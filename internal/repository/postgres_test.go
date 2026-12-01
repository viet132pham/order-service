package repository

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Test tích hợp (integration test) cho PostgresRepository: chạy với Postgres THẬT.
//
// Đọc TEST_DATABASE_URL (database orders_test, KHÁC database dev "orders", vì test
// TRUNCATE bảng). Không có biến này thì t.Skip, để `go test ./...` vẫn xanh trên máy
// không có Docker. Chạy thật: `make test-integration` (migrate orders_test rồi go test).
// Lỗi hay gặp: chưa migrate orders_test → lỗi "relation \"orders\" does not exist".

// testPool mở pool tới TEST_DATABASE_URL, tự đóng khi test xong. Không có biến → Skip.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("bỏ qua test Postgres: chưa đặt TEST_DATABASE_URL")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("mở pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatalf("không kết nối được TEST_DATABASE_URL: %v", err)
	}
	return pool
}

// truncate xóa sạch dữ liệu và đặt lại bộ đếm IDENTITY về 1 (RESTART IDENTITY), để test
// kiểm tra ID dùng chung được với bản in-memory. CASCADE vì order_items → orders → users có FK.
// Sau đó tạo sẵn 2 user (id 1 = userA, id 2 = userB): có khóa ngoại orders.user_id → users,
// thiếu user thì mọi INSERT đơn trong test đều lỗi FK.
// Email "seed-..." không trùng các email dùng trong runUserRepositoryTests.
func truncate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), "TRUNCATE users, orders, order_items RESTART IDENTITY CASCADE")
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
	_, err = pool.Exec(context.Background(),
		"INSERT INTO users (email, password_hash) VALUES ('seed-a@test.local', 'x'), ('seed-b@test.local', 'x')")
	if err != nil {
		t.Fatalf("seed users: %v", err)
	}
}

// TestPostgresRepository chạy CÙNG bộ test chung với bản in-memory.
func TestPostgresRepository(t *testing.T) {
	pool := testPool(t)
	runRepositoryTests(t, func(t *testing.T) OrderRepository {
		truncate(t, pool)
		return NewPostgresRepository(pool)
	})
}

// TestPostgresUserRepository chạy bộ test chung của UserRepository trên Postgres
// (trùng email → ErrEmailTaken nhờ lỗi 23505 của ràng buộc UNIQUE).
func TestPostgresUserRepository(t *testing.T) {
	pool := testPool(t)
	runUserRepositoryTests(t, func(t *testing.T) UserRepository {
		truncate(t, pool)
		return NewPostgresRepository(pool)
	})
}

// TestPostgresForeignKey: tạo đơn cho user_id chưa đăng ký → lỗi (khóa ngoại chặn),
// không phải âm thầm lưu đơn "mồ côi".
func TestPostgresForeignKey(t *testing.T) {
	pool := testPool(t)
	truncate(t, pool)
	if _, err := NewPostgresRepository(pool).Create(context.Background(), newOrder(999)); err == nil {
		t.Fatal("muốn lỗi khóa ngoại khi user 999 không tồn tại, được nil")
	}
}

// TestPostgresConcurrentUpdateStatus chứng minh SELECT ... FOR UPDATE có tác dụng.
//
// Hai goroutine cùng đổi MỘT đơn pending sang "paid" (vd hai webhook thanh toán trùng nhau).
// Có khóa dòng: goroutine sau phải chờ goroutine trước commit, đọc lại thấy "paid",
// paid→paid sai luật → đúng MỘT thành công, cái kia ErrInvalidTransition.
// Không khóa: cả hai cùng đọc "pending", cùng ghi → cả hai thành công (test fail).
//
// Không dùng cặp paid/cancelled như mô tả task: paid→cancelled là chuyển HỢP LỆ, nên nếu
// "paid" chạy trước thì cả hai đều thành công dù có khóa → test sai ngẫu nhiên.
// Lặp 20 lần cho chắc, vì một lần chạy có thể tình cờ không chen nhau.
func TestPostgresConcurrentUpdateStatus(t *testing.T) {
	pool := testPool(t)
	truncate(t, pool)
	repo := NewPostgresRepository(pool)
	ctx := context.Background()

	for round := 0; round < 20; round++ {
		created, err := repo.Create(ctx, newOrder(userA))
		if err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		start := make(chan struct{}) // "vạch xuất phát": hai goroutine cùng chạy một lúc
		errs := make([]error, 2)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = repo.UpdateStatus(ctx, userA, created.ID, StatusPaid)
			}()
		}
		close(start)
		wg.Wait()

		ok, conflict := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case errors.Is(err, ErrInvalidTransition):
				conflict++
			default:
				t.Fatalf("lượt %d: lỗi không mong đợi: %v", round, err)
			}
		}
		if ok != 1 || conflict != 1 {
			t.Fatalf("lượt %d: muốn đúng 1 thành công + 1 ErrInvalidTransition, được %d thành công, %d xung đột", round, ok, conflict)
		}
		saved, _ := repo.GetByID(ctx, userA, created.ID)
		if saved.Status != StatusPaid {
			t.Fatalf("lượt %d: trạng thái cuối phải là paid, được %s", round, saved.Status)
		}
	}
}

// TestPostgresCreateRollback: item thứ hai vi phạm CHECK (quantity = 0, gọi thẳng repo,
// bỏ qua validate của handler) → Create trả lỗi VÀ bảng orders không có thêm dòng nào.
// Chứng minh INSERT orders + INSERT order_items nằm trong một transaction.
func TestPostgresCreateRollback(t *testing.T) {
	pool := testPool(t)
	truncate(t, pool)
	repo := NewPostgresRepository(pool)
	ctx := context.Background()

	bad := newOrder(userA)
	bad.Items = append(bad.Items, OrderItem{ProductID: 2, Quantity: 0, Price: 1})
	if _, err := repo.Create(ctx, bad); err == nil {
		t.Fatal("muốn lỗi CHECK quantity > 0, được nil")
	}

	var orders, items int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM orders), (SELECT count(*) FROM order_items)").Scan(&orders, &items); err != nil {
		t.Fatal(err)
	}
	if orders != 0 || items != 0 {
		t.Fatalf("transaction chưa rollback: còn %d đơn, %d item", orders, items)
	}
}
