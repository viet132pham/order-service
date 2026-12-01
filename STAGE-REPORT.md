# Báo cáo theo stage (lead ghi, Việt đọc)

## Trước Stage 3: hoàn tất Stage 2 (T-207)

- Review T-207 (README cách chạy Stage 2): đạt, đã merge.
- Đã xóa container tạm `os-backend-pgtmp` (`docker rm`, không có `-v`).
- **Push:** remote `origin` dạng HTTPS không có thông tin đăng nhập trên máy (`could not read Username`). Lead push qua địa chỉ SSH của cùng repo (`git@github.com:viet132pham/order-service.git`); KHÔNG sửa cấu hình remote. Muốn `git push` thường chạy được thì Việt tự đổi remote sang SSH: `git remote set-url origin git@github.com:viet132pham/order-service.git`.
- Tag `stage-2` có từ trước, trỏ vào `9556bae` (trước T-207). Không dời tag, vì dời tag đã push phải force-push.

## Stage 3: Đăng nhập JWT, cấu hình, graceful shutdown (tag `stage-3`)

### Đã làm
- Bảng `users` (migration 000002). Khóa ngoại `orders.user_id → users` thêm bằng `NOT VALID` để không phải xóa dữ liệu dev cũ.
- `POST /auth/register` và `POST /auth/login`:
  - Mật khẩu hash bằng bcrypt.
  - Login trả JWT HS256 sống 15 phút.
  - Sai email hay sai mật khẩu đều trả cùng một lỗi, cùng thời gian phản hồi.
- Mọi route `/orders` cần `Authorization: Bearer`. Mỗi user chỉ thấy đơn của mình; xem đơn của người khác thì nhận 404. Lọc theo user nằm ngay trong SQL.
- `internal/config`: đọc `PORT`, `DATABASE_URL`, `JWT_SECRET` (ít nhất 32 byte). Thiếu biến nào thì báo hết một lần.
- Graceful shutdown bằng SIGINT/SIGTERM.
- Smoke test viết lại thành 12 bước, có cả bước user B không xem được đơn của user A.
- Thư viện mới:
  - `golang-jwt/jwt/v5` v5.4.0
  - `golang.org/x/crypto` v0.48.0 (bản cuối còn chạy với Go 1.24)

### Kết quả kiểm tra (trên bản gộp, trước khi merge)

| Kiểm tra | Kết quả |
|---|---|
| merge 2 nhánh | không xung đột |
| `gofmt -l .` / `go vet ./...` | sạch |
| `go test -race ./...` | xanh (auth, config, handler, repository) |
| `make migrate-up` | DB dev ở version 2 |
| `make test-integration` | xanh; test Postgres chạy thật, không skip |
| api PORT=8082 + `make smoke` | PASS 12/12, chạy 2 lần |
| `kill -TERM` | `shutdown complete`, exit 0 |
| `dummyHash` | là hash bcrypt hợp lệ (cost 10), so mất ~51ms |

### Vấn đề đã biết
- **Đơn cũ trên DB dev:** DB dev còn đơn cũ `user_id = 1`. User đăng ký đầu tiên (id 1, do worker tạo lúc chạy thử) "sở hữu" các đơn đó. Đây chỉ là dữ liệu dev. Muốn sạch thì Việt tự quyết việc xóa dữ liệu dev, vì lần này lead không được phép. Bài học production ghi ở review Stage 3 trong TASKS.md.
- **Build ở commit giữa:** mấy commit giữa của worker-backend (T-301, T-303, T-304) không build được riêng lẻ, do chia file theo task. Bản cuối thì build được. Stage sau sẽ chia task sao cho mỗi task build được.

### File Việt nên đọc (theo thứ tự)
1. `internal/auth/auth.go`: hash mật khẩu, tạo và kiểm tra JWT.
2. `internal/handler/auth.go`: register, login (chống dò email), middleware Bearer.
3. `queries/orders.sql`: mọi câu SQL đều có `AND user_id = ...`.
4. `migrations/000002_create_users.up.sql`: `NOT VALID` là gì.
5. `cmd/api/main.go`: config và graceful shutdown.
6. `internal/repository/repotest_test.go`: test phân quyền chạy cho cả Memory lẫn Postgres.
7. `INTERVIEW.md`, phần Stage 3.

## Stage 4: Redis cache-aside và rate limit login (tag `stage-4`)

### Đã làm
- Service `redis:7-alpine` trong docker-compose:
  - Chỉ mở ở 127.0.0.1, có healthcheck.
  - Không lưu xuống đĩa, vì đây chỉ là cache.
  - Container Postgres cũ KHÔNG bị tạo lại, dữ liệu dev còn nguyên.
- `internal/cache`: `CachedOrderRepository` bọc repository, cache `GET /orders/{id}` trong 60s.
  - Đổi trạng thái đơn thì xóa key.
  - Giữ đúng phân quyền: user khác đọc trúng cache vẫn nhận 404.
  - Redis lỗi thì đọc DB.
- `internal/ratelimit`: giới hạn `POST /auth/login` 10 lần/phút/IP.
  - Vượt giới hạn trả 429 kèm `Retry-After`.
  - Redis lỗi thì cho qua (fail-open).
  - Không tin header `X-Forwarded-For`.
- Config thêm `REDIS_URL`. Timeout Redis ngắn (dial 1s, đọc/ghi 500ms).
- Thứ tự đóng khi tắt: HTTP server → Redis → Postgres.
- Makefile:
  - `test-integration` truyền thêm `TEST_REDIS_URL` (DB số 1 của Redis).
  - Thêm target `make redis-cli`.
- Smoke có 13 bước, thêm bước "GET sau PATCH → paid" để kiểm cache được xóa đúng.
- Thư viện mới: `github.com/redis/go-redis/v9` v9.22.0, bản cuối còn chạy với Go 1.24.

### Kết quả kiểm tra (trên bản gộp, trước khi merge)

| Kiểm tra | Kết quả |
|---|---|
| merge 2 nhánh | không xung đột |
| `gofmt -l .` / `go vet ./...` | sạch |
| `go test -race ./...` | xanh (auth, cache, config, handler, ratelimit, repository) |
| `make test-integration` | xanh; chạy `-v` có đủ biến thì 0 test SKIP |
| api PORT=8082 + `make smoke` | PASS 13/13, chạy 2 lần |
| key cache | TTL 60 sau GET, mất sau PATCH |
| login lượt thứ 11 trong 1 phút | 429 |
| SIGTERM | `shutdown complete`, exit 0 |

### Vấn đề đã biết
- **Test rate limit** có thể fail nếu chạy đúng lúc chuyển phút. Chạy lại là qua.
- **Redis khởi động lại:** request đầu tiên sau đó có thể gặp kết nối chết. Request vẫn fail-open và có log warn.
- **Volume không tên:** image Redis tự tạo một anonymous volume rỗng. Thêm `tmpfs: /data` nếu muốn bỏ.
- **Cổng 8080:** vẫn bị một tiến trình `api` khác chiếm (không phải của lead, nên lead không tắt). Lead kiểm tra ở cổng 8082. Nếu chạy ở cổng khác 8080 thì nhớ đặt `BASE_URL` cho `make smoke` khớp `PORT`, kẻo smoke gọi nhầm server khác.
- **Trạng thái sau khi xong:** container `order-service-postgres-1` và `order-service-redis-1` vẫn chạy. Lead và các worker không còn tiến trình api nào chạy.

### File Việt nên đọc (theo thứ tự)
1. `internal/cache/order.go`: cache-aside, vì sao xóa key, race còn lại, fail-open.
2. `internal/ratelimit/ratelimit.go`: fixed window bằng `INCR` + `EXPIRE` trong pipeline.
3. `internal/handler/ratelimit.go`: middleware 429, `Retry-After`, IP lấy từ `RemoteAddr`.
4. `cmd/api/main.go`: timeout Redis, thứ tự đóng khi shutdown.
5. `docker-compose.yml`: service redis.
6. `INTERVIEW.md`, phần Stage 4.

### Dừng ở đây
Đã làm xong Stage 3 và Stage 4 như được giao. KHÔNG làm Stage 5.

## Stage 5: Docker hoá toàn bộ (tag `stage-5`)

### Đã làm
- **T-501 (backend):**
  - `GET /healthz`: ping Postgres với timeout 1s. Được thì trả 200 `{"status":"ok"}`, lỗi thì trả 503 `UNAVAILABLE`. Không cần token, không bị rate limit.
  - Cờ `api -healthcheck`, dùng cho healthcheck của Docker.
- **T-502 (devops):**
  - Dockerfile multi-stage: build bằng `golang:1.24-alpine`, chạy bằng `distroless/static-debian12:nonroot`.
  - `.dockerignore` loại `.env` và `.git`.
  - Compose thêm 2 service:
    - `migrate` (`migrate/migrate:v4.19.1`): chạy `up` khi postgres healthy rồi thoát.
    - `api`: chỉ khởi động khi migrate thành công và redis healthy, có healthcheck, cổng `127.0.0.1:${API_PORT:-8080}`.
  - Makefile thêm `docker-build`, `up`, `down` (giữ volume), `logs`. README có mục "Chạy bằng Docker".
- **Chưa làm (cố ý):** RabbitMQ và container `worker`, để Stage 6.

### Kết quả kiểm tra

| Kiểm tra | Kết quả |
|---|---|
| `gofmt -l .` / `go vet ./...` | sạch |
| `go test -race ./...` | xanh |
| `make test-integration` | xanh |
| `docker compose build api` | qua; image 15.3MB, không shell, user 65532, không có `.env` |
| `API_PORT=8082 docker compose up -d --wait` | postgres, redis, api healthy; migrate `Exited (0)` |
| container postgres | giữ nguyên ID, dữ liệu dev còn |
| `BASE_URL=http://localhost:8082 make smoke` (api trong container) | PASS 13/13, chạy 2 lần |
| log api | không chứa password/secret |

### Việt cần biết
- **Lỗi trong quá trình:** không bước nào fail. Không chạy lệnh xóa dữ liệu nào.
- **Đang chạy:** container `order-service-api-1` (cổng 127.0.0.1:8082), postgres và redis. Muốn tắt mà giữ dữ liệu thì chạy `make down` (không có `-v`).
- **`.env`:** lead đã tạo `.env` cho worktree `order-service` từ `.env.example` (giá trị dev, không commit). `.env` của os-devops đã cũ, nên chạy lại `cp .env.example .env` ở đó.
- **Chỉ chạy `docker compose up` từ worktree `order-service`.** Chạy từ os-backend hay os-devops thì compose tạo lại container postgres, vì bind mount `./scripts/db-init` có đường dẫn khác. Dữ liệu vẫn còn (volume giữ nguyên) nhưng DB bị gián đoạn.
- **Cổng 8080:** vẫn bị một tiến trình khác chiếm, nên dùng `API_PORT=8082`.

### File Việt nên đọc (theo thứ tự)
1. `Dockerfile`: hai stage, vì sao chia lớp như vậy.
2. `docker-compose.yml`: service `migrate`, `api`, `depends_on` với các condition.
3. `internal/handler/health.go`: `/healthz`, vì sao không kiểm Redis.
4. `cmd/api/main.go`: cờ `-healthcheck` (hàm `checkHealth`).
5. `.dockerignore`, `Makefile` (target `up`/`down`/`logs`).
6. `INTERVIEW.md`, phần Stage 5.

### Dừng ở đây
Đã xong Stage 5. KHÔNG làm Stage 6.
