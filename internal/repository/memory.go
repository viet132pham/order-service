package repository

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

// MemoryRepository lưu đơn hàng trong RAM (map). Dùng cho Stage 1 và cho test.
// Tắt chương trình là mất hết dữ liệu; Stage 2 thay bằng Postgres.
//
// Vì sao cần mutex: server Go xử lý mỗi request trong một goroutine riêng, nhiều
// request chạy song song. Map của Go KHÔNG an toàn khi vừa đọc vừa ghi cùng lúc:
// có thể hỏng dữ liệu hoặc panic "concurrent map writes" (gọi là data race).
// sync.RWMutex cho phép nhiều goroutine ĐỌC cùng lúc (RLock), nhưng khi GHI (Lock)
// thì chỉ một goroutine được vào, các goroutine khác phải chờ.
type MemoryRepository struct {
	mu     sync.RWMutex
	orders map[int64]Order
	lastID int64 // ID lớn nhất đã cấp; đơn mới nhận lastID+1
}

// Kiểm tra lúc biên dịch: MemoryRepository phải cài đủ các hàm của OrderRepository.
// Thiếu hàm nào thì lỗi build ngay ở đây, thay vì lỗi ở nơi khác khó hiểu hơn.
var _ OrderRepository = (*MemoryRepository)(nil)

// NewMemoryRepository tạo repository rỗng.
// Phải tạo bằng hàm này: dùng MemoryRepository{} trực tiếp thì map là nil,
// ghi vào map nil sẽ panic.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{orders: make(map[int64]Order)}
}

// now trả thời điểm hiện tại theo UTC, cắt tới micro giây.
// UTC: JSON ra dạng "...Z" đúng RFC 3339 như bảng CHỐT, không phụ thuộc múi giờ máy chủ.
// Micro giây: Postgres (Stage 2) chỉ lưu tới micro giây; cắt sẵn để format response
// không đổi khi chuyển từ in-memory sang Postgres.
func now() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

// cloneOrder trả bản sao của o với slice Items riêng.
//
// Vì sao cần: slice trong Go chỉ là "con trỏ" tới mảng bên dưới. Nếu lưu nguyên
// o.Items, caller sửa slice của họ sau khi Create thì dữ liệu trong repo cũng đổi
// theo mà không qua mutex → data race. Nên sao chép cả khi nhận vào lẫn khi trả ra.
func cloneOrder(o Order) Order {
	o.Items = slices.Clone(o.Items)
	return o
}

// Create gán ID tự tăng và thời gian tạo/cập nhật, rồi lưu đơn.
func (r *MemoryRepository) Create(_ context.Context, o Order) (Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.lastID++
	now := now()
	o.ID = r.lastID
	o.CreatedAt = now
	o.UpdatedAt = now

	r.orders[o.ID] = cloneOrder(o)
	return cloneOrder(o), nil
}

// GetByID lấy đơn theo id, không có thì trả ErrNotFound.
func (r *MemoryRepository) GetByID(_ context.Context, id int64) (Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	o, ok := r.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return cloneOrder(o), nil
}

// List trả các đơn mới nhất trước (created_at DESC, id DESC), bỏ qua offset đơn đầu,
// lấy tối đa limit đơn.
//
// ID được cấp tăng dần trong cùng một Lock với CreatedAt, nên ID lớn hơn = tạo sau
// (hoặc cùng lúc) → sắp theo ID giảm dần là đủ, đúng thứ tự created_at DESC, id DESC.
// Map không có thứ tự, nên không duyệt map. Vì repo không có hàm xóa, ID luôn liền
// nhau từ 1 đến lastID, nên đơn thứ offset+1 (tính từ mới nhất) có ID = lastID-offset
// → duyệt lùi từ đó về 1, chỉ tốn đúng limit bước.
// ponytail: dựa vào việc không có Delete; nếu thêm Delete thì phải gom key rồi sort.
func (r *MemoryRepository) List(_ context.Context, limit, offset int) ([]Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if offset < 0 {
		offset = 0
	}
	// Khởi tạo slice rỗng (không phải nil) để khi trả JSON ra là [] chứ không phải null.
	result := []Order{}
	// offset >= lastID thì id bắt đầu <= 0, vòng lặp không chạy → trả [].
	for id := r.lastID - int64(offset); id >= 1 && len(result) < limit; id-- {
		result = append(result, cloneOrder(r.orders[id]))
	}
	return result, nil
}

// UpdateStatus đổi trạng thái đơn nếu đúng luật chuyển (xem CanTransition).
//
// Đọc, kiểm tra và ghi nằm trong CÙNG một lần Lock. Nếu tách ra (RLock để đọc,
// mở khóa, rồi Lock để ghi) thì hai request "paid" và "cancelled" có thể cùng
// thấy đơn đang pending và cùng ghi đè nhau → sai luật.
func (r *MemoryRepository) UpdateStatus(_ context.Context, id int64, to Status) (Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	o, ok := r.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	if !CanTransition(o.Status, to) {
		// %w bọc lỗi gốc để handler vẫn nhận ra bằng errors.Is(err, ErrInvalidTransition).
		return Order{}, fmt.Errorf("%w: %s to %s", ErrInvalidTransition, o.Status, to)
	}

	o.Status = to
	o.UpdatedAt = now()
	r.orders[id] = o
	return cloneOrder(o), nil
}
