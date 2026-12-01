package repository

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// Bộ test DÙNG CHUNG cho mọi bản cài đặt OrderRepository (Memory, Postgres).
//
// Hai bản phải qua CÙNG một bộ test: đây là cách chứng minh "đổi bản cài đặt mà handler
// không cần biết". Nếu bản Postgres trả khác bản Memory ở chỗ nào (thứ tự, nil vs [],
// mã lỗi, múi giờ) thì test ở đây báo ngay.
//
// newRepo phải trả một repo KHÔNG CÓ ĐƠN NÀO, ID đơn bắt đầu từ 1 (bản Postgres TRUNCATE ...
// RESTART IDENTITY), và đơn của userA, userB phải lưu được (bản Postgres tạo sẵn 2 user này
// vì có khóa ngoại orders.user_id → users).
// Các test con chạy tuần tự (không t.Parallel) vì bản Postgres dùng chung một database.

// Hai user dùng trong test. Bản Postgres tạo sẵn đúng 2 user này (id 1, 2) sau TRUNCATE.
const (
	userA int64 = 1
	userB int64 = 2
)

// newOrder tạo một đơn mẫu ở trạng thái pending.
func newOrder(userID int64) Order {
	return Order{
		UserID: userID,
		Status: StatusPending,
		Items:  []OrderItem{{ProductID: 1, Quantity: 2, Price: 50000}},
		Total:  100000,
	}
}

// runRepositoryTests chạy toàn bộ bộ test chung trên repo do newRepo tạo ra.
func runRepositoryTests(t *testing.T, newRepo func(t *testing.T) OrderRepository) {
	t.Run("CreateThenGet", func(t *testing.T) { testCreateThenGet(t, newRepo(t)) })
	t.Run("GetByIDNotFound", func(t *testing.T) { testGetByIDNotFound(t, newRepo(t)) })
	t.Run("CreateCopiesItems", func(t *testing.T) { testCreateCopiesItems(t, newRepo(t)) })
	t.Run("ItemsKeepOrder", func(t *testing.T) { testItemsKeepOrder(t, newRepo(t)) })
	t.Run("ListPagination", func(t *testing.T) { testListPagination(t, newRepo(t)) })
	t.Run("TimesAreUTC", func(t *testing.T) { testTimesAreUTC(t, newRepo(t)) })
	t.Run("UpdateStatus", func(t *testing.T) { testUpdateStatus(t, newRepo) })
	t.Run("UpdateStatusNotFound", func(t *testing.T) { testUpdateStatusNotFound(t, newRepo(t)) })
	t.Run("ConcurrentAccess", func(t *testing.T) { testConcurrentAccess(t, newRepo(t)) })
	t.Run("OtherUserCannotSee", func(t *testing.T) { testOtherUserCannotSee(t, newRepo(t)) })
	t.Run("ListOnlyOwnOrders", func(t *testing.T) { testListOnlyOwnOrders(t, newRepo(t)) })
}

// testCreateThenGet: tạo đơn rồi lấy lại phải ra đúng dữ liệu, ID tự tăng từ 1.
func testCreateThenGet(t *testing.T, repo OrderRepository) {
	ctx := context.Background()

	created, err := repo.Create(ctx, newOrder(userA))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID != 1 || created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatalf("Create phải gán ID=1 và thời gian, được %+v", created)
	}

	got, err := repo.GetByID(ctx, userA, created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.UserID != userA || got.Total != 100000 || got.Status != StatusPending || len(got.Items) != 1 ||
		got.Items[0] != (OrderItem{ProductID: 1, Quantity: 2, Price: 50000}) {
		t.Fatalf("lấy lại sai dữ liệu: %+v", got)
	}
	if !got.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("created_at lấy lại (%v) khác lúc tạo (%v)", got.CreatedAt, created.CreatedAt)
	}

	second, _ := repo.Create(ctx, newOrder(userB))
	if second.ID != 2 {
		t.Fatalf("ID phải tự tăng lên 2, được %d", second.ID)
	}
}

// testGetByIDNotFound: id không tồn tại phải trả ErrNotFound.
func testGetByIDNotFound(t *testing.T, repo OrderRepository) {
	_, err := repo.GetByID(context.Background(), userA, 999)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("muốn ErrNotFound, được %v", err)
	}
}

// testCreateCopiesItems: caller sửa slice Items sau khi Create/GetByID
// không được làm đổi dữ liệu đang lưu trong repo.
func testCreateCopiesItems(t *testing.T, repo OrderRepository) {
	ctx := context.Background()

	in := newOrder(userA)
	created, _ := repo.Create(ctx, in)
	in.Items[0].Price = 1      // sửa slice đã truyền vào
	created.Items[0].Price = 2 // sửa slice được trả về
	got, _ := repo.GetByID(ctx, userA, created.ID)
	got.Items[0].Price = 3 // sửa slice lấy ra

	again, _ := repo.GetByID(ctx, userA, created.ID)
	if again.Items[0].Price != 50000 {
		t.Fatalf("dữ liệu trong repo bị sửa từ bên ngoài: price=%d", again.Items[0].Price)
	}
}

// testItemsKeepOrder: items trả về đúng thứ tự client gửi (không sắp theo product_id),
// và List gắn đúng items cho từng đơn (không lẫn items của đơn khác).
func testItemsKeepOrder(t *testing.T, repo OrderRepository) {
	ctx := context.Background()
	a := newOrder(userA)
	a.Items = []OrderItem{{ProductID: 30, Quantity: 1, Price: 1}, {ProductID: 10, Quantity: 2, Price: 2}, {ProductID: 20, Quantity: 3, Price: 3}}
	b := newOrder(userA) // cùng user để List trả cả hai đơn
	b.Items = []OrderItem{{ProductID: 99, Quantity: 9, Price: 9}}
	ca, _ := repo.Create(ctx, a)
	cb, _ := repo.Create(ctx, b)

	got, _ := repo.GetByID(ctx, userA, ca.ID)
	if !equalItems(got.Items, a.Items) {
		t.Fatalf("GetByID: items sai thứ tự/nội dung: %+v", got.Items)
	}
	list, _ := repo.List(ctx, userA, 10, 0)
	if len(list) != 2 || list[0].ID != cb.ID || !equalItems(list[0].Items, b.Items) || !equalItems(list[1].Items, a.Items) {
		t.Fatalf("List: items gắn sai đơn: %+v", list)
	}
}

// equalItems so sánh hai slice item theo đúng thứ tự.
func equalItems(a, b []OrderItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// testListPagination: 5 đơn (id 1..5), mới nhất trước, kiểm tra nhiều cặp limit/offset.
func testListPagination(t *testing.T, repo OrderRepository) {
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := repo.Create(ctx, newOrder(userA)); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name          string
		limit, offset int
		wantIDs       []int64
	}{
		{"trang đầu", 2, 0, []int64{5, 4}},
		{"trang giữa", 2, 2, []int64{3, 2}},
		{"trang cuối thiếu", 2, 4, []int64{1}},
		{"offset vượt quá", 2, 10, []int64{}},
		{"limit lớn hơn tổng", 100, 0, []int64{5, 4, 3, 2, 1}},
		{"offset âm coi như 0", 1, -3, []int64{5}},
		{"limit 0", 0, 0, []int64{}},
		{"offset vượt int32", 2, 3_000_000_000, []int64{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.List(ctx, userA, tt.limit, tt.offset)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if got == nil {
				t.Fatal("List phải trả slice rỗng, không phải nil")
			}
			if len(got) != len(tt.wantIDs) {
				t.Fatalf("muốn %d đơn, được %d", len(tt.wantIDs), len(got))
			}
			for i, o := range got {
				if o.ID != tt.wantIDs[i] {
					t.Fatalf("vị trí %d: muốn ID %d, được %d", i, tt.wantIDs[i], o.ID)
				}
				if len(o.Items) != 1 {
					t.Fatalf("đơn %d phải có đủ 1 item, được %d", o.ID, len(o.Items))
				}
			}
		})
	}
}

// testTimesAreUTC: mọi hàm trả CreatedAt/UpdatedAt ở múi giờ UTC (JSON ra "...Z").
// Bản Postgres dễ sai chỗ này vì pgx trả time theo múi giờ của máy.
func testTimesAreUTC(t *testing.T, repo OrderRepository) {
	ctx := context.Background()
	check := func(where string, o Order) {
		t.Helper()
		if o.CreatedAt.Location() != time.UTC || o.UpdatedAt.Location() != time.UTC {
			t.Fatalf("%s: thời gian phải là UTC, được %v / %v", where, o.CreatedAt, o.UpdatedAt)
		}
	}
	created, _ := repo.Create(ctx, newOrder(userA))
	check("Create", created)
	got, _ := repo.GetByID(ctx, userA, created.ID)
	check("GetByID", got)
	list, _ := repo.List(ctx, userA, 1, 0)
	check("List", list[0])
	updated, _ := repo.UpdateStatus(ctx, userA, created.ID, StatusPaid)
	check("UpdateStatus", updated)
	if updated.UpdatedAt.Before(created.UpdatedAt) {
		t.Fatalf("updated_at sau khi đổi trạng thái (%v) không được sớm hơn lúc tạo (%v)", updated.UpdatedAt, created.UpdatedAt)
	}
}

// testUpdateStatus: chạy qua mọi cặp trạng thái, so với luật trong TASKS.md.
// Mỗi cặp dùng một repo mới (newRepo) để không ảnh hưởng nhau.
func testUpdateStatus(t *testing.T, newRepo func(t *testing.T) OrderRepository) {
	all := []Status{StatusPending, StatusPaid, StatusShipped, StatusCancelled}
	allowed := map[[2]Status]bool{
		{StatusPending, StatusPaid}:      true,
		{StatusPending, StatusCancelled}: true,
		{StatusPaid, StatusShipped}:      true,
		{StatusPaid, StatusCancelled}:    true,
	}
	ctx := context.Background()

	for _, from := range all {
		for _, to := range all {
			t.Run(string(from)+"->"+string(to), func(t *testing.T) {
				repo := newRepo(t)
				o := newOrder(userA)
				o.Status = from
				created, err := repo.Create(ctx, o)
				if err != nil {
					t.Fatal(err)
				}

				got, err := repo.UpdateStatus(ctx, userA, created.ID, to)
				if allowed[[2]Status{from, to}] {
					if err != nil || got.Status != to || len(got.Items) != 1 {
						t.Fatalf("muốn thành công sang %s, được %+v, err=%v", to, got, err)
					}
					saved, _ := repo.GetByID(ctx, userA, created.ID)
					if saved.Status != to {
						t.Fatalf("trạng thái chưa được lưu: %s", saved.Status)
					}
					return
				}
				if !errors.Is(err, ErrInvalidTransition) {
					t.Fatalf("muốn ErrInvalidTransition, được %v", err)
				}
				saved, _ := repo.GetByID(ctx, userA, created.ID)
				if saved.Status != from {
					t.Fatalf("chuyển sai luật mà trạng thái vẫn bị đổi thành %s", saved.Status)
				}
			})
		}
	}
}

// testUpdateStatusNotFound: đổi trạng thái đơn không tồn tại → ErrNotFound.
func testUpdateStatusNotFound(t *testing.T, repo OrderRepository) {
	_, err := repo.UpdateStatus(context.Background(), userA, 42, StatusPaid)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("muốn ErrNotFound, được %v", err)
	}
}

// testConcurrentAccess: nhiều goroutine cùng tạo/đọc/đổi trạng thái.
// Bản Memory: chạy với -race thì thiếu mutex sẽ bị báo. Bản Postgres: kiểm tra pool
// dùng song song được và không mất đơn nào.
func testConcurrentAccess(t *testing.T, repo OrderRepository) {
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 50)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o, err := repo.Create(ctx, newOrder(userA))
			if err != nil {
				errs <- err
				return
			}
			repo.GetByID(ctx, userA, o.ID)
			repo.List(ctx, userA, 10, 0)
			if _, err := repo.UpdateStatus(ctx, userA, o.ID, StatusPaid); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("lỗi khi chạy song song: %v", err)
	}

	all, _ := repo.List(ctx, userA, 100, 0)
	if len(all) != 50 {
		t.Fatalf("muốn 50 đơn, được %d", len(all))
	}
}

// testOtherUserCannotSee: user B không đọc, không đổi trạng thái được đơn của user A.
// Phải ra ErrNotFound (giống đơn không tồn tại, handler trả 404), và đơn của A không bị đổi.
func testOtherUserCannotSee(t *testing.T, repo OrderRepository) {
	ctx := context.Background()
	created, err := repo.Create(ctx, newOrder(userA))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.GetByID(ctx, userB, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("B đọc đơn của A: muốn ErrNotFound, được %v", err)
	}
	if _, err := repo.UpdateStatus(ctx, userB, created.ID, StatusPaid); !errors.Is(err, ErrNotFound) {
		t.Fatalf("B đổi đơn của A: muốn ErrNotFound, được %v", err)
	}
	if list, _ := repo.List(ctx, userB, 100, 0); len(list) != 0 {
		t.Fatalf("B list phải rỗng, được %d đơn", len(list))
	}
	saved, err := repo.GetByID(ctx, userA, created.ID)
	if err != nil || saved.Status != StatusPending {
		t.Fatalf("đơn của A bị đổi bởi B: %+v, err=%v", saved, err)
	}
}

// testListOnlyOwnOrders: đơn của hai user xen kẽ nhau (id 1..5: A, B, A, B, A).
// List của mỗi user chỉ ra đơn của mình, mới nhất trước, và offset/limit tính trên đơn CỦA
// user đó (không phải trên toàn bảng). Bắt lỗi bản Memory trừ offset thẳng vào ID.
func testListOnlyOwnOrders(t *testing.T, repo OrderRepository) {
	ctx := context.Background()
	for _, u := range []int64{userA, userB, userA, userB, userA} {
		if _, err := repo.Create(ctx, newOrder(u)); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name          string
		user          int64
		limit, offset int
		wantIDs       []int64
	}{
		{"A tất cả", userA, 10, 0, []int64{5, 3, 1}},
		{"A trang 1", userA, 2, 0, []int64{5, 3}},
		{"A offset 1", userA, 2, 1, []int64{3, 1}},
		{"A offset 2", userA, 2, 2, []int64{1}},
		{"A offset 3 → rỗng", userA, 2, 3, []int64{}},
		{"B tất cả", userB, 10, 0, []int64{4, 2}},
		{"user không có đơn", 99, 10, 0, []int64{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.List(ctx, tt.user, tt.limit, tt.offset)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || len(got) != len(tt.wantIDs) {
				t.Fatalf("muốn %v, được %+v", tt.wantIDs, got)
			}
			for i, o := range got {
				if o.ID != tt.wantIDs[i] || o.UserID != tt.user {
					t.Fatalf("vị trí %d: muốn id %d của user %d, được id %d của user %d", i, tt.wantIDs[i], tt.user, o.ID, o.UserID)
				}
			}
		})
	}
}

// runUserRepositoryTests: bộ test chung cho UserRepository (Memory và Postgres).
// newRepo phải trả repo KHÔNG có user nào trùng các email dùng ở đây.
func runUserRepositoryTests(t *testing.T, newRepo func(t *testing.T) UserRepository) {
	ctx := context.Background()

	t.Run("CreateThenGet", func(t *testing.T) {
		repo := newRepo(t)
		u, err := repo.CreateUser(ctx, "an@example.com", "hash-1")
		if err != nil {
			t.Fatal(err)
		}
		if u.ID <= 0 || u.Email != "an@example.com" || u.PasswordHash != "hash-1" || u.CreatedAt.Location() != time.UTC {
			t.Fatalf("user tạo ra sai: %+v", u)
		}
		got, err := repo.GetUserByEmail(ctx, "an@example.com")
		if err != nil || got.ID != u.ID || got.PasswordHash != "hash-1" || !got.CreatedAt.Equal(u.CreatedAt) {
			t.Fatalf("lấy lại sai: %+v, err=%v", got, err)
		}
		other, err := repo.CreateUser(ctx, "binh@example.com", "hash-2")
		if err != nil || other.ID == u.ID {
			t.Fatalf("user thứ hai phải có id khác: %+v, err=%v", other, err)
		}
	})

	t.Run("DuplicateEmail", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.CreateUser(ctx, "an@example.com", "hash-1"); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.CreateUser(ctx, "an@example.com", "hash-2"); !errors.Is(err, ErrEmailTaken) {
			t.Fatalf("muốn ErrEmailTaken, được %v", err)
		}
		// Hash cũ không bị ghi đè.
		got, _ := repo.GetUserByEmail(ctx, "an@example.com")
		if got.PasswordHash != "hash-1" {
			t.Fatalf("hash bị ghi đè: %q", got.PasswordHash)
		}
	})

	t.Run("NotFound", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.GetUserByEmail(ctx, "khongco@example.com"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("muốn ErrNotFound, được %v", err)
		}
	})
}
