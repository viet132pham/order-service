# order-service

Dịch vụ quản lý đơn hàng viết bằng Go: người dùng đăng nhập, tạo đơn, đơn lưu PostgreSQL, cache bằng Redis,
sự kiện đẩy qua RabbitMQ cho worker xử lý (có retry, DLQ, idempotency). Toàn bộ chạy bằng Docker Compose,
có CI trên GitHub Actions và quan sát hệ thống bằng OpenTelemetry. Dự án làm theo từng stage, mỗi stage một bước nhỏ.

## Stack dự kiến

| Mảng | Công nghệ |
|---|---|
| HTTP | Go 1.24, chi |
| Database | PostgreSQL, pgx, sqlc, golang-migrate |
| Cache / rate limit | Redis (go-redis) |
| Queue | RabbitMQ |
| Auth | JWT |
| Observability | OpenTelemetry, Jaeger, Prometheus, Grafana |
| Đóng gói / CI | Docker multi-stage, docker-compose, GitHub Actions |

## Cách chạy

Yêu cầu: Go 1.24, make, Docker (có Compose v2), curl, jq,
[golang-migrate CLI](https://github.com/golang-migrate/migrate) (`migrate`), [sqlc](https://sqlc.dev) (chỉ cần khi sửa `queries/`).

Chạy lần đầu:

```bash
cp .env.example .env   # biến môi trường local (DATABASE_URL, PORT, JWT_SECRET...); .env không được commit
make db-up             # bật Postgres trong Docker, đợi tới khi healthy
make migrate-up        # tạo bảng orders, order_items, users
make run               # chạy API (terminal 1), cần DATABASE_URL và JWT_SECRET (≥ 32 byte)
make smoke             # terminal 2: register → login → orders có token, in OK từng bước
```

`JWT_SECRET` trong `.env.example` chỉ dùng cho dev. Production tự sinh: `openssl rand -hex 32`.

Cổng 8080 đã bị chiếm: sửa `PORT=8081` trong `.env`, rồi chạy smoke với `BASE_URL=http://localhost:8081 make smoke`.

Lệnh khác:

```bash
make test              # unit test (test cần Postgres tự skip)
make test-integration  # migrate DB test (orders_test) rồi chạy mọi test với -race, cần make db-up trước
make vet               # kiểm tra tĩnh
make lint              # tạm thời = go vet (golangci-lint thêm ở Stage 7)
make worker            # chạy worker
make db-psql           # mở psql vào DB dev
make db-down           # tắt Postgres, GIỮ dữ liệu
make db-reset          # XOÁ HẾT dữ liệu rồi bật DB trống (sau đó chạy lại make migrate-up)
make migrate-down      # lùi 1 migration
make migrate-create name=ten_migration   # tạo cặp file migration mới
make sqlc              # sinh lại code Go từ queries/*.sql
```

Ví dụ gọi API (cổng mặc định 8080, đổi bằng biến môi trường `PORT`). Tiền tính bằng VND, số nguyên.
Mọi route `/orders` cần header `Authorization: Bearer <token>`; token lấy từ `/auth/login`, hết hạn sau 15 phút.

```bash
# Đăng ký → 201 (email trùng → 409 EMAIL_TAKEN; mật khẩu 8–72 byte)
curl -s -X POST localhost:8080/auth/register -H 'Content-Type: application/json' \
  -d '{"email":"a@example.com","password":"matkhau123"}' | jq

# Đăng nhập → 200 + access_token (sai email hoặc mật khẩu → 401 INVALID_CREDENTIALS)
TOKEN=$(curl -s -X POST localhost:8080/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"a@example.com","password":"matkhau123"}' | jq -r .access_token)

# Tạo đơn → 201. KHÔNG gửi user_id: server lấy từ token (gửi kèm → 400)
curl -s -X POST localhost:8080/orders -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"product_id":10,"quantity":2,"price":50000}]}' | jq

# Lấy đơn theo id → 200 (không có, hoặc là đơn của user khác → 404)
curl -s localhost:8080/orders/1 -H "Authorization: Bearer $TOKEN" | jq

# Danh sách đơn của chính mình, mới nhất trước (limit mặc định 20, tối đa 100) → 200
curl -s 'localhost:8080/orders?limit=10&offset=0' -H "Authorization: Bearer $TOKEN" | jq

# Đổi trạng thái → 200 (chuyển sai luật → 409)
curl -s -X PATCH localhost:8080/orders/1/status -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"paid"}' | jq

# Không có / sai / hết hạn token → 401 UNAUTHORIZED
curl -si localhost:8080/orders
```

## Kiến trúc

_(điền ở stage sau)_

## Quyết định thiết kế

- **Đổi trạng thái đơn trong một transaction có `SELECT ... FOR UPDATE`**: khóa dòng đơn khi đọc status, kiểm tra luật chuyển rồi mới `UPDATE`. Hai request đổi cùng một đơn sẽ chạy lần lượt, không có chuyện cả hai cùng đọc `pending` rồi ghi đè lên nhau.
- **Index `orders (user_id, created_at DESC, id DESC)`**: khớp đúng truy vấn "đơn của một user, mới nhất trước". Postgres đọc theo thứ tự của index, không phải sắp xếp lại. `id DESC` để thứ tự ổn định khi hai đơn trùng `created_at`.
- **Tiền là `BIGINT` theo đơn vị VND**: số nguyên cộng trừ chính xác. Float sai số khi cộng tiền (0.1 + 0.2 ≠ 0.3), còn VND không có phần lẻ nên không cần `NUMERIC`.

## Chưa làm / định hướng

_(điền ở stage sau)_
