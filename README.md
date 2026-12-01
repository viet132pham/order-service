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
cp .env.example .env   # biến môi trường local (DATABASE_URL, REDIS_URL, PORT, JWT_SECRET...); .env không được commit
make db-up             # bật Postgres + Redis trong Docker, đợi tới khi cả hai healthy
make migrate-up        # tạo bảng orders, order_items, users
make run               # chạy API (terminal 1), cần DATABASE_URL, REDIS_URL và JWT_SECRET (≥ 32 byte)
make smoke             # terminal 2: register → login → orders có token, in OK từng bước
```

`JWT_SECRET` trong `.env.example` chỉ dùng cho dev. Production tự sinh: `openssl rand -hex 32`.

Cổng 8080 đã bị chiếm: sửa `PORT=8081` trong `.env`, rồi chạy smoke với `BASE_URL=http://localhost:8081 make smoke`.

Redis trong Compose chỉ làm cache và bộ đếm rate limit nên KHÔNG lưu xuống đĩa: tắt/bật lại container là mất hết, không sao.
Dev dùng Redis DB số 0 (`REDIS_URL=.../0`), test tích hợp dùng DB số 1 (`TEST_REDIS_URL=.../1`).
`POST /auth/login` giới hạn 10 lần/phút/IP; `make smoke` gọi login 3 lần, nên chạy liền quá 3 lần trong một phút sẽ bị 429.

## Chạy bằng Docker

Chạy cả api trong container (không cần Go hay `migrate` trên máy, chỉ cần Docker):

```bash
cp .env.example .env                        # cần JWT_SECRET; thiếu thì compose báo lỗi ngay
make up                                     # build image api, bật postgres + redis, chạy migrate, bật api; đợi healthy
BASE_URL=http://localhost:$API_PORT make smoke   # API_PORT lấy từ .env (mặc định 8080)
make logs                                   # xem log api
make down                                   # tắt tất cả, GIỮ dữ liệu Postgres
```

Cổng 8080 trên máy đã bị chiếm: `API_PORT=8082 make up` rồi `BASE_URL=http://localhost:8082 make smoke`.
`make up` chạy song song với `make run` được, miễn là `PORT` và `API_PORT` khác nhau.
Image `order-service-api:dev` không có shell: không `docker exec ... sh` được, xem log bằng `make logs`.

Lệnh khác:

```bash
make test              # unit test (test cần Postgres tự skip)
make test-integration  # migrate DB test (orders_test) rồi chạy mọi test với -race (cả test Redis), cần make db-up trước
make vet               # kiểm tra tĩnh
make lint              # tạm thời = go vet (golangci-lint thêm ở Stage 7)
make worker            # chạy worker
make db-psql           # mở psql vào DB dev
make redis-cli         # mở redis-cli trong container; ví dụ: echo 'KEYS order-service:*' | make -s redis-cli
make db-down           # tắt Postgres + Redis, GIỮ dữ liệu Postgres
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

# Đăng nhập → 200 + access_token (sai email hoặc mật khẩu → 401 INVALID_CREDENTIALS;
# quá 10 lần/phút từ một IP → 429 RATE_LIMITED kèm header Retry-After)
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
- **Cache-aside cho `GET /orders/{id}`** (app tự đọc Redis trước; không có thì đọc Postgres rồi ghi vào Redis, TTL 60s): khi đổi trạng thái thì XÓA key chứ không ghi giá trị mới, vì hai request cập nhật song song có thể ghi giá trị cũ đè lên giá trị mới. Vẫn còn một khe nhỏ (request đọc DB ra bản cũ, ghi vào cache sau khi request khác vừa xóa key); TTL 60s là giới hạn trên của thời gian dữ liệu cũ. Redis lỗi thì đọc thẳng DB, API không hỏng.
- **Rate limit `POST /auth/login` kiểu fixed window** (đếm số lần trong từng khung 60s cố định, `INCR` + `EXPIRE` trong Redis): 10 lần/phút/IP, đúng hay sai mật khẩu đều tính. Đơn giản, nhưng quanh ranh giới hai khung có thể lọt tới 2× giới hạn; cần chặt hơn thì đổi sang sliding window. IP lấy từ kết nối TCP, KHÔNG tin `X-Forwarded-For` vì client tự đặt header này được (mỗi request giả một IP là vượt giới hạn). Redis lỗi thì cho qua (fail-open): ưu tiên người dùng đăng nhập được hơn là chặn tất cả.
- **Image api multi-stage + distroless + non-root**: stage build có Go toolchain, stage chạy (`distroless/static`) chỉ có binary tĩnh, chạy bằng user `nonroot` (uid 65532). Image nhỏ (dưới 30MB), không shell, không package manager → ít lỗ hổng, kẻ tấn công vào được container cũng khó làm gì. Healthcheck vì thế gọi chính binary (`/api -healthcheck`) thay vì `curl`.
- **Migration chạy bằng service `migrate` riêng**, chạy một lần rồi thoát; api chỉ khởi động khi migrate exit 0 (`service_completed_successfully`). Không để api tự migrate: nhiều bản api cùng migrate sẽ tranh nhau, và migrate lỗi thì api không được chạy trên schema cũ.
- **Tiền là `BIGINT` theo đơn vị VND**: số nguyên cộng trừ chính xác. Float sai số khi cộng tiền (0.1 + 0.2 ≠ 0.3), còn VND không có phần lẻ nên không cần `NUMERIC`.

## Chưa làm / định hướng

_(điền ở stage sau)_
