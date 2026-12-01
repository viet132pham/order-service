package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/viet132pham/order-service/internal/db"
)

// PostgresRepository lưu đơn hàng và user trong PostgreSQL, dùng code do sqlc sinh (internal/db).
//
// pgxpool.Pool là "hồ" kết nối (connection pool): giữ sẵn vài kết nối tới DB và cho các
// request mượn rồi trả lại, thay vì mở/đóng kết nối mới cho mỗi request (rất chậm).
// Pool an toàn khi nhiều goroutine dùng cùng lúc, nên struct này không cần mutex như bản
// in-memory: việc chống ghi đè nhau do transaction + khóa dòng của Postgres lo.
type PostgresRepository struct {
	pool *pgxpool.Pool
	q    *db.Queries // các hàm sqlc chạy thẳng trên pool (ngoài transaction)
}

// Kiểm tra lúc biên dịch: PostgresRepository phải cài đủ cả hai interface.
var (
	_ OrderRepository = (*PostgresRepository)(nil)
	_ UserRepository  = (*PostgresRepository)(nil)
)

// NewPostgresRepository tạo repository dùng pool cho trước.
// Pool do main.go tạo và đóng (defer pool.Close()); repository chỉ mượn.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool, q: db.New(pool)}
}

// toOrder chuyển một dòng bảng orders (kiểu của sqlc) + các item sang repository.Order.
//
// .UTC(): pgx trả time.Time theo múi giờ của máy (WSL có thể là +07:00). Quên .UTC() thì
// JSON ra "+07:00" thay vì "Z", sai bảng CHỐT. Giá trị thời điểm không đổi, chỉ đổi cách hiển thị.
// items nil được đổi thành [] để JSON ra [] chứ không ra null.
func toOrder(row db.Order, items []OrderItem) Order {
	if items == nil {
		items = []OrderItem{}
	}
	return Order{
		ID:        row.ID,
		UserID:    row.UserID,
		Status:    Status(row.Status),
		Items:     items,
		Total:     row.Total,
		CreatedAt: row.CreatedAt.UTC(),
		UpdatedAt: row.UpdatedAt.UTC(),
	}
}

// itemsByOrder lấy items của nhiều đơn bằng MỘT câu SQL rồi gom theo order_id.
//
// Vì sao không gọi một câu cho mỗi đơn: trang 20 đơn sẽ thành 21 câu SQL (lỗi N+1 query),
// mỗi câu là một lượt đi-về tới DB. Một câu "order_id = ANY(mảng)" chỉ tốn một lượt.
// q có thể là bản thường hoặc bản trong transaction (q.WithTx(tx)).
func itemsByOrder(ctx context.Context, q *db.Queries, orderIDs []int64) (map[int64][]OrderItem, error) {
	rows, err := q.ListItemsByOrderIDs(ctx, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	// Câu SQL đã ORDER BY order_id, id → append theo thứ tự này giữ đúng thứ tự client gửi.
	byOrder := make(map[int64][]OrderItem, len(orderIDs))
	for _, it := range rows {
		byOrder[it.OrderID] = append(byOrder[it.OrderID], OrderItem{
			ProductID: it.ProductID,
			Quantity:  it.Quantity,
			Price:     it.Price,
		})
	}
	return byOrder, nil
}

// Create lưu đơn và các item trong MỘT transaction.
//
// Transaction = nhóm câu SQL "được ăn cả, ngã về không": hoặc tất cả được lưu (Commit),
// hoặc không câu nào được lưu (Rollback). Nhờ vậy không bao giờ có đơn mà thiếu item
// (vd item thứ 2 vi phạm CHECK thì dòng orders vừa INSERT cũng bị hủy).
func (r *PostgresRepository) Create(ctx context.Context, o Order) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin: %w", err)
	}
	// Luôn defer Rollback ngay sau Begin: mọi đường return lỗi phía dưới tự hủy transaction.
	// Sau khi Commit thành công thì Rollback không làm gì, nên an toàn.
	// Lỗi hay gặp: quên Rollback → kết nối bị giữ trong transaction dở, pool cạn dần.
	defer tx.Rollback(ctx)
	qtx := r.q.WithTx(tx)

	row, err := qtx.CreateOrder(ctx, db.CreateOrderParams{
		UserID: o.UserID,
		Status: string(o.Status),
		Total:  o.Total,
	})
	if err != nil {
		return Order{}, fmt.Errorf("insert order: %w", err)
	}
	for _, it := range o.Items {
		err := qtx.CreateOrderItem(ctx, db.CreateOrderItemParams{
			OrderID:   row.ID,
			ProductID: it.ProductID,
			Quantity:  it.Quantity,
			Price:     it.Price,
		})
		if err != nil {
			return Order{}, fmt.Errorf("insert order item: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit: %w", err)
	}

	// Trả bản sao Items (không dùng chung slice của caller), giống bản in-memory.
	items := make([]OrderItem, len(o.Items))
	copy(items, o.Items)
	return toOrder(row, items), nil
}

// GetByID lấy đơn kèm items, chỉ khi đơn thuộc userID (SQL: WHERE id AND user_id).
// Không có đơn, hoặc đơn của user khác → ErrNotFound.
func (r *PostgresRepository) GetByID(ctx context.Context, userID, id int64) (Order, error) {
	row, err := r.q.GetOrder(ctx, db.GetOrderParams{ID: id, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("get order: %w", err)
	}
	items, err := itemsByOrder(ctx, r.q, []int64{id})
	if err != nil {
		return Order{}, err
	}
	return toOrder(row, items[id]), nil
}

// List trả một trang đơn CỦA userID, mới nhất trước (created_at DESC, id DESC), mỗi đơn
// đủ items. Câu SQL WHERE user_id ... ORDER BY created_at DESC, id DESC dùng index
// orders_user_created_idx.
// Tổng cộng 2 câu SQL dù trang có bao nhiêu đơn: 1 câu lấy đơn + 1 câu lấy items.
//
// Hai câu chạy ngoài transaction vẫn nhất quán: đơn và items của nó được commit cùng lúc
// (Create dùng một transaction), không có Delete, nên đơn nào thấy ở câu 1 thì items đã có.
func (r *PostgresRepository) List(ctx context.Context, userID int64, limit, offset int) ([]Order, error) {
	// Giữ đúng hành vi bản in-memory (cùng bộ test): offset âm coi như 0, limit <= 0 → [].
	// Không chặn thì Postgres báo lỗi "OFFSET/LIMIT must not be negative".
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		return []Order{}, nil
	}

	rows, err := r.q.ListOrders(ctx, db.ListOrdersParams{UserID: userID, Limit: int64(limit), Offset: int64(offset)})
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	result := make([]Order, 0, len(rows)) // make(…, 0) → JSON ra [] khi không có đơn nào
	if len(rows) == 0 {
		return result, nil
	}

	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	items, err := itemsByOrder(ctx, r.q, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result = append(result, toOrder(row, items[row.ID]))
	}
	return result, nil
}

// UpdateStatus đổi trạng thái theo luật CanTransition, trong MỘT transaction có khóa dòng:
//
//  1. BEGIN
//  2. SELECT status ... FOR UPDATE: khóa dòng; transaction khác muốn đổi đơn này phải chờ
//     tới khi transaction này COMMIT/ROLLBACK. Không có dòng (hoặc đơn của user khác,
//     vì WHERE có user_id) → ErrNotFound.
//  3. CanTransition sai → rollback (qua defer), trả ErrInvalidTransition.
//  4. UPDATE ... RETURNING
//  5. COMMIT (nhả khóa)
//
// Không khóa thì hai request "paid" chạy cùng lúc đều đọc thấy "pending", đều qua kiểm tra
// và đều ghi → cả hai báo thành công (vd trừ tiền hai lần). Có FOR UPDATE thì request thứ hai
// đọc sau khi request đầu commit, thấy "paid" → paid→paid sai luật → 409.
func (r *PostgresRepository) UpdateStatus(ctx context.Context, userID, id int64, to Status) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)
	qtx := r.q.WithTx(tx)

	current, err := qtx.GetOrderStatusForUpdate(ctx, db.GetOrderStatusForUpdateParams{ID: id, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("lock order: %w", err)
	}
	from := Status(current)
	if !CanTransition(from, to) {
		// Cùng format với bản in-memory; %w để handler nhận ra bằng errors.Is → 409.
		return Order{}, fmt.Errorf("%w: %s to %s", ErrInvalidTransition, from, to)
	}

	row, err := qtx.UpdateOrderStatus(ctx, db.UpdateOrderStatusParams{ID: id, UserID: userID, Status: string(to)})
	if err != nil {
		return Order{}, fmt.Errorf("update status: %w", err)
	}
	items, err := itemsByOrder(ctx, qtx, []int64{id})
	if err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit: %w", err)
	}
	return toOrder(row, items[id]), nil
}

// toUser chuyển một dòng bảng users (kiểu của sqlc) sang repository.User.
// .UTC() cùng lý do như toOrder: pgx trả time theo múi giờ của máy.
func toUser(row db.User) User {
	return User{
		ID:           row.ID,
		Email:        row.Email,
		PasswordHash: row.PasswordHash,
		CreatedAt:    row.CreatedAt.UTC(),
	}
}

// pgUniqueViolation là mã lỗi SQLSTATE của Postgres khi vi phạm ràng buộc UNIQUE.
const pgUniqueViolation = "23505"

// CreateUser INSERT user mới. Email trùng → ErrEmailTaken.
//
// Không SELECT kiểm tra trước: hai request đăng ký cùng email chạy song song đều thấy
// "chưa có" rồi cùng INSERT. Để ràng buộc UNIQUE của DB chặn, rồi đọc mã lỗi 23505.
// errors.As lấy *pgconn.PgError ra từ lỗi (kể cả khi đã bị bọc) để đọc Code.
// Lỗi hay gặp: so chuỗi lỗi ("duplicate key...") thay vì Code → vỡ khi đổi ngôn ngữ/phiên bản DB.
// Bảng users chỉ có một UNIQUE (email; id là IDENTITY ALWAYS nên không trùng được),
// nên 23505 ở đây chắc chắn là trùng email.
func (r *PostgresRepository) CreateUser(ctx context.Context, email, passwordHash string) (User, error) {
	row, err := r.q.CreateUser(ctx, db.CreateUserParams{Email: email, PasswordHash: passwordHash})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	return toUser(row), nil
}

// GetUserByEmail tìm user theo email. Không có → ErrNotFound.
func (r *PostgresRepository) GetUserByEmail(ctx context.Context, email string) (User, error) {
	row, err := r.q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user: %w", err)
	}
	return toUser(row), nil
}
