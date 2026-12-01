-- Câu SQL cho người dùng (bảng users). sqlc sinh thành hàm Go trong internal/db.

-- name: CreateUser :one
-- Tạo user. email phải được chuẩn hóa (chữ thường, bỏ khoảng trắng) TRƯỚC khi gọi.
-- Trùng email → Postgres báo lỗi unique violation (SQLSTATE 23505); repository đổi
-- thành ErrEmailTaken. Không SELECT kiểm tra trước rồi mới INSERT: hai request đăng ký
-- cùng lúc đều thấy "chưa có" rồi cùng INSERT; để UNIQUE của DB chặn mới chắc chắn.
INSERT INTO users (email, password_hash)
VALUES ($1, $2)
RETURNING *;

-- name: GetUserByEmail :one
-- Tìm user theo email (đã chuẩn hóa). Dùng index của ràng buộc UNIQUE.
-- Không có → pgx.ErrNoRows (repository đổi thành ErrNotFound).
SELECT * FROM users
WHERE email = $1;
