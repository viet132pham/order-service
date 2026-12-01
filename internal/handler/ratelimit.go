package handler

import (
	"context"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"
)

// loginLimiter là phần DUY NHẤT của rate limiter mà handler cần. Khai báo ngay ở đây (nơi
// dùng) thay vì import *ratelimit.Limiter: test handler truyền một bản giả, không cần Redis.
// *ratelimit.Limiter tự khớp interface này (Go không cần khai "implements").
type loginLimiter interface {
	Allow(ctx context.Context, key string) (allowed bool, retryAfter time.Duration, err error)
}

// rateLimitLogin là middleware giới hạn số lần gọi POST /auth/login theo IP. Tính MỌI lần
// gọi (đúng hay sai mật khẩu đều tính), vì kẻ dò mật khẩu chính là người gọi nhiều nhất.
//
// Vượt giới hạn → 429 RATE_LIMITED kèm header Retry-After (số giây, làm tròn lên, ≥ 1).
//
// Redis lỗi → CHO QUA (fail-open) và log error. Đánh đổi: khi Redis sập, login tạm thời
// không bị giới hạn (kẻ tấn công dò được nhanh hơn trong lúc đó), đổi lại người dùng thật
// vẫn đăng nhập được. Fail-closed (chặn hết) thì Redis sập = cả hệ thống không ai login được,
// tức là cache/limiter trở thành điểm chết của toàn bộ dịch vụ. bcrypt vẫn làm chậm việc dò.
func rateLimitLogin(limiter loginLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, retryAfter, err := limiter.Allow(r.Context(), "login:"+clientIP(r))
			if err != nil {
				slog.Error("rate limit lỗi, cho qua (fail-open)", "err", err)
				next.ServeHTTP(w, r)
				return
			}
			if !allowed {
				secs := max(1, int(math.Ceil(retryAfter.Seconds())))
				// Header phải đặt TRƯỚC writeError (writeError gọi WriteHeader).
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				writeError(w, http.StatusTooManyRequests, codeRateLimited, "too many login attempts, try again later")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP lấy IP từ r.RemoteAddr (dạng "ip:port", IPv6 là "[::1]:port"; SplitHostPort xử lý cả hai).
//
// KHÔNG tin X-Forwarded-For / X-Real-IP: client tự đặt được các header này, mỗi request giả
// một IP khác là vượt giới hạn. Cũng vì vậy main.go KHÔNG dùng middleware.RealIP của chi
// (nó ghi đè RemoteAddr bằng header). Khi chạy sau reverse proxy tin cậy (Stage 8) mới đọc
// header, và chỉ đọc giá trị do proxy đó thêm vào.
// Lỗi hay gặp: dùng nguyên RemoteAddr làm key → mỗi kết nối có port khác → không bao giờ bị chặn.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr // không có port (hiếm, vd test tự đặt) → dùng nguyên chuỗi
	}
	return host
}
