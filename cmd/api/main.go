// Package main là điểm vào (entrypoint) của HTTP API server.
//
// Stage 0: chỉ in một dòng log rồi thoát, để kiểm tra module và lệnh
// `go run ./cmd/api` chạy được. Router, handler, cổng... thêm ở Stage 1 (T-104).
package main

import "log/slog"

// main là hàm Go gọi đầu tiên khi chạy chương trình.
// Dùng log/slog (thư viện chuẩn từ Go 1.21) thay vì fmt.Println vì
// slog in kèm thời gian + mức log, và sau này đổi sang JSON log chỉ cần đổi handler.
func main() {
	slog.Info("api starting")
}
