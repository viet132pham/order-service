# Makefile — gom các lệnh hay dùng thành tên ngắn: `make run`, `make test`...
# Lưu ý: dòng lệnh bên dưới mỗi target PHẢI thụt bằng TAB, không phải dấu cách
# (lỗi hay gặp nhất: "missing separator").

# .PHONY: báo cho make biết đây là tên lệnh, không phải tên file.
# Nếu lỡ có file tên "test" trong thư mục, make vẫn chạy target test.
.PHONY: run worker test vet lint smoke

# run: chạy HTTP API (cmd/api)
run:
	go run ./cmd/api

# worker: chạy worker xử lý queue (cmd/worker)
worker:
	go run ./cmd/worker

# test: chạy toàn bộ unit test
test:
	go test ./...

# vet: kiểm tra tĩnh các lỗi hay gặp (Printf sai format, copy mutex...)
vet:
	go vet ./...

# lint: TẠM THỜI chỉ gọi go vet vì golangci-lint chưa cài; Stage 7 thay bằng golangci-lint run
lint:
	go vet ./...

# smoke: gọi thử 4 endpoint vào API đang chạy (chạy `make run` ở terminal khác trước)
smoke:
	bash scripts/smoke.sh
