// Package main là điểm vào (entrypoint) của worker xử lý hàng đợi.
//
// Stage 0: chỉ in một dòng log rồi thoát. Worker sẽ tiêu thụ (consume) message
// từ RabbitMQ ở các stage sau. Tách thành binary riêng với API để scale độc lập:
// nhiều request thì thêm API, nhiều message thì thêm worker.
package main

import "log/slog"

// main in log khởi động rồi thoát, chưa có logic.
func main() {
	slog.Info("worker starting")
}
