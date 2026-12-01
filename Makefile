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
REDIS_PORT ?= 6379
# Redis: dev dùng DB số 0, test dùng DB số 1 (đuôi /0, /1 trong URL) để test không đụng cache của api dev.
REDIS_URL ?= redis://localhost:6379/0
TEST_REDIS_URL ?= redis://localhost:6379/1
PORT ?= 8080
# Khóa ký JWT, giống .env.example: CHỈ cho dev, ≥ 32 byte (ngắn hơn thì api từ chối khởi động).
# Production không dùng Makefile này mà truyền JWT_SECRET tự sinh (openssl rand -hex 32).
JWT_SECRET ?= dev-only-jwt-secret-change-me-0123456789abcdef

# export: đưa biến make thành biến môi trường cho lệnh con (go run, docker compose...).
# CỐ Ý không export TEST_DATABASE_URL và TEST_REDIS_URL: nếu export thì `make test` cũng chạy
# test tích hợp và fail khi Docker chưa bật. Chỉ target test-integration truyền hai biến này.
export POSTGRES_USER POSTGRES_PASSWORD POSTGRES_DB POSTGRES_PORT REDIS_PORT DATABASE_URL REDIS_URL PORT JWT_SECRET

# .PHONY: báo cho make biết đây là tên lệnh, không phải tên file.
# Nếu lỡ có file tên "test" trong thư mục, make vẫn chạy target test.
.PHONY: run worker test vet lint smoke \
	db-up db-down db-psql db-reset redis-cli \
	migrate-up migrate-down migrate-create migrate-test sqlc test-integration \
	docker-build up down logs

# ---- Go ----

# run: chạy HTTP API (cmd/api); DATABASE_URL, REDIS_URL, PORT, JWT_SECRET lấy từ .env đã export ở trên
run:
	go run ./cmd/api

# worker: chạy worker xử lý queue (cmd/worker)
worker:
	go run ./cmd/worker

# test: chạy unit test (test tích hợp tự skip vì không có TEST_DATABASE_URL / TEST_REDIS_URL)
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

# ---- Database + Redis (docker compose) ----

# db-up: bật MỌI service (Postgres + Redis) chạy nền. --wait đợi tới khi TẤT CẢ service
# có healthcheck báo healthy; một service không healthy thì lệnh trả lỗi.
db-up:
	docker compose up -d --wait

# db-down: tắt Postgres + Redis, GIỮ volume Postgres (dữ liệu còn; Redis vốn không lưu gì)
db-down:
	docker compose down

# db-psql: mở psql vào database dev bên trong container (thoát bằng \q)
db-psql:
	docker compose exec postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)

# redis-cli: mở redis-cli trong container (DB số 0 = dev; gõ SELECT 1 để sang DB test, thoát bằng quit).
# -T: không cấp TTY giả, để gửi lệnh qua stdin được (echo PING | make -s redis-cli).
# Gõ tay vẫn dùng được, chỉ mất phần gợi ý lệnh/lịch sử của chế độ tương tác.
redis-cli:
	docker compose exec -T redis redis-cli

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

# test-integration: migrate DB test rồi chạy toàn bộ test (kể cả test cần Postgres/Redis), bật race detector.
# -count=1 tắt cache kết quả test: DB thay đổi nhưng code không đổi thì Go vẫn tưởng test cũ còn đúng.
test-integration: migrate-test
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" TEST_REDIS_URL="$(TEST_REDIS_URL)" go test -race -count=1 ./...

# ---- Chạy toàn bộ bằng Docker (api trong container) ----
# Không target nào dùng "-v": volume pgdata (dữ liệu Postgres) luôn được giữ.

# docker-build: build image order-service-api:dev từ Dockerfile
docker-build:
	docker compose build api

# up: build lại image api rồi bật mọi service (postgres, redis, migrate, api) chạy nền.
# --wait đợi tới khi mọi service healthy (migrate phải exit 0); có service lỗi thì lệnh trả lỗi.
# Đổi cổng api trên máy: API_PORT=8082 make up
up:
	docker compose up -d --build --wait

# down: tắt và xóa container, GIỮ volume (dữ liệu Postgres còn). Giống db-down: tắt cả Postgres/Redis
# mà các worktree khác đang dùng chung.
down:
	docker compose down

# logs: xem log api theo thời gian thực (Ctrl+C để thoát, container vẫn chạy)
logs:
	docker compose logs -f api
