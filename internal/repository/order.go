// Package repository là tầng lưu trữ đơn hàng (order) và người dùng (user).
//
// Repository (kho dữ liệu) là lớp duy nhất biết dữ liệu nằm ở đâu (RAM, Postgres...).
// Handler HTTP chỉ gọi qua interface OrderRepository, không biết bên dưới là gì.
package repository

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Status là trạng thái của đơn hàng.
// Dùng kiểu riêng (không dùng string trơn) để trình biên dịch nhắc khi truyền nhầm
// một chuỗi bất kỳ vào chỗ cần trạng thái.
type Status string

// Các trạng thái hợp lệ của đơn hàng.
const (
	StatusPending   Status = "pending"   // vừa tạo, chờ thanh toán
	StatusPaid      Status = "paid"      // đã thanh toán
	StatusShipped   Status = "shipped"   // đã giao cho đơn vị vận chuyển
	StatusCancelled Status = "cancelled" // đã hủy
)

// transitions là bảng luật chuyển trạng thái: từ trạng thái (key) được phép sang
// những trạng thái nào (value). Trạng thái không có trong bảng (shipped, cancelled)
// là trạng thái cuối, không chuyển đi đâu được nữa.
var transitions = map[Status][]Status{
	StatusPending: {StatusPaid, StatusCancelled},
	StatusPaid:    {StatusShipped, StatusCancelled},
}

// Valid cho biết s có phải một trong 4 trạng thái hợp lệ không.
// Handler dùng hàm này để trả 400 khi client gửi trạng thái lạ (vd "done"),
// phân biệt với 409 khi trạng thái hợp lệ nhưng sai luật chuyển.
func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusPaid, StatusShipped, StatusCancelled:
		return true
	}
	return false
}

// CanTransition trả true nếu được phép chuyển đơn từ trạng thái from sang to.
// Ví dụ: pending→paid được, shipped→pending không được.
// Lưu ý: from == to (vd paid→paid) cũng trả false vì không có trong bảng luật.
func CanTransition(from, to Status) bool {
	return slices.Contains(transitions[from], to)
}

// Các lỗi chuẩn của repository. Handler so sánh bằng errors.Is để chọn HTTP status:
// ErrNotFound → 404 (hoặc 401 khi login), ErrInvalidTransition → 409, ErrEmailTaken → 409.
// Lỗi thường gặp: so sánh bằng `err == ErrNotFound` sẽ sai khi lỗi đã bị bọc
// (wrap) bằng fmt.Errorf("%w"), nên luôn dùng errors.Is.
var (
	ErrNotFound          = errors.New("not found") // dùng chung cho đơn và user
	ErrInvalidTransition = errors.New("invalid status transition")
	ErrEmailTaken        = errors.New("email already registered")
)

// OrderItem là một dòng sản phẩm trong đơn.
// Tiền (Price) là int64 theo đơn vị nhỏ nhất (VND), KHÔNG dùng float:
// float cộng dồn bị sai số (0.1 + 0.2 != 0.3), không chấp nhận được với tiền.
type OrderItem struct {
	ProductID int64 `json:"product_id"`
	Quantity  int64 `json:"quantity"`
	Price     int64 `json:"price"` // đơn giá, VND
}

// Order là một đơn hàng. Tag `json:"..."` quy định tên field khi trả ra API.
type Order struct {
	ID        int64       `json:"id"`      // repository tự gán khi Create
	UserID    int64       `json:"user_id"` // chủ đơn; từ Stage 3 handler gán từ JWT, không lấy từ body
	Status    Status      `json:"status"`
	Items     []OrderItem `json:"items"`
	Total     int64       `json:"total"` // tổng tiền VND, handler tính từ Items
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// OrderRepository là "hợp đồng" mà mọi kiểu lưu trữ đơn hàng phải tuân theo.
//
// Vì sao cần interface: Stage 1 lưu trong RAM (MemoryRepository), Stage 2 đổi sang
// Postgres. Handler chỉ phụ thuộc interface này, nên khi đổi sang Postgres chỉ cần
// viết bản cài đặt mới và truyền vào ở main.go, handler không sửa dòng nào.
// Test handler cũng dùng bản in-memory, không cần database thật.
//
// Vì sao có context.Context ở mọi hàm: bản Postgres cần ctx để hủy câu truy vấn khi
// client ngắt kết nối hoặc hết thời gian chờ. Có sẵn từ bây giờ để chữ ký hàm
// không phải đổi ở Stage 2. Bản in-memory chưa dùng tới ctx.
//
// Phân quyền (Stage 3): GetByID, List, UpdateStatus nhận userID và CHỈ đụng tới đơn của
// user đó. Lọc nằm ở repository (Postgres: WHERE ... AND user_id = $n) chứ không để handler
// lấy đơn ra rồi tự so user_id: đặt ở đây thì không handler nào "quên" lọc được.
// Đơn của user khác trả ErrNotFound, giống hệt đơn không tồn tại (không lộ là đơn có thật).
type OrderRepository interface {
	// Create lưu đơn mới, tự gán ID, CreatedAt, UpdatedAt và trả về đơn đã lưu.
	// Không tự tính Total hay đặt Status: việc đó của handler. o.UserID do handler gán từ token.
	Create(ctx context.Context, o Order) (Order, error)

	// GetByID lấy đơn theo id của userID. Không có, hoặc là đơn của user khác → ErrNotFound.
	GetByID(ctx context.Context, userID, id int64) (Order, error)

	// List trả các đơn CỦA userID: tối đa limit đơn, bỏ qua offset đơn đầu, sắp mới nhất trước
	// (created_at DESC, id DESC). id DESC là khóa phụ: hai đơn trùng created_at vẫn có
	// thứ tự cố định, nên phân trang không lặp và không sót đơn.
	// Không còn đơn nào → slice rỗng, không phải lỗi.
	List(ctx context.Context, userID int64, limit, offset int) ([]Order, error)

	// UpdateStatus đổi trạng thái đơn của userID và trả về đơn sau khi đổi.
	// Không có đơn (hoặc đơn của user khác) → ErrNotFound; sai luật chuyển → ErrInvalidTransition.
	UpdateStatus(ctx context.Context, userID, id int64, to Status) (Order, error)
}

// User là một tài khoản đăng nhập.
// PasswordHash có tag `json:"-"`: encoding/json BỎ QUA field này, nên dù lỡ trả nguyên
// struct User ra API thì hash mật khẩu cũng không bao giờ lọt ra ngoài.
type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"` // đã chuẩn hóa (chữ thường, không khoảng trắng 2 đầu)
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

// UserRepository lưu và tìm user. Email truyền vào phải ĐÃ chuẩn hóa (handler làm),
// repository so sánh nguyên văn.
type UserRepository interface {
	// CreateUser tạo user mới. Email đã có → ErrEmailTaken.
	CreateUser(ctx context.Context, email, passwordHash string) (User, error)

	// GetUserByEmail tìm user theo email. Không có → ErrNotFound.
	GetUserByEmail(ctx context.Context, email string) (User, error)
}
