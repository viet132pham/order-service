package handler

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"github.com/viet132pham/order-service/internal/auth"
	"github.com/viet132pham/order-service/internal/repository"
)

// Giới hạn cho đăng ký.
const (
	maxEmailLen    = 254 // độ dài tối đa của một địa chỉ email theo RFC 5321
	minPasswordLen = 8   // byte
	// 72 byte là giới hạn của bcrypt: phần sau byte 72 bị bỏ qua (hoặc báo lỗi ở bản
	// x/crypto mới). Chặn từ đầu để người dùng không tưởng mật khẩu dài hơn thì an toàn hơn.
	// Đếm theo BYTE (len của string), không theo ký tự: chữ "ệ" chiếm 3 byte.
	maxPasswordLen = 72
)

// dummyHash là hash bcrypt của một chuỗi ngẫu nhiên không ai biết, dùng khi login với email
// KHÔNG tồn tại: vẫn chạy bcrypt so với hash này để thời gian phản hồi giống hệt trường hợp
// sai mật khẩu. Nếu trả 401 ngay thì kẻ tấn công đo thời gian (vài ms so với ~60ms) là biết
// email nào đã đăng ký (tấn công dò qua thời gian - timing attack).
// Cost trong hash ($10$) PHẢI bằng bcrypt.DefaultCost mà HashPassword dùng, nếu không thời
// gian vẫn lệch. Viết sẵn thành hằng để khỏi tốn ~60ms hash lúc khởi động.
const dummyHash = "$2a$10$deVabCtio0dy.gKprkds1eeDXrdjSw9FGiI8S729Pi9GrvRRTHJKe"

// invalidCredentialsMsg là câu lỗi DUY NHẤT cho cả sai email lẫn sai mật khẩu, để kẻ tấn
// công không phân biệt được "email chưa đăng ký" với "sai mật khẩu".
const invalidCredentialsMsg = "invalid email or password"

// AuthHandler xử lý /auth/register và /auth/login.
type AuthHandler struct {
	users  repository.UserRepository
	tokens *auth.TokenManager
}

// credentialsRequest là body của cả register và login.
type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// loginResponse là body của login thành công. expires_in tính bằng GIÂY (chuẩn OAuth2).
type loginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

// normalizeEmail chuẩn hóa email trước khi lưu và trước khi tìm: bỏ khoảng trắng hai đầu,
// đổi về chữ thường. Nhờ vậy UNIQUE trong DB chặn được "A@x.com" và "a@x.com".
// Lỗi hay gặp: chỉ chuẩn hóa lúc register mà quên lúc login → user không đăng nhập được.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// validEmail kiểm tra email (đã chuẩn hóa) hợp lệ: không quá 254 ký tự, net/mail parse
// được, và địa chỉ parse ra TRÙNG chuỗi gửi lên. Điều kiện cuối chặn các dạng mail.ParseAddress
// vẫn chấp nhận nhưng không phải "một địa chỉ trơn", vd `An <an@x.com>` (có tên hiển thị).
func validEmail(email string) bool {
	if email == "" || len(email) > maxEmailLen {
		return false
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}

// register xử lý POST /auth/register: validate → hash mật khẩu → lưu user → 201.
// Response là repository.User: PasswordHash có tag json:"-" nên không bao giờ lọt ra.
func (h *AuthHandler) register(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid JSON body: "+err.Error())
		return
	}
	email := normalizeEmail(req.Email)
	if !validEmail(email) {
		writeError(w, http.StatusBadRequest, codeValidation, "email is invalid")
		return
	}
	if len(req.Password) < minPasswordLen || len(req.Password) > maxPasswordLen {
		writeError(w, http.StatusBadRequest, codeValidation, "password must be 8 to 72 bytes")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	user, err := h.users.CreateUser(r.Context(), email, hash)
	if errors.Is(err, repository.ErrEmailTaken) {
		writeError(w, http.StatusConflict, codeEmailTaken, "email already registered")
		return
	}
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

// login xử lý POST /auth/login: tìm user → so mật khẩu → cấp JWT → 200.
// Sai email hay sai mật khẩu đều trả CÙNG 401 INVALID_CREDENTIALS, cùng câu lỗi,
// và cùng tốn một lần bcrypt (xem dummyHash).
func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid JSON body: "+err.Error())
		return
	}

	user, err := h.users.GetUserByEmail(r.Context(), normalizeEmail(req.Email))
	if errors.Is(err, repository.ErrNotFound) {
		auth.CheckPassword(dummyHash, req.Password) // chỉ để tốn thời gian như nhánh sai mật khẩu
		writeError(w, http.StatusUnauthorized, codeInvalidCredentials, invalidCredentialsMsg)
		return
	}
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, codeInvalidCredentials, invalidCredentialsMsg)
		return
	}

	token, ttl, err := h.tokens.Issue(user.ID)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int(ttl.Seconds()),
	})
}

// userIDKey là key để cất user id trong context của request.
// Kiểu RIÊNG, không export: package khác không tạo được key trùng, nên không ai ghi đè
// hay đọc nhầm giá trị này (dùng string "user_id" làm key thì dễ đụng hàng).
type userIDKey struct{}

// userIDFrom lấy user id do requireAuth đặt vào context.
// Route không đi qua requireAuth thì trả 0: repository lọc theo user 0 không ra đơn nào,
// và tạo đơn với user_id 0 bị CHECK (user_id > 0) chặn → an toàn mặc định, không lộ dữ liệu.
func userIDFrom(ctx context.Context) int64 {
	id, _ := ctx.Value(userIDKey{}).(int64)
	return id
}

// requireAuth là middleware bắt buộc header "Authorization: Bearer <token>".
// Token hợp lệ → đặt user id vào context rồi gọi handler tiếp theo.
// Thiếu header, sai scheme, token sai/hết hạn/sai thuật toán → 401 UNAUTHORIZED kèm header
// "WWW-Authenticate: Bearer" (chuẩn HTTP: 401 phải nói client cần xác thực kiểu gì).
// KHÔNG log token hay lý do chi tiết: log token là ai đọc log cũng mượn được phiên đăng nhập.
func requireAuth(tokens *auth.TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Tên scheme không phân biệt hoa thường theo chuẩn ("bearer" cũng được).
			scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
				writeUnauthorized(w)
				return
			}
			userID, err := tokens.Parse(token)
			if err != nil {
				writeUnauthorized(w)
				return
			}
			ctx := context.WithValue(r.Context(), userIDKey{}, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// writeUnauthorized trả 401 UNAUTHORIZED kèm WWW-Authenticate. Header phải đặt TRƯỚC
// writeError (writeError gọi WriteHeader, sau đó đặt header không còn tác dụng).
func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, codeUnauthorized, "missing or invalid access token")
}
