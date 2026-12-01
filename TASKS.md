# TASKS — order-service

Quy ước chung cho mọi task:
- Trước khi làm: `git merge main` trong worktree của mình.
- Chỉ sửa file trong mục "File được sửa". Cần sửa file khác → ghi vào BLOCKED, không tự sửa.
- Xong: chạy `go vet ./...` và `go test ./...`, commit trên nhánh của mình, đổi status thành `review`.
- Với `TASKS.md`, worker CHỈ được sửa dòng tiêu đề (status) và mục **Review note** của task mình. Lead KHÔNG sửa trong khối task; lead ghi nhận xét ở mục "Lead review" cuối file. Vì vậy các bên không sửa cùng dòng, merge không xung đột.
- Chú thích tiếng Việt cho mọi hàm, struct, logic quan trọng (theo CLAUDE.md).
- Không thêm thư viện ngoài danh sách trong CLAUDE.md. Stage 0–1 chỉ cần `github.com/go-chi/chi/v5`.

Phân vùng file (để hai worker không đụng nhau):
- worker-backend: `go.mod`, `go.sum`, `cmd/`, `internal/`
- worker-devops: `Makefile`, `.gitignore`, `README.md`, `scripts/`
- lead: `TASKS.md`

---

# Stage 0 — Khung dự án

## T-001 | Stage 0 | assignee: worker-backend | status: review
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
**Review note**:
_Worker ghi (theo yêu cầu của Việt):_
Luồng chạy:
1. `go.mod` khai báo module `github.com/viet132pham/order-service`, `go 1.24.0`. Chưa có dependency nên chưa có `go.sum`.
2. `go run ./cmd/api` → Go build package `main` trong `cmd/api` → gọi `main()`.
3. `main()` gọi `slog.Info("api starting")` → in `<thời gian> INFO api starting` ra stderr → hết hàm, chương trình thoát với mã 0.
4. `go run ./cmd/worker` giống hệt, in `worker starting`.
5. Hai binary tách riêng để sau này scale API và worker độc lập. Mọi package dùng chung sẽ nằm ở `internal/` (task sau mới tạo).
6. Đã kiểm tra: cả hai lệnh `go run` in đúng log; `go vet ./...` sạch; `go test ./...` báo `[no test files]` (đúng, chưa có logic để test); `gofmt -l .` không báo file nào.

3 chỗ dễ sai nhất:
1. Module path sai (ví dụ để `<github-user>` hoặc sai tên GitHub) → mọi import `.../internal/...` sau này phải sửa hàng loạt. Đã dùng `github.com/viet132pham/order-service`.
2. Dùng `slog` (in ra stderr kèm thời gian + mức log) chứ không phải `fmt.Println` (stdout). Script nào grep log từ stdout sẽ không thấy — cần `2>&1`.
3. Không tạo thư mục rỗng `internal/...` vì git không lưu thư mục rỗng; Makefile của T-002 nên gọi `./cmd/api`, không gọi đường dẫn file `main.go`.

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
- Phân trang: `?limit=&offset=`, limit mặc định 20, offset mặc định 0.

### Định dạng response (CHỐT, T-102/T-103/T-105 làm theo đúng mục này)

Quy tắc chung:
- Mọi response (kể cả lỗi) có header `Content-Type: application/json`.
- Tên field dạng `snake_case`. Thời gian theo RFC 3339, UTC (`2026-12-01T09:00:00Z`), là mặc định khi Go encode `time.Time`.
- Một đơn (POST, GET theo id, PATCH) → trả **thẳng object order**, không bọc.
- Danh sách → bọc trong `{"data": [...], "limit": n, "offset": n}`, để sau này thêm field phân trang mà không phá client.
- Mảng rỗng phải là `[]`, KHÔNG được là `null`. Lỗi hay gặp: slice nil trong Go encode thành `null`, nên phải khởi tạo `make([]T, 0)`.
- Chưa trả `total_count` cho list (Postgres phải chạy thêm `COUNT(*)`). Thêm khi có client cần.

Object order:
```json
{
  "id": 1,
  "user_id": 1,
  "status": "pending",
  "items": [{"product_id": 10, "quantity": 2, "price": 50000}],
  "total": 100000,
  "created_at": "2026-12-01T09:00:00Z",
  "updated_at": "2026-12-01T09:00:00Z"
}
```

Object lỗi (mọi lỗi đều dùng format này, không có field khác):
```json
{"error": "mô tả cho người đọc", "code": "VALIDATION_ERROR"}
```
`code` dành cho máy đọc (client dùng để `if`), `error` dành cho người đọc và có thể đổi câu chữ.

| Endpoint | Thành công | Lỗi |
|---|---|---|
| `POST /orders` | 201 + object order (`status` = `pending`, `total` do server tính) | 400 `VALIDATION_ERROR` (JSON sai cú pháp, field lạ, body > 1MB, `user_id <= 0`, không có item, `quantity <= 0`, `price < 0`) |
| `GET /orders/{id}` | 200 + object order | 400 `VALIDATION_ERROR` (id không phải số nguyên dương); 404 `NOT_FOUND` |
| `GET /orders?limit=&offset=` | 200 + `{"data":[order...],"limit":n,"offset":n}`, sắp theo `id` tăng dần | 400 `VALIDATION_ERROR` (limit không phải số, `< 1` hoặc `> 100`; offset không phải số hoặc `< 0`) |
| `PATCH /orders/{id}/status` body `{"status":"paid"}` | 200 + object order đã cập nhật | 400 `VALIDATION_ERROR` (id sai, JSON sai, status không thuộc 4 giá trị); 404 `NOT_FOUND`; 409 `INVALID_TRANSITION` (status hợp lệ nhưng không được chuyển, kể cả chuyển sang chính nó) |
| Route không tồn tại / sai method | — | 404 `NOT_FOUND` / 405 `METHOD_NOT_ALLOWED` (gán `r.NotFound`, `r.MethodNotAllowed` của chi trong `Routes()`, T-103) |
| Lỗi không lường trước | — | 500 `INTERNAL`, `error` chỉ ghi "internal error", KHÔNG lộ chi tiết lỗi; chi tiết ghi vào log |

Ngoại lệ đã biết: panic bị `middleware.Recoverer` của chi bắt và trả 500 dạng text, không phải JSON. Chấp nhận ở Stage 1, xem lại ở Stage 7b.
- Chưa có tầng `service`: logic còn ít, thêm ở Stage 2 khi có transaction. Validate viết tay, không dùng thư viện validator.

## T-101 | Stage 1 | assignee: worker-backend | status: review
**Goal**
Package `internal/repository`: struct `Order`, `OrderItem`, các hằng số status, hàm `CanTransition(from, to)`, lỗi `ErrNotFound`, interface `OrderRepository` (Create, GetByID, List(limit, offset), UpdateStatus), và bản cài đặt in-memory (map + `sync.RWMutex`).
Giải thích trong chú thích: vì sao cần interface (Stage 2 thay bằng Postgres mà handler không đổi), vì sao cần mutex (nhiều request chạy song song → data race).

**File được sửa**: `internal/repository/order.go`, `internal/repository/memory.go`, `internal/repository/memory_test.go`
**File KHÔNG được sửa**: `cmd/**`, `internal/handler/**`, `Makefile`, `README.md`, `TASKS.md`
**Done khi**
- Test bao: tạo rồi lấy lại, lấy id không tồn tại → `ErrNotFound`, List phân trang đúng, UpdateStatus đúng/sai luật chuyển.
- `go test -race ./internal/repository/` xanh.
**Review note** (worker-backend):
Luồng chạy:
1. `order.go`: kiểu `Status` + 4 hằng số, bảng `transitions` (from → danh sách to), `CanTransition` tra bảng; `Status.Valid()` để handler phân biệt 400 (trạng thái lạ) với 409 (sai luật).
2. `OrderRepository` có `context.Context` ở mọi hàm (Postgres ở Stage 2 cần ctx để hủy query) → đổi sang Postgres không phải sửa chữ ký hàm.
3. `Create`: `Lock` → `lastID++` → gán ID, `CreatedAt`, `UpdatedAt` (UTC) → lưu bản sao. Repo KHÔNG tính `Total`, KHÔNG đặt `Status` (handler làm ở T-103).
4. `GetByID`: `RLock` → tra map → không có thì `ErrNotFound`.
5. `List`: `RLock` → duyệt ID từ `offset+1` tới tối đa `limit` đơn, thứ tự ID tăng dần; luôn trả `[]` chứ không phải `nil` (để JSON ra `[]`, không ra `null`).
6. `UpdateStatus`: đọc + kiểm tra luật + ghi trong CÙNG một `Lock`; sai luật → lỗi bọc `ErrInvalidTransition` (dùng `errors.Is`).
7. Thêm ngoài mô tả task: `ErrInvalidTransition` (cần cho test "sai luật chuyển" và để handler trả 409), `Status.Valid()`, json tag trên struct (T-103 không được sửa repository nên phải có sẵn).
Đã kiểm tra: `go vet ./...` sạch, `gofmt -l .` sạch, `go test -race ./...` xanh (8 test, gồm test 16 cặp trạng thái và test 50 goroutine song song).
Cần lead quyết: List sắp ID tăng dần (cũ trước). Muốn mới nhất trước thì báo, Stage 2 SQL phải khớp.

3 chỗ dễ sai nhất:
1. Trả/lưu thẳng `Order` có slice `Items`: slice dùng chung mảng bên dưới → caller sửa là repo đổi theo, không qua mutex → data race. Đã sao chép bằng `cloneOrder` (có test `TestCreateCopiesItems`).
2. Tách đọc và ghi của `UpdateStatus` ra hai lần khóa → hai request song song cùng thấy `pending` và cùng ghi đè. Phải giữ một `Lock` cho cả ba bước.
3. `List` dựa vào việc ID liền nhau (repo không có Delete). Nếu sau này thêm Delete phải đổi sang gom key rồi sort, không được duyệt map (map của Go không có thứ tự, mỗi lần duyệt ra một kiểu).

## T-102 | Stage 1 | assignee: worker-backend | status: review
**Goal**
Helper trả JSON trong `internal/handler`: `writeJSON(w, status, v)` và `writeError(w, status, code, msg)` theo format lỗi thống nhất ở trên.

**File được sửa**: `internal/handler/respond.go`, `internal/handler/respond_test.go`
**File KHÔNG được sửa**: `internal/repository/**`, `cmd/**`, `Makefile`, `README.md`, `TASKS.md`
**Phụ thuộc**: không (làm song song với T-101 được).
**Done khi**: test kiểm tra đúng status code, header `Content-Type: application/json`, body đúng format.
**Review note** (worker-backend):
Luồng chạy:
1. Handler (T-103) gọi `writeJSON(w, 201, order)` hoặc `writeError(w, 404, codeNotFound, "...")`.
2. `writeError` chỉ gói `msg` + `code` vào struct `errorResponse` rồi gọi `writeJSON` → mọi lỗi cùng một format `{"error","code"}`.
3. `writeJSON` gọi `json.Marshal(v)` TRƯỚC, chưa gửi gì cho client.
4. Marshal lỗi → ghi log, gửi 500 + body cố định `{"error":"internal server error","code":"INTERNAL"}`.
5. Marshal được → `Header().Set("Content-Type", "application/json")` → `WriteHeader(status)` → `Write(body)`.
6. Hằng số mã lỗi `codeValidation`, `codeNotFound`, `codeInvalidTransition`, `codeInternal` đặt sẵn ở `respond.go` để T-103 dùng, tránh gõ sai chuỗi.
Đã kiểm tra: `go vet ./...` sạch, `gofmt -l .` sạch, `go test -race ./...` xanh (3 test: JSON thường, 4 loại lỗi, dữ liệu không mã hóa được → 500).

3 chỗ dễ sai nhất:
1. Gọi `Header().Set` SAU `WriteHeader`/`Write` → header bị bỏ qua, client nhận `text/plain`. Thứ tự phải là Set header → WriteHeader → Write.
2. Dùng `json.NewEncoder(w).Encode(v)` sau khi đã `WriteHeader(200)`: nếu mã hóa lỗi thì status 200 đã đi mất, client nhận 200 với body hỏng. Vì vậy Marshal trước.
3. Đưa lỗi nội bộ (`err.Error()` từ DB, stack trace) vào `msg` → lộ thông tin cho client. Lỗi 500 chỉ nên trả câu chung, chi tiết ghi vào log.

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

---

# Lead review

## Review T-001 (worker-backend, commit 9c498b6) — APPROVE
- Done khi: `go run ./cmd/api` → `INFO api starting`, `go run ./cmd/worker` → `INFO worker starting`; `go vet ./...` sạch; `gofmt -l .` sạch. ĐẠT.
- Đúng phạm vi file (go.mod, cmd/api, cmd/worker) + Review note trong TASKS.md.
- Module path `github.com/viet132pham/order-service`: Việt xác nhận đúng tên tài khoản GitHub trước khi tạo repo; sai thì sửa ngay bây giờ (sau này phải sửa mọi import).
- Dùng `slog` thay `fmt.Println`: tốt, Stage 7b chỉ cần đổi handler sang JSON.

## Review T-002 (worker-devops, commit 1641d45) — APPROVE
- Done khi: chạy thử trên bản gộp hai nhánh: `make run|worker|test|vet|lint` đều OK; lệnh thụt bằng TAB. ĐẠT.
- `.PHONY` đủ 5 target, mỗi target có chú thích tiếng Việt; `lint` ghi rõ là tạm thời.
- `.gitignore` có `.env` (không commit secret).

## Review T-003 (worker-devops, commit 1641d45) — APPROVE
- Done khi: Markdown hợp lệ, các lệnh trong README khớp target Makefile, chạy được trên bản gộp. ĐẠT.
- Lưu ý stage sau: bảng stack ghi "dự kiến"; khi phỏng vấn chỉ nhận những gì đã làm xong.

## Ghi chú quy trình
- Mâu thuẫn trong TASKS.md cũ: "đổi status thành review" nhưng TASKS.md lại nằm trong "File KHÔNG được sửa". Lỗi của lead, đã sửa bằng quy ước ở đầu file.
