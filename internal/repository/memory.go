package repository

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

// MemoryRepository lưu đơn hàng và user trong RAM (map). Dùng cho Stage 1 và cho test.
// Tắt chương trình là mất hết dữ liệu; Stage 2 thay bằng Postgres.
//
// Vì sao cần mutex: server Go xử lý mỗi request trong một goroutine riêng, nhiều
// request chạy song song. Map của Go KHÔNG an toàn khi vừa đọc vừa ghi cùng lúc:
// có thể hỏng dữ liệu hoặc panic "concurrent map writes" (gọi là data race).
// sync.RWMutex cho phép nhiều goroutine ĐỌC cùng lúc (RLock), nhưng khi GHI (Lock)
// thì chỉ một goroutine được vào, các goroutine khác phải chờ.
//
// Bản này KHÔNG kiểm tra khóa ngoại (đơn của user_id chưa đăng ký vẫn lưu được), khác
// Postgres. Đủ cho test handler; muốn kiểm FK thì xem test Postgres.
type MemoryRepository struct {
	mu         sync.RWMutex
	orders     map[int64]Order
	lastID     int64           // ID đơn lớn nhất đã cấp; đơn mới nhận lastID+1
	users      map[string]User // key = email (đã chuẩn hóa), giống ràng buộc UNIQUE của Postgres
	lastUserID int64           // ID user lớn nhất đã cấp
}

// Kiểm tra lúc biên dịch: MemoryRepository phải cài đủ các hàm của cả hai interface.
// Thiếu hàm nào thì lỗi build ngay ở đây, thay vì lỗi ở nơi khác khó hiểu hơn.
var (
	_ OrderRepository = (*MemoryRepository)(nil)
	_ UserRepository  = (*MemoryRepository)(nil)
)

// NewMemoryRepository tạo repository rỗng.
// Phải tạo bằng hàm này: dùng MemoryRepository{} trực tiếp thì map là nil,
// ghi vào map nil sẽ panic.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{orders: make(map[int64]Order), users: make(map[string]User)}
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

// GetByID lấy đơn theo id của userID. Không có, hoặc đơn của user khác → ErrNotFound.
func (r *MemoryRepository) GetByID(_ context.Context, userID, id int64) (Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	o, ok := r.orders[id]
	if !ok || o.UserID != userID {
		return Order{}, ErrNotFound
	}
	return cloneOrder(o), nil
}

// List trả các đơn CỦA userID, mới nhất trước (created_at DESC, id DESC), bỏ qua offset
// đơn đầu (tính trong các đơn của user đó), lấy tối đa limit đơn.
//
// ID được cấp tăng dần trong cùng một Lock với CreatedAt, nên ID lớn hơn = tạo sau
// (hoặc cùng lúc) → duyệt ID giảm dần là đúng thứ tự created_at DESC, id DESC.
// Map không có thứ tự, nên không duyệt map mà duyệt lùi từ lastID về 1 (repo không có
// hàm xóa nên ID liền nhau). Đơn của user khác thì bỏ qua; đơn của user thì đếm offset
// trước rồi mới lấy.
// Lỗi hay gặp: trừ offset vào ID như bản cũ (lastID - offset) → sai, vì offset tính trên
// đơn CỦA user, còn ID là của mọi user.
// ponytail: quét O(tổng số đơn) mỗi lần gọi; đủ cho test. Cần nhanh thì thêm map
// userID → []id. Dựa vào việc không có Delete; nếu thêm Delete thì phải bỏ qua ID trống.
func (r *MemoryRepository) List(_ context.Context, userID int64, limit, offset int) ([]Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Khởi tạo slice rỗng (không phải nil) để khi trả JSON ra là [] chứ không phải null.
	result := []Order{}
	skipped := 0 // số đơn của user đã bỏ qua vì offset; offset âm thì coi như 0
	for id := r.lastID; id >= 1 && len(result) < limit; id-- {
		o := r.orders[id]
		if o.UserID != userID {
			continue
		}
		if skipped < offset {
			skipped++
			continue
		}
		result = append(result, cloneOrder(o))
	}
	return result, nil
}

// UpdateStatus đổi trạng thái đơn nếu đúng luật chuyển (xem CanTransition).
//
// Đọc, kiểm tra và ghi nằm trong CÙNG một lần Lock. Nếu tách ra (RLock để đọc,
// mở khóa, rồi Lock để ghi) thì hai request "paid" và "cancelled" có thể cùng
// thấy đơn đang pending và cùng ghi đè nhau → sai luật.
// Đơn của user khác trả ErrNotFound và KHÔNG bị đổi.
func (r *MemoryRepository) UpdateStatus(_ context.Context, userID, id int64, to Status) (Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	o, ok := r.orders[id]
	if !ok || o.UserID != userID {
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

// CreateUser tạo user mới với ID tự tăng. Email đã có → ErrEmailTaken.
// Kiểm tra trùng và ghi nằm trong CÙNG một Lock: hai request đăng ký cùng email chạy song
// song thì chỉ một cái thành công (giống ràng buộc UNIQUE của Postgres).
func (r *MemoryRepository) CreateUser(_ context.Context, email, passwordHash string) (User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.users[email]; ok {
		return User{}, ErrEmailTaken
	}
	r.lastUserID++
	u := User{ID: r.lastUserID, Email: email, PasswordHash: passwordHash, CreatedAt: now()}
	r.users[email] = u
	return u, nil
}

// GetUserByEmail tìm user theo email (so nguyên văn). Không có → ErrNotFound.
func (r *MemoryRepository) GetUserByEmail(_ context.Context, email string) (User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	u, ok := r.users[email]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}
