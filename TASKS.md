# TASKS — order-service

Quy ước chung cho mọi task:
- Trước khi làm: `git merge main` trong worktree của mình.
- Chỉ sửa file trong mục "File được sửa". Cần sửa file khác → ghi vào BLOCKED, không tự sửa.
- Xong: chạy `go vet ./...` và `go test ./...`, commit trên nhánh của mình, đổi status thành `review`.
- Với `TASKS.md`, worker CHỈ được sửa dòng tiêu đề (status) và mục **Review note** của task mình. Lead KHÔNG sửa trong khối task; lead ghi nhận xét ở mục "Lead review" cuối file. Vì vậy các bên không sửa cùng dòng, merge không xung đột.
- Chú thích tiếng Việt cho mọi hàm, struct, logic quan trọng (theo CLAUDE.md).
- Không thêm thư viện ngoài danh sách trong CLAUDE.md. Stage 0–1 chỉ cần `github.com/go-chi/chi/v5`; Stage 2 thêm `github.com/jackc/pgx/v5`.

Phân vùng file (để hai worker không đụng nhau):
- worker-backend: `go.mod`, `go.sum`, `cmd/`, `internal/`, `migrations/`, `queries/`, `sqlc.yaml`
- worker-devops: `Makefile`, `.gitignore`, `README.md`, `scripts/`, `docker-compose.yml`, `.env.example`
- lead: `TASKS.md`

---

# Stage 0 — Khung dự án

## T-001 | Stage 0 | assignee: worker-backend | status: done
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

## T-101 | Stage 1 | assignee: worker-backend | status: done
**Goal**
Package `internal/repository`: struct `Order`, `OrderItem`, các hằng số status, hàm `CanTransition(from, to)`, lỗi `ErrNotFound`, interface `OrderRepository` (Create, GetByID, List(limit, offset), UpdateStatus), và bản cài đặt in-memory (map + `sync.RWMutex`).
Giải thích trong chú thích: vì sao cần interface (Stage 2 thay bằng Postgres mà handler không đổi), vì sao cần mutex (nhiều request chạy song song → data race).

**File được sửa**: `internal/repository/order.go`, `internal/repository/memory.go`, `internal/repository/memory_test.go`
**File KHÔNG được sửa**: `cmd/**`, `internal/handler/**`, `Makefile`, `README.md`, `TASKS.md`
**Done khi**
- Test bao: tạo rồi lấy lại, lấy id không tồn tại → `ErrNotFound`, List phân trang đúng, UpdateStatus đúng/sai luật chuyển.
- `go test -race ./internal/repository/` xanh.
**Review note** (worker-backend, cập nhật theo "Định dạng response (CHỐT)"):
Luồng chạy:
1. `order.go`: kiểu `Status` + 4 hằng số, bảng `transitions`, `CanTransition` tra bảng; `Status.Valid()` để handler phân biệt 400 (trạng thái lạ) với 409 (sai luật).
2. `OrderRepository` có `context.Context` ở mọi hàm (Postgres Stage 2 cần ctx để hủy query) → đổi sang Postgres không phải sửa chữ ký hàm.
3. `Create`: `Lock` → `lastID++` → gán ID, `CreatedAt`, `UpdatedAt` → lưu bản sao. Repo KHÔNG tính `Total`, KHÔNG đặt `Status` (handler làm).
4. Thời gian lấy qua `now()`: UTC (JSON ra `...Z`, RFC 3339) và cắt tới micro giây (bằng độ chính xác của Postgres, để format không đổi ở Stage 2).
5. `GetByID`: `RLock` → tra map → không có thì `ErrNotFound`.
6. `List` (sửa theo review vòng 2): `RLock` → duyệt lùi từ ID `lastID - offset` về 1, tối đa `limit` đơn → **mới nhất trước** (tương đương `created_at DESC, id DESC`, vì ID cấp tăng dần trong cùng Lock với `CreatedAt`); offset ≥ số đơn thì vòng lặp không chạy → `[]`; luôn trả `[]`, không trả `nil`.
7. `UpdateStatus`: đọc + kiểm tra luật + ghi trong CÙNG một `Lock`; sai luật (kể cả chuyển sang chính nó) → lỗi bọc `ErrInvalidTransition`, câu lỗi dạng `paid to paid` (không dùng `->` vì JSON mã hóa `>` thành `\u003e`).
8. Thêm ngoài mô tả task: `ErrInvalidTransition`, `Status.Valid()`, json tag (T-103 không được sửa repository).
Đã kiểm tra: `go vet ./...`, `gofmt -l .` sạch; `go test -race ./...` xanh (8 test, gồm 16 cặp trạng thái và 50 goroutine song song). `TestListPagination` (5 đơn) mong đợi: trang đầu `{5,4}`, trang giữa `{3,2}`, trang cuối `{1}`, limit 100 `{5,4,3,2,1}`, offset âm `{5}`.

3 chỗ dễ sai nhất:
1. Lưu/trả thẳng `Order` có slice `Items`: slice dùng chung mảng bên dưới → caller sửa là repo đổi theo, không qua mutex → data race. Đã sao chép bằng `cloneOrder` (test `TestCreateCopiesItems`).
2. Tách đọc và ghi của `UpdateStatus` ra hai lần khóa → hai request song song cùng thấy `pending` rồi cùng ghi. Phải giữ một `Lock` cho cả ba bước.
3. `List` dựa vào việc ID liền nhau (không có Delete): đơn thứ offset+1 tính từ mới nhất có ID = `lastID - offset`. Thêm Delete thì phải gom key rồi sort giảm dần; không duyệt map (map Go không có thứ tự). Stage 2 SQL phải `ORDER BY created_at DESC, id DESC`, thiếu `id DESC` thì hai đơn trùng giờ có thể lặp/sót giữa các trang.

## T-102 | Stage 1 | assignee: worker-backend | status: done
**Goal**
Helper trả JSON trong `internal/handler`: `writeJSON(w, status, v)` và `writeError(w, status, code, msg)` theo format lỗi thống nhất ở trên.

**File được sửa**: `internal/handler/respond.go`, `internal/handler/respond_test.go`
**File KHÔNG được sửa**: `internal/repository/**`, `cmd/**`, `Makefile`, `README.md`, `TASKS.md`
**Phụ thuộc**: không (làm song song với T-101 được).
**Done khi**: test kiểm tra đúng status code, header `Content-Type: application/json`, body đúng format.
**Review note** (worker-backend, cập nhật theo "Định dạng response (CHỐT)"):
Luồng chạy:
1. Handler gọi `writeJSON(w, status, v)` cho thành công, `writeError(w, status, code, msg)` cho lỗi 400/404/405/409, `writeInternalError(w, r, err)` cho lỗi 500.
2. `writeError` gói `msg` + `code` vào `errorResponse` → body luôn đúng 2 field `{"error","code"}`.
3. `writeJSON` gọi `json.Marshal(v)` TRƯỚC; lỗi thì log và trả 500 body cố định `{"error":"internal error","code":"INTERNAL"}`.
4. Marshal được → `Content-Type: application/json` → `WriteHeader(status)` → `Write(body)`.
5. `writeInternalError` ghi chi tiết lỗi + method + path + `request_id` vào log, client chỉ nhận `"internal error"` (đúng bảng CHỐT).
6. Hằng mã lỗi: `VALIDATION_ERROR`, `NOT_FOUND`, `INVALID_TRANSITION`, `METHOD_NOT_ALLOWED` (mới thêm), `INTERNAL`.
Đã kiểm tra: `go vet ./...`, `gofmt -l .` sạch; `go test -race ./...` xanh (4 test: JSON thường, 5 loại lỗi, dữ liệu không mã hóa được → 500, lỗi 500 không lộ chi tiết).

3 chỗ dễ sai nhất:
1. `Header().Set` SAU `WriteHeader`/`Write` → header bị bỏ qua, client nhận `text/plain`.
2. Encode thẳng ra `w` sau `WriteHeader(200)`: mã hóa lỗi thì 200 đã gửi đi, client nhận 200 kèm body hỏng. Vì vậy Marshal trước.
3. Trả `err.Error()` của lỗi nội bộ cho client → lộ IP DB, câu SQL. Mọi lỗi 500 phải đi qua `writeInternalError`.

## T-103 | Stage 1 | assignee: worker-backend | status: done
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
**Review note** (worker-backend):
Luồng chạy:
1. `NewOrderHandler(repo)` nhận `OrderRepository` từ ngoài (dependency injection); `Routes()` tạo chi router, gán `NotFound` (404 `NOT_FOUND`) và `MethodNotAllowed` (405 `METHOD_NOT_ALLOWED`) trả JSON, rồi đăng ký 4 route với đường dẫn đầy đủ `/orders...`.
2. `POST /orders`: `decodeJSON` (giới hạn 1MB bằng `MaxBytesReader`, `DisallowUnknownFields`, chặn dữ liệu thừa sau object) → `validateCreate` (user_id > 0, ≥ 1 item, product_id > 0, quantity > 0, price ≥ 0, chống tràn int64) → tính total → `repo.Create` với status `pending` → 201 + object order.
3. `GET /orders/{id}`: `parseID` chỉ nhận số nguyên dương (sai → 400) → `repo.GetByID` → `ErrNotFound` → 404, khác → 200.
4. `GET /orders`: `limit` mặc định 20, phải 1..100; `offset` mặc định 0, phải ≥ 0; sai → 400. Trả `{"data","limit","offset"}` mới nhất trước (thứ tự do repository lo); `data` nil thì đổi thành `[]`.
5. `PATCH /orders/{id}/status`: kiểm tra id → body → `Status.Valid()` (400) → `repo.UpdateStatus`: `ErrNotFound` → 404, `ErrInvalidTransition` → 409, khác → 500.
6. Mọi lỗi không lường trước đi qua `writeInternalError` → 500 `"internal error"`, chi tiết vào log.
7. Thêm `go.mod`/`go.sum` (chi v5.5.0) trong task này vì handler cần chi để biên dịch; `go.mod` thuộc vùng của worker-backend.
Đã kiểm tra: `go vet ./...`, `gofmt -l .` sạch; `go test -race ./...` xanh. `TestOrderAPI` table-driven 48 case bao mọi dòng của bảng CHỐT, mỗi case kiểm tra status, `Content-Type`, body lỗi đúng 2 field; 500 dùng repo giả luôn lỗi và kiểm tra không lộ chi tiết. Đã thử: tăng giới hạn body lên 2MB thì case "body > 1MB" fail → test có tác dụng thật.
Sửa theo review vòng 2: thêm `product_id <= 0` → 400 (+ case test); 3 case list đổi sang mới nhất trước (seed id 1, 2: mặc định `[2,1]`, `limit=1&offset=1` → `[1]`, `limit=100` → `[2,1]`). Câu lỗi bỏ dấu `>` (`must be positive`, `must not be negative`) vì JSON mã hóa `>` thành `\u003e`.
Đã chạy thật: `PORT=18080 make run` + `BASE_URL=http://localhost:18080 make smoke` → 6/6 OK, `SMOKE TEST PASS`; thêm 2 đơn rồi list ra `[3,2,1]`, `offset=1&limit=2` ra `[2,1]`.

3 chỗ dễ sai nhất:
1. `json.Decoder.Decode` chỉ đọc object đầu: `{...}{...}` vẫn qua nếu không Decode thêm lần nữa và đòi `io.EOF`.
2. `price * quantity` tràn int64 → total âm. Phải kiểm tra `quantity <= (MaxInt64 - total) / price` TRƯỚC khi nhân.
3. Phân biệt 400 và 409 ở PATCH: kiểm tra `Status.Valid()` trước khi gọi repo, nếu không `"done"` sẽ ra 409 thay vì 400.

## T-104 | Stage 1 | assignee: worker-backend | status: done
**Goal**
Nối mọi thứ trong `cmd/api/main.go`: tạo repo in-memory, handler, chi router với middleware RequestID + Logger + Recoverer, đọc cổng từ biến môi trường `PORT` (mặc định `8080`), `http.Server` có `ReadHeaderTimeout` (chống Slowloris). Graceful shutdown để Stage 3.

**File được sửa**: `cmd/api/main.go`, `go.mod`, `go.sum`
**File KHÔNG được sửa**: `internal/**`, `Makefile`, `README.md`, `TASKS.md`
**Phụ thuộc**: T-103.
**Done khi**: `make run` rồi `curl` được cả 4 endpoint.
**Review note** (worker-backend):
Luồng chạy:
1. Tạo `MemoryRepository` → `NewOrderHandler(repo)` (Stage 2 chỉ đổi dòng tạo repo).
2. chi router dùng middleware theo thứ tự `RequestID` → `Logger` → `Recoverer` (Recoverer sau Logger để request panic vẫn được log).
3. `r.Mount("/", orders.Routes())`: mount ở `/` để mọi đường dẫn lạ (`/`, `/abc`) cũng vào NotFound JSON của handler.
4. Cổng đọc từ `PORT`, mặc định `8080`.
5. `http.Server` có `ReadHeaderTimeout: 5s` (chống Slowloris). Thêm ngoài task: `ReadTimeout`/`WriteTimeout` 10s, `IdleTimeout` 60s, vì ReadHeaderTimeout không chặn được việc gửi body chậm.
6. `ListenAndServe` chặn tới khi dừng; lỗi khác `ErrServerClosed` (vd cổng bị chiếm) → log + `exit 1`. Graceful shutdown để Stage 3.
Đã kiểm tra: build và chạy với `PORT=18080`, `curl` cả 4 endpoint: POST 201, GET 200/404/400, list 200 (offset vượt quá → `"data":[]`), limit=101 → 400, PATCH 200/409/400, `/nope` và `/` → 404 JSON, `DELETE /orders` → 405 JSON. Log của chi Logger có request id.

3 chỗ dễ sai nhất:
1. Gọi `r.Use(...)` SAU khi đăng ký route → chi panic. Middleware phải khai báo trước `Mount`.
2. Mount handler ở `/orders` mà Routes() đã có `/orders` → đường dẫn thành `/orders/orders`; đồng thời route lạ rơi về 404 text mặc định của chi.
3. Panic bị `Recoverer` trả 500 dạng text, không phải JSON (ngoại lệ đã ghi trong bảng CHỐT, xem lại ở Stage 7b).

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

# Stage 2 — PostgreSQL thật

Thiết kế chung cho Stage 2 (lead quyết, worker làm theo):

**Không đổi so với Stage 1**
- Interface `repository.OrderRepository` giữ NGUYÊN chữ ký 4 hàm. Handler và bảng "Định dạng response (CHỐT)" không đổi. `make smoke` phải PASS y như cũ.
- `MemoryRepository` vẫn giữ lại, dùng cho test handler (không cần DB).

**Thư viện** (đều có trong CLAUDE.md): `github.com/jackc/pgx/v5` (gồm `pgxpool`), GHIM ở **v5.8.0**: pgx v5.9 trở lên đòi Go 1.25, máy và dự án đang dùng Go 1.24. Chạy `go get`/`go mod tidy` với `GOTOOLCHAIN=local` để Go không tự tải bản toolchain mới. Muốn nâng pgx thì nâng Go cho cả máy dev, `go.mod` và CI (Stage 7) cùng lúc. sqlc (sinh code, không phải thư viện runtime), golang-migrate (dùng bằng CLI, KHÔNG import vào code Go).
- Không dùng testcontainers (không có trong danh sách). Test tích hợp chạy với Postgres của docker-compose.

**Schema**
- Chỉ 2 bảng: `orders`, `order_items`.
- Bảng `users`: để Stage 3 (cùng lúc với register/login). Lý do: Stage 2 chưa có API tạo user; nếu thêm khóa ngoại `orders.user_id → users` bây giờ thì `POST /orders` với `user_id: 1` sẽ lỗi. Stage 3 thêm bảng `users` và khóa ngoại.
- `orders`:
  - `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` (chuẩn SQL mới, thay cho `BIGSERIAL`)
  - `user_id BIGINT NOT NULL CHECK (user_id > 0)`
  - `status TEXT NOT NULL CHECK (status IN ('pending','paid','shipped','cancelled'))`
  - `total BIGINT NOT NULL CHECK (total >= 0)`
  - `created_at`, `updated_at`: `TIMESTAMPTZ NOT NULL DEFAULT now()`
- `order_items`:
  - `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`
  - `order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE`
  - `product_id BIGINT NOT NULL CHECK (product_id > 0)`
  - `quantity BIGINT NOT NULL CHECK (quantity > 0)`
  - `price BIGINT NOT NULL CHECK (price >= 0)`
- Tiền vẫn là số nguyên VND (`BIGINT`), không dùng `NUMERIC`/float.
- CHECK constraint là lớp bảo vệ thứ hai (handler đã validate). Nếu code có bug thì DB vẫn chặn được dữ liệu sai.

**Index**
- `CREATE INDEX orders_user_created_idx ON orders (user_id, created_at DESC, id DESC);` cho truy vấn "đơn của một user, mới nhất trước" (Stage 3 dùng khi mỗi user chỉ xem đơn của mình).
- Kiểm tra index bằng EXPLAIN trên bảng ít dòng: phải `SET enable_seqscan = off; SET enable_bitmapscan = off;`. (ĐÍNH CHÍNH Done khi của T-203: bản cũ chỉ ghi tắt seqscan.) Lý do: bảng ít dòng thì Postgres chọn quét cả bảng vì rẻ hơn; tắt seqscan thì nó chuyển sang Bitmap Scan. Bitmap Scan đọc theo vị trí trên đĩa, không giữ thứ tự của index, nên vẫn phải Sort. Vì vậy phải tắt cả hai mới thấy `Index Scan` không có `Sort`.
- `CREATE INDEX order_items_order_id_idx ON order_items (order_id);` Lý do: Postgres KHÔNG tự tạo index cho khóa ngoại, nên thiếu index này thì lấy items của một đơn phải quét cả bảng.
- Ở Stage 2 list chưa lọc theo user, nên list toàn bộ sẽ quét bảng rồi sắp xếp. Chấp nhận, vì list toàn bộ chỉ tồn tại tới Stage 3. Chưa thêm index theo `status`: API chưa có lọc theo status.

**Truy vấn**
- List: `ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2` (đúng như spec Stage 1). Tham số LIMIT/OFFSET phải ép `::bigint` (`sqlc.arg('offset')::bigint`). Không ép thì sqlc sinh kiểu `int32`; handler cho offset tới MaxInt, nên offset > ~2,1 tỷ bị tràn thành số âm, Postgres báo lỗi, API trả 500 thay vì `[]`.
- Items của một trang đơn: lấy bằng MỘT câu `WHERE order_id = ANY($1) ORDER BY order_id, id`, không gọi một câu cho mỗi đơn (lỗi N+1 query: 20 đơn → 21 câu SQL).
- Items trả theo đúng thứ tự client gửi lên (`ORDER BY id`).

**Transaction**
- Create: INSERT `orders` + INSERT các `order_items` trong MỘT transaction. Lỗi giữa chừng → rollback, không có đơn thiếu item.
- UpdateStatus: đọc–kiểm tra–ghi trong MỘT transaction và khóa dòng:
  1. `BEGIN`
  2. `SELECT status FROM orders WHERE id = $1 FOR UPDATE` (khóa dòng; transaction khác muốn đổi đơn này phải chờ). Không có dòng → `ErrNotFound`.
  3. `CanTransition(from, to)` sai → rollback, trả `ErrInvalidTransition`.
  4. `UPDATE orders SET status = $2, updated_at = now() WHERE id = $1 RETURNING ...`
  5. `COMMIT`
- Luôn `defer tx.Rollback(ctx)` ngay sau `Begin`. Rollback sau khi đã commit thì không làm gì, nên an toàn.

**Thời gian**
- Repository trả `CreatedAt`/`UpdatedAt` đã gọi `.UTC()`. pgx trả `time.Time` theo múi giờ máy (WSL có thể là +07:00), nên quên `.UTC()` thì JSON ra `+07:00` thay vì `Z`, sai bảng CHỐT.

**Timeout**
- `statement_timeout = 5s`: đặt trên pool (`cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000"`). Câu SQL chạy quá 5s thì Postgres tự hủy và trả lỗi, handler trả 500.
- Mọi truy vấn dùng `r.Context()`: client ngắt kết nối thì truy vấn bị hủy theo.
- Quy tắc: `statement_timeout (5s) < WriteTimeout (10s)`. WriteTimeout phải lớn hơn thời gian truy vấn chậm nhất. Nếu ngược lại, server cắt kết nối trước khi handler kịp trả lỗi, và client chỉ thấy kết nối đứt, không có response.
- Ping DB lúc khởi động (timeout 5s). Không kết nối được thì log lỗi và `exit 1` (biết lỗi ngay, không đợi tới request đầu tiên).

**Cấu hình (biến môi trường)**
- `DATABASE_URL`: BẮT BUỘC cho api. Thiếu thì log lỗi rõ ràng rồi `exit 1`. Không lùi về in-memory, vì lùi âm thầm sẽ làm mất dữ liệu mà không ai biết.
- `TEST_DATABASE_URL`: test tích hợp dùng biến này. Không có thì `t.Skip`, để `go test ./...` vẫn chạy được trên máy không có Docker.
- Dev và test dùng HAI database khác nhau (`orders`, `orders_test`) trên cùng container: test TRUNCATE bảng sẽ không xóa dữ liệu dev.
- Giá trị local mẫu (chỉ dùng cho máy dev, không phải secret production):
  - `DATABASE_URL=postgres://order:order@localhost:5432/orders?sslmode=disable`
  - `TEST_DATABASE_URL=postgres://order:order@localhost:5432/orders_test?sslmode=disable`

**Phân vùng file Stage 2**
- worker-backend: `migrations/`, `queries/`, `sqlc.yaml`, `internal/`, `cmd/`, `go.mod`, `go.sum`
- worker-devops: `docker-compose.yml`, `.env.example`, `scripts/`, `Makefile`, `.gitignore`, `README.md`

Thứ tự phụ thuộc: T-201 (DB chạy) → T-202 (lệnh make). Song song: T-203 → T-204 → T-205 → T-206 (backend). Cuối cùng T-207 (devops chạy thử toàn bộ).

## T-201 | Stage 2 | assignee: worker-devops | status: review
**Goal**
`docker-compose.yml` chỉ có service `postgres`:
- Image `postgres:17-alpine`. User/password/db lấy từ biến môi trường, có giá trị mặc định khớp `.env.example`.
- Cổng chỉ bind vào máy local: `127.0.0.1:${POSTGRES_PORT:-5432}:5432`. KHÔNG mở `0.0.0.0` (database không bao giờ được mở ra ngoài).
- Named volume `pgdata` để dữ liệu còn sau khi `down`.
- Healthcheck bằng `pg_isready`.
- Script init `scripts/db-init/01-create-test-db.sql` mount vào `/docker-entrypoint-initdb.d/`, tạo database `orders_test`. Lưu ý trong chú thích: script init CHỈ chạy lần đầu khi volume còn trống.

`.env.example`: `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `POSTGRES_PORT`, `DATABASE_URL`, `TEST_DATABASE_URL`, `PORT`. Mỗi biến một dòng chú thích. `.env` đã có trong `.gitignore`.

**File được sửa**: `docker-compose.yml`, `.env.example`, `scripts/db-init/01-create-test-db.sql`
**File KHÔNG được sửa**: `Makefile`, `migrations/**`, `queries/**`, `internal/**`, `cmd/**`, `go.mod`, `TASKS.md` (trừ status và Review note)
**Done khi**
- `docker compose up -d --wait` → service `healthy`.
- `docker compose exec postgres psql -U order -l` thấy cả `orders` và `orders_test`.
- `docker compose down` rồi `up` lại: dữ liệu còn. `docker compose down -v` thì mất (ghi rõ trong chú thích là lệnh phá hủy).
**Review note** (worker-devops):
Đã kiểm tra (Docker 29.10, Compose v2.29):
- `docker compose config -q` OK; `docker compose up -d --wait` → `order-service-postgres-1 (healthy)`, cổng `127.0.0.1:5432->5432`.
- `docker compose exec postgres psql -U order -l` thấy `orders` và `orders_test`.
- Tạo bảng có 1 dòng → `docker compose down` → `up -d --wait` → dòng vẫn còn (đã xoá bảng thử sau đó).
- CHƯA chạy lệnh xoá volume (`down -v`) vì CLAUDE.md yêu cầu hỏi Việt trước khi chạy lệnh phá huỷ. Sẽ chạy cùng `make db-reset` ở T-207 khi Việt đồng ý.
Luồng chạy:
1. `docker compose up -d --wait` đọc `docker-compose.yml`, thay `${POSTGRES_USER:-order}`... bằng biến môi trường hoặc `.env`; không có thì dùng mặc định.
2. Lần đầu: volume `pgdata` trống → image postgres tạo user `order`, DB `orders`, rồi chạy mọi file trong `/docker-entrypoint-initdb.d/` → tạo `orders_test`.
3. Healthcheck chạy `pg_isready` mỗi 2s; `--wait` chỉ trả về khi container `healthy`.
4. Cổng chỉ mở trên `127.0.0.1`, nên chỉ máy dev kết nối được.
5. `down` xoá container, giữ volume; lần `up` sau thấy volume có dữ liệu → bỏ qua bước khởi tạo và script init.
6. `name: order-service` cố định tên project, nên 3 worktree (thư mục khác tên) dùng chung một container và volume, không tranh cổng 5432.
3 chỗ dễ sai nhất:
- Script init và `POSTGRES_USER/PASSWORD/DB` CHỈ có tác dụng lần đầu (volume trống). Sửa `.env` hay thêm file init rồi `up` lại sẽ không có tác dụng gì; phải `make db-reset` (mất dữ liệu).
- Viết cổng `"5432:5432"` sẽ mở ra `0.0.0.0`, và Docker tự thêm luật iptables nên firewall của host (ufw) KHÔNG chặn được.
- Trong `healthcheck` phải viết `$${POSTGRES_USER}`. Viết `${...}` thì compose thay biến lúc đọc file, bằng giá trị trên máy host chứ không phải giá trị trong container.

## T-202 | Stage 2 | assignee: worker-devops | status: review
**Goal**
Thêm target Makefile (mỗi target một dòng chú thích tiếng Việt, khai báo `.PHONY`):
- Đọc `.env` nếu có: `-include .env` + `export`. Chưa có `.env` thì dùng giá trị mặc định giống `.env.example`.
- `db-up` (`docker compose up -d --wait`), `db-down` (giữ volume), `db-psql` (mở psql trong container).
- `db-reset`: `down -v` rồi `up`. Chú thích ghi rõ: XÓA HẾT dữ liệu.
- `migrate-up`, `migrate-down` (lùi 1 bước), `migrate-create name=...` (`migrate create -ext sql -dir migrations -seq $(name)`). Chạy trên `DATABASE_URL`.
- `migrate-test`: `migrate-up` trên `TEST_DATABASE_URL`.
- `sqlc`: `sqlc generate`.
- `test-integration`: `migrate-test` rồi `TEST_DATABASE_URL=... go test -race -count=1 ./...`.
- `run` giữ nguyên (biến từ `.env` đã được export).

**File được sửa**: `Makefile`
**File KHÔNG được sửa**: `docker-compose.yml` (của T-201, đã xong thì sửa qua task mới), `migrations/**`, `internal/**`, `cmd/**`, `go.mod`
**Phụ thuộc**: T-201. Chạy thật `migrate-*` cần T-203 đã merge; viết trước được.
**Done khi**: `make db-up`, `make db-psql`, `make db-down` chạy được; `make -n migrate-up migrate-test test-integration sqlc` in đúng lệnh; sau khi T-203 merge thì `make migrate-up && make migrate-down && make migrate-up` chạy không lỗi.
**Review note** (worker-devops):
Đã kiểm tra:
- `make db-up` → healthy; `make db-psql` (gửi câu lệnh qua stdin) → `current_database = orders`, `current_user = order`; `make db-down` đã chạy ở T-201.
- `make -n migrate-up migrate-down migrate-test test-integration sqlc` in đúng lệnh với URL mặc định.
- Có `.env` thử (`POSTGRES_DB=foo`, `DATABASE_URL=...`) → `make -n` dùng giá trị trong `.env` (đã xoá file thử).
- `make migrate-create` thiếu `name` → dừng với thông báo `Thiếu tên: ...`.
- `TEST_DATABASE_URL` không xuất hiện trong môi trường của lệnh con khi chạy `make test`.
- `gofmt -l .` sạch, `go vet ./...` sạch, `go test -race -count=1 ./...` xanh.
- CHƯA chạy được: `make migrate-up && make migrate-down && make migrate-up` (chưa có `migrations/`, chờ T-203 merge), `make test-integration`, `make sqlc` (chờ `sqlc.yaml`), `make db-reset` (lệnh phá huỷ, chờ Việt đồng ý).
Luồng chạy:
1. `-include .env`: có file thì mỗi dòng `KEY=VALUE` thành biến make; không có thì bỏ qua.
2. `?=` gán giá trị mặc định (giống `.env.example`) cho biến chưa được đặt.
3. `export ...` đưa biến thành biến môi trường cho lệnh con: `go run` đọc được `DATABASE_URL`, `PORT`; `docker compose` đọc được `POSTGRES_*`.
4. `db-*` bọc `docker compose`; `migrate-*` gọi CLI `migrate -path migrations -database <URL>`.
5. `test-integration` chạy `migrate-test` trước (target phụ thuộc), rồi `go test -race -count=1` với `TEST_DATABASE_URL`.
3 chỗ dễ sai nhất:
- Make đọc `.env` như makefile, không phải shell: `KEY="abc"` thì giá trị có cả dấu nháy, `KEY=abc # note` thì có cả chú thích → URL hỏng. `.env.example` đã ghi chú điều này.
- CỐ Ý không export `TEST_DATABASE_URL`: nếu export thì `make test` cũng chạy test tích hợp và fail khi DB chưa bật. Đừng gộp vào dòng `export`.
- `migrate down` thiếu số `1` sẽ hỏi để lùi TẤT CẢ migration (mất bảng). Thiếu `-count=1` thì Go dùng kết quả test cache, DB đổi mà test không chạy lại.

## T-203 | Stage 2 | assignee: worker-backend | status: review
**Goal**
Migration đầu tiên (golang-migrate, đánh số tuần tự):
- `migrations/000001_create_orders.up.sql`: 2 bảng + CHECK + 2 index đúng như mục "Schema" và "Index" ở trên.
- `migrations/000001_create_orders.down.sql`: xóa đúng những gì file up đã tạo, theo thứ tự ngược lại (`order_items` trước `orders`).
- Chú thích SQL (`--`) tiếng Việt: vì sao IDENTITY, vì sao index `order_id`, vì sao `DESC` trong index.

**File được sửa**: `migrations/000001_create_orders.up.sql`, `migrations/000001_create_orders.down.sql`
**File KHÔNG được sửa**: `internal/**`, `cmd/**`, `Makefile`, `docker-compose.yml`
**Phụ thuộc**: không (chạy thử cần Postgres; trước khi T-201 merge thì dùng `docker run` tạm).
**Done khi**
- `migrate up`, `migrate down 1`, `migrate up` trên DB trống đều chạy không lỗi.
- Trong psql: INSERT đơn có `status='done'` hoặc `total=-1` bị CHECK chặn; xóa một đơn thì items bị xóa theo (CASCADE).
- `EXPLAIN SELECT * FROM orders WHERE user_id = 1 ORDER BY created_at DESC, id DESC LIMIT 20;` sau khi `SET enable_seqscan = off;` thấy `Index Scan using orders_user_created_idx` và KHÔNG có node `Sort`. Dán kết quả EXPLAIN vào Review note. (Bảng ít dòng thì Postgres vẫn chọn quét cả bảng vì rẻ hơn, nên mới cần `enable_seqscan = off` để kiểm tra.)
**Review note** (worker-backend):
Luồng chạy:
1. `migrate -path migrations -database "$DATABASE_URL" up` đọc bảng `schema_migrations` để biết đang ở version nào, chạy các file `*.up.sql` chưa chạy theo số thứ tự, rồi ghi version mới (ở đây là 1).
2. File up tạo `orders` (IDENTITY `GENERATED ALWAYS`, CHECK cho `user_id`, `status`, `total`), rồi `order_items` (FK `ON DELETE CASCADE`, CHECK cho `product_id`, `quantity`, `price`), rồi 2 index.
3. `migrate ... down 1` chạy file down: `DROP TABLE order_items` trước (vì có FK trỏ tới `orders`), rồi `orders`. Index bị xóa theo bảng.
4. golang-migrate chạy mỗi file trong một transaction; DDL của Postgres rollback được, nên lỗi giữa file thì không để lại bảng dở.
Đã kiểm tra (Postgres 17 chạy tạm bằng `docker run`, cổng 127.0.0.1:55432, vì T-201 chưa merge):
- `migrate up` → `down 1` → `up` → `version` = 1, không lỗi.
- `status='done'`, `total=-1`, `user_id=0`, item `quantity=0` đều bị CHECK chặn. INSERT tự ghi `id` bị chặn (`GENERATED ALWAYS`). Đơn có 2 item, xóa đơn → còn 0 item (CASCADE).
- EXPLAIN (bảng có 20.000 đơn / 200 user, đã `ANALYZE`, `SET enable_seqscan = off`):
```
 Limit  (cost=0.29..64.79 rows=20 width=48)
   ->  Index Scan using orders_user_created_idx on orders  (cost=0.29..326.02 rows=101 width=48)
         Index Cond: (user_id = 1)
```
  Không có node `Sort`. Không `SET` gì Postgres cũng chọn đúng plan này khi có dữ liệu.
- Lưu ý cho lead: trên bảng TRỐNG, chỉ `enable_seqscan = off` thì Postgres chọn `Bitmap Index Scan` + `Sort` (bitmap scan không giữ thứ tự index). Phải thêm `SET enable_bitmapscan = off` mới ra `Index Scan` không `Sort`. Bản kiểm tra trong Done khi nên có thêm dòng này, hoặc chạy trên bảng có dữ liệu.

3 chỗ dễ sai nhất:
1. Sửa file migration đã chạy ở máy khác (hoặc đã lên production) → các DB lệch schema mà `schema_migrations` vẫn ghi cùng version. Đổi schema = tạo file mới `000002_...`.
2. Quên index trên `order_items.order_id`: Postgres không tự tạo index cho FK, lấy items và CASCADE khi xóa đơn đều phải quét cả bảng.
3. File down sai thứ tự (`orders` trước) → lỗi phụ thuộc; hoặc dùng `DROP ... CASCADE` để "chữa" → âm thầm xóa luôn thứ phụ thuộc khác. Một migration lỗi giữa chừng mà không nằm trong transaction sẽ để version ở trạng thái `dirty`, phải `migrate force N` sau khi sửa tay.


## T-204 | Stage 2 | assignee: worker-backend | status: review
**Goal**
Cấu hình sqlc và viết câu SQL:
- `sqlc.yaml`: engine postgresql, schema = `migrations/`, queries = `queries/`, sinh Go ra `internal/db` (package `db`), `sql_package: pgx/v5`, `emit_json_tags: false` (struct sinh ra không trả thẳng ra API; repository tự chuyển sang `repository.Order`).
- `queries/orders.sql`: `CreateOrder`, `CreateOrderItem`, `GetOrder`, `ListOrders` (`ORDER BY created_at DESC, id DESC LIMIT/OFFSET`), `ListItemsByOrderIDs` (`WHERE order_id = ANY(@order_ids::bigint[]) ORDER BY order_id, id`), `GetOrderStatusForUpdate` (`SELECT status ... FOR UPDATE`), `UpdateOrderStatus` (`RETURNING *`).
- Code sinh ra trong `internal/db/` ĐƯỢC commit (build không cần cài sqlc). Không sửa tay file sinh ra.

**File được sửa**: `sqlc.yaml`, `queries/orders.sql`, `internal/db/**` (sinh ra), `go.mod`, `go.sum`
**File KHÔNG được sửa**: `migrations/**` (của T-203), `internal/repository/**`, `internal/handler/**`, `cmd/**`, `Makefile`
**Phụ thuộc**: T-203.
**Done khi**: `sqlc generate` không lỗi và chạy lại không đổi file nào (`git status` sạch); `go build ./...` và `go vet ./...` sạch.
**Review note** (worker-backend):
Luồng chạy:
1. `sqlc generate` đọc `sqlc.yaml` → đọc schema từ `migrations/*.up.sql` (bỏ qua file down) → đọc các câu trong `queries/orders.sql`.
2. Mỗi câu có dòng `-- name: Tên :one|:many|:exec` → sinh một hàm Go có tham số/kết quả đúng kiểu cột. Sai tên cột → lỗi ngay lúc generate.
3. Kết quả trong `internal/db/`: `models.go` (struct `Order`, `OrderItem` theo bảng, không json tag), `orders.sql.go` (7 hàm), `db.go` (`Queries`, `New(DBTX)`, `WithTx(tx)`).
4. `DBTX` là interface có `Exec/Query/QueryRow`: cả `pgxpool.Pool` lẫn `pgx.Tx` đều thỏa, nên cùng một bộ hàm chạy được trong hoặc ngoài transaction (`q.WithTx(tx)`).
5. `timestamptz` được override sang `time.Time` (cột đều NOT NULL), thay vì `pgtype.Timestamptz`.
6. `ListItemsByOrderIDs` nhận `[]int64`, gửi cả mảng trong MỘT câu `= ANY($1::bigint[])` (tránh N+1).
Đã kiểm tra: `sqlc generate` không lỗi; generate lần 2 → `diff -r` không khác; `go build ./...`, `go vet ./...`, `gofmt -l .` sạch.
Quyết định cần lead biết:
- **pgx v5.8.0**, không dùng bản mới nhất: pgx v5.9.0 trở lên khai báo `go 1.25`, `go get` sẽ tự nâng `go.mod` lên 1.25 và tải toolchain mới, trái với môi trường Go 1.24 trong CLAUDE.md. Lệnh chạy với `GOTOOLCHAIN=local` để chặn việc tự nâng. Nâng Go thì nâng pgx theo.
- **`LIMIT/OFFSET` ép `::bigint`**: không ép thì sqlc sinh `int32`; handler cho `offset` tới `MaxInt`, ép xuống int32 bị tràn thành số âm → Postgres lỗi → 500 thay vì `[]`.

3 chỗ dễ sai nhất:
1. Sửa tay file trong `internal/db/` → lần `sqlc generate` sau ghi đè mất. Phải sửa `queries/*.sql` hoặc `sqlc.yaml` rồi generate lại.
2. Đổi migration mà quên generate lại → code Go lệch schema, chỉ lỗi lúc chạy. Sau mỗi migration mới phải `sqlc generate` và commit cả `internal/db/`.
3. `GetOrderStatusForUpdate` gọi ngoài transaction (qua pool) → khóa `FOR UPDATE` nhả ngay khi câu lệnh xong, không bảo vệ gì. Phải gọi qua `q.WithTx(tx)`.


## T-205 | Stage 2 | assignee: worker-backend | status: review
**Goal**
`PostgresRepository` cài `OrderRepository` bằng `pgxpool.Pool` + code sqlc. Làm đúng các mục "Transaction", "Truy vấn", "Thời gian" ở trên:
- `NewPostgresRepository(pool *pgxpool.Pool)`; có dòng `var _ OrderRepository = (*PostgresRepository)(nil)`.
- `pgx.ErrNoRows` → `ErrNotFound`. `ErrInvalidTransition` bọc bằng `%w` giống bản in-memory.
- List luôn trả `[]` (không trả nil), mỗi đơn có đủ items.

**Test chung cho cả hai bản cài đặt**: chuyển các test trong `memory_test.go` thành hàm dùng chung, ví dụ `runRepositoryTests(t, newRepo func(t *testing.T) OrderRepository)`. Chạy bộ test đó cho cả Memory và Postgres. Hai bản phải qua CÙNG một bộ test: đây là cách chứng minh "đổi bản cài đặt mà handler không cần biết".
- Bản Postgres: đọc `TEST_DATABASE_URL`, không có thì `t.Skip`. Trước mỗi test chạy `TRUNCATE orders, order_items RESTART IDENTITY CASCADE` (id lại bắt đầu từ 1, để test kiểm tra ID dùng chung được).
- Thêm test riêng cho Postgres: 2 goroutine cùng đổi một đơn `pending` sang `paid` (vd hai webhook thanh toán trùng nhau) → đúng MỘT thành công, cái còn lại nhận `ErrInvalidTransition` (paid→paid sai luật); trạng thái cuối là `paid`. Lặp nhiều lượt. (Đính chính: bản cũ ghi một sang `paid`, một sang `cancelled` là SAI. paid→cancelled là chuyển hợp lệ, nên nếu `paid` chạy trước thì cả hai đều thành công dù đã có khóa.) Đây là test chứng minh `FOR UPDATE` có tác dụng.
- Test Create lỗi giữa chừng: item vi phạm CHECK (vd `quantity = 0`, gọi thẳng repo, bỏ qua handler) → trả lỗi VÀ bảng `orders` không có thêm dòng nào (transaction đã rollback).

**File được sửa**: `internal/repository/postgres.go`, `internal/repository/postgres_test.go`, `internal/repository/memory_test.go` (chỉ để chuyển sang bộ test chung), `internal/repository/repotest_test.go` (bộ test chung, nếu tách file), `go.mod`, `go.sum`
**File KHÔNG được sửa**: `internal/repository/order.go` (interface giữ nguyên), `internal/repository/memory.go`, `internal/handler/**`, `internal/db/**` (chỉ sinh bằng sqlc), `migrations/**`, `cmd/**`, `Makefile`
**Phụ thuộc**: T-204. Cần T-201 + T-202 để chạy `make test-integration`.
**Done khi**
- `go test -race ./...` KHÔNG có `TEST_DATABASE_URL`: xanh, test Postgres hiện SKIP.
- `make test-integration`: xanh, test Postgres chạy thật (không SKIP; kiểm tra bằng `-v`).
- `gofmt`, `go vet` sạch.
**Review note** (worker-backend):
Luồng chạy:
1. `NewPostgresRepository(pool)` giữ `pool` (để mở transaction) và `db.New(pool)` (hàm sqlc chạy ngoài transaction).
2. `Create`: `Begin` → `defer tx.Rollback` → `CreateOrder` (DB tự sinh id, created_at) → `CreateOrderItem` từng item → `Commit`. Item nào lỗi (CHECK) thì return, defer rollback luôn cả dòng `orders`.
3. `GetByID`: `GetOrder` (`pgx.ErrNoRows` → `ErrNotFound`) → `ListItemsByOrderIDs([id])`.
4. `List`: offset âm → 0, limit ≤ 0 → `[]` (giống bản in-memory) → `ListOrders` (mới nhất trước) → MỘT câu `ListItemsByOrderIDs(ids)` → gom theo `order_id` → luôn trả `[]`, mỗi đơn đủ items. Tổng 2 câu SQL/trang (không N+1).
5. `UpdateStatus`: `Begin` → `GetOrderStatusForUpdate` (khóa dòng; không có → `ErrNotFound`) → `CanTransition` sai → `ErrInvalidTransition` bọc `%w`, format `paid to paid` giống in-memory → `UpdateOrderStatus` → lấy items trong cùng tx → `Commit`.
6. `toOrder` gọi `.UTC()` cho `CreatedAt/UpdatedAt` và đổi items nil → `[]`.
7. Test: `repotest_test.go` chứa bộ test chung `runRepositoryTests(t, newRepo)` (9 nhóm: tạo/lấy, not found, sao chép items, thứ tự items + items đúng đơn, phân trang, UTC, 16 cặp trạng thái, not found khi đổi, 50 goroutine). `memory_test.go` và `postgres_test.go` cùng gọi bộ này. Bản Postgres `TRUNCATE ... RESTART IDENTITY CASCADE` trước mỗi lần tạo repo.
Đã kiểm tra:
- Không có `TEST_DATABASE_URL`: `go test -race ./...` xanh, 3 test Postgres SKIP.
- Có `TEST_DATABASE_URL` (Postgres 17 tạm bằng `docker run`, đã `migrate up` orders_test): `go test -race -count=1 -v ./internal/repository/` → mọi test Postgres PASS, không SKIP; chạy thêm với `TZ=Asia/Ho_Chi_Minh` vẫn PASS. CHƯA chạy được `make test-integration` vì T-202 chưa merge; lệnh tương đương đã chạy là `migrate up` trên orders_test + `TEST_DATABASE_URL=... go test -race -count=1 ./...`.
- Thử phá code để chắc test có tác dụng: bỏ `FOR UPDATE` → test đồng thời FAIL ("2 thành công, 0 xung đột"); bỏ `.UTC()` + TZ +07 → `TimesAreUTC` FAIL; `CreateOrder` chạy ngoài tx → test rollback FAIL ("còn 1 đơn"). Đã khôi phục.
- `gofmt -l .`, `go vet ./...` sạch.
Lệch so với mô tả task (cần lead xem):
- **Test `FOR UPDATE` dùng 2 goroutine cùng sang `paid`, không phải `paid` + `cancelled`.** Với cặp paid/cancelled: nếu `paid` chạy trước thì `paid → cancelled` là chuyển HỢP LỆ → cả hai thành công dù có khóa → test fail ngẫu nhiên, và không chứng minh được gì. Cùng sang `paid`: có khóa → đúng 1 thành công + 1 `ErrInvalidTransition`; không khóa → 2 thành công (đã thử, xem trên). Lặp 20 lượt cho chắc.
- Thêm vào bộ test chung: `ItemsKeepOrder`, `TimesAreUTC`, case `offset vượt int32`.

3 chỗ dễ sai nhất:
1. Gọi `GetOrderStatusForUpdate` qua `r.q` (pool) thay vì `qtx` → khóa nhả ngay sau câu SELECT, hai request vẫn ghi đè nhau. Mọi câu trong transaction phải đi qua `r.q.WithTx(tx)`.
2. Quên `defer tx.Rollback(ctx)` → return lỗi giữa chừng thì transaction treo, giữ kết nối và khóa dòng tới khi kết nối bị đóng; pool cạn dần.
3. Quên `.UTC()` → máy WSL múi +07 trả `"+07:00"` thay vì `"Z"`. Test với máy UTC sẽ không thấy lỗi, nên test `TimesAreUTC` nên chạy kèm `TZ=Asia/Ho_Chi_Minh`.


## T-206 | Stage 2 | assignee: worker-backend | status: review
**Goal**
Nối Postgres vào `cmd/api/main.go` theo mục "Timeout" và "Cấu hình":
- Đọc `DATABASE_URL` (thiếu → log + `exit 1`).
- `pgxpool.ParseConfig` → đặt `statement_timeout` = 5000 ms → `pgxpool.NewWithConfig` → `Ping` với timeout 5s (lỗi → log + `exit 1`) → `defer pool.Close()`.
- Thay `NewMemoryRepository()` bằng `NewPostgresRepository(pool)`. Handler không đổi.
- Giữ `WriteTimeout` 10s. Chú thích ghi quy tắc `statement_timeout < WriteTimeout`.
- Log lúc khởi động KHÔNG được in `DATABASE_URL` (chứa mật khẩu).

**File được sửa**: `cmd/api/main.go`, `go.mod`, `go.sum`
**File KHÔNG được sửa**: `internal/**`, `migrations/**`, `Makefile`, `docker-compose.yml`
**Phụ thuộc**: T-205.
**Done khi**
- Không có `DATABASE_URL` → thoát mã 1 với log rõ ràng.
- DB tắt (`make db-down`) → `make run` thoát mã 1 sau ≤ 5s, không treo.
- `make db-up && make migrate-up && make run`, rồi `make smoke` PASS. Tắt api, bật lại: `GET /orders/{id}` của đơn vừa tạo vẫn trả 200 (dữ liệu đã nằm trong DB).
**Review note** (worker-backend):
Luồng chạy:
1. `main()` chỉ gọi `run()`; lỗi → log `api stopped` + `os.Exit(1)`. Tách ra vì `os.Exit` bỏ qua mọi `defer`, nếu viết thẳng trong `main` thì `defer pool.Close()` không bao giờ chạy.
2. `run()` đọc `DATABASE_URL`; rỗng → lỗi "thiếu biến môi trường DATABASE_URL". Không lùi về in-memory, không log URL (chứa mật khẩu).
3. `newPool`: `pgxpool.ParseConfig` → `RuntimeParams["statement_timeout"] = "5000"` → `NewWithConfig` (chưa kết nối) → `Ping` với timeout 5s; lỗi → đóng pool, trả lỗi. Thành công → log host + database + `statement_timeout_ms`, không có mật khẩu.
4. `defer pool.Close()` → `NewPostgresRepository(pool)` → handler, router, middleware giữ nguyên Stage 1.
5. `http.Server` giữ `WriteTimeout` 10s; hằng `statementTimeout` (5s) < `writeTimeout` (10s), chú thích giải thích quy tắc.
Đã kiểm tra (Postgres 17 tạm bằng `docker run`, cổng 55432; T-201/T-202 chưa merge nên chưa chạy được bằng `make db-up`/`make db-down`):
- Không có `DATABASE_URL` → exit 1, log `thiếu biến môi trường DATABASE_URL`.
- URL sai cú pháp chứa mật khẩu → exit 1, log hiện `order:xxxxxx@...` (pgx tự che mật khẩu).
- DB tắt (cổng đóng) → exit 1 sau 0,01s. DB không trả lời (IP không tồn tại) → exit 1 sau 5,0s (`context deadline exceeded`), không treo.
- Chạy với DB thật: `make smoke` PASS 6/6, chạy lần 2 vẫn PASS. Tắt api, bật lại: `GET /orders/1` → 200 với đúng dữ liệu (status `paid` từ bước smoke). List `[2,1]`, mỗi đơn đủ items. `offset=3000000000` → `"data": []` (không lỗi int32).
- statement_timeout thật: psql giữ khóa đơn 2 (`FOR UPDATE` + `pg_sleep(8)`), gọi `PATCH /orders/2/status` → `500 {"error":"internal error","code":"INTERNAL"}` sau 5,0s; log ghi `canceling statement due to statement timeout (SQLSTATE 57014)` kèm request_id. Sau đó không còn kết nối `idle in transaction` (defer Rollback đã chạy).
- `gofmt -l .`, `go vet ./...` sạch; `go test -race ./...` xanh.

3 chỗ dễ sai nhất:
1. `defer pool.Close()` trong hàm có `os.Exit` → defer không chạy. Phải đưa logic vào `run() error`.
2. Log/bọc lỗi kèm `DATABASE_URL` → lộ mật khẩu vào log. Chỉ log host/database; lỗi parse của pgx đã tự che mật khẩu, lỗi tự viết thì không được nối URL vào.
3. `statement_timeout` ≥ `WriteTimeout` → server cắt kết nối trước khi handler trả 500, client chỉ thấy kết nối đứt. Đổi một trong hai mốc thì phải giữ quy tắc này (đã đặt thành hằng số cạnh nhau).


## T-207 | Stage 2 | assignee: worker-devops | status: review
**Goal**
Chạy thử toàn bộ luồng Stage 2 trên máy sạch và cập nhật README:
- Mục "Cách chạy": `cp .env.example .env` → `make db-up` → `make migrate-up` → `make run` → `make smoke`. Thêm `make test-integration`.
- Mục "Quyết định thiết kế": 3 gạch đầu dòng ngắn: transaction + `FOR UPDATE` cho đổi trạng thái, index `(user_id, created_at DESC, id DESC)`, tiền là `BIGINT` VND.
- Nếu `scripts/smoke.sh` cần sửa để chạy nhiều lần trên DB có sẵn dữ liệu thì sửa (bước 6 dùng id 999999999 vẫn ổn).

**File được sửa**: `README.md`, `scripts/smoke.sh`
**File KHÔNG được sửa**: `internal/**`, `cmd/**`, `migrations/**`, `docker-compose.yml`, `Makefile`
**Phụ thuộc**: T-202, T-206 đã merge.
**Done khi**: làm theo đúng README từ `make db-reset` (DB trống) tới `make smoke` PASS mà không phải gõ lệnh nào ngoài README; `make test-integration` xanh. Chạy `make smoke` 2 lần liên tiếp đều PASS.
**Review note** (worker-devops):
Đã kiểm tra (trên main `9556bae` đã merge vào nhánh, Việt cho phép chạy `make db-reset` một lần):
- `make db-reset` → healthy; `\dt` trên `orders`: "Did not find any relations" (DB trống).
- Theo README: `cp .env.example .env` → `make db-up` → `make migrate-up` (`1/u create_orders`) → `make run` → log `connected to postgres ... statement_timeout_ms=5000`.
- `make smoke` 2 lần liên tiếp: cả 6 bước OK, `SMOKE TEST PASS` (lần 1 đơn id=1, lần 2 id=2).
- `make test-integration`: migrate `orders_test` rồi `go test -race -count=1 ./...` → `ok` handler + repository; chạy `-v` có `TEST_DATABASE_URL` thì 0 test SKIP.
- `gofmt -l .` sạch, `go vet ./...` sạch.
- Lệch so với README: cổng 8080 đang bị API của session lead chiếm (`/home/zit/order-service`, không phải của mình nên không tắt). Mình dùng đúng cách README ghi: `PORT=8081` trong `.env` + `BASE_URL=http://localhost:8081 make smoke`. Máy sạch (8080 trống) thì không cần bước này.
- `scripts/smoke.sh` KHÔNG cần sửa: bước 1 lấy id của đơn vừa tạo, bước 3 chỉ cần ≥1 đơn, bước 6 dùng id 999999999.
Luồng chạy:
1. `cp .env.example .env`: Makefile `-include .env` rồi export `DATABASE_URL`, `PORT`... cho lệnh con.
2. `make db-up`: compose bật Postgres; volume trống → tạo DB `orders` + chạy script init tạo `orders_test`; `--wait` đợi healthy.
3. `make migrate-up`: golang-migrate áp các file `migrations/*.up.sql` chưa chạy, ghi phiên bản vào bảng `schema_migrations`.
4. `make run`: api đọc `DATABASE_URL`, ping DB (5s), tạo pool có `statement_timeout`, nghe ở `PORT`.
5. `make smoke`: 6 request thật qua handler → PostgresRepository → Postgres.
6. `make test-integration`: migrate `orders_test` rồi chạy mọi test với `TEST_DATABASE_URL`, nên test Postgres chạy thật thay vì skip.
3 chỗ dễ sai nhất:
- Sau `make db-reset` phải chạy lại `make migrate-up`: DB mới trống, api vẫn khởi động được (ping OK) nhưng request đầu tiên trả 500 vì chưa có bảng. README đã ghi.
- Cổng 8080 bị process khác chiếm thì `make run` lỗi "address already in use"; nhưng `make smoke` mặc định vẫn gọi 8080 và có thể PASS nhầm vào server KHÁC. Đổi `PORT` thì phải đổi cả `BASE_URL`.
- Nhiều worktree dùng chung một Postgres (`name: order-service`): `make db-reset` ở bất kỳ worktree nào cũng xoá dữ liệu của tất cả, kể cả api đang chạy ở worktree khác.

---

# Stage 3 — Đăng nhập JWT, cấu hình, graceful shutdown

Thiết kế chung cho Stage 3 (lead quyết, worker làm theo):

**Thư viện mới** (chạy `go get` với `GOTOOLCHAIN=local`; chọn bản còn hỗ trợ Go 1.24):
- `github.com/golang-jwt/jwt/v5`: CLAUDE.md có ghi JWT. KHÔNG tự viết JWT bằng tay: viết tay rất dễ sai ở các lỗ như `alg: none`.
- `golang.org/x/crypto/bcrypt`: hash mật khẩu. Thuộc nhóm `golang.org/x` do đội Go duy trì.

**Schema (migration 000002)**
- `users`:
  - `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`
  - `email TEXT NOT NULL UNIQUE`
  - `password_hash TEXT NOT NULL`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- Email được chuẩn hóa trước khi lưu: `strings.ToLower(strings.TrimSpace(email))`. Nhờ vậy `UNIQUE` chặn được cả trường hợp `A@x.com` và `a@x.com`.
- Khóa ngoại `orders.user_id → users(id)` thêm bằng `NOT VALID`. DB dev đang có đơn với `user_id = 1` mà chưa có user nào, và Stage này KHÔNG được xóa dữ liệu. `NOT VALID` chỉ kiểm tra các dòng MỚI, không quét dữ liệu cũ. File down: drop FK rồi drop `users`.

**API mới**
- `POST /auth/register` body `{"email","password"}`:
  - 201 + `{"id","email","created_at"}`. KHÔNG bao giờ trả `password_hash` (struct dùng tag `json:"-"`).
  - 400 `VALIDATION_ERROR`: email không hợp lệ (`net/mail.ParseAddress`, địa chỉ parse ra phải trùng chuỗi gửi lên, dài tối đa 254), hoặc password dưới 8 / trên 72 byte. 72 là giới hạn của bcrypt: phần thừa bị cắt âm thầm.
  - 409 `EMAIL_TAKEN`.
- `POST /auth/login` body `{"email","password"}`:
  - 200 + `{"access_token": "...", "token_type": "Bearer", "expires_in": 900}`.
  - 400 `VALIDATION_ERROR` khi body sai format.
  - 401 `INVALID_CREDENTIALS`: dùng CÙNG một câu lỗi cho sai email và sai mật khẩu, để kẻ tấn công không dò được email nào đã đăng ký.
  - Email không tồn tại thì VẪN chạy bcrypt so với một hash giả, để thời gian phản hồi giống hệt trường hợp sai mật khẩu (chống dò qua thời gian).
- Mọi route `/orders...` bắt buộc header `Authorization: Bearer <token>`. Thiếu, sai, hết hạn hoặc sai thuật toán → 401 `UNAUTHORIZED`, kèm header `WWW-Authenticate: Bearer`.
- `POST /orders` body chỉ còn `{"items": [...]}`. `user_id` lấy từ token. Gửi `user_id` trong body → 400 (field lạ). Response vẫn có `user_id`.
- Mỗi user chỉ thấy đơn của mình. GET, PATCH đơn của user khác → 404 `NOT_FOUND` (KHÔNG trả 403, để không lộ việc đơn đó có tồn tại). List chỉ trả đơn của user đang đăng nhập.
- Mã lỗi mới: `UNAUTHORIZED` (401), `INVALID_CREDENTIALS` (401), `EMAIL_TAKEN` (409). Định dạng lỗi `{error, code}` giữ nguyên.

**JWT**
- HS256. Claims: `sub` = user id (chuỗi số), `iat`, `exp` = iat + 15 phút. TTL là hằng số, không đưa vào cấu hình.
- Khi parse phải có `jwt.WithValidMethods([]string{"HS256"})` (chặn `alg: none` và nhầm thuật toán) và `jwt.WithExpirationRequired()`. `sub` phải parse ra int64 > 0.
- Secret lấy từ `JWT_SECRET`, BẮT BUỘC, tối thiểu 32 byte. Thiếu hoặc ngắn → api không khởi động.
- KHÔNG log mật khẩu, token, `JWT_SECRET`, `DATABASE_URL`.

**Repository (đổi interface, cả Memory và Postgres)**
```go
type OrderRepository interface {
    Create(ctx context.Context, o Order) (Order, error)                                 // o.UserID do handler gán từ token
    GetByID(ctx context.Context, userID, id int64) (Order, error)                       // không phải của user → ErrNotFound
    List(ctx context.Context, userID int64, limit, offset int) ([]Order, error)         // chỉ đơn của user, mới nhất trước
    UpdateStatus(ctx context.Context, userID, id int64, to Status) (Order, error)       // không phải của user → ErrNotFound
}
type User struct {
    ID           int64     `json:"id"`
    Email        string    `json:"email"`
    PasswordHash string    `json:"-"`
    CreatedAt    time.Time `json:"created_at"`
}
type UserRepository interface {
    CreateUser(ctx context.Context, email, passwordHash string) (User, error) // trùng email → ErrEmailTaken
    GetUserByEmail(ctx context.Context, email string) (User, error)          // không có → ErrNotFound
}
```
- Lọc theo user nằm trong repository (SQL `WHERE id = $1 AND user_id = $2`), không để handler tự kiểm tra sau khi lấy. Đặt ở repository thì không có đường nào quên lọc.
- `MemoryRepository` và `PostgresRepository` cài CẢ HAI interface. Postgres: lỗi unique violation (SQLSTATE `23505`, kiểm tra bằng `pgconn.PgError`) → `ErrEmailTaken`.
- List dùng `WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT/OFFSET ::bigint`, nên giờ đã dùng index `orders_user_created_idx`.
- Bộ test chung (`runRepositoryTests`) cập nhật theo interface mới và thêm test: user B không đọc, không đổi, không list được đơn của user A. Có test bộ chung cho UserRepository: tạo user, trùng email → `ErrEmailTaken`, lấy theo email, không có → `ErrNotFound`.

**Cấu hình**
- Package `internal/config`, hàm `Load() (Config, error)` đọc:
  - `PORT` (mặc định 8080)
  - `DATABASE_URL` (bắt buộc)
  - `JWT_SECRET` (bắt buộc, ≥ 32 byte)
- Thiếu nhiều biến thì báo HẾT trong một lỗi (`errors.Join`), không bắt người dùng sửa từng cái một.

**Graceful shutdown** (tắt êm: ngừng nhận request mới, đợi request đang chạy xong rồi mới thoát)
- Dùng `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`. Nhận tín hiệu thì gọi `srv.Shutdown` với timeout 10s, sau đó đóng pool (thứ tự: server trước, DB sau).
- Tắt bình thường thì thoát mã 0 và log `shutdown complete`.

**Phân vùng file Stage 3**
- worker-backend: `migrations/`, `queries/`, `internal/`, `cmd/`, `go.mod`, `go.sum`, `sqlc.yaml`
- worker-devops: `.env.example`, `Makefile`, `scripts/`, `README.md`, `docker-compose.yml`

## T-301 | Stage 3 | assignee: worker-backend | status: review
**Goal**
Tạo migration `000002_create_users` (bảng `users`, FK `NOT VALID`) theo mục "Schema". Thêm `queries/users.sql` (`CreateUser`, `GetUserByEmail`). Sửa `queries/orders.sql` để mọi câu đọc/ghi đơn lọc theo `user_id`. Chạy `sqlc generate`.
**File được sửa**: `migrations/000002_create_users.up.sql`, `migrations/000002_create_users.down.sql`, `queries/users.sql`, `queries/orders.sql`, `internal/db/**` (sinh bằng sqlc)
**File KHÔNG được sửa**: `migrations/000001_*` (đã chạy, không sửa), `Makefile`, `scripts/**`, `README.md`
**Done khi**: trên DB dev đang có dữ liệu, `make migrate-up` chạy không lỗi; `make migrate-down` (lùi 000002) rồi `make migrate-up` lại chạy được. Chỉ chạy trên `orders_test` khi cần thử down, KHÔNG xóa dữ liệu dev. `sqlc generate` chạy lại không đổi file; `go build ./...` qua. INSERT đơn với `user_id` không tồn tại bị FK chặn.
**Review note**:
- Luồng: `000002` up tạo `users` (email UNIQUE, password_hash, created_at) rồi `ALTER TABLE orders ADD CONSTRAINT orders_user_id_fkey ... NOT VALID`; down bỏ FK trước rồi DROP `users` (không CASCADE). `queries/users.sql`: `CreateUser`, `GetUserByEmail`. `queries/orders.sql`: `GetOrder`, `ListOrders`, `GetOrderStatusForUpdate`, `UpdateOrderStatus` đều thêm `AND user_id = ...` (dùng `sqlc.arg` cho tên tham số rõ). `CreateOrder` không đổi (user_id đã là tham số).
- Đã kiểm tra:
  - Postgres tạm `os-backend-mig-test` (cổng 55433, không volume): up 1 → INSERT đơn `user_id=1` (giả lập dữ liệu dev cũ) → up 000002 OK, `convalidated = f` → INSERT đơn `user_id=999` bị chặn (`violates foreign key constraint "orders_user_id_fkey"`) → tạo user rồi INSERT đơn hợp lệ OK → email trùng bị `users_email_key` chặn → down 1 OK (bảng orders còn nguyên 2 đơn) → up lại OK, version 2. Đã `docker stop`.
  - DB dev (có 3 đơn `user_id=1`, chưa có user): `make migrate-up` → `2/u create_users`, version 2, dirty f, vẫn 3 đơn. KHÔNG chạy `migrate-down` trên DB dev (theo quy tắc không xóa dữ liệu dev).
  - `sqlc generate` chạy lại: md5 của `internal/db/*` không đổi.
  - `go build ./internal/db/` qua. `go build ./...` CHƯA qua ở commit này: chữ ký hàm sqlc đổi (thêm user_id) nên `internal/repository` lỗi biên dịch, mà T-301 không được sửa repository. Qua lại từ T-303 (repository), hết hẳn ở T-305 (cmd/api). Spec tự mâu thuẫn nhẹ ở điểm này, không chặn.
- Lưu ý vận hành: DB dev giờ đã ở version 2. Code CŨ (main) gọi `POST /orders` với `user_id: 1` sẽ bị FK chặn → 500, vì chưa có user id 1. Smoke bản cũ trên main sẽ fail bước tạo đơn cho tới khi Stage 3 merge.
- 3 chỗ dễ sai nhất:
  1. Quên `NOT VALID` → migration fail trên DB dev vì đơn cũ `user_id=1` không có user.
  2. File down DROP `users` trước khi bỏ FK → lỗi "other objects depend on it" (hoặc dùng CASCADE thì âm thầm xóa luôn FK, che lỗi).
  3. Lọc user ở `GetOrder` mà quên ở `GetOrderStatusForUpdate`/`UpdateOrderStatus` → user B vẫn PATCH được đơn của A. Ở đây cả 4 câu đọc/ghi đơn đều có `user_id`.

## T-302 | Stage 3 | assignee: worker-backend | status: review
**Goal**
Package `internal/auth`, chỉ chứa logic, không có HTTP:
- `HashPassword`, `CheckPassword` (bcrypt, `bcrypt.DefaultCost`).
- `TokenManager`, tạo bằng `NewTokenManager(secret []byte)`, có `Issue(userID int64) (token string, expiresIn time.Duration, err error)` và `Parse(token string) (userID int64, err error)`. Làm đúng theo mục "JWT".
- Test: token đúng; sai chữ ký; hết hạn; `alg: none`; token ký bằng HS512; `sub` không phải số hoặc ≤ 0.
**File được sửa**: `internal/auth/**`, `go.mod`, `go.sum`
**File KHÔNG được sửa**: `internal/handler/**`, `internal/repository/**`, `cmd/**`
**Done khi**: `go test -race ./internal/auth/` xanh, bao đủ các case trên.
**Review note**:
- Thư viện: `github.com/golang-jwt/jwt/v5 v5.4.0` (go 1.21), `golang.org/x/crypto v0.48.0` (bản mới nhất còn `go 1.24`; v0.49+ đòi go 1.25). `go get` tự nâng `x/sync` 0.17→0.19, `x/text` 0.29→0.34 (vẫn go 1.24). pgx giữ v5.8.0, dòng `go 1.24.0` không đổi.
- Luồng: `HashPassword`/`CheckPassword` bọc bcrypt (`DefaultCost`). `Issue` ký `RegisteredClaims{sub, iat, exp=iat+15m}` bằng HS256, trả `TokenTTL`. `Parse` dùng `jwt.ParseWithClaims` + `WithValidMethods(["HS256"])` + `WithExpirationRequired()`, rồi `sub` → `ParseInt` > 0. Mọi lỗi bọc `ErrInvalidToken` (thêm ngoài spec, để handler chỉ cần `errors.Is` → 401).
- Đã kiểm tra: `go test -race -count=1 -v ./internal/auth/` PASS: token đúng (sub="42", exp-iat=15m); bị từ chối: sai chữ ký, hết hạn, KHÔNG có exp, `alg: none`, HS512 cùng secret, sub chữ/rỗng/0/âm, chuỗi rác, rỗng; mật khẩu 73 byte bị từ chối; hai lần hash khác nhau. Thử xóa tạm 2 option parser → case "không có exp" và "HS512 cùng secret" FAIL đúng như mong đợi (đã khôi phục). `gofmt`, `go vet` sạch.
- 3 chỗ dễ sai nhất:
  1. Quên `WithValidMethods` → token HS512 (hoặc RS256 với public key làm secret) vẫn qua.
  2. Quên `WithExpirationRequired` → token không có `exp` sống vĩnh viễn (thư viện chỉ kiểm exp NẾU có).
  3. `sub` phải là CHUỖI (`"42"`), không phải số; parse không kiểm `> 0` thì token `sub="0"` có thể trùng giá trị mặc định "chưa đăng nhập".

## T-303 | Stage 3 | assignee: worker-backend | status: review
**Goal**
Đổi repository theo mục "Repository" cho cả Memory và Postgres. Cập nhật bộ test chung và thêm test phân quyền + UserRepository.
**File được sửa**: `internal/repository/**`, `go.mod`, `go.sum`
**File KHÔNG được sửa**: `internal/handler/**` (sửa ở T-304), `internal/db/**` (chỉ sinh bằng sqlc), `cmd/**`
**Phụ thuộc**: T-301.
**Done khi**: `go test -race ./internal/repository/` (Memory) xanh; `make test-integration` xanh và test Postgres không SKIP.
**Review note**:
- Luồng: interface đổi đúng spec (`GetByID/List/UpdateStatus` nhận `userID`); thêm `User` (`PasswordHash` tag `json:"-"`), `UserRepository`, `ErrEmailTaken`. Postgres: truyền `user_id` xuống các câu sqlc đã lọc ở T-301; `CreateUser` dùng `errors.As(err, &*pgconn.PgError)` + `Code == "23505"` → `ErrEmailTaken`. Memory: `GetByID`/`UpdateStatus` coi đơn của user khác như không có; `List` duyệt lùi từ `lastID`, bỏ đơn của user khác, đếm offset trên đơn CỦA user; users lưu trong map key = email (cùng mutex).
- Đã kiểm tra:
  - `go test -race -count=1 ./internal/repository/` (Memory) xanh.
  - `make migrate-test` (orders_test lên version 2) rồi `TEST_DATABASE_URL=... go test -race -count=1 -v ./internal/repository/`: PASS cả `TestPostgresRepository`, `TestPostgresUserRepository`, `TestPostgresForeignKey`, `TestPostgresConcurrentUpdateStatus`, `TestPostgresCreateRollback`, không SKIP.
  - `make test-integration` (chạy `go test ./...`) ở commit NÀY chưa xanh vì `internal/handler` và `cmd/api` còn dùng interface cũ (T-303 không được sửa 2 chỗ đó). Chạy lại đầy đủ ở cuối T-305.
  - `EXPLAIN` câu list (tắt seqscan + bitmapscan, DB nhỏ): `Index Scan using orders_user_created_idx`, `Index Cond: (user_id = 1)`, không có `Sort`.
- Test mới trong bộ chung: `OtherUserCannotSee` (B đọc/đổi đơn của A → `ErrNotFound`, đơn A vẫn pending, B list rỗng), `ListOnlyOwnOrders` (đơn A/B xen kẽ id 1..5: A → `{5,3,1}`, offset/limit tính trên đơn của A, B → `{4,2}`), bộ `runUserRepositoryTests` (tạo + lấy lại, trùng email → `ErrEmailTaken` và hash cũ không bị ghi đè, không có → `ErrNotFound`). Thêm `TestPostgresForeignKey` (đơn của user 999 → lỗi).
- Làm thêm/khác spec: `truncate` của test Postgres giờ TRUNCATE cả `users` và tạo sẵn 2 user (id 1, 2), vì FK chặn mọi INSERT đơn khi chưa có user. Test dùng hằng `userA=1`, `userB=2` thay cho 7/8. `ErrNotFound` đổi chữ thành `"not found"` (dùng chung cho đơn và user; handler không dùng chuỗi này).
- 3 chỗ dễ sai nhất:
  1. Memory `List` giữ cách cũ `lastID - offset` → sai khi có nhiều user (offset phải tính trên đơn của user). Có test `ListOnlyOwnOrders` bắt.
  2. Phát hiện trùng email bằng SELECT trước rồi INSERT → race khi 2 request đăng ký cùng lúc. Phải để UNIQUE chặn và đọc mã `23505` (không so chuỗi lỗi).
  3. Quên seed user trong test Postgres → mọi test tạo đơn fail vì FK (dễ nhầm là lỗi code).

## T-304 | Stage 3 | assignee: worker-backend | status: review
**Goal**
Handler:
- `POST /auth/register`, `POST /auth/login` theo mục "API mới".
- Middleware Bearer nằm trong `internal/handler`, dùng `auth.TokenManager.Parse`. Middleware đặt user id vào context (key không export). Đặt ở handler để dùng được `writeError` mà không bị import vòng.
- Mọi route `/orders` đi qua middleware; handler orders lấy user id từ context.
- 404/405 JSON vẫn áp dụng cho mọi route, kể cả `/auth`.
- Thêm các hằng mã lỗi mới vào `respond.go`.
- Test httptest table-driven bao mọi dòng trong mục "API mới", kể cả: user B đọc/PATCH đơn của A → 404; `user_id` trong body → 400; không token / token sai / token hết hạn → 401 kèm `WWW-Authenticate`; response register không có field `password_hash`.
**File được sửa**: `internal/handler/**`
**File KHÔNG được sửa**: `internal/repository/**`, `internal/auth/**`, `cmd/**`
**Phụ thuộc**: T-302, T-303.
**Done khi**: `go test -race ./...` xanh.
**Review note**:
- Luồng: `handler.NewRouter(orders, users, tokens)` thay cho `NewOrderHandler(repo).Routes()`: gán NotFound/MethodNotAllowed JSON cho cả router; `POST /auth/register`, `POST /auth/login` công khai; 4 route `/orders` nằm trong `r.Group` có `requireAuth(tokens)`. `requireAuth`: tách `Authorization` thành scheme + token (`strings.Cut`), scheme `Bearer` không phân biệt hoa thường, `tokens.Parse` → đặt user id vào context bằng key kiểu riêng `userIDKey{}`; lỗi → `WWW-Authenticate: Bearer` + 401 `UNAUTHORIZED`. Handler đơn lấy `userIDFrom(ctx)` truyền xuống repository. `createOrderRequest` bỏ `user_id` nên gửi `user_id` → 400 nhờ `DisallowUnknownFields`.
- Register: chuẩn hóa email → `net/mail.ParseAddress` + địa chỉ parse ra phải trùng chuỗi + ≤ 254 → password 8..72 byte → bcrypt → `CreateUser` (`ErrEmailTaken` → 409). Response là `repository.User` (hash có `json:"-"`). Login: decode lỗi → 400; email không có → vẫn `CheckPassword(dummyHash, ...)` rồi 401; sai mật khẩu → 401 cùng câu `invalid email or password`; đúng → `{access_token, token_type: "Bearer", expires_in: 900}`.
- Đã kiểm tra: `go test -race -count=1 ./internal/...` xanh (handler 92 subtest PASS). Bao: không token / Basic / `Bearer ` rỗng / token rác / hết hạn / ký bằng secret khác → 401 + `WWW-Authenticate: Bearer` (test kiểm header này với MỌI response: 401 phải có, còn lại không có); B GET/PATCH đơn của A → 404; B list → `[]`; B tạo đơn → `user_id` = 2; `user_id` trong body → 400; register 201 (đúng 3 field, không có `password_hash`, không chứa `$2a$`), email chuẩn hóa, 72 byte OK, 7/73 byte → 400, email sai/có tên hiển thị/rỗng/255 ký tự → 400, trùng (kể cả khác hoa thường) → 409; login đúng → token parse ra user 1, expires_in 900; sai mật khẩu và email không tồn tại → 401 cùng câu lỗi; JSON sai → 400; repo lỗi → 500; `/auth/nope` → 404 JSON, `GET /auth/login` → 405 JSON. `TestLoginThenUseToken` chạy cả luồng register → login → POST /orders. `gofmt`, `go vet ./internal/...` sạch.
- `go test ./...` / `go vet ./...` ở commit NÀY còn lỗi ở `cmd/api` (`undefined: handler.NewOrderHandler`) vì T-304 không được sửa `cmd/**`; sửa ở T-305.
- Khác/thêm so với spec: (1) Bỏ `NewOrderHandler`/`Routes()`, thay bằng một hàm `NewRouter` dựng cả `/auth` lẫn `/orders` để 404/405 JSON áp cho mọi route. (2) `dummyHash` là hằng bcrypt cost 10 viết sẵn (không hash lúc khởi động). (3) Login không validate format email/độ dài mật khẩu: sai gì cũng là 401 `INVALID_CREDENTIALS` (chỉ JSON hỏng mới 400), để không phân biệt được các trường hợp. (4) Route sai method/không tồn tại dưới `/orders` (vd `DELETE /orders`) trả 405/404 mà KHÔNG cần token: không trả dữ liệu gì nên không lộ. (5) Không có test đo thời gian cho `dummyHash` (đo thời gian trong test dễ fail ngẫu nhiên); chỉ kiểm bằng đọc code.
- 3 chỗ dễ sai nhất:
  1. Đặt `WWW-Authenticate` SAU `writeError` → header bị bỏ (đã gửi rồi). Phải đặt trước `WriteHeader`.
  2. Login trả 401 ngay khi email không tồn tại (không chạy bcrypt) → dò được email đã đăng ký qua thời gian phản hồi; hoặc dùng 2 câu lỗi khác nhau cho sai email/sai mật khẩu.
  3. Context key là `string` ("user_id") → package khác có thể đụng key; và để `user_id` trong struct request (dù bỏ qua) thì client vẫn gửi được mà không bị 400.

## T-305 | Stage 3 | assignee: worker-backend | status: review
**Goal**
Package `internal/config` (mục "Cấu hình") có test bằng `t.Setenv`. `cmd/api/main.go`: dùng `config.Load()`, tạo `TokenManager`, nối handler mới, graceful shutdown (mục "Graceful shutdown").
**File được sửa**: `internal/config/**`, `cmd/api/main.go`
**File KHÔNG được sửa**: `internal/handler/**`, `internal/repository/**`, `Makefile`, `.env.example`
**Phụ thuộc**: T-304.
**Done khi**
- Thiếu cả `DATABASE_URL` lẫn `JWT_SECRET` → exit 1, log nêu cả hai biến.
- `JWT_SECRET` ngắn hơn 32 byte → exit 1.
- `kill -TERM <pid>` → log `shutdown complete`, exit 0.
- `make run` + `make smoke` (bản mới của T-306) PASS.
**Review note**:
- Luồng: `config.Load()` đọc `PORT` (mặc định 8080), `DATABASE_URL`, `JWT_SECRET` (≥ 32 byte), gom mọi lỗi bằng `errors.Join`, câu lỗi chỉ nêu tên biến/độ dài, không in giá trị. `main.run()`: Load → `signal.NotifyContext(SIGINT, SIGTERM)` → pool → `NewPostgresRepository` (dùng cho cả orders và users) → `auth.NewTokenManager(cfg.JWTSecret)` → `handler.NewRouter(repo, repo, tokens)` → `ListenAndServe` trong goroutine; `select` chờ lỗi server hoặc tín hiệu → `stop()` → `srv.Shutdown` (context mới, 10s) → đọc `ErrServerClosed` → `pool.Close()` → log `shutdown complete` → exit 0.
- Đã kiểm tra (binary build từ nhánh, PORT=8083, DB dev):
  - Thiếu cả hai biến → exit 1, log: `thiếu biến môi trường DATABASE_URL\nthiếu biến môi trường JWT_SECRET ...` (cả hai trong một lỗi).
  - `JWT_SECRET=short` → exit 1, `JWT_SECRET phải dài ít nhất 32 byte, hiện có 5 byte`.
  - `kill -TERM` khi đang có 1 request login gửi body chậm 2s: log `shutdown signal received` → request đó vẫn nhận 401 đầy đủ sau 2,04s → kết nối MỚI sau SIGTERM bị từ chối (curl exit 7) → log `shutdown complete`, exit 0.
  - `scripts/smoke.sh` bản mới (T-306) chưa có trên main nên chưa chạy `make smoke`. Tự gọi curl theo đúng 12 bước của T-306 (email ngẫu nhiên): register A 201 → register lại 409 `EMAIL_TAKEN` → login sai mật khẩu 401 `INVALID_CREDENTIALS` (email không tồn tại cũng 401 cùng câu) → login 200 (`token_type: Bearer`, `expires_in: 900`) → `GET /orders` không token 401 + `Www-Authenticate: Bearer` → POST đơn 201 (`user_id` từ token; gửi `user_id` → 400 `unknown field`) → GET 200 → list 200 → PATCH paid 200 → PATCH pending 409 → GET 999999999 404 → B GET đơn A 404, B PATCH đơn A 404, B list `[]` → token rác 401 `UNAUTHORIZED`. Đã tắt api.
  - `gofmt -l .` sạch; `go vet ./...` sạch; `go test -race -count=1 ./...` xanh (config, auth, handler, repository); `make test-integration` xanh, `-v` thấy 5 test Postgres PASS, không SKIP.
- PHÁT HIỆN CẦN LEAD QUYẾT: DB dev có 3 đơn cũ `user_id = 1` (Stage 1-2, khi chưa có users). Người ĐĂNG KÝ ĐẦU TIÊN trên DB dev nhận `id = 1` và thấy luôn 3 đơn cũ đó (đã thấy khi chạy thử: list của user A có đơn id 3 trạng thái paid không phải do A tạo). Chỉ là dữ liệu dev, nhưng trên production cùng tình huống là lộ dữ liệu. Không tự xử lý vì spec cấm xóa dữ liệu; hướng sửa nếu cần: migration gán đơn cũ cho một user "legacy" riêng, hoặc cho IDENTITY của users bắt đầu sau `max(orders.user_id)`.
- Làm thêm/khác spec: `shutdownTimeout` là hằng 10s (spec ghi 10s); sau Shutdown đọc lại kênh lỗi để chắc chắn `ListenAndServe` đã trả `ErrServerClosed`; `defer pool.Close()` vẫn giữ cho đường lỗi (Close gọi 2 lần an toàn).
- 3 chỗ dễ sai nhất:
  1. Gọi `srv.Shutdown(ctx)` với chính `ctx` của NotifyContext (đã bị hủy) → Shutdown trả về ngay, không chờ request nào.
  2. Đóng pool trước server → request đang chạy dở lỗi "closed pool" → 500. Thứ tự phải là server trước, DB sau.
  3. Coi `http.ErrServerClosed` là lỗi → tắt bình thường mà exit 1 (Docker/K8s tưởng app crash); hoặc gọi `os.Exit` trong `run()` → bỏ qua mọi `defer`.

## T-306 | Stage 3 | assignee: worker-devops | status: review
**Goal**
- `.env.example`: thêm `JWT_SECRET` với giá trị CHỈ dùng cho dev, dài ≥ 32 byte; chú thích rằng production phải tự sinh (vd `openssl rand -hex 32`).
- `Makefile`: thêm `JWT_SECRET ?=` (cùng giá trị dev) và export biến này.
- `scripts/smoke.sh` viết lại cho luồng có đăng nhập. Email dùng hậu tố ngẫu nhiên (`$(date +%s)-$RANDOM`) để chạy nhiều lần không trùng. Các bước:
  1. register A → 201
  2. register A lần nữa → 409 `EMAIL_TAKEN`
  3. login sai mật khẩu → 401 `INVALID_CREDENTIALS`
  4. login A → 200, lấy token
  5. `GET /orders` không token → 401 `UNAUTHORIZED`
  6. POST đơn (không có `user_id`) → 201
  7. GET đơn theo id → 200
  8. list → 200
  9. PATCH sang paid → 200
  10. PATCH sang pending → 409
  11. GET id 999999999 → 404
  12. register + login B; B GET đơn của A → 404
- README: cập nhật ví dụ curl (register, login, gọi kèm `Authorization`).
**File được sửa**: `.env.example`, `Makefile`, `scripts/smoke.sh`, `README.md`
**File KHÔNG được sửa**: `internal/**`, `cmd/**`, `migrations/**`, `go.mod`
**Phụ thuộc**: viết theo spec được ngay; chạy thật cần T-305 đã merge.
**Done khi**: `bash -n` qua; sau khi backend merge thì `make smoke` PASS 2 lần liên tiếp.
**Review note**:
- Luồng chạy: `make run` (Makefile export `JWT_SECRET` dev 46 byte, `.env` có thì `.env`/shell được ưu tiên) → `make smoke`: register A → 409 trùng → login sai 401 → login A lấy token → `/orders` không token 401 + `WWW-Authenticate` → tạo/xem/list/PATCH đơn kèm `Authorization: Bearer` → 404 id lạ → register + login B, B xem đơn A → 404. Email `smoke-{a,b}-$(date +%s)-$RANDOM@example.com`, body JSON tạo bằng `jq -n --arg`.
- Thêm ngoài danh sách bước (vẫn trong spec "API mới"): bước 1 kiểm tra không có `password_hash`; bước 4 kiểm tra `token_type == "Bearer"`, `expires_in == 900`; bước 6 kiểm tra `user_id` = id của A; bước 8 kiểm tra list của A có ĐÚNG 1 đơn (thấy đơn người khác là lọc user hỏng).
- Đã kiểm tra:
  - `bash -n scripts/smoke.sh`: qua.
  - `BASE_URL=http://localhost:1 bash scripts/smoke.sh` → `FAIL [1. POST /auth/register A → 201]: không gọi được ...`, exit 1.
  - `make -n smoke` → `bash scripts/smoke.sh`. `make -pn run` có `JWT_SECRET = dev-only-...`; đặt `JWT_SECRET` ở shell thì shell thắng. Chạy target tạm (file ngoài repo) in env của lệnh con: `JWT_SECRET` có (46 byte), `TEST_DATABASE_URL` KHÔNG có (giữ quyết định cũ).
  - Server giả theo spec (Go, file trong scratchpad /tmp, không commit, cổng 8084): `make smoke` PASS 12/12 hai lần liên tiếp. Hai bản server cố ý sai: bỏ lọc user → FAIL bước 12 (nhận 200); bỏ header `WWW-Authenticate` → FAIL bước 5. Smoke bắt được lỗi thật, không chỉ "xanh".
  - `gofmt -l .` rỗng; `go vet ./...` sạch; `go test ./...` xanh (chưa có code Stage 3 của backend).
  - CHƯA kiểm được: chạy với api thật (chờ T-305 merge), "`make smoke` PASS 2 lần" trên api thật.
- 3 chỗ dễ sai nhất:
  1. Lấy token kiểu `TOKEN=$(login ...)`: hàm chạy trong subshell, dòng `FAIL [...]` bị nuốt vào biến, người chạy chỉ thấy script dừng im lặng. Vì vậy `login` chỉ kiểm tra rồi để body trong file, người gọi tự `jq -r .access_token`.
  2. `.env` dạng KEY=VALUE được Makefile đọc nguyên văn: bọc `JWT_SECRET` trong dấu nháy thì dấu nháy thành một phần secret (token ký bằng make khác token ký bằng shell). Thêm nữa: `.env` cũ (copy trước Stage 3) không có `JWT_SECRET` nên Makefile dùng giá trị mặc định; chạy `go run` trực tiếp không qua make thì api không khởi động.
  3. Email cố định trong smoke: lần chạy thứ hai bước 1 trả 409 thay vì 201, smoke đỏ dù server đúng. Tương tự, bước 8 chỉ đúng "đúng 1 đơn" vì A là user mới tạo trong lần chạy này.

---

# Stage 4 — Redis: cache và rate limit

Thiết kế chung cho Stage 4 (lead quyết, worker làm theo):

**Thư viện mới**: `github.com/redis/go-redis/v9` (CLAUDE.md có ghi go-redis). Chạy `go get` với `GOTOOLCHAIN=local` và chọn bản hỗ trợ Go 1.24. KHÔNG dùng miniredis hay testcontainers: test chạy với Redis thật trong docker-compose.

**Hạ tầng**
- Service `redis` trong docker-compose: image `redis:7-alpine`, cổng chỉ bind `127.0.0.1:${REDIS_PORT:-6379}`, healthcheck `redis-cli ping`.
- Tắt lưu xuống đĩa: `--save "" --appendonly no`. Đây là cache, mất khi khởi động lại cũng không sao. Không cần volume.
- Biến môi trường:
  - `REDIS_URL` (bắt buộc cho api), dev là `redis://localhost:6379/0`.
  - `TEST_REDIS_URL` (test tích hợp), dev là `redis://localhost:6379/1`. Không có thì test Redis `t.Skip`.
  - Dev và test dùng hai DB số khác nhau của Redis.

**Cache-aside cho `GET /orders/{id}`** (cache-aside: app tự đọc cache trước; không có thì đọc DB rồi ghi vào cache)
- Package `internal/cache`, kiểu `CachedOrderRepository` BỌC một `repository.OrderRepository` và cài lại đúng interface đó (decorator). Handler không biết có cache.
- Key: `<prefix>order:<id>`. Prefix truyền vào constructor (production `order-service:`; test dùng prefix ngẫu nhiên để không đụng nhau và không cần xóa cả DB).
- Value: JSON của `repository.Order`. TTL 60s.
- `GetByID(userID, id)`:
  1. Đọc cache.
  2. Có (hit) → nếu `order.UserID != userID` thì trả `ErrNotFound` (giữ đúng phân quyền Stage 3), ngược lại trả đơn.
  3. Không có (miss) → gọi repo bên trong → thành công thì ghi cache.
  - KHÔNG cache kết quả `ErrNotFound`.
- `UpdateStatus`: gọi repo bên trong; thành công thì XÓA key (`DEL`). Không ghi giá trị mới vào cache.
- `Create`, `List`: đi thẳng xuống repo bên trong, không cache (list đổi liên tục, cache dễ cũ).
- Redis lỗi (tắt, timeout): KHÔNG làm hỏng API. Đọc lỗi → log warn rồi đọc DB. Ghi/xóa lỗi → log, vẫn trả kết quả thành công. TTL 60s giới hạn thời gian dữ liệu có thể cũ.
- Chú thích PHẢI giải thích:
  - Vì sao xóa key chứ không ghi đè: hai request cập nhật song song có thể ghi đè giá trị cũ lên giá trị mới.
  - Race còn lại của cache-aside: request A đọc DB ra giá trị cũ → B cập nhật DB và xóa key → A ghi giá trị cũ vào cache. TTL là giới hạn trên của khoảng cũ này.

**Rate limit `POST /auth/login`**
- Package `internal/ratelimit`, `Limiter` dùng Redis, kiểu fixed window (đếm số request trong từng khung 60s cố định):
  - key `<prefix>ratelimit:login:<ip>:<số thứ tự cửa sổ>`, với số thứ tự = unix time / 60.
  - `INCR`, rồi `EXPIRE` 60s, gửi chung trong MỘT pipeline (`TxPipelined`).
  - Hàm `Allow(ctx, key string) (allowed bool, retryAfter time.Duration, err error)`.
- Giới hạn 10 lần/phút/IP, tính MỌI lần gọi login (đúng hay sai đều tính).
- Vượt → 429, code `RATE_LIMITED`, header `Retry-After` = số giây còn lại của cửa sổ (≥ 1).
- IP lấy từ `r.RemoteAddr` (dùng `net.SplitHostPort`). KHÔNG tin `X-Forwarded-For`: client tự đặt header này được, nên mỗi request giả một IP là vượt giới hạn. Ở Stage 8, khi đứng sau reverse proxy tin cậy, mới xử lý.
- Redis lỗi → cho qua (fail-open), log error. Chọn ưu tiên đăng nhập được hơn là chặn tất cả khi Redis sập. Ghi rõ đánh đổi này trong chú thích.
- Middleware trong `internal/handler` (để dùng `writeError`). Handler phụ thuộc một interface nhỏ khai báo NGAY trong package handler (`type loginLimiter interface { Allow(...) }`), để test handler dùng được bản giả mà không cần Redis.
- Fixed window cho phép tối đa 2× giới hạn quanh ranh giới hai cửa sổ (10 request cuối phút này + 10 đầu phút sau). Đánh dấu `ponytail:` kèm hướng nâng cấp (sliding window).

**Cấu hình và main**
- `config.Load` thêm `REDIS_URL` (bắt buộc), parse bằng `redis.ParseURL`.
- main.go: tạo client, `Ping` với timeout 5s (lỗi → exit 1), bọc repo bằng `CachedOrderRepository`, tạo limiter.
- Thứ tự đóng khi shutdown: HTTP server → Redis → Postgres.
- KHÔNG log `REDIS_URL` (có thể chứa mật khẩu).

**Phân vùng file Stage 4**
- worker-backend: `internal/`, `cmd/`, `go.mod`, `go.sum`
- worker-devops: `docker-compose.yml`, `.env.example`, `Makefile`, `scripts/`, `README.md`

## T-401 | Stage 4 | assignee: worker-backend | status: review
**Goal**
`internal/cache`: `CachedOrderRepository` theo mục "Cache-aside".
Test với Redis thật (`TEST_REDIS_URL`, không có thì Skip), repo bên trong là `MemoryRepository`. Các case:
- Lần GET thứ hai lấy từ cache: repo bên trong được bọc thêm một bộ đếm số lần gọi.
- User khác đọc đơn đang có trong cache → `ErrNotFound`.
- `UpdateStatus` xóa key, GET sau đó ra trạng thái mới.
- `ErrNotFound` không bị cache.
- Redis tắt: client trỏ tới cổng không có ai nghe → API vẫn trả đúng dữ liệu từ repo bên trong.
- Key có TTL > 0 và ≤ 60s.
**File được sửa**: `internal/cache/**`, `go.mod`, `go.sum`
**File KHÔNG được sửa**: `internal/repository/**`, `internal/handler/**`, `cmd/**`
**Done khi**: `go test -race ./...` xanh (không có Redis thì Skip); `make test-integration` xanh và test cache không SKIP.
**Review note**:
- Thư viện: `github.com/redis/go-redis/v9 v9.22.0` = bản mới nhất có `go 1.24` trong go.mod (v9.23+ đòi Go 1.26). pgx, x/crypto giữ nguyên.
- Luồng: `GetByID` → `GET <prefix>order:<id>` → hit: so `UserID` (khác → ErrNotFound) → trả; miss (`redis.Nil`) hoặc Redis lỗi → repo bên trong → OK thì `SET ... EX 60`. `UpdateStatus` → repo bên trong → OK thì `DEL`. `Create`/`List` đi thẳng. Giá trị JSON hỏng → coi như miss, log warn.
- Đã kiểm tra: 6 test trong `internal/cache/order_test.go` với Redis thật (container tạm cổng 56379, DB 1, prefix ngẫu nhiên, không FLUSHDB) đều PASS: hit lần 2 (repo đếm 1 lần), user khác → ErrNotFound qua cache, DEL sau UpdateStatus + GET ra `paid`, ErrNotFound không cache (cả id không có và đơn của user khác), TTL trong (0, 60s]. `TestRedisDown` (127.0.0.1:1) không cần biến môi trường nên luôn chạy: GET/PATCH/List vẫn đúng. gofmt, go vet sạch.
- 3 chỗ dễ sai nhất: (1) quên so `UserID` khi hit → user B đọc được đơn của A đang nằm trong cache (test không có cache vẫn xanh nên rất dễ lọt); (2) cache `ErrNotFound` hoặc xóa key TRƯỚC khi ghi DB; (3) coi `redis.Nil` là lỗi → log rác mỗi lần miss.

## T-402 | Stage 4 | assignee: worker-backend | status: review
**Goal**
Rate limit + nối Redis vào api. Gộp làm MỘT task để commit nào cũng build được (bài học Stage 3: đổi chữ ký `NewRouter` thì `main.go` phải đổi cùng commit).
- `internal/ratelimit` theo mục "Rate limit", có test với Redis thật:
  - 10 lần đầu được phép, lần 11 bị chặn và có `retryAfter`.
  - IP khác không bị ảnh hưởng.
  - Key có TTL.
  - Redis tắt → trả lỗi.
- Middleware cho `POST /auth/login` trong `internal/handler`, thêm hằng `RATE_LIMITED`. Test handler dùng limiter giả:
  - Vượt giới hạn → 429 + `Retry-After` + body `{error, code}`.
  - Limiter trả lỗi → vẫn cho login (fail-open).
- `internal/config` thêm `REDIS_URL`; `cmd/api/main.go` nối Redis theo mục "Cấu hình và main" (bọc repo bằng `CachedOrderRepository`, tạo limiter, thứ tự đóng).
**File được sửa**: `internal/ratelimit/**`, `internal/handler/**`, `internal/config/**`, `cmd/api/main.go`, `go.mod`, `go.sum`
**File KHÔNG được sửa**: `internal/repository/**`, `internal/cache/**` (của T-401), `Makefile`, `docker-compose.yml`
**Phụ thuộc**: T-401; chạy thật cần Redis. Trước khi T-403 merge, dùng container tạm `docker run --rm` (xem prompt).
**Done khi**
- `go test -race ./...` xanh; `make test-integration` (truyền thêm `TEST_REDIS_URL`) xanh, test cache và ratelimit không SKIP.
- Thiếu `REDIS_URL` → exit 1; Redis không trả lời → exit 1 sau ≤ 5s.
- Login sai 11 lần liên tiếp → lần thứ 11 trả 429 kèm `Retry-After`.
- `redis-cli` thấy key `order-service:order:<id>` sau khi GET, mất sau khi PATCH.
**Review note**:
- Luồng login: `POST /auth/login` → `rateLimitLogin` lấy IP từ `RemoteAddr` (`SplitHostPort`) → `Limiter.Allow("login:<ip>")` = `MULTI INCR + EXPIRE 60 EXEC` trên key `order-service:ratelimit:login:<ip>:<unix/60>` → count > 10 → 429 `RATE_LIMITED` + `Retry-After` (làm tròn lên, ≥ 1); Redis lỗi → log error, cho qua. main: config (REDIS_URL bắt buộc) → Postgres → Redis Ping 5s → `CachedOrderRepository(repo)` + limiter → `NewRouter(orders, users, tokens, limiter)`; tắt: HTTP → Redis → Postgres.
- Đã kiểm tra (Redis container tạm cổng 56379, api PORT=8083): gofmt, go vet sạch; `go test -race -count=1 ./...` xanh (không biến môi trường thì Skip); test tích hợp (TEST_DATABASE_URL + TEST_REDIS_URL, `-v`) xanh, cache/ratelimit/Postgres không SKIP. `BASE_URL=http://localhost:8083 make smoke` PASS (smoke bản Stage 3). Sau GET thấy `order-service:order:12` (TTL 60), sau PATCH key mất, GET lại ra `paid`. Login sai 11 lần đầu phút mới: 10 lần 401, lần 11 → 429 `Retry-After: 56`; thêm `X-Forwarded-For` giả vẫn 429. `docker pause` Redis → login vẫn chạy (401, 0,55s, log `fail-open`). SIGTERM → `shutdown complete`. Thiếu REDIS_URL → exit 1. REDIS_URL=10.255.255.1 → exit 1 sau ~1s; mật khẩu trong URL không xuất hiện trong log.
- Làm thêm ngoài spec: (1) main đặt timeout Redis ngắn (dial 1s, dial 1 lần, đọc/ghi 500ms, không retry lệnh): mặc định go-redis (dial 5s × 5 lần × 4 lượt retry) khi Redis treo làm request chờ quá `writeTimeout` → fail-open vô nghĩa. (2) `config` KHÔNG bọc lỗi `redis.ParseURL`: lỗi của net/url in nguyên URL kèm mật khẩu (đã thử), nên chỉ báo câu chung + dạng đúng; có test kiểm mật khẩu không lộ. (3) `NewRouter` thêm tham số `limiter` (test truyền `allowAll`).
- 3 chỗ dễ sai nhất: (1) INCR và EXPIRE không cùng transaction → key mất TTL, IP bị chặn vĩnh viễn; (2) lấy IP từ `X-Forwarded-For` hoặc dùng `middleware.RealIP` / để nguyên port trong key → giới hạn bị qua mặt; (3) đặt `Retry-After` SAU `writeError` (header đã gửi, mất header).

## T-403 | Stage 4 | assignee: worker-devops | status: review
**Goal**
- docker-compose: thêm service `redis` theo mục "Hạ tầng".
- `.env.example`: thêm `REDIS_PORT`, `REDIS_URL`, `TEST_REDIS_URL`.
- Makefile:
  - `REDIS_URL ?=` và export.
  - `test-integration` truyền thêm `TEST_REDIS_URL` (vẫn KHÔNG export biến này ra ngoài).
  - target `redis-cli` (mở redis-cli trong container).
  - `db-up` đợi cả hai service healthy.
- `scripts/smoke.sh`: thêm bước "GET đơn sau khi PATCH sang paid → status `paid`" (kiểm tra cache được xóa đúng). KHÔNG thêm bước làm cạn rate limit: chạy smoke 2 lần trong một phút sẽ tự chặn chính nó.
- README: thêm Redis vào yêu cầu/cách chạy; mục "Quyết định thiết kế" thêm cache-aside (xóa key khi cập nhật, TTL 60s) và rate limit (fixed window, không tin `X-Forwarded-For`).
**File được sửa**: `docker-compose.yml`, `.env.example`, `Makefile`, `scripts/smoke.sh`, `README.md`
**File KHÔNG được sửa**: `internal/**`, `cmd/**`, `go.mod`
**Done khi**: `docker compose up -d --wait` thấy postgres + redis healthy; `make redis-cli` chạy được; sau khi backend merge thì `make smoke` PASS 2 lần liên tiếp.
**Review note**:
- Luồng chạy: `make db-up` (= `docker compose up -d --wait`) bật Postgres + Redis, đợi cả hai healthy → `make run` (đọc `REDIS_URL` đã export) → `make smoke`. `make test-integration` truyền `TEST_DATABASE_URL` + `TEST_REDIS_URL` (DB số 1) chỉ cho lệnh `go test`; hai biến test KHÔNG export nên `make test` vẫn skip test tích hợp.
- Đã kiểm tra (trong worktree os-devops, DB dùng chung, không chạy lệnh xóa dữ liệu):
  - `docker compose config -q` OK. `up -d --wait --dry-run` trước: postgres chỉ "Running" (không tạo lại), chỉ tạo mới redis. Chạy thật: postgres vẫn là container cũ (CREATED 22 phút trước), redis mới; `docker compose ps` cả hai `healthy`, redis bind `127.0.0.1:6379`.
  - `echo PING | make -s redis-cli` → `PONG`; `CONFIG GET save` → rỗng, `CONFIG GET appendonly` → `no`.
  - `make -n test-integration` có `TEST_REDIS_URL="redis://localhost:6379/1"`; `make -n test` vẫn là `go test ./...`.
  - `bash -n scripts/smoke.sh` OK. Build api Stage 3 (bản trên main, chưa có Redis), chạy `PORT=8084` + `BASE_URL=http://localhost:8084 make smoke`: 13/13 OK, PASS 2 lần liên tiếp; api tắt sạch (`shutdown complete`, exit 0).
  - `gofmt -l .` sạch; `go vet ./...` sạch; `go test ./...` xanh (`GOTOOLCHAIN=local`).
  - CHƯA kiểm: `make smoke` với api có Redis (chờ T-402 merge). Không chạy `make test-integration` (worker-backend đang dùng DB test).
- 3 chỗ dễ sai nhất:
  1. `--save ""` trong compose: dạng chuỗi (`command: redis-server --save ""`) dễ bị tách sai dấu nháy, nên dùng dạng mảng (`["redis-server", "--save", "", ...]`); đã kiểm bằng `CONFIG GET save` trả rỗng. Lưu ý: image `redis:7-alpine` tự khai báo `VOLUME /data` nên Docker vẫn tạo một anonymous volume (rỗng, vì không lưu gì); compose không khai báo volume nào. Muốn bỏ hẳn thì thêm `tmpfs: /data`.
  2. Bước 10 smoke chỉ bắt được lỗi "PATCH quên xóa cache" vì bước 7 đã GET đơn đó (đưa bản `pending` vào cache) TRƯỚC khi PATCH. Đổi thứ tự hoặc bỏ bước 7 thì bước 10 luôn qua dù cache sai.
  3. Rate limit 10 lần/phút/IP: mỗi lần smoke gọi login 3 lần → chạy liền 4 lần trong một phút sẽ bị 429 ở bước 3/4 (không phải lỗi code). Done khi "PASS 2 lần liên tiếp" vẫn an toàn. Thêm `redis-cli` dùng `exec -T` (để nhận lệnh qua stdin); gõ tay vẫn được, chỉ mất gợi ý lệnh của chế độ tương tác.

---

# Stage 5 — Docker hoá toàn bộ

Thiết kế chung cho Stage 5 (lead quyết, worker làm theo):

**Phạm vi**
- Compose chạy: `postgres`, `redis`, `migrate` (chạy migration một lần rồi thoát), `api`.
- CHƯA có `rabbitmq` và container `worker`: `cmd/worker` hiện chỉ in log rồi thoát, chạy trong container với `restart` sẽ lặp vô hạn. Cả hai thêm ở Stage 6.

**Dockerfile (multi-stage, chỉ build api)**
- Stage build: `golang:1.24-alpine`.
  - `COPY go.mod go.sum` → `go mod download` TRƯỚC, rồi mới `COPY . .`. Vì sao: Docker cache theo từng lớp; sửa code mà không đổi dependency thì không phải tải lại module.
  - Build bằng `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api`.
- Stage chạy: `gcr.io/distroless/static-debian12:nonroot`. Image chỉ có binary (không shell, không package manager), chạy bằng user không phải root (uid 65532).
  - `EXPOSE 8080`.
  - `ENTRYPOINT ["/api"]`.
- `.dockerignore`: `.git`, `.env`, `bin/`, `*.out`, `coverage*`, `.idea/`, `.vscode/`. `.env` KHÔNG được lọt vào image.

**Healthcheck của api**
- distroless không có `curl`/`wget`/shell, nên healthcheck chạy chính binary: `["CMD", "/api", "-healthcheck"]`.
- `GET /healthz`: không cần token, không bị rate limit.
  - Ping Postgres (timeout 1s). Được → 200 `{"status":"ok"}`. Lỗi → 503 `{"error":"database unavailable","code":"UNAVAILABLE"}`.
  - KHÔNG kiểm Redis. Api vẫn chạy khi Redis sập (fail-open, Stage 4); nếu healthz kiểm Redis thì Redis sập sẽ đánh dấu api unhealthy, dù api vẫn phục vụ được.
- `api -healthcheck`: GET `http://127.0.0.1:$PORT/healthz` với timeout 2s; 200 thì exit 0, khác thì exit 1. Chế độ này KHÔNG đọc `DATABASE_URL`/`JWT_SECRET`, nên phải rẽ nhánh trước `config.Load`.

**Migration khi khởi động**
- Service `migrate`:
  - image `migrate/migrate` GHIM phiên bản (vd `v4.18.3`, worker kiểm tra tag có thật).
  - mount `./migrations:/migrations:ro`.
  - `command: ["-path", "/migrations", "-database", "<URL tới postgres:5432>", "up"]`.
  - `depends_on: postgres: condition: service_healthy`.
  - `restart: "no"`.
- `api`: `depends_on` gồm `migrate: condition: service_completed_successfully` và `redis: condition: service_healthy`.
- Migration lỗi → api KHÔNG khởi động. Đây là điều mong muốn: code mới chạy trên schema cũ còn tệ hơn.

**Service api**
- `build: .`, `image: order-service-api:dev`, `restart: unless-stopped`.
- Cổng chỉ bind `127.0.0.1:${API_PORT:-8080}:8080`. Máy dev đang có tiến trình khác chiếm 8080, nên kiểm tra với `API_PORT=8082` và `BASE_URL=http://localhost:8082`.
- Biến môi trường:
  - `PORT=8080`
  - `DATABASE_URL`: host `postgres`, KHÔNG phải `localhost`. Trong container, `localhost` là chính container đó.
  - `REDIS_URL`: host `redis`.
  - `JWT_SECRET: ${JWT_SECRET:?...}`: thiếu thì compose báo lỗi ngay, không có giá trị mặc định trong compose.
- Healthcheck như trên: `interval` 5s, `timeout` 3s, `retries` 10, `start_period` 5s.

**Không đổi**
- `make run` (api chạy trên máy) vẫn dùng được song song.
- `name: order-service` giữ nguyên. Volume `pgdata` dùng tiếp: KHÔNG `down -v`.

**Phân vùng file Stage 5**
- worker-backend: `internal/handler/**`, `cmd/api/main.go`
- worker-devops: `Dockerfile`, `.dockerignore`, `docker-compose.yml`, `.env.example`, `Makefile`, `README.md`, `scripts/`

## T-501 | Stage 5 | assignee: worker-backend | status: review
**Goal**
- `GET /healthz` theo mục "Healthcheck của api". Handler phụ thuộc một interface nhỏ khai báo trong package handler (`type pinger interface { Ping(context.Context) error }`); `*pgxpool.Pool` thỏa interface này.
- Cờ `-healthcheck` trong `cmd/api/main.go` (dùng `flag` của thư viện chuẩn).
- Test handler: ping được → 200; ping lỗi → 503 + body `{error, code}`; không cần token; không bị rate limit.
**File được sửa**: `internal/handler/**`, `cmd/api/main.go`
**File KHÔNG được sửa**: `internal/repository/**`, `internal/cache/**`, `internal/ratelimit/**`, `internal/config/**`, `Dockerfile`, `docker-compose.yml`, `Makefile`
**Done khi**
- `go test -race ./...` xanh.
- Chạy api trên máy: `curl /healthz` → 200.
- `api -healthcheck` exit 0 khi api chạy, exit 1 khi api tắt.
- Mỗi commit build được.
**Review note**:
- Luồng: Docker gọi `/api -healthcheck` → `main` thấy cờ, rẽ nhánh TRƯỚC `config.Load` → `checkHealth` GET `http://127.0.0.1:$PORT/healthz` (timeout 2s) → router: `GET /healthz` nằm ngoài nhóm `requireAuth`, không gắn `rateLimitLogin` → `healthz(db)` Ping Postgres (timeout 1s) → 200 `{"status":"ok"}` hoặc 503 `{"error":"database unavailable","code":"UNAVAILABLE"}` → 200 thì exit 0, khác thì in lý do ra stderr, exit 1.
- File: `internal/handler/health.go` (interface `pinger` + handler), `health_test.go`, `respond.go` (+`codeUnavailable`), `order.go` (`NewRouter` thêm tham số `db pinger`, các test truyền `okDB`), `cmd/api/main.go` (cờ `-healthcheck`, truyền `pool`).
- Đã kiểm: `gofmt -l .` sạch; `go vet ./...` sạch; `go test -race -count=1 ./...` xanh; `make test-integration` xanh. Api PORT=8083: `curl -i /healthz` → 200 `{"status":"ok"}`; `PORT=8083 ./api -healthcheck` → exit 0 (cả khi `env -i`, không có DATABASE_URL/JWT_SECRET); `make smoke` PASS 13/13; `POST /healthz` → 405 JSON; tắt api → `-healthcheck` in `connection refused`, exit 1.
- Test: ping được → 200; ping lỗi → 503 + body đúng (không lộ lỗi driver); Ping có deadline; gọi không token với limiter TỪ CHỐI mọi request vẫn ra 200/503 (không 401/429).
- Khác spec: không tắt log của `middleware.Logger` cho `/healthz` (mỗi 5s một dòng). Muốn tắt phải tách route khỏi router có Logger, thêm code cho việc không bắt buộc. Handler không tự log lỗi khi DB sập (tránh lặp dòng mỗi 5s).
- 3 chỗ dễ sai nhất:
  1. Gọi `config.Load` trước khi xét `-healthcheck` → trong container healthcheck chạy không có biến bắt buộc → exit 1 mãi, api bị coi là unhealthy.
  2. Đặt `/healthz` trong nhóm `requireAuth` hoặc sau rate limit → 401/429; hoặc kiểm Redis → Redis sập làm api unhealthy dù vẫn phục vụ được (fail-open).
  3. Ping không có timeout (hoặc timeout ≥ 2s của client) → DB treo thì healthcheck bị cắt bởi timeout thay vì nhận 503 rõ ràng.

## T-502 | Stage 5 | assignee: worker-devops | status: done
**Goal**
- `Dockerfile`, `.dockerignore` theo mục "Dockerfile". Chú thích tiếng Việt giải thích từng lớp.
- `docker-compose.yml`: thêm `migrate` và `api` theo các mục trên. Giữ nguyên `postgres`, `redis` (KHÔNG đổi cấu hình làm container cũ bị tạo lại vô cớ).
- `.env.example`: thêm `API_PORT`.
- Makefile:
  - `docker-build` (`docker compose build api`)
  - `up` (`docker compose up -d --build --wait`)
  - `down` (`docker compose down`, GIỮ volume)
  - `logs` (`docker compose logs -f api`)
  - Không có target nào dùng `-v`.
- README: mục "Chạy bằng Docker": `cp .env.example .env` → `make up` → `BASE_URL=http://localhost:$API_PORT make smoke`. Mục "Quyết định thiết kế" thêm: multi-stage + distroless + non-root; migration chạy bằng service riêng.
**File được sửa**: `Dockerfile`, `.dockerignore`, `docker-compose.yml`, `.env.example`, `Makefile`, `README.md`
**File KHÔNG được sửa**: `internal/**`, `cmd/**`, `go.mod`, `migrations/**`
**Phụ thuộc**: healthcheck cần T-501. Viết trước được; kiểm tra đầy đủ sau khi `git merge main` có T-501.
**Done khi**
- `docker compose build` qua.
- `docker image ls order-service-api:dev` dưới 30MB.
- `docker run --rm --entrypoint "" order-service-api:dev id` lỗi (không có shell/id: chứng minh distroless).
- `docker inspect` thấy `User` là `nonroot` hoặc `65532`.
- `API_PORT=8082 docker compose up -d --wait` → postgres, redis, api healthy; migrate `Exited (0)`.
- `BASE_URL=http://localhost:8082 make smoke` PASS 2 lần.
- `.env` không có trong image (`docker run --rm --entrypoint /api order-service-api:dev -h` không cần; kiểm bằng `docker save` hoặc `docker history` rằng không COPY `.env`).
**Review note** (worker-devops, lượt 1: viết xong, CHƯA kiểm phần cần T-501):
- Đã kiểm:
  - `docker compose config -q` OK; thiếu `JWT_SECRET` → compose báo lỗi ngay (exit 15).
  - `docker compose build api` qua; image `order-service-api:dev` 14.8MB (binary 12.7MB).
  - `docker run --rm --entrypoint "" order-service-api:dev id` lỗi `executable file not found` (không có shell/id).
  - `docker inspect` → `User=65532`, `Entrypoint=[/api]`.
  - `.env` không có trong image: `docker history` không có lệnh nào nhắc `.env`; `docker export` chỉ thấy file `api` của ta.
  - `docker compose run --rm --no-deps migrate` 2 lần → `no change`, exit 0 (DB ở version 2).
  - gofmt sạch; `go vet`, `go test ./...` xanh; `make -n docker-build up down logs` đúng lệnh, không target nào dùng `-v`.
- Tag migrate: `migrate/migrate:v4.19.1` (đã `docker pull` thành công; bản mới nhất có trong v4.19.x).
- Lưu ý cho lead: config-hash của postgres khác nhau giữa các worktree vì bind mount `./scripts/db-init` là đường dẫn tuyệt đối theo worktree (có sẵn từ trước, không do T-502). Container hiện tại tạo từ `/home/zit/order-service`. Chạy `up`/`run` (không `--no-deps`) từ os-devops/os-backend sẽ TẠO LẠI container postgres (dữ liệu vẫn còn vì volume giữ nguyên, nhưng gián đoạn worker khác). Vì vậy migrate kiểm bằng `--no-deps`; `up --wait` nên chạy từ worktree `order-service` sau khi merge.
- `.env` của worktree os-devops (bản cũ, không commit) thiếu `JWT_SECRET`/`REDIS_URL`; kiểm tra bằng `export JWT_SECRET=...`.
- Chưa kiểm (chờ T-501): `API_PORT=8082 docker compose up -d --wait` (api healthy, migrate Exited 0), `make smoke` 2 lần.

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

## Review T-201 + T-202 (worker-devops, commit 824c5ec) — APPROVE, MERGE ĐƯỢC

Kiểm tra trong compose project tạm `osreview`, cổng 55499 (`COMPOSE_PROJECT_NAME` ghi đè `name:`), để không đụng DB thật `order-service` đang chạy. Project tạm đã xóa sau khi kiểm tra.

**T-201: Done khi ĐẠT**
- `docker compose up -d --wait` → healthy sau ~3s. Ngay sau `--wait`, kết nối TCP từ máy vào được (migrate báo `no migration`, không phải `connection refused`).
- `\l` thấy `orders` và `orders_test`.
- Tạo bảng + 1 dòng → `down` → `up` → dòng vẫn còn. `down -v` xóa sạch.
- Cổng chỉ bind `127.0.0.1`; dùng `$$` trong healthcheck; script init mount `:ro`. Chú thích về "init chỉ chạy lần đầu" đúng.
- Thử bật DB trống và theo dõi: lúc đang khởi tạo, healthcheck báo `starting` và TCP bị từ chối; chỉ chuyển `healthy` khi TCP đã nhận kết nối. Không thấy race.

**T-202: ĐẠT phần kiểm được; phần migrate chờ T-203**
- `make db-psql` (gửi lệnh qua stdin) chạy được, vào đúng DB `orders`.
- `make -n migrate-up migrate-test test-integration sqlc` in đúng lệnh; `make migrate-create` thiếu `name` → dừng với thông báo rõ.
- `make test` không có `TEST_DATABASE_URL` trong môi trường → test tích hợp sẽ skip đúng ý.
- Còn lại: `make migrate-up && make migrate-down && make migrate-up` kiểm khi T-203 merge (ghi vào review T-203).

**`name: order-service`: CHẤP NHẬN.** Giải quyết đúng vấn đề: 3 worktree có tên thư mục khác nhau, nếu không đặt tên thì mỗi nơi tạo một container và tranh nhau cổng 5432. Hệ quả cần nhớ (quy tắc cho mọi worker):
- DB dùng chung cho cả 3 worktree: `make db-down`/`make db-reset` ở bất kỳ đâu đều ảnh hưởng tất cả. `db-reset` (xóa dữ liệu) phải hỏi Việt trước.
- `make test-integration` TRUNCATE `orders_test`: KHÔNG chạy cùng lúc từ hai worktree, nếu không test sẽ fail ngẫu nhiên.
- Stage sau, khi một nhánh có thêm service (Redis...) mà nhánh khác chưa có, `up` từ nhánh cũ sẽ cảnh báo "orphan containers". Đó chỉ là cảnh báo, KHÔNG thêm `--remove-orphans` (sẽ xóa service của nhánh kia).

**Không export `TEST_DATABASE_URL`: CHẤP NHẬN.** Lý do đúng: `make test` phải chạy được khi không có Docker; chỉ `test-integration` truyền biến này.

**Góp ý không chặn merge** (làm khi có task chạm vào Makefile/compose):
- `DATABASE_URL ?=` đang ghi cứng `5432`. Đổi `POSTGRES_PORT` mà quên sửa URL thì api kết nối sai cổng. Nếu ghép từ biến (`postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable`) thì chỉ cần sửa một chỗ.
- Healthcheck có thể thêm `-h 127.0.0.1` để chắc chắn chỉ báo healthy khi Postgres nhận kết nối TCP. Lần kiểm tra này không gặp lỗi, nên chỉ là phòng xa.

## Review Stage 2: T-201, T-202 (worker-devops, 824c5ec) + T-203..T-206 (worker-backend, 24026f1..371287f) — APPROVE, MERGE ĐƯỢC

Kiểm tra trên bản gộp `main` + `worker-devops` + `worker-backend`, compose project riêng `osreview` (cổng 55499) để không đụng DB dùng chung; đã `down -v` project tạm sau khi xong.
- Merge không xung đột. `gofmt -l .` sạch; `go vet ./...` sạch; `go test -race ./...` (không có DB) xanh, test Postgres SKIP đúng ý.
- `sqlc generate` chạy lại không đổi file nào trong `internal/db`.
- `docker compose up -d --wait` healthy; `make migrate-up` → `migrate-down` → `migrate-up` chạy không lỗi (phần còn lại của T-202 giờ đã ĐẠT).
- `make test-integration` xanh; `-v` thấy `TestPostgresRepository`, `TestPostgresConcurrentUpdateStatus`, `TestPostgresCreateRollback` đều PASS, không SKIP.
- `make run` (Postgres) + `make smoke`: PASS, chạy 2 lần liên tiếp đều PASS. Tắt api rồi bật lại: `GET /orders/{id}` vẫn 200 (dữ liệu nằm trong DB). Items giữ đúng thứ tự gửi lên; list `[3,2,1]`; offset `MaxInt64` → `[]`.
- Khởi động lỗi: thiếu `DATABASE_URL` → exit 1. DB không trả lời (IP không tồn tại) → exit 1 sau đúng 5s, không treo. URL sai có mật khẩu → mật khẩu KHÔNG xuất hiện trong log.

**4 điểm worker-backend nêu: CHẤP NHẬN cả 4, spec đã sửa theo**
1. **Test FOR UPDATE, cả hai goroutine cùng sang `paid`**: worker đúng, spec cũ của lead SAI (paid→cancelled hợp lệ, nên nếu `paid` chạy trước thì cả hai đều thành công dù có khóa → test fail ngẫu nhiên). Lead tự kiểm chứng: xóa `FOR UPDATE` trong bản sao tạm của code sqlc thì test FAIL ngay lượt 1 ("2 thành công, 0 xung đột"). Vậy test bắt được đúng lỗi nó cần bắt. Đã sửa mô tả T-205.
2. **pgx v5.8.0 + `GOTOOLCHAIN=local`**: đúng. Không ghim thì `go get` kéo pgx mới, Go tự đòi toolchain 1.25. Đã ghi vào mục "Thư viện". Lưu ý cho Stage 7: CI phải dùng Go 1.24 (đọc từ `go.mod`).
3. **`::bigint` cho LIMIT/OFFSET**: đúng, và có case test `offset vượt int32` trong bộ test chung (chạy cho cả Memory và Postgres). Đã ghi vào mục "Truy vấn".
4. **`enable_bitmapscan = off`**: đúng. Lead chạy lại: chỉ tắt seqscan thì ra `Bitmap Heap Scan` + `Sort`; tắt thêm bitmapscan thì ra `Index Scan using orders_user_created_idx`, không có `Sort`. Đã ghi đính chính vào mục "Index" của spec chung (không sửa trong khối T-203 để tránh xung đột merge).

**Từng task**
- **T-201, T-202**: APPROVE (xem review trước). Phần migrate của T-202 giờ đã kiểm xong.
- **T-203**: APPROVE. CHECK đủ, IDENTITY, 2 index đúng spec; file down đúng thứ tự, không dùng CASCADE. Chú thích "không sửa migration đã chạy, tạo migration mới" rất đáng nhớ.
- **T-204**: APPROVE. `ANY(@order_ids::bigint[])` tránh N+1; override `timestamptz → time.Time` hợp lý vì mọi cột đều NOT NULL. Code sinh ra đã commit.
- **T-205**: APPROVE. Bộ test chung `runRepositoryTests` chạy cho cả hai bản cài đặt; `defer tx.Rollback` ngay sau `Begin`; `.UTC()` ở `toOrder`, có test `TimesAreUTC` riêng.
- **T-206**: APPROVE. Tách `run()` để `defer pool.Close()` vẫn chạy khi lỗi (vì `os.Exit` bỏ qua mọi defer); `statementTimeout < writeTimeout` ghi bằng hằng số kèm chú thích.

**Ghi chú nhỏ, không chặn**
- `CreateOrderItem` INSERT từng item một (đã đánh dấu `ponytail:`, nói rõ khi nào đổi sang `:copyfrom`). Đủ dùng.
- `created_at` = `now()` = thời điểm BẮT ĐẦU transaction. Hai đơn tạo trong cùng một transaction sẽ trùng `created_at`; `id DESC` lo phần thứ tự. Câu hỏi phỏng vấn hay.

## Review T-207 (worker-devops, commit e86c4dd) — APPROVE, ĐÃ MERGE
- Chỉ sửa `README.md` + TASKS.md (status, Review note): đúng phạm vi. `scripts/smoke.sh` không cần sửa (lý do worker nêu đúng).
- Kiểm tra trên bản gộp main + worker-devops: gofmt, go vet sạch; `go test -race` xanh; `make migrate-up` (no change); `make test-integration` xanh; api ở PORT=8082 + `BASE_URL=http://localhost:8082 make smoke` PASS.
- README: thứ tự lệnh chạy lần đầu đúng; mục "Quyết định thiết kế" có 3 ý đúng spec; có cảnh báo `db-reset` xóa dữ liệu.
- Điểm worker nêu rất đáng giữ: cổng 8080 bị chiếm thì `make smoke` mặc định có thể PASS nhầm vào server khác. Luôn đặt `BASE_URL` khớp `PORT`.
- Stage 2 hoàn tất.

## Review Stage 3: T-301..T-305 (worker-backend, 900aa35..c23e5e8) + T-306 (worker-devops, b659475) — APPROVE, ĐÃ MERGE

Kiểm tra trên bản gộp main + 2 nhánh (DB dùng chung, không chạy lệnh xóa dữ liệu): merge không xung đột; gofmt, go vet sạch; `go test -race ./...` xanh (auth, config, handler, repository); `make migrate-up` (DB dev đã ở version 2); `make test-integration` xanh; api PORT=8082 + `make smoke` (12 bước) PASS 2 lần liên tiếp; `kill -TERM` → log `shutdown complete`, exit 0.

**Bảo mật (lead đọc kỹ)**
- JWT: `WithValidMethods(HS256)` + `WithExpirationRequired`; `sub` phải > 0; mọi lỗi parse bọc `ErrInvalidToken` → 401 + `WWW-Authenticate`. Đúng spec.
- Login: cùng câu lỗi cho sai email/sai mật khẩu; email không tồn tại vẫn chạy bcrypt với `dummyHash`. Lead đã kiểm `dummyHash` là hash bcrypt HỢP LỆ (cost 10, so mất ~51ms). Hash sai định dạng thì bcrypt trả lỗi ngay và mất tác dụng chống dò.
- Lọc theo user nằm trong SQL (`WHERE id = $1 AND user_id = $2`, cả ở `FOR UPDATE` và `UPDATE`): không có đường nào quên lọc.
- Response register không có `password_hash` (tag `json:"-"`); smoke kiểm điều này.

**Phần làm khác spec: CHẤP NHẬN**
- Gộp thành `handler.NewRouter(orders, users, tokens)`: hợp lý, để 404/405 JSON áp cho mọi route. 404/405 dưới `/orders` không cần token: không lộ dữ liệu.
- Login không validate định dạng email/độ dài mật khẩu (sai gì cũng 401): đúng hơn spec, vì báo "email sai định dạng" ở login chẳng giúp ai.
- `go build` không qua ở các commit giữa (T-301, T-303, T-304) do chia file theo task: chấp nhận cho lần này. Lần sau lead chia task theo lát dọc (mỗi task build được) hoặc cho phép sửa file của task kế tiếp.

**Vấn đề đã biết (dữ liệu dev, KHÔNG chặn merge)**
- DB dev có đơn cũ `user_id = 1` từ Stage 1–2. User đăng ký đầu tiên trên DB dev nhận id 1 nên "sở hữu" các đơn đó. Chỉ là dữ liệu dev (chưa có production, DB test luôn sạch). Không sửa vì lần này cấm lệnh xóa dữ liệu. Bài học cho production: trước khi thêm khóa ngoại cho dữ liệu cũ, gán đơn mồ côi cho một user "legacy" riêng (hoặc cho IDENTITY của `users` bắt đầu sau `max(orders.user_id)`), rồi mới `VALIDATE CONSTRAINT`.

## Review Stage 4: T-401, T-402 (worker-backend, 88ec42e, b1e3533) + T-403 (worker-devops, 335b947) — APPROVE, ĐÃ MERGE

Kiểm tra trên bản gộp main + 2 nhánh, dùng Postgres + Redis của compose (không chạy lệnh xóa dữ liệu):
- Merge không xung đột; gofmt, go vet sạch; `go test -race ./...` xanh (auth, cache, config, handler, ratelimit, repository).
- `make test-integration` xanh (Makefile đã truyền `TEST_REDIS_URL`); chạy `-v` với cả hai biến: 0 test SKIP.
- api PORT=8082 + `make smoke` (13 bước, có bước "GET sau PATCH") PASS 2 lần liên tiếp.
- Cache: sau GET key `order-service:order:<id>` có TTL 60; sau PATCH key mất.
- Rate limit: cùng một phút, lượt login thứ 11 trở đi trả 429. `Retry-After` làm tròn lên, luôn ≥ 1.
- SIGTERM → `shutdown complete`, exit 0.

**Phần làm thêm: CHẤP NHẬN**
- Timeout Redis ngắn (dial 1s, đọc/ghi 500ms, không retry): đúng. Mặc định của go-redis có thể làm request chờ lâu hơn `writeTimeout` 10s, và khi đó fail-open vô nghĩa. Quy tắc mới: timeout của mọi phụ thuộc (DB, Redis) phải nhỏ hơn `writeTimeout`.
- Không bọc lỗi `redis.ParseURL` vào thông báo, vì lỗi của net/url in nguyên URL kèm mật khẩu. Có test kiểm điều này: tốt.
- `TestRedisDown` luôn chạy (trỏ cổng không ai nghe), không cần Redis thật: tốt.
- go-redis v9.22.0 (bản cuối còn chạy với Go 1.24).

**Vấn đề đã biết (không chặn)**
- Test "lần 11 bị chặn" có thể fail nếu chạy đúng lúc chuyển phút (fixed window). Chạy lại là qua.
- Không retry lệnh Redis, nên sau khi Redis khởi động lại, request đầu có thể gặp kết nối chết. Request đó vẫn fail-open và có log warn.
- Image `redis:7-alpine` tự khai báo `VOLUME /data`, nên Docker tạo một anonymous volume (volume không tên) rỗng. Muốn bỏ thì thêm `tmpfs: /data` ở task devops sau.

## Review T-501 (worker-backend, c62ec78) — APPROVE, ĐÃ MERGE
- gofmt, go vet sạch; `go test -race ./...` xanh trên bản gộp. Worker đã chạy `make test-integration` xanh và smoke với api trên máy.
- `/healthz` nằm ngoài `requireAuth` và rate limit; test dùng limiter từ chối mọi request + không token, nên nếu sau này ai lỡ gắn middleware vào thì test fail. Tốt.
- `-healthcheck` rẽ nhánh trước `config.Load`; worker thử với `env -i` (không có biến nào) vẫn exit 0. Đúng ý: healthcheck trong container không cần secret.
- Ping có timeout 1s, không kiểm Redis, body 503 không lộ lỗi driver: đúng spec.
- Chấp nhận: mỗi 5s có một dòng log của `middleware.Logger` cho `/healthz`. Tách router chỉ để bớt log là chưa đáng.

## Review T-502 (worker-devops, fb7ae00) — APPROVE, ĐÃ MERGE (lead kiểm nốt phần chờ T-501)
Worker làm xong phần build ở lượt 1 và để status `in-progress`, chờ T-501. Lead merge T-501 trước, rồi kiểm phần còn lại NGAY TRONG worktree `order-service` (`git merge --no-commit`). Lý do: compose tính cấu hình postgres theo đường dẫn tuyệt đối của bind mount `./scripts/db-init`, nên chạy `up` từ worktree khác sẽ tạo lại container postgres. Worker đã phát hiện điểm này: rất tốt.
- gofmt, go vet sạch; `go test -race` xanh; `make test-integration` xanh.
- `docker compose build api` qua. Image `order-service-api:dev` 15.3MB; không có shell; `User=65532`; `.env` không có trong image (`.dockerignore`, worker kiểm bằng `docker export`).
- `API_PORT=8082 docker compose up -d --wait`: postgres, redis, api healthy; migrate `Exited (0)`. Container postgres GIỮ NGUYÊN ID (không bị tạo lại), dữ liệu dev còn.
- `BASE_URL=http://localhost:8082 make smoke` với api TRONG CONTAINER: PASS 2 lần. `/healthz` → `{"status":"ok"}`. Log api không chứa password/secret.
- migrate ghim `v4.19.1`; `${JWT_SECRET:?}` làm compose báo lỗi ngay khi thiếu; host `postgres`/`redis` thay vì `localhost`. Makefile không có target nào dùng `-v`.
- Ghi chú: `.env` của từng worktree là file riêng, không commit. Lead đã tạo `.env` cho worktree `order-service` từ `.env.example` (giá trị dev). `.env` của os-devops đã cũ (thiếu `JWT_SECRET`, `REDIS_URL`), nên chạy lại `cp .env.example .env` ở đó.
