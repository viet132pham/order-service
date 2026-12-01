// Package main là điểm vào (entrypoint) của HTTP API server.
//
// main.go chỉ làm việc "lắp ráp" (wiring): đọc cấu hình, mở pool Postgres, tạo repository,
// TokenManager, router rồi chạy server tới khi nhận tín hiệu tắt (graceful shutdown).
// Logic nghiệp vụ nằm trong internal/, không viết ở đây.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/viet132pham/order-service/internal/auth"
	"github.com/viet132pham/order-service/internal/cache"
	"github.com/viet132pham/order-service/internal/config"
	"github.com/viet132pham/order-service/internal/handler"
	"github.com/viet132pham/order-service/internal/ratelimit"
	"github.com/viet132pham/order-service/internal/repository"
)

// Các mốc thời gian. Quy tắc: statementTimeout < writeTimeout.
// WriteTimeout là thời gian tối đa server dành để xử lý + gửi response. Nếu câu SQL được
// chạy lâu hơn WriteTimeout thì server cắt kết nối TRƯỚC khi handler kịp trả 500, client chỉ
// thấy kết nối đứt mà không có response. Để statement_timeout nhỏ hơn thì Postgres hủy câu
// SQL trước, handler còn thời gian trả 500 JSON đàng hoàng.
const (
	statementTimeout = 5 * time.Second  // Postgres tự hủy câu SQL chạy quá mốc này
	writeTimeout     = 10 * time.Second // phải > statementTimeout (xem trên)
	pingTimeout      = 5 * time.Second  // chờ DB lúc khởi động tối đa bao lâu
	// shutdownTimeout: lúc tắt, chờ request đang chạy xong tối đa bao lâu. Nên ≥ writeTimeout
	// (request lâu nhất) để request hợp lệ không bị cắt ngang. Docker mặc định đợi 10s sau
	// SIGTERM rồi mới SIGKILL, nên không đặt dài hơn.
	shutdownTimeout = 10 * time.Second
)

// Redis.
const (
	// redisKeyPrefix đứng đầu mọi key của service này (cache, rate limit), để nhiều service
	// dùng chung một Redis không đè key của nhau, và dễ tìm bằng `redis-cli --scan --pattern 'order-service:*'`.
	redisKeyPrefix = "order-service:"
	// loginLimitPerMinute: số lần gọi POST /auth/login tối đa mỗi phút mỗi IP.
	loginLimitPerMinute = 10
	// Timeout từng lệnh Redis. Mặc định của go-redis (dial 5s, thử dial 5 lần, retry lệnh 3 lần)
	// khi Redis treo (máy chết, mạng rớt gói) có thể làm một request chờ cả phút, vượt
	// writeTimeout → client bị cắt kết nối. Cache/limiter đều fail-open, nên thà lỗi nhanh rồi
	// đọc DB còn hơn chờ: mỗi lệnh tối đa ~1s, GET + SET cache < writeTimeout.
	redisDialTimeout = 1 * time.Second
	redisIOTimeout   = 500 * time.Millisecond
)

// main chỉ gọi run và chuyển lỗi thành mã thoát 1.
// Tách run() ra vì os.Exit thoát NGAY, bỏ qua mọi defer (vd defer pool.Close()).
// Trong run() thì return lỗi bình thường, các defer vẫn chạy.
//
// Cờ -healthcheck rẽ nhánh TRƯỚC run()/config.Load: chế độ này chỉ cần PORT, không có
// DATABASE_URL/JWT_SECRET/REDIS_URL. Nếu để config.Load chạy trước thì nó báo thiếu biến
// và exit 1 → Docker tưởng api unhealthy dù api đang chạy tốt (lỗi dễ gặp nhất ở đây).
func main() {
	healthcheck := flag.Bool("healthcheck", false, "gọi GET /healthz của api đang chạy trên PORT; 200 → exit 0, khác → exit 1 (dùng cho Docker HEALTHCHECK)")
	flag.Parse()
	if *healthcheck {
		if err := checkHealth(); err != nil {
			fmt.Fprintln(os.Stderr, "healthcheck failed:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	if err := run(); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

// checkHealth gọi GET http://127.0.0.1:$PORT/healthz (PORT mặc định 8080, giống config).
//
// Vì sao cần chế độ này: image distroless không có shell, curl hay wget, nên Docker
// HEALTHCHECK không chạy được `curl -f localhost:8080/healthz`. Thứ duy nhất chạy được
// trong container là chính binary /api, nên ta cho binary tự làm HTTP client.
//
// Dùng 127.0.0.1 thay vì "localhost": tránh phụ thuộc /etc/hosts và việc localhost có thể
// phân giải ra ::1 (IPv6). Timeout 2s < timeout 3s của Docker healthcheck, để tiến trình
// tự thoát với lý do rõ ràng thay vì bị Docker giết. Không 200 (vd 503 khi DB sập) → lỗi.
func checkHealth() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err // vd "connection refused" khi api chưa chạy/đã tắt
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET /healthz trả %s", resp.Status)
	}
	return nil
}

// run dựng server, chạy tới khi nhận SIGINT (Ctrl+C) / SIGTERM (docker stop, kill) rồi tắt êm.
//
// Graceful shutdown (tắt êm): ngừng nhận request mới, đợi request đang chạy xong (tối đa
// shutdownTimeout), rồi mới đóng Redis và pool DB. Thứ tự: HTTP server → Redis → Postgres.
// Server TRƯỚC: đóng DB/Redis trước thì request đang chạy dở gặp lỗi "pool closed" → 500.
// Không có bước này thì `docker stop` / deploy bản mới cắt ngang request đang xử lý.
func run() error {
	// config.Load kiểm tra DATABASE_URL, JWT_SECRET, REDIS_URL (bắt buộc) và báo hết lỗi một lần.
	// KHÔNG log cfg: chứa mật khẩu DB, mật khẩu Redis và JWT secret.
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("cấu hình không hợp lệ (xem .env.example):\n%w", err)
	}

	// ctx bị hủy (Done) khi nhận SIGINT hoặc SIGTERM. Gọi stop() để trả lại hành vi mặc
	// định: nhấn Ctrl+C lần hai thì thoát ngay, không chờ nữa.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := newPool(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	// Đóng pool cả khi run() trả lỗi giữa chừng. Đường tắt bình thường gọi pool.Close()
	// trước rồi; Close gọi hai lần vẫn an toàn (bên trong dùng sync.Once).
	defer pool.Close()

	rdb, err := newRedis(cfg.Redis)
	if err != nil {
		return err
	}
	// Như pool: đóng cả khi run() trả lỗi giữa chừng. Close lần hai trả lỗi "client is
	// closed", bỏ qua được.
	defer rdb.Close()

	// PostgresRepository cài cả OrderRepository lẫn UserRepository nên truyền cho cả hai.
	repo := repository.NewPostgresRepository(pool)
	// Đơn hàng đi qua lớp cache (cache-aside cho GET /orders/{id}); user thì không cache.
	orders := cache.NewCachedOrderRepository(repo, rdb, redisKeyPrefix)
	limiter := ratelimit.New(rdb, redisKeyPrefix, loginLimitPerMinute)
	tokens := auth.NewTokenManager(cfg.JWTSecret)

	r := chi.NewRouter()
	// Thứ tự middleware quan trọng:
	//  1. RequestID gắn id riêng cho mỗi request (Logger và log lỗi 500 dùng lại id này).
	//  2. Logger ghi log method, path, status, thời gian xử lý.
	//  3. Recoverer bắt panic để một request lỗi không làm sập cả server; đặt SAU Logger
	//     để request bị panic vẫn được log.
	r.Use(middleware.RequestID, middleware.Logger, middleware.Recoverer)
	// NewRouter đã ghi đường dẫn đầy đủ ("/auth/...", "/orders..."), nên mount ở "/". Mount ở
	// "/" còn giúp route lạ (vd /abc) đi vào NotFound JSON của handler thay vì 404 dạng text.
	// KHÔNG thêm middleware.RealIP: nó ghi đè RemoteAddr bằng X-Forwarded-For do client tự
	// đặt được, rate limit login theo IP sẽ bị qua mặt (xem handler/ratelimit.go).
	r.Mount("/", handler.NewRouter(orders, repo, tokens, limiter, pool))

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,
		// ReadHeaderTimeout chống Slowloris: kẻ tấn công mở rất nhiều kết nối và gửi
		// header cực chậm để giữ chỗ mãi. Quá 5 giây chưa gửi xong header thì cắt.
		ReadHeaderTimeout: 5 * time.Second,
		// ReadHeaderTimeout chỉ bảo vệ phần header, body gửi chậm vẫn giữ kết nối được.
		// ReadTimeout/WriteTimeout giới hạn cả request/response, IdleTimeout đóng kết nối
		// keep-alive bỏ không quá lâu. WriteTimeout phải > statementTimeout (xem trên).
		ReadTimeout:  10 * time.Second,
		WriteTimeout: writeTimeout,
		IdleTimeout:  60 * time.Second,
	}

	// ListenAndServe chặn (block) tới khi server dừng, nên chạy trong goroutine riêng; goroutine
	// chính đứng chờ tín hiệu tắt. Kênh có buffer 1 để goroutine gửi lỗi xong là thoát được,
	// kể cả khi không còn ai đọc (không rò goroutine).
	serveErr := make(chan error, 1)
	go func() {
		slog.Info("api starting", "addr", srv.Addr)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		// Server dừng khi CHƯA gọi Shutdown → lỗi thật (vd cổng đã bị chiếm:
		// "address already in use"). Trả về để main thoát với mã 1.
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}
	stop() // từ đây Ctrl+C lần hai sẽ giết tiến trình ngay
	slog.Info("shutdown signal received, waiting for in-flight requests", "timeout", shutdownTimeout)

	// Shutdown: đóng listener (không nhận kết nối mới), đóng kết nối rảnh, chờ request đang
	// chạy xong. Dùng context MỚI (không dùng ctx đã bị hủy, nếu không Shutdown trả về ngay).
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// Hết 10s mà còn request chưa xong → context.DeadlineExceeded, thoát mã 1.
		return fmt.Errorf("http shutdown: %w", err)
	}
	// Sau Shutdown, ListenAndServe trả http.ErrServerClosed: dừng bình thường, không phải lỗi.
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}

	// Server đã xong hết request, giờ mới đóng Redis rồi DB.
	if err := rdb.Close(); err != nil {
		slog.Warn("đóng Redis lỗi", "err", err)
	}
	pool.Close()
	slog.Info("shutdown complete")
	return nil
}

// newPool tạo pool kết nối Postgres, đặt statement_timeout và Ping thử.
//
// pgxpool.NewWithConfig KHÔNG kết nối ngay (kết nối lười, lúc có request đầu tiên mới mở).
// Ping lúc khởi động để biết ngay DB sai/tắt, thay vì đợi tới request đầu tiên mới lỗi 500.
// Ping có timeout 5s: DB không trả lời thì thoát, không treo mãi.
func newPool(dbURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		// pgx tự che mật khẩu trong lỗi parse (thay bằng xxxxx), nên bọc lỗi này an toàn.
		return nil, fmt.Errorf("DATABASE_URL không hợp lệ: %w", err)
	}
	// statement_timeout là tham số của Postgres (đơn vị mili giây), gửi kèm khi mở mỗi kết nối.
	// Câu SQL chạy quá 5s thì Postgres tự hủy và trả lỗi → handler trả 500.
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = fmt.Sprint(statementTimeout.Milliseconds())

	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("tạo pool: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		// Lỗi của pgx chỉ ghi host/user/database, không ghi mật khẩu.
		return nil, fmt.Errorf("không kết nối được Postgres (DB đã chạy chưa? đã migrate chưa?): %w", err)
	}
	slog.Info("connected to postgres",
		"host", cfg.ConnConfig.Host,
		"database", cfg.ConnConfig.Database,
		"statement_timeout_ms", statementTimeout.Milliseconds(),
	)
	return pool, nil
}

// newRedis tạo client Redis và Ping thử với timeout 5s (như Postgres: biết ngay lúc khởi động
// Redis sai/tắt, thay vì đợi request đầu tiên). Redis không trả lời → lỗi → exit 1.
//
// Redis là bắt buộc lúc KHỞI ĐỘNG (cấu hình sai thì báo sớm), nhưng khi đang chạy mà Redis
// sập thì cache và rate limit đều fail-open, API vẫn phục vụ được.
// KHÔNG log REDIS_URL hay opt.Password; chỉ log địa chỉ và số DB.
func newRedis(opt *redis.Options) (*redis.Client, error) {
	opt.DialTimeout = redisDialTimeout
	opt.DialerRetries = 1 // thử kết nối 1 lần mỗi lệnh (mặc định 5)
	opt.ReadTimeout = redisIOTimeout
	opt.WriteTimeout = redisIOTimeout
	opt.MaxRetries = -1 // -1 (không phải 0) = không thử lại lệnh; 0 nghĩa là "mặc định 3"
	rdb := redis.NewClient(opt)

	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		rdb.Close()
		// Lỗi của go-redis chỉ ghi địa chỉ (host:port), không ghi mật khẩu.
		return nil, fmt.Errorf("không kết nối được Redis (đã chạy chưa?): %w", err)
	}
	slog.Info("connected to redis", "addr", opt.Addr, "db", opt.DB)
	return rdb, nil
}
