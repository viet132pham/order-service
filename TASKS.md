# TASKS — order-service

Quy ước chung cho mọi task:
- Trước khi làm: `git merge main` trong worktree của mình.
- Chỉ sửa file trong mục "File được sửa". Cần sửa file khác → ghi vào BLOCKED, không tự sửa.
- Xong: chạy `go vet ./...` và `go test ./...`, commit trên nhánh của mình, đổi status thành `review`.
- Chú thích tiếng Việt cho mọi hàm, struct, logic quan trọng (theo CLAUDE.md).
- Không thêm thư viện ngoài danh sách trong CLAUDE.md. Stage 0–1 chỉ cần `github.com/go-chi/chi/v5`.

Phân vùng file (để hai worker không đụng nhau):
- worker-backend: `go.mod`, `go.sum`, `cmd/`, `internal/`
- worker-devops: `Makefile`, `.gitignore`, `README.md`, `scripts/`
- lead: `TASKS.md`

---

# Stage 0 — Khung dự án

## T-001 | Stage 0 | assignee: worker-backend | status: todo
**Goal**
Khởi tạo Go module và hai điểm vào chương trình (entrypoint), chưa có logic.
- `go mod init` với module path `github.com/<github-user>/order-service` (hỏi Việt tên GitHub; chưa có thì ghi BLOCKED).
- `cmd/api/main.go`: chỉ in log "api starting" rồi thoát.
- `cmd/worker/main.go`: chỉ in log "worker starting" rồi thoát.
- KHÔNG tạo sẵn các thư mục rỗng `internal/...`: git không lưu thư mục rỗng, package nào cần thì task sau tạo.

**File được sửa**: `go.mod`, `cmd/api/main.go`, `cmd/worker/main.go`
**File KHÔNG được sửa**: `Makefile`, `.gitignore`, `README.md`, `TASKS.md`, `CLAUDE.md`, `order-service-lo-trinh.md`
**Done khi**
- `go run ./cmd/api` và `go run ./cmd/worker` chạy, in đúng dòng log.
- `go vet ./...` sạch.
**Review note**: (lead ghi)

## T-002 | Stage 0 | assignee: worker-devops | status: review
**Goal**
Tạo `.gitignore` cho Go và `Makefile` với các target:
- `run` → `go run ./cmd/api`
- `worker` → `go run ./cmd/worker`
- `test` → `go test ./...`
- `vet` → `go vet ./...`
- `lint` → tạm thời gọi `go vet ./...` (golangci-lint chưa cài, sẽ thêm ở Stage 7). Ghi chú điều này trong Makefile.
- `.gitignore`: binary build (`/bin/`), `*.out`, `coverage*`, `.env` (không commit secret), file của IDE.
Mỗi target có một dòng chú thích tiếng Việt. Khai báo `.PHONY`.

**File được sửa**: `Makefile`, `.gitignore`
**File KHÔNG được sửa**: `go.mod`, `cmd/**`, `internal/**`, `README.md`, `TASKS.md`
**Phụ thuộc**: cần T-001 đã merge vào main để kiểm tra `make run`. Viết trước được, kiểm tra sau khi `git merge main`.
**Done khi**: `make run`, `make worker`, `make test`, `make vet`, `make lint` đều chạy không lỗi.
**Review note** (worker-devops):
Luồng chạy:
1. Gõ `make <target>`, make đọc `Makefile` ở thư mục hiện tại và tìm target trùng tên.
2. `.PHONY` báo đó là lệnh chứ không phải file, nên make luôn chạy (kể cả khi có file tên `test`).
3. make chạy từng dòng lệnh (thụt bằng TAB) trong một shell riêng; lệnh trả mã lỗi ≠ 0 thì make dừng và báo lỗi.
4. `run`/`worker` → `go run` biên dịch tạm và chạy `cmd/api` / `cmd/worker`.
5. `test`/`vet` chạy trên `./...` = mọi package trong module; `lint` tạm gọi `go vet` (Stage 7 đổi sang golangci-lint).
6. `.gitignore` khiến git bỏ qua `/bin/`, `*.out`, `coverage*`, `.env`, file IDE khi `git add`.
Đã kiểm tra: cả 5 target chạy OK trên một module giả có `cmd/api`, `cmd/worker`. Trong repo thật chỉ chạy được sau khi T-001 merge vào main
(hiện chưa có `go.mod` → `go vet ./...` báo "directory prefix . does not contain main module").
3 chỗ dễ sai nhất:
- Thụt lệnh bằng dấu cách thay vì TAB → lỗi `missing separator` (editor hay tự đổi TAB thành space).
- `.gitignore` chỉ có tác dụng với file CHƯA được track; `.env` lỡ commit rồi thì phải `git rm --cached .env` và đổi secret.
- `coverage*` không có `/` nên khớp ở mọi thư mục; `/bin/` có `/` đầu nên chỉ khớp ở gốc repo — đặt sai dấu `/` sẽ bỏ sót hoặc bỏ nhầm file.

## T-003 | Stage 0 | assignee: worker-devops | status: review
**Goal**
`README.md` ngắn: mục tiêu dự án (1 đoạn), stack dự kiến, cách chạy hiện tại (`make run`, `make test`), các mục để trống chờ điền ở stage sau: "Kiến trúc", "Quyết định thiết kế", "Chưa làm / định hướng".

**File được sửa**: `README.md`
**File KHÔNG được sửa**: mọi file khác
**Done khi**: README hiển thị đúng trên GitHub/VS Code preview, lệnh trong README chạy được.
**Review note** (worker-devops):
Luồng chạy:
1. GitHub/VS Code render `README.md` bằng Markdown: `#` là tiêu đề, `|` là bảng, ``` là khối code.
2. Người đọc xem đoạn mục tiêu → bảng stack → mục "Cách chạy".
3. Lệnh trong "Cách chạy" là các target của Makefile (T-002), nên README và Makefile phải khớp tên.
4. Ba mục "Kiến trúc", "Quyết định thiết kế", "Chưa làm / định hướng" để trống, stage sau điền.
5. T-105 sẽ thêm ví dụ curl vào mục "Cách chạy".
Đã kiểm tra: các lệnh `make ...` trong README đều có trong Makefile (`make -n` in đúng lệnh). Chạy thật cần T-001.
3 chỗ dễ sai nhất:
- README ghi lệnh/target không còn tồn tại khi Makefile đổi → người mới làm theo bị lỗi; sửa Makefile thì sửa README cùng lúc.
- Stack ghi những thứ chưa làm dễ bị hỏi vặn khi phỏng vấn; bảng ghi rõ là "dự kiến", cần cập nhật theo tiến độ thật.
- Khối code thiếu dấu ``` đóng → toàn bộ phần dưới bị render thành code.

---

# Stage 1 — API cơ bản (in-memory)

Thiết kế chung cho Stage 1 (lead quyết, worker làm theo):
- Router: chi v5. Middleware log + recover dùng sẵn của chi (`middleware.Logger`, `middleware.Recoverer`, `middleware.RequestID`), không tự viết.
- Order: `id` (int64, tự tăng), `user_id` (int64, tạm lấy từ body; Stage 3 lấy từ JWT), `status`, `items` [{`product_id`, `quantity`, `price`}], `total`, `created_at`, `updated_at`.
- Tiền lưu bằng **int64 đơn vị nhỏ nhất (VND)**, không dùng float (float sai số khi cộng tiền).
- Status: `pending`, `paid`, `shipped`, `cancelled`. Chuyển hợp lệ: pending→paid, pending→cancelled, paid→shipped, paid→cancelled. Còn lại trả 409.
- Lỗi JSON thống nhất: `{"error": "mô tả", "code": "VALIDATION_ERROR" | "NOT_FOUND" | "INVALID_TRANSITION" | "INTERNAL"}`.
- Phân trang: `?limit=&offset=`, limit mặc định 20, tối đa 100.
- Chưa có tầng `service`: logic còn ít, thêm ở Stage 2 khi có transaction. Validate viết tay, không dùng thư viện validator.

## T-101 | Stage 1 | assignee: worker-backend | status: todo
**Goal**
Package `internal/repository`: struct `Order`, `OrderItem`, các hằng số status, hàm `CanTransition(from, to)`, lỗi `ErrNotFound`, interface `OrderRepository` (Create, GetByID, List(limit, offset), UpdateStatus), và bản cài đặt in-memory (map + `sync.RWMutex`).
Giải thích trong chú thích: vì sao cần interface (Stage 2 thay bằng Postgres mà handler không đổi), vì sao cần mutex (nhiều request chạy song song → data race).

**File được sửa**: `internal/repository/order.go`, `internal/repository/memory.go`, `internal/repository/memory_test.go`
**File KHÔNG được sửa**: `cmd/**`, `internal/handler/**`, `Makefile`, `README.md`, `TASKS.md`
**Done khi**
- Test bao: tạo rồi lấy lại, lấy id không tồn tại → `ErrNotFound`, List phân trang đúng, UpdateStatus đúng/sai luật chuyển.
- `go test -race ./internal/repository/` xanh.
**Review note**: (lead ghi)

## T-102 | Stage 1 | assignee: worker-backend | status: todo
**Goal**
Helper trả JSON trong `internal/handler`: `writeJSON(w, status, v)` và `writeError(w, status, code, msg)` theo format lỗi thống nhất ở trên.

**File được sửa**: `internal/handler/respond.go`, `internal/handler/respond_test.go`
**File KHÔNG được sửa**: `internal/repository/**`, `cmd/**`, `Makefile`, `README.md`, `TASKS.md`
**Phụ thuộc**: không (làm song song với T-101 được).
**Done khi**: test kiểm tra đúng status code, header `Content-Type: application/json`, body đúng format.
**Review note**: (lead ghi)

## T-103 | Stage 1 | assignee: worker-backend | status: todo
**Goal**
Handler cho 4 endpoint, nhận `repository.OrderRepository` qua struct (dependency injection), có hàm `Routes()` trả `chi.Router`:
- `POST /orders` → 201. Validate: `user_id > 0`, có ít nhất 1 item, `quantity > 0`, `price >= 0`. Server tự tính `total`, status mặc định `pending`.
- `GET /orders/{id}` → 200 / 404. id không phải số → 400.
- `GET /orders?limit=&offset=` → 200, trả `{"data": [...], "limit": n, "offset": n}`.
- `PATCH /orders/{id}/status` body `{"status": "paid"}` → 200 / 400 / 404 / 409.
- Body JSON sai cú pháp hoặc có field lạ → 400 (`DisallowUnknownFields`). Giới hạn kích thước body 1MB (`http.MaxBytesReader`).

**File được sửa**: `internal/handler/order.go`, `internal/handler/order_test.go`
**File KHÔNG được sửa**: `internal/repository/**`, `internal/handler/respond.go`, `cmd/**`, `Makefile`, `README.md`, `TASKS.md`
**Phụ thuộc**: T-101, T-102.
**Done khi**: test bằng `httptest` (table-driven) bao mọi status code liệt kê ở trên; `go test -race ./...` xanh.
**Review note**: (lead ghi)

## T-104 | Stage 1 | assignee: worker-backend | status: todo
**Goal**
Nối mọi thứ trong `cmd/api/main.go`: tạo repo in-memory, handler, chi router với middleware RequestID + Logger + Recoverer, đọc cổng từ biến môi trường `PORT` (mặc định `8080`), `http.Server` có `ReadHeaderTimeout` (chống Slowloris). Graceful shutdown để Stage 3.

**File được sửa**: `cmd/api/main.go`, `go.mod`, `go.sum`
**File KHÔNG được sửa**: `internal/**`, `Makefile`, `README.md`, `TASKS.md`
**Phụ thuộc**: T-103.
**Done khi**: `make run` rồi `curl` được cả 4 endpoint.
**Review note**: (lead ghi)

## T-105 | Stage 1 | assignee: worker-devops | status: todo
**Goal**
Script smoke test `scripts/smoke.sh` dùng `curl` + `jq`: tạo đơn, lấy lại theo id, list, đổi status hợp lệ (200) và không hợp lệ (409), lấy id không tồn tại (404). Sai ở bước nào thì in bước đó và `exit 1`. Đọc `BASE_URL` từ env (mặc định `http://localhost:8080`). Dùng `set -euo pipefail`.
Thêm target `smoke` vào Makefile. Cập nhật README: mục "Cách chạy" có ví dụ curl cho 4 endpoint.

**File được sửa**: `scripts/smoke.sh`, `Makefile`, `README.md`
**File KHÔNG được sửa**: `go.mod`, `cmd/**`, `internal/**`, `TASKS.md`
**Phụ thuộc**: viết theo spec API ở trên được ngay; chạy thật cần T-104 đã merge.
**Done khi**: `make run` (terminal 1) + `make smoke` (terminal 2) in OK cho mọi bước.
**Review note**: (lead ghi)
