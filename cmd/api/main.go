// Package main là điểm vào (entrypoint) của HTTP API server.
//
// main.go chỉ làm việc "lắp ráp" (wiring): tạo repository, handler, router rồi chạy
// server. Logic nghiệp vụ nằm trong internal/, không viết ở đây.
package main

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/viet132pham/order-service/internal/handler"
	"github.com/viet132pham/order-service/internal/repository"
)

// main dựng server và chạy tới khi bị tắt (Ctrl+C).
// Chưa có graceful shutdown (chờ request đang chạy xong rồi mới tắt): để Stage 3.
func main() {
	// Stage 1 lưu trong RAM. Stage 2 chỉ cần đổi dòng này sang repo Postgres,
	// handler không đổi vì chỉ phụ thuộc interface repository.OrderRepository.
	repo := repository.NewMemoryRepository()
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
		// Thêm ngoài yêu cầu task: ReadHeaderTimeout chỉ bảo vệ phần header, body gửi
		// chậm vẫn giữ kết nối được. ReadTimeout/WriteTimeout giới hạn cả request/response,
		// IdleTimeout đóng kết nối keep-alive bỏ không quá lâu.
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	slog.Info("api starting", "addr", srv.Addr)
	// ListenAndServe chặn (block) tại đây cho tới khi server dừng. Nó luôn trả về lỗi;
	// ErrServerClosed là dừng bình thường (sẽ dùng ở Stage 3), lỗi khác (vd cổng đã bị
	// chiếm: "address already in use") thì log và thoát với mã 1.
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
