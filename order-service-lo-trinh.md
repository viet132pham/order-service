# Dự án thực tế: order-service bằng Go (backend + DevOps)

Mục tiêu: một dự án trên GitHub chứng minh bạn làm được backend chuẩn và vận hành cơ bản. Dùng làm portfolio cho JoyCraft, XIPAT, Base.vn.

Hệ thống: dịch vụ quản lý đơn hàng. Người dùng đăng nhập, tạo đơn, đơn được lưu Postgres, cache bằng Redis, và đẩy sự kiện qua RabbitMQ cho worker xử lý. Chạy toàn bộ bằng Docker Compose, có CI trên GitHub Actions.

## Cách làm việc với Claude Code (quan trọng)

1. Làm từng giai đoạn nhỏ, mỗi giai đoạn một commit. Đừng nhờ làm cả dự án một lần.
2. Sau mỗi giai đoạn, bắt Claude giải thích: "Giải thích từng file bạn vừa tạo, vì sao chọn cách này". Bạn phải trả lời được câu đó khi phỏng vấn.
3. Tự gõ lại ít nhất một phần quan trọng của mỗi giai đoạn (handler, transaction, worker), không chỉ copy.
4. Cuối mỗi giai đoạn: chạy test, chạy thử bằng curl, rồi mới commit.
5. Giữ README cập nhật: cách chạy, sơ đồ kiến trúc, quyết định thiết kế.

## Cấu trúc thư mục gợi ý

```
order-service/
  cmd/api/main.go
  cmd/worker/main.go
  internal/
    config/  handler/  service/  repository/  auth/  queue/  cache/
  migrations/
  queries/            (sqlc)
  Dockerfile
  docker-compose.yml
  .github/workflows/ci.yml
  README.md
```

---

## Giai đoạn 0: Chuẩn bị (30 phút)

Cài Go (bản mới nhất ổn định), Docker Desktop hoặc Docker Engine, Git. Tạo repo GitHub `order-service`.

Prompt cho Claude Code:
```
Hãy tạo khung dự án Go tên order-service (Go modules), cấu trúc thư mục như sau: cmd/api, cmd/worker, internal/{config,handler,service,repository,auth,queue,cache}, migrations. Thêm .gitignore cho Go, Makefile với các lệnh run, test, lint, và README.md ngắn mô tả mục tiêu dự án. Chưa viết logic. Giải thích ngắn gọn bằng tiếng Việt vì sao tổ chức như vậy.
```

## Giai đoạn 1: API cơ bản (1 ngày)

Học: router chi, JSON, validation, xử lý lỗi, test handler bằng `httptest`.

Prompt:
```
Dùng chi router, viết API REST cho orders: POST /orders, GET /orders/{id}, GET /orders (có phân trang), PATCH /orders/{id}/status. Tạm thời lưu trong bộ nhớ (map có mutex) qua một interface Repository để sau thay bằng Postgres. Validate input, trả lỗi JSON thống nhất {error, code}. Có middleware log request và recover. Viết unit test cho handler bằng httptest. Giải thích bằng tiếng Việt từng phần, đặc biệt vì sao dùng interface cho repository.
```

Kiểm tra: `curl` được cả 4 endpoint, `go test ./...` xanh.

## Giai đoạn 2: PostgreSQL thật (1–2 ngày)

Học: pgx, sqlc, golang-migrate, transaction, index, `EXPLAIN`.

Prompt:
```
Thay repository in-memory bằng PostgreSQL. Dùng pgx (pgxpool), sqlc sinh code từ file SQL trong thư mục queries, golang-migrate cho migration trong thư mục migrations. Bảng: users, orders, order_items (một đơn có nhiều item). Tạo đơn phải nằm trong một transaction (đơn + items). Thêm index phù hợp cho truy vấn danh sách đơn theo user và status. Cung cấp docker-compose chỉ có service postgres để chạy local. Viết integration test dùng database thật (testcontainers hoặc compose). Giải thích bằng tiếng Việt: transaction để làm gì, vì sao cần index, và cách đọc EXPLAIN của một câu truy vấn.
```

## Giai đoạn 3: Đăng nhập JWT và cấu hình (1 ngày)

Học: hash mật khẩu (bcrypt/argon2), JWT access token, middleware xác thực, config từ biến môi trường, graceful shutdown.

Prompt:
```
Thêm đăng ký và đăng nhập: POST /auth/register, POST /auth/login trả JWT (có hết hạn). Mật khẩu hash bằng argon2id hoặc bcrypt. Middleware kiểm tra JWT cho các route /orders, mỗi user chỉ xem được đơn của mình. Cấu hình đọc từ biến môi trường (không hard-code secret). Thêm graceful shutdown cho HTTP server. Viết test cho luồng đăng nhập và phân quyền. Giải thích bằng tiếng Việt các rủi ro bảo mật thường gặp và cách code này tránh chúng.
```

## Giai đoạn 4: Redis cache và rate limit (1 ngày)

Học: cache-aside, TTL, cache invalidation, rate limit đơn giản.

Prompt:
```
Thêm Redis bằng go-redis. Cache GET /orders/{id} theo mô hình cache-aside với TTL 60 giây, xoá cache khi đơn được cập nhật. Thêm rate limit theo IP (hoặc theo user) cho /auth/login, ví dụ 10 lần mỗi phút, dùng Redis. Thêm Redis vào docker-compose. Giải thích bằng tiếng Việt: cache-aside là gì, khi nào dữ liệu cache bị cũ, và cách tránh.
```

## Giai đoạn 5: Docker hoá toàn bộ (1 ngày)

Học: Dockerfile multi-stage, docker-compose, healthcheck, biến môi trường, volume.

Prompt:
```
Viết Dockerfile multi-stage cho api và worker (build bằng golang, chạy bằng image nhỏ như distroless hoặc alpine, chạy bằng user không phải root). Viết docker-compose.yml chạy cả api, worker, postgres, redis, rabbitmq, có healthcheck và depends_on đúng điều kiện, dữ liệu postgres dùng volume. Chạy migration tự động khi khởi động. Thêm file .env.example. Giải thích bằng tiếng Việt vì sao dùng multi-stage và image nhỏ.
```

Kiểm tra: `docker compose up` xong là gọi được API trên máy sạch.

## Giai đoạn 6: RabbitMQ và worker (2 ngày)

Học: message queue, producer/consumer, ack, retry với backoff, dead-letter queue, idempotency. Đây là phần gây ấn tượng nhất.

Prompt:
```
Khi tạo đơn thành công, API publish sự kiện order.created lên RabbitMQ. Viết worker (cmd/worker) consume sự kiện, mô phỏng xử lý (ví dụ gửi thông báo, ghi log). Yêu cầu: ack thủ công, retry với backoff khi lỗi (dùng delayed queue hoặc TTL + dead-letter), sau N lần lỗi thì đẩy vào dead-letter queue, và xử lý idempotent (cùng một sự kiện nhận 2 lần chỉ xử lý 1 lần, dùng bảng hoặc khoá Redis). Viết test cho logic retry và idempotency. Giải thích bằng tiếng Việt: vì sao cần idempotent, và cách phát hiện sự kiện bị lặp.
```

## Giai đoạn 7: CI với GitHub Actions (nửa ngày)

Prompt:
```
Viết workflow GitHub Actions: khi push và khi có pull request thì chạy go vet, golangci-lint, go test (có dịch vụ postgres, redis), build Docker image. Khi push vào nhánh main thì đẩy image lên GitHub Container Registry. Giải thích bằng tiếng Việt từng bước trong workflow.
```

## Giai đoạn 7b: OpenTelemetry, theo dõi hệ thống (1 ngày)

Học: log có cấu trúc, trace (theo dõi một request đi qua API, Postgres, RabbitMQ, worker), metrics (số request, độ trễ, tỉ lệ lỗi). Đây là phần JD hay gọi là "monitoring, logging, alerting".

Prompt:
```
Thêm OpenTelemetry cho order-service bằng Go SDK: (1) trace cho HTTP handler (otelhttp), truy vấn Postgres và việc publish/consume RabbitMQ, truyền trace context qua header của message để thấy được một đơn đi từ API đến worker trong cùng một trace; (2) metrics cơ bản: số request, độ trễ, số lỗi, độ dài queue; (3) log có cấu trúc (slog) kèm trace_id. Export bằng OTLP tới OpenTelemetry Collector, hiển thị bằng Jaeger (trace) và Prometheus + Grafana (metrics) chạy trong docker-compose. Thêm một dashboard Grafana đơn giản và một rule cảnh báo khi tỉ lệ lỗi vượt 5%. Giải thích bằng tiếng Việt: trace, span, metric khác nhau thế nào và khi nào dùng cái nào.
```

Kiểm tra: gọi POST /orders rồi mở Jaeger, thấy một trace đi qua cả API và worker.

## Giai đoạn 8: Triển khai và vận hành (2 ngày, tuỳ chọn)

Chạy trên máy bạn bằng Docker Compose là đủ để demo và quay video. Nếu muốn lên server thật:

- Hosting miễn phí hiện nay đều có hạn chế: Oracle Always Free có cấu hình thấp hơn trước và cần thẻ, Render miễn phí sẽ ngủ khi không dùng, Fly.io không còn miễn phí hoàn toàn. Không có thẻ thì đừng cố, chỉ cần chạy local và có README tốt.
- Nếu có VPS: cài Docker, dùng Nginx làm reverse proxy, HTTPS bằng Let's Encrypt (certbot hoặc Caddy), backup Postgres định kỳ bằng `pg_dump` và cron.

Prompt:
```
Viết hướng dẫn và các file cấu hình để triển khai order-service lên một VPS Ubuntu bằng Docker Compose: Nginx (hoặc Caddy) reverse proxy, HTTPS bằng Let's Encrypt, script backup Postgres bằng pg_dump chạy bằng cron và giữ 7 bản gần nhất, và một endpoint /healthz để giám sát. Giải thích bằng tiếng Việt từng bước và rủi ro bảo mật cần chú ý (firewall, không mở cổng database ra ngoài).
```

Kubernetes (k3s) chỉ nên làm khi đã xong mọi thứ trên và còn thời gian. Với JD hiện tại, Docker và CI quan trọng hơn.

## Giai đoạn 9: Mở rộng (chọn sau)

- MongoDB: lưu nhật ký sự kiện (event log) của đơn hàng.
- gRPC: tách một service nhỏ (ví dụ inventory) và gọi từ order-service qua gRPC.

## Khi nào nên đưa lên CV

Sau giai đoạn 5 (API + Postgres + Redis + Docker chạy được), bạn đã có đủ để thêm vào CV một dòng Personal Project và link GitHub. Báo tôi để cập nhật CV các bản.

## README cần có (nhà tuyển dụng đọc đầu tiên)

1. Mô tả ngắn, sơ đồ kiến trúc (API, Postgres, Redis, RabbitMQ, worker).
2. Cách chạy: `docker compose up`, và ví dụ `curl`.
3. Quyết định thiết kế: vì sao dùng queue, vì sao có idempotency, vì sao cache-aside.
4. Cách chạy test.
5. Những gì chưa làm và định hướng.