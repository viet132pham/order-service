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
- Thứ tự danh sách (CHỐT): **mới nhất trước**, tương đương `ORDER BY created_at DESC, id DESC`.
  - `id DESC` là khóa phụ: hai đơn trùng `created_at` vẫn có thứ tự cố định, nên phân trang không lặp và không sót đơn.
  - In-memory (Stage 1): ID cấp tăng dần trong cùng một Lock, nên sắp theo `id` giảm dần là đủ; duyệt từ `lastID - offset` lùi về 1.
  - Postgres (Stage 2): câu SQL phải dùng đúng `ORDER BY created_at DESC, id DESC`. Index cho list theo user: `(user_id, created_at DESC, id DESC)`.
  - ponytail: phân trang bằng offset sẽ chậm dần khi offset lớn (DB vẫn phải đọc qua các dòng bị bỏ). Khi cần thì đổi sang keyset (`WHERE (created_at, id) < ($1, $2)`).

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
| `POST /orders` | 201 + object order (`status` = `pending`, `total` do server tính) | 400 `VALIDATION_ERROR` (JSON sai cú pháp, field lạ, body > 1MB, `user_id <= 0`, không có item, `product_id <= 0`, `quantity <= 0`, `price < 0`, total tràn int64) |
| `GET /orders/{id}` | 200 + object order | 400 `VALIDATION_ERROR` (id không phải số nguyên dương); 404 `NOT_FOUND` |
| `GET /orders?limit=&offset=` | 200 + `{"data":[order...],"limit":n,"offset":n}`, mới nhất trước (xem "Thứ tự danh sách") | 400 `VALIDATION_ERROR` (limit không phải số, `< 1` hoặc `> 100`; offset không phải số hoặc `< 0`) |
| `PATCH /orders/{id}/status` body `{"status":"paid"}` | 200 + object order đã cập nhật | 400 `VALIDATION_ERROR` (id sai, JSON sai, status không thuộc 4 giá trị); 404 `NOT_FOUND`; 409 `INVALID_TRANSITION` (status hợp lệ nhưng không được chuyển, kể cả chuyển sang chính nó) |
| Route không tồn tại / sai method | — | 404 `NOT_FOUND` / 405 `METHOD_NOT_ALLOWED` (gán `r.NotFound`, `r.MethodNotAllowed` của chi trong `Routes()`, T-103) |
| Lỗi không lường trước | — | 500 `INTERNAL`, `error` là một câu chung chung cố định (vd "internal server error"), KHÔNG lộ chi tiết lỗi; chi tiết ghi vào log |

Ngoại lệ đã biết: panic bị `middleware.Recoverer` của chi bắt và trả 500 dạng text, không phải JSON. Chấp nhận ở Stage 1, xem lại ở Stage 7b.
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

## T-105 | Stage 1 | assignee: worker-devops | status: review
**Goal**
Script smoke test `scripts/smoke.sh` dùng `curl` + `jq`: tạo đơn, lấy lại theo id, list, đổi status hợp lệ (200) và không hợp lệ (409), lấy id không tồn tại (404). Sai ở bước nào thì in bước đó và `exit 1`. Đọc `BASE_URL` từ env (mặc định `http://localhost:8080`). Dùng `set -euo pipefail`.
Thêm target `smoke` vào Makefile. Cập nhật README: mục "Cách chạy" có ví dụ curl cho 4 endpoint.

**File được sửa**: `scripts/smoke.sh`, `Makefile`, `README.md`
**File KHÔNG được sửa**: `go.mod`, `cmd/**`, `internal/**`, `TASKS.md`
**Phụ thuộc**: viết theo spec API ở trên được ngay; chạy thật cần T-104 đã merge.
**Done khi**: `make run` (terminal 1) + `make smoke` (terminal 2) in OK cho mọi bước.
**Review note** (worker-devops):
CHƯA chạy `make smoke` với API thật vì T-104 chưa merge. Đã kiểm tra:
- `bash -n scripts/smoke.sh` (chỉ kiểm tra cú pháp, không chạy): OK.
- Nhánh lỗi: `BASE_URL=http://localhost:1` → in `FAIL [1. POST /orders → 201]: không gọi được ...`, exit 1.
- Luồng đúng: chạy với một server giả viết theo spec Stage 1 (file tạm, không commit) → 6 bước OK, exit 0. Cần chạy lại với API thật sau T-104.
Luồng chạy:
1. `make smoke` → `bash scripts/smoke.sh`; `BASE_URL` lấy từ env, mặc định `http://localhost:8080`.
2. Kiểm tra có `curl`, `jq`; tạo file tạm chứa body, `trap ... EXIT` xoá file khi kết thúc.
3. Hàm `req` gọi curl: body ghi vào file, status code lấy qua `-w '%{http_code}'`.
4. `expect_status` so status code; `expect_json` dùng `jq -e` kiểm tra field (sai/thiếu field/không phải JSON → fail).
5. Các bước: POST tạo đơn (201, pending, total 100000) → GET theo id (200) → list (200, data là mảng) → PATCH paid (200) → PATCH pending (409, INVALID_TRANSITION) → GET id 999999999 (404, NOT_FOUND).
6. Bước nào sai thì `fail` in tên bước, lý do, body response rồi `exit 1`; đủ 6 bước thì in `SMOKE TEST PASS`.
3 chỗ dễ sai nhất:
- Script giả định response POST/GET/PATCH trả thẳng object order (`.id`, `.status`, `.total`), không bọc trong `{"data": ...}`. Spec chỉ nói rõ dạng bọc cho list; nếu T-103 bọc cả đơn lẻ thì phải sửa các biểu thức jq.
- Chạy smoke nhiều lần trên cùng server: bước 3 vẫn đúng (chỉ cần ≥1 đơn), nhưng nếu đã có hơn 999999999 đơn thì bước 6 sai. Với in-memory thì không xảy ra; sang Postgres có dữ liệu thật cần chọn id khác.
- Thiếu `|| fail` sau curl: `set -e` sẽ dừng script khi server chưa chạy mà không in bước nào hỏng. Đừng xoá phần này khi sửa script.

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

## Review T-101 (worker-backend, commit 464d503) — CHANGES REQUESTED (sửa nhỏ)
- Done khi: test bao đủ 4 ý; `go test -race` xanh trên bản gộp main + 2 nhánh. ĐẠT theo spec CŨ.
- Tốt: `cloneOrder` chống chia sẻ slice và có test riêng; đọc/kiểm tra/ghi trong một Lock; `var _ OrderRepository = ...`; test đủ 16 cặp trạng thái; slice rỗng thay vì nil.
- Thêm `ErrInvalidTransition`, `Status.Valid()`, json tag ngoài mô tả task: hợp lý, chấp nhận.
- PHẢI SỬA vì spec vừa chốt thứ tự **mới nhất trước**:
  1. `MemoryRepository.List`: duyệt từ `lastID - offset` lùi về 1, lấy tối đa `limit` đơn.
  2. Chú thích của `List` trong interface (`order.go`) và trong `memory.go`: đổi "ID tăng dần" thành "mới nhất trước (created_at DESC, id DESC)".
  3. `TestListPagination`: với 5 đơn, kết quả mong đợi đổi thành trang đầu `{5,4}`, trang giữa `{3,2}`, trang cuối `{1}`, limit 100 `{5,4,3,2,1}`, offset âm `{5}`.
- Sửa trong file của T-101, commit riêng, đổi status lại thành `review`.

## Review T-102 (worker-backend, commit 9bf0061) — CHANGES REQUESTED (1 dòng)
- Done khi: test kiểm tra đủ status, Content-Type, body đúng 2 field; có thêm test Marshal lỗi → 500. ĐẠT.
- Tốt: Marshal trước rồi mới `WriteHeader`; body 500 viết sẵn thành byte.
- PHẢI SỬA: spec đã thêm mã `METHOD_NOT_ALLOWED` (405). Thêm hằng `codeMethodNotAllowed` vào `respond.go` (và một dòng vào test table) để T-103 dùng, không gõ chuỗi tay.

## Review T-105 (worker-devops, commit 62487eb) — APPROVE CODE, chưa xong Done khi
- Code: `set -euo pipefail`, `trap` xóa file tạm, `|| fail` sau curl, `jq -e`: tốt. `bash -n` OK. Makefile và README đúng phạm vi.
- Khớp spec response đã chốt (object thẳng, list bọc, lỗi `{error, code}`). Thứ tự mới nhất trước không ảnh hưởng (bước 3 chỉ kiểm tra `length >= 1`).
- Done khi CHƯA kiểm được: cần chạy `make run` + `make smoke` với API thật sau khi T-104 merge. Giữ status `review` đến lúc đó.

## Review vòng 2: T-101..T-104 (worker-backend, đến commit 277654d) — CHANGES REQUESTED (1 lỗi chặn)

Đã kiểm tra trên bản gộp `worker-backend` + `main`: merge không xung đột; `gofmt -l .` sạch; `go vet ./...` sạch; `go test -race ./...` xanh. Chạy server thật (`PORT=18090`), curl đủ 4 endpoint + 404/405, và `scripts/smoke.sh` PASS 6/6.

### LỖI CHẶN: list chưa theo thứ tự mới nhất trước
- Chạy thật: tạo 3 đơn rồi `GET /orders?limit=2` → `data[0].id = 1`. Spec CHỐT (commit d71e1f1 trên main) là mới nhất trước.
- Nguyên nhân: nhánh chưa `git merge main` sau d71e1f1, nên worker đọc bảng CHỐT bản cũ ("id tăng dần"). Commit sửa T-101 (86afb2a) không đụng tới `List`.
- Cần sửa:
  1. `git merge main` TRƯỚC (bắt buộc theo CLAUDE.md).
  2. `memory.go` `List`: duyệt `for id := r.lastID - int64(offset); id >= 1 && len(result) < limit; id--`. Sửa chú thích ở `memory.go` và ở interface (`order.go`) thành "mới nhất trước (created_at DESC, id DESC)".
  3. `memory_test.go` `TestListPagination`: 5 đơn → trang đầu `{5,4}`, giữa `{3,2}`, cuối `{1}`, limit 100 `{5,4,3,2,1}`, offset âm `{5}`, offset 10 `{}`.
  4. `order_test.go`: `list mặc định` → `wantList(20, 0, 2, 1)`, `list phân trang` (limit=1, offset=1) → `wantList(1, 1, 1)`, `limit=100` → `wantList(100, 0, 2, 1)`.
  5. Sửa dòng 6 trong Review note của T-101.

### Sửa thêm (nhỏ, cùng vòng)
- Spec vừa bổ sung: `product_id <= 0` → 400 `VALIDATION_ERROR` (lỗ hổng do lead bỏ sót, worker đã nêu). Thêm 1 điều kiện trong `validateCreate` và 1 case test.

### Phần làm thêm ngoài mô tả: CHẤP NHẬN cả 4
- **Chặn tràn số total**: kiểm tra `quantity > (MaxInt64 - total) / price` trước khi nhân là đúng (không nhân trước rồi mới kiểm tra). Có case test. Đã thêm vào bảng CHỐT.
- **Chặn body thừa sau object**: Decode lần hai phải ra `io.EOF` là cách chuẩn. Khoảng trắng/xuống dòng ở cuối vẫn qua, `{...}{}` → 400 (đã curl thử).
- **ReadTimeout/WriteTimeout 10s, IdleTimeout 60s**: hợp lý. Lưu ý cho sau này: WriteTimeout phải lớn hơn thời gian xử lý lâu nhất của một handler, nếu không client nhận kết nối bị cắt mà không có response. Xem lại khi có Postgres (Stage 2).
- **go.mod/go.sum trong commit T-103**: đúng, vì handler cần chi để biên dịch. Lỗi phân quyền file nằm ở spec (lead chỉ cho T-104 sửa go.mod), không phải lỗi worker.

### Từng task
- **T-101**: CHANGES REQUESTED (thứ tự list). Phần `now()` cắt tới micro giây, UTC: tốt, nghĩ trước cho Stage 2.
- **T-102**: APPROVE. Đã có `codeMethodNotAllowed`; `writeInternalError` log kèm request_id và có test không lộ chi tiết lỗi.
- **T-103**: CHANGES REQUESTED (test list theo thứ tự mới + `product_id`). Còn lại rất tốt: 47 case bao đủ bảng CHỐT, có repo giả cho nhánh 500 và cho list trả nil, tự kiểm chứng test case 1MB có tác dụng.
- **T-104**: APPROVE. Done khi đạt: chạy thật, curl đủ 4 endpoint; thứ tự middleware và `Mount("/")` đúng; log có request id.

## Review T-105 vòng 2 — APPROVE, DONE
- Chạy `scripts/smoke.sh` với API thật (bản gộp worker-backend + main): 6/6 OK, `SMOKE TEST PASS`. Done khi ĐẠT.
- Có thể merge (đã merge ở d76174e). Không cần sửa thêm.

## Ghi chú quy trình (vòng 2)
- Worker PHẢI `git merge main` trước mỗi lượt làm, kể cả lượt sửa theo review. Lần này bỏ bước đó nên làm theo spec cũ.

## Review vòng 3: T-101 (706a993), T-103 (840ed2e) — APPROVE, STAGE 1 MERGE ĐƯỢC

Kiểm tra trên bản gộp `main` + `worker-backend`: merge không xung đột; `gofmt -l .` sạch; `go vet ./...` sạch; `go test -race ./...` xanh; chạy server thật + `make smoke` PASS 6/6.

- **Thứ tự list mới nhất trước**: ĐẠT. Chạy thật: 3 đơn → `[3,2,1]`; `limit=2&offset=2` → `[1]`. Test repo (`{5,4}`, `{3,2}`, `{1}`...) và test handler (`[2,1]`) đã đổi theo. Chú thích ở `order.go` và `memory.go` đã ghi `created_at DESC, id DESC`. Offset cực lớn (`MaxInt64`) → `[]`, không tràn số vì `lastID - offset` không nhỏ hơn `-MaxInt64`.
- **product_id <= 0**: ĐẠT. `product_id: 0` → 400 `VALIDATION_ERROR`, có case test.
- **Đổi ">" trong câu lỗi thành chữ** ("positive", "must not be negative", "non-negative integer"): CHẤP NHẬN. Lý do đúng: `json.Marshal` mặc định mã hóa `<`, `>`, `&` thành `<`, `>`, `&` (chống chèn HTML), nên câu lỗi đọc bằng curl khó hiểu. `code` không đổi nên client không bị ảnh hưởng.
- Nhánh chưa có commit 4bb7ad3 (review vòng 2 trên main), nhưng commit đó chỉ đổi TASKS.md, merge tự gộp được, không ảnh hưởng code.

Trạng thái Stage 1: T-101, T-102, T-103, T-104, T-105 đều APPROVE. Sau khi Việt merge `worker-backend`, worker đổi status các task thành `done` ở lượt sau.

Ghi chú cho Stage 2+ (chưa làm bây giờ): ID kiểu int64 vượt 2^53 thì JavaScript đọc sai (thấy ở `jq` làm tròn offset lớn). Với ID tự tăng thì không bao giờ tới mức đó; chỉ cần biết để trả lời phỏng vấn.
