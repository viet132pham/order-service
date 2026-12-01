package handler

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/viet132pham/order-service/internal/auth"
	"github.com/viet132pham/order-service/internal/repository"
)

// Giới hạn của API.
const (
	maxBodyBytes = 1 << 20 // 1MB: body lớn hơn bị từ chối, chống client gửi body khổng lồ làm tràn RAM
	defaultLimit = 20      // số đơn mỗi trang khi client không gửi ?limit=
	maxLimit     = 100     // trần của ?limit=, tránh một request đòi cả triệu đơn
)

// OrderHandler gom các handler của /orders.
//
// Nhận repository qua field (dependency injection: "tiêm" phụ thuộc từ ngoài vào,
// không tự tạo bên trong). Nhờ vậy main.go quyết định dùng bản in-memory hay Postgres,
// còn test có thể truyền một repo giả để thử các nhánh lỗi.
type OrderHandler struct {
	repo repository.OrderRepository
}

// NewRouter dựng router của toàn API: /auth/register, /auth/login (công khai) và
// 4 endpoint /orders (bắt buộc Bearer token qua middleware requireAuth).
//
// Gán NotFound và MethodNotAllowed để route sai (kể cả dưới /auth) cũng trả JSON đúng
// format lỗi; mặc định chi trả text "404 page not found", client parse JSON sẽ hỏng.
// Đường dẫn ghi đầy đủ nên main.go mount router này ở "/".
//
// r.Group: nhóm route dùng chung middleware mà không đổi tiền tố đường dẫn. requireAuth
// chỉ áp cho các route trong nhóm; route lạ hoặc sai method (404/405) trả lỗi ngay,
// không cần token (không lộ gì vì không có dữ liệu nào được trả).
//
// limiter giới hạn số lần gọi /auth/login theo IP (r.With chỉ gắn middleware cho đúng route đó).
// main.go truyền *ratelimit.Limiter; test truyền bản giả. Không được truyền nil (panic khi login).
//
// db dùng cho GET /healthz (main.go truyền *pgxpool.Pool). /healthz đăng ký NGOÀI nhóm
// requireAuth và KHÔNG gắn rateLimitLogin: Docker healthcheck không có token, và gọi mỗi 5s.
func NewRouter(orders repository.OrderRepository, users repository.UserRepository, tokens *auth.TokenManager, limiter loginLimiter, db pinger) chi.Router {
	oh := &OrderHandler{repo: orders}
	ah := &AuthHandler{users: users, tokens: tokens}
	r := chi.NewRouter()

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, codeNotFound, "route not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, codeMethodNotAllowed, "method not allowed")
	})

	r.Get("/healthz", healthz(db))
	r.Post("/auth/register", ah.register)
	r.With(rateLimitLogin(limiter)).Post("/auth/login", ah.login)

	r.Group(func(r chi.Router) {
		r.Use(requireAuth(tokens))
		r.Post("/orders", oh.create)
		r.Get("/orders", oh.list)
		r.Get("/orders/{id}", oh.get)
		r.Patch("/orders/{id}/status", oh.updateStatus)
	})
	return r
}

// createOrderRequest là body của POST /orders.
// Không có field user_id/status/total/id: server tự đặt (user_id lấy từ token). Client gửi
// thừa các field đó sẽ bị từ chối 400 nhờ DisallowUnknownFields. Điều này quan trọng với
// user_id: nếu nhận từ body thì user A tạo được đơn đứng tên user B.
type createOrderRequest struct {
	Items []repository.OrderItem `json:"items"`
}

// updateStatusRequest là body của PATCH /orders/{id}/status.
type updateStatusRequest struct {
	Status repository.Status `json:"status"`
}

// listResponse là body của GET /orders. Bọc mảng trong object để sau này thêm field
// (vd total_count) mà không phá client đang dùng.
type listResponse struct {
	Data   []repository.Order `json:"data"`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
}

// decodeJSON đọc body JSON vào dst. Trả lỗi khi:
//   - body > 1MB (http.MaxBytesReader cắt và báo lỗi),
//   - JSON sai cú pháp hoặc sai kiểu (vd "user_id": "abc"),
//   - có field lạ (DisallowUnknownFields: bắt lỗi gõ sai tên field như "userId"),
//   - có dữ liệu thừa sau object (vd `{...}{...}`): Decode mặc định chỉ đọc object
//     đầu và bỏ qua phần sau, nên phải kiểm tra lần Decode thứ hai phải ra io.EOF.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("body must contain a single JSON object")
	}
	return nil
}

// validateCreate kiểm tra body POST /orders và trả về total (VND).
// Luật: có ít nhất 1 item, mỗi item có product_id > 0, quantity > 0, price >= 0.
// Trả lỗi có câu mô tả để đưa thẳng cho client (đây là lỗi do client, không phải lỗi nội bộ).
// Câu lỗi viết bằng chữ ("positive", "not be negative") thay vì ">", vì json.Marshal
// mã hóa ">" thành "\u003e", đọc bằng curl rất khó hiểu.
func validateCreate(req createOrderRequest) (int64, error) {
	if len(req.Items) == 0 {
		return 0, errors.New("items must have at least 1 item")
	}
	var total int64
	for i, it := range req.Items {
		if it.ProductID <= 0 {
			return 0, errors.New("items[" + strconv.Itoa(i) + "].product_id must be positive")
		}
		if it.Quantity <= 0 {
			return 0, errors.New("items[" + strconv.Itoa(i) + "].quantity must be positive")
		}
		if it.Price < 0 {
			return 0, errors.New("items[" + strconv.Itoa(i) + "].price must not be negative")
		}
		// Chống tràn số int64: price*quantity cộng dồn vượt ~9.2e18 thì quay vòng thành
		// số âm. Kiểm tra quantity <= (Max - total) / price TRƯỚC khi nhân.
		if it.Price > 0 && it.Quantity > (math.MaxInt64-total)/it.Price {
			return 0, errors.New("order total is too large")
		}
		total += it.Price * it.Quantity
	}
	return total, nil
}

// create xử lý POST /orders: đọc body → validate → tính total → lưu với status pending,
// user_id lấy từ token (requireAuth đặt vào context) → 201.
func (h *OrderHandler) create(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid JSON body: "+err.Error())
		return
	}
	total, err := validateCreate(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, err.Error())
		return
	}

	order, err := h.repo.Create(r.Context(), repository.Order{
		UserID: userIDFrom(r.Context()),
		Status: repository.StatusPending, // đơn mới luôn là pending, client không được chọn
		Items:  req.Items,
		Total:  total,
	})
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, order)
}

// parseID đọc {id} trên URL, chỉ nhận số nguyên dương.
// "abc", "0", "-1", "1.5" đều trả false → handler trả 400.
func parseID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	return id, err == nil && id > 0
}

// get xử lý GET /orders/{id}: 200 + đơn, 400 nếu id sai, 404 nếu không có HOẶC là đơn của
// user khác (KHÔNG trả 403: 403 cho biết đơn đó có tồn tại, kẻ dò id sẽ biết).
func (h *OrderHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, codeValidation, "id must be a positive integer")
		return
	}
	order, err := h.repo.GetByID(r.Context(), userIDFrom(r.Context()), id)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "order not found")
		return
	}
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

// parseIntParam đọc tham số query kiểu số nguyên; không có (hoặc rỗng) thì dùng def.
// Trả false nếu có gửi nhưng không phải số, hoặc nằm ngoài [min, max].
func parseIntParam(r *http.Request, name string, def, min, max int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > max {
		return 0, false
	}
	return n, true
}

// list xử lý GET /orders?limit=&offset=: 200 + {data, limit, offset}, chỉ đơn của user
// đang đăng nhập, mới nhất trước
// (created_at DESC, id DESC). Thứ tự do repository đảm bảo, handler không sắp lại.
func (h *OrderHandler) list(w http.ResponseWriter, r *http.Request) {
	limit, ok := parseIntParam(r, "limit", defaultLimit, 1, maxLimit)
	if !ok {
		writeError(w, http.StatusBadRequest, codeValidation, "limit must be an integer from 1 to 100")
		return
	}
	offset, ok := parseIntParam(r, "offset", 0, 0, math.MaxInt)
	if !ok {
		writeError(w, http.StatusBadRequest, codeValidation, "offset must be a non-negative integer")
		return
	}

	orders, err := h.repo.List(r.Context(), userIDFrom(r.Context()), limit, offset)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	// Slice nil encode ra JSON là null, client chờ [] sẽ lỗi. Bản in-memory đã trả []
	// nhưng bản Postgres sau này có thể trả nil, nên chặn ở đây cho chắc.
	if orders == nil {
		orders = []repository.Order{}
	}
	writeJSON(w, http.StatusOK, listResponse{Data: orders, Limit: limit, Offset: offset})
}

// updateStatus xử lý PATCH /orders/{id}/status.
// Thứ tự kiểm tra: id → body → status thuộc 4 giá trị (400) → repo (404 / 409).
// Đơn của user khác → repo trả ErrNotFound → 404, đơn không bị đổi.
func (h *OrderHandler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, codeValidation, "id must be a positive integer")
		return
	}
	var req updateStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid JSON body: "+err.Error())
		return
	}
	if !req.Status.Valid() {
		writeError(w, http.StatusBadRequest, codeValidation, "status must be one of: pending, paid, shipped, cancelled")
		return
	}

	order, err := h.repo.UpdateStatus(r.Context(), userIDFrom(r.Context()), id, req.Status)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "order not found")
	case errors.Is(err, repository.ErrInvalidTransition):
		// err.Error() ở đây là "invalid status transition: shipped to paid": do client gây ra,
		// không chứa thông tin nội bộ, nên trả nguyên cho client dễ hiểu.
		writeError(w, http.StatusConflict, codeInvalidTransition, err.Error())
	case err != nil:
		writeInternalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, order)
	}
}
