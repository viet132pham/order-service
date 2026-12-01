package handler

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/viet132pham/order-service/internal/repository"
)

// fakeLimiter là limiter giả cho test handler: trả kết quả cố định, ghi lại key được hỏi.
type fakeLimiter struct {
	allowed    bool
	retryAfter time.Duration
	err        error
	gotKey     string
}

func (f *fakeLimiter) Allow(_ context.Context, key string) (bool, time.Duration, error) {
	f.gotKey = key
	return f.allowed, f.retryAfter, f.err
}

// allowAll cho mọi request qua; dùng cho các test không quan tâm rate limit.
var allowAll = &fakeLimiter{allowed: true}

// postLogin gọi POST /auth/login (email không tồn tại) qua router thật với limiter cho trước.
func postLogin(limiter loginLimiter, xff string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"email":"a@example.com","password":"12345678"}`))
	req.RemoteAddr = "203.0.113.7:51234"
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	repo := repository.NewMemoryRepository()
	NewRouter(repo, repo, testTokens, limiter, okDB).ServeHTTP(rec, req)
	return rec
}

func TestLoginRateLimited(t *testing.T) {
	lim := &fakeLimiter{allowed: false, retryAfter: 1500 * time.Millisecond}
	rec := postLogin(lim, "1.2.3.4")

	if rec.Code != 429 {
		t.Fatalf("muốn 429, được %d %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Retry-After"); got != "2" { // 1.5s làm tròn lên
		t.Fatalf("Retry-After = %q, muốn \"2\"", got)
	}
	checkErrorBody(t, rec.Body.Bytes(), codeRateLimited)
	// Key theo RemoteAddr (bỏ port), KHÔNG theo X-Forwarded-For do client tự đặt.
	if lim.gotKey != "login:203.0.113.7" {
		t.Fatalf("key = %q, muốn login:203.0.113.7", lim.gotKey)
	}
}

func TestLoginRetryAfterAtLeastOne(t *testing.T) {
	rec := postLogin(&fakeLimiter{allowed: false, retryAfter: 0}, "")
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("muốn 429 + Retry-After 1, được %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

// TestLoginFailOpen: limiter lỗi (Redis sập) → login vẫn chạy bình thường (ở đây 401 vì
// email không tồn tại, nghĩa là handler login ĐÃ được gọi, không bị chặn 429/500).
func TestLoginFailOpen(t *testing.T) {
	rec := postLogin(&fakeLimiter{err: errors.New("redis down")}, "")
	if rec.Code != 401 {
		t.Fatalf("muốn 401 từ handler login, được %d %s", rec.Code, rec.Body)
	}
	checkErrorBody(t, rec.Body.Bytes(), codeInvalidCredentials)
}

func TestClientIP(t *testing.T) {
	for addr, want := range map[string]string{
		"1.2.3.4:5678":  "1.2.3.4",
		"[::1]:5678":    "::1",
		"khong-co-port": "khong-co-port",
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = addr
		if got := clientIP(req); got != want {
			t.Fatalf("clientIP(%q) = %q, muốn %q", addr, got, want)
		}
	}
}
