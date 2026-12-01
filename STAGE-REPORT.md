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
