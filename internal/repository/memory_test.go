package repository

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// newOrder tạo một đơn mẫu ở trạng thái pending để test dùng chung.
func newOrder(userID int64) Order {
	return Order{
		UserID: userID,
		Status: StatusPending,
		Items:  []OrderItem{{ProductID: 1, Quantity: 2, Price: 50000}},
		Total:  100000,
	}
}

// TestCreateThenGet: tạo đơn rồi lấy lại phải ra đúng dữ liệu, ID tự tăng từ 1.
func TestCreateThenGet(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()

	created, err := repo.Create(ctx, newOrder(7))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID != 1 || created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatalf("Create phải gán ID=1 và thời gian, được %+v", created)
	}

	got, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.UserID != 7 || got.Total != 100000 || got.Status != StatusPending || len(got.Items) != 1 {
		t.Fatalf("lấy lại sai dữ liệu: %+v", got)
	}

	second, _ := repo.Create(ctx, newOrder(8))
	if second.ID != 2 {
		t.Fatalf("ID phải tự tăng lên 2, được %d", second.ID)
	}
}

// TestGetByIDNotFound: id không tồn tại phải trả ErrNotFound.
func TestGetByIDNotFound(t *testing.T) {
	_, err := NewMemoryRepository().GetByID(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("muốn ErrNotFound, được %v", err)
	}
}

// TestCreateCopiesItems: caller sửa slice Items sau khi Create/GetByID
// không được làm đổi dữ liệu đang lưu trong repo.
func TestCreateCopiesItems(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()

	in := newOrder(1)
	created, _ := repo.Create(ctx, in)
	in.Items[0].Price = 1      // sửa slice đã truyền vào
	created.Items[0].Price = 2 // sửa slice được trả về
	got, _ := repo.GetByID(ctx, created.ID)
	got.Items[0].Price = 3 // sửa slice lấy ra

	again, _ := repo.GetByID(ctx, created.ID)
	if again.Items[0].Price != 50000 {
		t.Fatalf("dữ liệu trong repo bị sửa từ bên ngoài: price=%d", again.Items[0].Price)
	}
}

// TestListPagination: 5 đơn (id 1..5), mới nhất trước, kiểm tra nhiều cặp limit/offset.
func TestListPagination(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	for i := 0; i < 5; i++ {
		repo.Create(ctx, newOrder(1))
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.List(ctx, tt.limit, tt.offset)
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
			}
		})
	}
}

// TestUpdateStatus: chạy qua mọi cặp trạng thái, so với luật trong TASKS.md.
func TestUpdateStatus(t *testing.T) {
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
				repo := NewMemoryRepository()
				o := newOrder(1)
				o.Status = from
				created, _ := repo.Create(ctx, o)

				got, err := repo.UpdateStatus(ctx, created.ID, to)
				if allowed[[2]Status{from, to}] {
					if err != nil || got.Status != to {
						t.Fatalf("muốn thành công sang %s, được %+v, err=%v", to, got, err)
					}
					saved, _ := repo.GetByID(ctx, created.ID)
					if saved.Status != to {
						t.Fatalf("trạng thái chưa được lưu: %s", saved.Status)
					}
					return
				}
				if !errors.Is(err, ErrInvalidTransition) {
					t.Fatalf("muốn ErrInvalidTransition, được %v", err)
				}
				saved, _ := repo.GetByID(ctx, created.ID)
				if saved.Status != from {
					t.Fatalf("chuyển sai luật mà trạng thái vẫn bị đổi thành %s", saved.Status)
				}
			})
		}
	}
}

// TestUpdateStatusNotFound: đổi trạng thái đơn không tồn tại → ErrNotFound.
func TestUpdateStatusNotFound(t *testing.T) {
	_, err := NewMemoryRepository().UpdateStatus(context.Background(), 42, StatusPaid)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("muốn ErrNotFound, được %v", err)
	}
}

// TestStatusValid: 4 trạng thái hợp lệ, chuỗi lạ thì không.
func TestStatusValid(t *testing.T) {
	for _, s := range []Status{StatusPending, StatusPaid, StatusShipped, StatusCancelled} {
		if !s.Valid() {
			t.Errorf("%s phải hợp lệ", s)
		}
	}
	for _, s := range []Status{"", "done", "PAID"} {
		if s.Valid() {
			t.Errorf("%q không được hợp lệ", s)
		}
	}
}

// TestConcurrentAccess: nhiều goroutine cùng tạo/đọc/đổi trạng thái.
// Chỉ có ý nghĩa khi chạy với -race: thiếu mutex thì race detector báo lỗi.
func TestConcurrentAccess(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o, _ := repo.Create(ctx, newOrder(1))
			repo.GetByID(ctx, o.ID)
			repo.List(ctx, 10, 0)
			repo.UpdateStatus(ctx, o.ID, StatusPaid)
		}()
	}
	wg.Wait()

	all, _ := repo.List(ctx, 100, 0)
	if len(all) != 50 {
		t.Fatalf("muốn 50 đơn, được %d", len(all))
	}
}
