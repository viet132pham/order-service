package handler

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/viet132pham/order-service/internal/repository"
)

// fakePinger giả lập pool Postgres cho /healthz: trả err cố định, ghi lại ctx có deadline không.
type fakePinger struct {
	err         error
	hadDeadline bool
}

func (f *fakePinger) Ping(ctx context.Context) error {
	_, f.hadDeadline = ctx.Deadline()
	return f.err
}

// okDB: DB luôn "sống"; dùng cho các test không quan tâm /healthz.
var okDB = &fakePinger{}

// getHealthz gọi GET /healthz qua router thật, KHÔNG gửi token, với limiter luôn từ chối
// (nếu /healthz lỡ bị gắn rate limit hoặc requireAuth thì sẽ ra 429/401 thay vì 200/503).
func getHealthz(db pinger) *httptest.ResponseRecorder {
	repo := repository.NewMemoryRepository()
	denyAll := &fakeLimiter{allowed: false}
	rec := httptest.NewRecorder()
	NewRouter(repo, repo, testTokens, denyAll, db).ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	return rec
}

func TestHealthzOK(t *testing.T) {
	db := &fakePinger{}
	rec := getHealthz(db)
	if rec.Code != 200 {
		t.Fatalf("muốn 200, được %d %s", rec.Code, rec.Body)
	}
	if got := rec.Body.String(); got != "{\"status\":\"ok\"}\n" {
		t.Fatalf("body = %q", got)
	}
	if !db.hadDeadline {
		t.Fatal("Ping phải có timeout (ctx có deadline), nếu không DB treo thì healthz treo theo")
	}
}

func TestHealthzDBDown(t *testing.T) {
	rec := getHealthz(&fakePinger{err: errors.New("connection refused")})
	if rec.Code != 503 {
		t.Fatalf("muốn 503, được %d %s", rec.Code, rec.Body)
	}
	checkErrorBody(t, rec.Body.Bytes(), codeUnavailable)
	// Không lộ lỗi nội bộ của driver ra ngoài.
	if got := rec.Body.String(); got != "{\"error\":\"database unavailable\",\"code\":\"UNAVAILABLE\"}\n" {
		t.Fatalf("body = %q", got)
	}
}
