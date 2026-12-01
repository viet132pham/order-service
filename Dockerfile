# Dockerfile — build image cho api (cmd/api) theo kiểu multi-stage.
# Multi-stage = nhiều FROM trong một file: stage đầu có đủ Go toolchain để biên dịch,
# stage cuối chỉ copy đúng file binary sang một image rất nhỏ. Toolchain (~250MB) không nằm trong image chạy.
# Build: docker compose build api   (hoặc make docker-build)

# ---- Stage 1: build ----
# alpine: bản golang nhỏ, đủ để build vì ta tắt CGO (không cần trình biên dịch C).
FROM golang:1.24-alpine AS build

WORKDIR /src

# Copy go.mod/go.sum và tải module TRƯỚC, rồi mới copy code.
# Vì sao: Docker cache theo từng lớp (mỗi lệnh = một lớp); lớp nào có input không đổi thì dùng lại.
# Sửa code mà không đổi dependency → lớp "go mod download" vẫn dùng cache, không tải lại module.
# Lỗi hay gặp: "COPY . ." trước rồi mới download → sửa một dòng code cũng tải lại toàn bộ module.
COPY go.mod go.sum ./
RUN go mod download

# Copy phần còn lại của source. .dockerignore loại .git, .env... nên chúng không vào build context.
COPY . .

# CGO_ENABLED=0: binary tĩnh, không phụ thuộc thư viện C (libc) → chạy được trên distroless/static.
#   Quên cờ này thì binary cần libc, chạy trên image static báo lỗi "no such file or directory" rất khó hiểu.
# -trimpath: bỏ đường dẫn thư mục máy build khỏi binary (build lặp lại giống nhau, không lộ đường dẫn).
# -ldflags="-s -w": bỏ bảng symbol và thông tin debug → binary nhỏ hơn khoảng 30%.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# ---- Stage 2: chạy ----
# distroless/static: chỉ có chứng chỉ CA, múi giờ, /etc/passwd; KHÔNG shell, KHÔNG package manager.
# Ít file → ít lỗ hổng bảo mật, kẻ tấn công vào được container cũng không có shell để dùng.
# Tag :nonroot → mặc định chạy bằng user nonroot (uid 65532), không phải root.
# Hệ quả: không "docker exec ... sh" được; healthcheck phải gọi chính binary (/api -healthcheck).
FROM gcr.io/distroless/static-debian12:nonroot

# Chỉ copy binary từ stage build. Không có source, không có .env.
COPY --from=build /out/api /api

# EXPOSE chỉ là ghi chú (api nghe cổng 8080 trong container); mở cổng thật là "ports" trong compose.
EXPOSE 8080

# Dạng mảng (exec form): chạy /api trực tiếp làm PID 1, nhận SIGTERM khi "docker stop" → shutdown êm.
# Dạng chuỗi cần /bin/sh -c, mà distroless không có shell.
ENTRYPOINT ["/api"]
