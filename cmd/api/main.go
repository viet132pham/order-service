// Package main là điểm vào (entrypoint) của HTTP API server.
//
// main.go chỉ làm việc "lắp ráp" (wiring): đọc cấu hình, mở pool Postgres, tạo repository,
// handler, router rồi chạy server. Logic nghiệp vụ nằm trong internal/, không viết ở đây.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/viet132pham/order-service/internal/handler"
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
)

// main chỉ gọi run và chuyển lỗi thành mã thoát 1.
// Tách run() ra vì os.Exit thoát NGAY, bỏ qua mọi defer (vd defer pool.Close()).
// Trong run() thì return lỗi bình thường, các defer vẫn chạy.
func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

// run dựng server và chạy tới khi bị tắt (Ctrl+C) hoặc gặp lỗi.
// Chưa có graceful shutdown (chờ request đang chạy xong rồi mới tắt): để Stage 3.
func run() error {
	// DATABASE_URL BẮT BUỘC. Không lùi về in-memory: lùi âm thầm thì dữ liệu mất khi tắt
	// server mà không ai biết. Thiếu cấu hình thì dừng ngay, báo rõ.
	// KHÔNG log giá trị DATABASE_URL: nó chứa mật khẩu DB.
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("thiếu biến môi trường DATABASE_URL (xem .env.example)")
	}

	pool, err := newPool(dbURL)
	if err != nil {
		return err
	}
	defer pool.Close() // đóng mọi kết nối khi run() kết thúc

	// Stage 2: đổi MemoryRepository → PostgresRepository. Handler không đổi dòng nào
	// vì chỉ phụ thuộc interface repository.OrderRepository.
	repo := repository.NewPostgresRepository(pool)
	orders := handler.NewOrderHandler(repo)

	r := chi.NewRouter()
	// Thứ tự middleware quan trọng:
	//  1. RequestID gắn id riêng cho mỗi request (Logger và log lỗi 500 dùng lại id này).
	//  2. Logger ghi log method, path, status, thời gian xử lý.
	//  3. Recoverer bắt panic để một request lỗi không làm sập cả server; đặt SAU Logger
	//     để request bị panic vẫn được log.
	r.Use(middleware.RequestID, middleware.Logger, middleware.Recoverer)
	// Routes() đã ghi đường dẫn đầy đủ "/orders...", nên mount ở "/". Mount ở "/" còn
	// giúp route lạ (vd /abc) đi vào NotFound JSON của handler thay vì 404 dạng text.
	r.Mount("/", orders.Routes())

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:    ":" + port,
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

	slog.Info("api starting", "addr", srv.Addr)
	// ListenAndServe chặn (block) tại đây cho tới khi server dừng. Nó luôn trả về lỗi;
	// ErrServerClosed là dừng bình thường (sẽ dùng ở Stage 3), lỗi khác (vd cổng đã bị
	// chiếm: "address already in use") thì trả về để main thoát với mã 1.
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}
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
