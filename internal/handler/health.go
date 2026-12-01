package handler

import (
	"context"
	"net/http"
	"time"
)

// healthPingTimeout: thời gian tối đa chờ Postgres trả lời Ping trong /healthz.
// Phải nhỏ hơn timeout 2s của `api -healthcheck` (và 3s của Docker healthcheck), để
// DB treo thì handler vẫn kịp trả 503 thay vì để client tự hết giờ.
const healthPingTimeout = 1 * time.Second

// pinger là phần DUY NHẤT của pool Postgres mà /healthz cần. Khai báo ở nơi dùng (package
// handler) thay vì phụ thuộc thẳng *pgxpool.Pool: *pgxpool.Pool đã có sẵn
// Ping(context.Context) error nên tự thỏa interface này, còn test truyền bản giả để thử
// nhánh DB lỗi mà không cần Postgres thật.
type pinger interface {
	Ping(ctx context.Context) error
}

// healthz trả handler cho GET /healthz (Docker healthcheck gọi qua `api -healthcheck`).
//
//   - Ping Postgres được → 200 {"status":"ok"}.
//   - Ping lỗi/quá 1s → 503 {"error":"database unavailable","code":"UNAVAILABLE"}.
//
// Vì sao KHÔNG kiểm Redis: khi Redis sập, cache và rate limit đều fail-open, api vẫn phục
// vụ được. Nếu healthz kiểm Redis thì Redis sập sẽ làm Docker đánh dấu api unhealthy (và
// orchestrator có thể khởi động lại/rút api khỏi load balancer) dù api vẫn chạy tốt.
// Còn Postgres sập thì mọi endpoint đều 500, nên báo unhealthy là đúng.
//
// Không ghi log lỗi ở đây: Docker gọi mỗi 5s, DB sập thì log sẽ bị lấp đầy bởi cùng một
// dòng. Trạng thái unhealthy đã hiện trong `docker ps`/`docker inspect`.
// Lỗi thường gặp: đặt route này trong nhóm requireAuth → healthcheck nhận 401 mãi.
func healthz(db pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthPingTimeout)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, codeUnavailable, "database unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
