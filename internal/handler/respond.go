// Package handler chứa các HTTP handler của API đơn hàng.
package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
)

// Mã lỗi thống nhất trả cho client trong field "code".
// Client dựa vào code (ổn định) để xử lý, còn "error" là câu mô tả cho người đọc.
const (
	codeValidation        = "VALIDATION_ERROR"   // dữ liệu gửi lên sai → 400
	codeNotFound          = "NOT_FOUND"          // không có tài nguyên → 404
	codeInvalidTransition = "INVALID_TRANSITION" // sai luật chuyển trạng thái → 409
	codeMethodNotAllowed  = "METHOD_NOT_ALLOWED" // đúng đường dẫn nhưng sai method → 405
	codeInternal          = "INTERNAL"           // lỗi phía server → 500

	codeUnauthorized       = "UNAUTHORIZED"        // thiếu/sai/hết hạn Bearer token → 401
	codeInvalidCredentials = "INVALID_CREDENTIALS" // login sai email HOẶC mật khẩu (cùng mã) → 401
	codeEmailTaken         = "EMAIL_TAKEN"         // đăng ký email đã có → 409
	codeRateLimited        = "RATE_LIMITED"        // gọi quá nhiều lần (login) → 429, kèm Retry-After
	codeUnavailable        = "UNAVAILABLE"         // phụ thuộc bắt buộc (Postgres) không trả lời → 503 (/healthz)
)

// internalErrorMsg là câu DUY NHẤT trả cho client khi lỗi 500 (theo bảng CHỐT).
// Không đưa err.Error() ra ngoài: có thể lộ câu SQL, tên bảng, đường dẫn file...
const internalErrorMsg = "internal error"

// errorResponse là format lỗi chung của toàn API:
// {"error": "mô tả", "code": "VALIDATION_ERROR"}.
type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// internalErrorBody là body cố định dùng khi chính việc mã hóa JSON bị lỗi.
// Viết sẵn thành byte để chắc chắn gửi được, không phụ thuộc json.Marshal nữa.
var internalErrorBody = []byte(`{"error":"internal error","code":"INTERNAL"}` + "\n")

// writeJSON mã hóa v thành JSON và gửi cho client với HTTP status cho trước.
//
// Thứ tự bắt buộc: Header().Set → WriteHeader → Write. Đặt header SAU WriteHeader
// thì bị bỏ qua (header đã gửi đi rồi).
//
// Vì sao Marshal trước rồi mới WriteHeader: nếu mã hóa lỗi (vd v chứa channel,
// hoặc số NaN) mà status 200 đã gửi đi thì không đổi được nữa, client nhận 200 với
// body hỏng. Marshal trước thì còn kịp đổi sang 500.
func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		slog.Error("writeJSON: mã hóa JSON thất bại", "err", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write(internalErrorBody)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// Lỗi Write lúc này thường do client đã ngắt kết nối; không làm gì thêm được,
	// header đã gửi rồi, nên chỉ ghi log.
	if _, err := w.Write(append(body, '\n')); err != nil {
		slog.Warn("writeJSON: gửi response thất bại", "err", err)
	}
}

// writeError gửi lỗi theo format thống nhất. code nên là một trong các hằng code* ở trên.
// Lưu ý: msg sẽ hiện cho client, đừng đưa lỗi nội bộ (câu SQL, stack trace) vào đây.
func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, errorResponse{Error: msg, Code: code})
}

// writeInternalError ghi CHI TIẾT lỗi vào log rồi trả 500 với câu chung "internal error".
// Log kèm request_id (do middleware.RequestID gắn vào context) để tra cứu: client báo
// lỗi lúc nào, dev tìm đúng dòng log đó. Chạy trong test không có middleware thì
// request_id rỗng, không sao.
func writeInternalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("lỗi không lường trước",
		"err", err,
		"method", r.Method,
		"path", r.URL.Path,
		"request_id", middleware.GetReqID(r.Context()),
	)
	writeError(w, http.StatusInternalServerError, codeInternal, internalErrorMsg)
}
