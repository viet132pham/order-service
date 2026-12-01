# order-service — bối cảnh dự án

## Người dùng
Việt, dev PHP/Magento 2 hơn 3,5 năm, đang chuyển sang backend Go + DevOps.
Mục tiêu: có dự án thật cho CV và phỏng vấn. Việt CHỈ ĐỌC code, không viết.
Trả lời bằng tiếng Việt, giải thích thuật ngữ khi dùng lần đầu.

## Môi trường
Windows + WSL Ubuntu. Go 1.24, Docker, make, jq, sqlc, golang-migrate, git.

## Dự án
Order service bằng Go: chi, pgx + sqlc + golang-migrate, go-redis, RabbitMQ (ack, retry, DLQ, idempotency),
OpenTelemetry + Jaeger + Prometheus + Grafana, Docker multi-stage, docker-compose, GitHub Actions, JWT.
Lộ trình các stage ở order-service-lo-trinh.md.

## Quy tắc code
- Chú thích TIẾNG VIỆT rõ ràng cho mọi hàm, struct, logic quan trọng: làm gì, vì sao, lỗi thường gặp.
- Giữ code đơn giản, dễ đọc. Không dùng generic, reflect nếu không cần.
- Chạy go vet và go test ./... trước khi báo xong.
- Không commit secret. Hỏi Việt trước khi chạy lệnh phá hủy.

## Mô hình 3 session
- lead (order-service): lập kế hoạch, ghi TASKS.md, review diff. KHÔNG viết code.
- worker-backend (os-backend): API, DB, queue.
- worker-devops (os-devops): Docker, CI, observability.
- Worker chỉ làm task có assignee là mình, chỉ sửa file được phép, chạy git merge main trước khi làm.
- Không ai tự merge vào main. Việt merge sau khi lead review.
- Thiếu công cụ/thông tin: ghi vào mục BLOCKED trong task.

## Mẫu task trong TASKS.md
## T-001 | Stage 0 | assignee: worker-backend | status: todo
Goal / File được sửa / File KHÔNG được sửa / Done khi / Review note

## Cuối mỗi stage
Lead hỏi Việt 3 câu phỏng vấn về stage đó.
