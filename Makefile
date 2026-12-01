# Makefile — gom các lệnh hay dùng thành tên ngắn: `make run`, `make test`...
# Lưu ý: dòng lệnh bên dưới mỗi target PHẢI thụt bằng TAB, không phải dấu cách
# (lỗi hay gặp nhất: "missing separator").

# ---- Biến môi trường ----
# Đọc .env nếu có (dấu "-" = không có file thì bỏ qua, không báo lỗi).
# Make đọc .env như một makefile: dòng KEY=VALUE thành biến make. Vì vậy giá trị
# KHÔNG được có dấu nháy hay chú thích cuối dòng (make sẽ coi đó là một phần giá trị).
-include .env

# Giá trị mặc định khi chưa có .env (giống .env.example). "?=" chỉ gán khi biến chưa có,
# nên giá trị trong .env hoặc biến môi trường của shell được ưu tiên.
POSTGRES_USER ?= order
POSTGRES_PASSWORD ?= order
POSTGRES_DB ?= orders
POSTGRES_PORT ?= 5432
DATABASE_URL ?= postgres://order:order@localhost:5432/orders?sslmode=disable
TEST_DATABASE_URL ?= postgres://order:order@localhost:5432/orders_test?sslmode=disable
PORT ?= 8080
# Khóa ký JWT, giống .env.example: CHỈ cho dev, ≥ 32 byte (ngắn hơn thì api từ chối khởi động).
# Production không dùng Makefile này mà truyền JWT_SECRET tự sinh (openssl rand -hex 32).
JWT_SECRET ?= dev-only-jwt-secret-change-me-0123456789abcdef

# export: đưa biến make thành biến môi trường cho lệnh con (go run, docker compose...).
# CỐ Ý không export TEST_DATABASE_URL: nếu export thì `make test` cũng chạy test tích hợp
# và fail khi DB chưa bật. Chỉ target test-integration truyền biến này.
export POSTGRES_USER POSTGRES_PASSWORD POSTGRES_DB POSTGRES_PORT DATABASE_URL PORT JWT_SECRET

# .PHONY: báo cho make biết đây là tên lệnh, không phải tên file.
# Nếu lỡ có file tên "test" trong thư mục, make vẫn chạy target test.
.PHONY: run worker test vet lint smoke \
	db-up db-down db-psql db-reset \
	migrate-up migrate-down migrate-create migrate-test sqlc test-integration

# ---- Go ----

# run: chạy HTTP API (cmd/api); DATABASE_URL, PORT, JWT_SECRET lấy từ .env đã export ở trên
run:
	go run ./cmd/api

# worker: chạy worker xử lý queue (cmd/worker)
worker:
	go run ./cmd/worker

# test: chạy unit test (test tích hợp tự skip vì không có TEST_DATABASE_URL)
test:
	go test ./...

# vet: kiểm tra tĩnh các lỗi hay gặp (Printf sai format, copy mutex...)
vet:
	go vet ./...

# lint: TẠM THỜI chỉ gọi go vet vì golangci-lint chưa cài; Stage 7 thay bằng golangci-lint run
lint:
	go vet ./...

# smoke: chạy luồng register → login → orders (có token) vào API đang chạy (chạy `make run` ở terminal khác trước)
smoke:
	bash scripts/smoke.sh

# ---- Database (docker compose) ----

# db-up: bật Postgres chạy nền, đợi tới khi healthcheck báo healthy
db-up:
	docker compose up -d --wait

# db-down: tắt Postgres, GIỮ volume (dữ liệu còn, lần sau db-up dùng lại)
db-down:
	docker compose down

# db-psql: mở psql vào database dev bên trong container (thoát bằng \q)
db-psql:
	docker compose exec postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)

# db-reset: LỆNH PHÁ HUỶ — XOÁ HẾT dữ liệu (down -v xoá volume) rồi bật DB trống (chạy lại script init)
db-reset:
	docker compose down -v
	docker compose up -d --wait

# ---- Migration (golang-migrate CLI) và sqlc ----

# migrate-up: áp dụng mọi migration chưa chạy lên DB dev
migrate-up:
	migrate -path migrations -database "$(DATABASE_URL)" up

# migrate-down: lùi ĐÚNG 1 migration (thiếu số 1 thì migrate hỏi để lùi tất cả)
migrate-down:
	migrate -path migrations -database "$(DATABASE_URL)" down 1

# migrate-create: tạo cặp file up/down mới, đánh số tăng dần. Dùng: make migrate-create name=add_users
migrate-create:
	$(if $(name),,$(error Thiếu tên: make migrate-create name=ten_migration))
	migrate create -ext sql -dir migrations -seq $(name)

# migrate-test: áp dụng migration lên DB test (orders_test)
migrate-test:
	migrate -path migrations -database "$(TEST_DATABASE_URL)" up

# sqlc: sinh code Go từ file SQL trong queries/ (cấu hình ở sqlc.yaml)
sqlc:
	sqlc generate

# test-integration: migrate DB test rồi chạy toàn bộ test (kể cả test cần Postgres), bật race detector.
# -count=1 tắt cache kết quả test: DB thay đổi nhưng code không đổi thì Go vẫn tưởng test cũ còn đúng.
test-integration: migrate-test
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -race -count=1 ./...
