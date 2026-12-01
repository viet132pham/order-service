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

Yêu cầu: Go 1.24, make.

```bash
make run      # chạy API
make worker   # chạy worker
make test     # chạy test
make vet      # kiểm tra tĩnh
make lint     # tạm thời = go vet (golangci-lint thêm ở Stage 7)
make smoke    # smoke test 4 endpoint (cần `make run` ở terminal khác, cần curl + jq)
```

Ví dụ gọi API (cổng mặc định 8080, đổi bằng biến môi trường `PORT`). Tiền tính bằng VND, số nguyên:

```bash
# Tạo đơn → 201
curl -s -X POST localhost:8080/orders -H 'Content-Type: application/json' \
  -d '{"user_id":1,"items":[{"product_id":10,"quantity":2,"price":50000}]}' | jq

# Lấy đơn theo id → 200 (không có → 404)
curl -s localhost:8080/orders/1 | jq

# Danh sách có phân trang (limit mặc định 20, tối đa 100) → 200
curl -s 'localhost:8080/orders?limit=10&offset=0' | jq

# Đổi trạng thái → 200 (chuyển sai luật → 409)
curl -s -X PATCH localhost:8080/orders/1/status -H 'Content-Type: application/json' \
  -d '{"status":"paid"}' | jq
```

## Kiến trúc

_(điền ở stage sau)_

## Quyết định thiết kế

_(điền ở stage sau)_

## Chưa làm / định hướng

_(điền ở stage sau)_
