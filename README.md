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
```

## Kiến trúc

_(điền ở stage sau)_

## Quyết định thiết kế

_(điền ở stage sau)_

## Chưa làm / định hướng

_(điền ở stage sau)_
