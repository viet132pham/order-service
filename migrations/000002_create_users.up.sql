-- Migration 000002 (up): tạo bảng users và khóa ngoại orders.user_id → users(id).
-- Chạy bằng: `make migrate-up`. golang-migrate chạy cả file trong MỘT transaction,
-- lỗi giữa chừng thì không có gì được tạo dở.

-- Bảng người dùng (đăng ký / đăng nhập bằng email + mật khẩu).
CREATE TABLE users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- Email lưu ở dạng ĐÃ CHUẨN HÓA (chữ thường, bỏ khoảng trắng 2 đầu) do code Go làm
    -- trước khi INSERT. Nhờ vậy UNIQUE chặn được cả "A@x.com" lẫn "a@x.com".
    -- UNIQUE tự tạo index, nên tìm user theo email (lúc login) không phải quét cả bảng.
    -- Lỗi hay gặp: quên chuẩn hóa ở một chỗ (vd login) → user đăng ký "A@x.com" không
    -- đăng nhập được bằng "a@x.com".
    email         TEXT NOT NULL UNIQUE,
    -- Chỉ lưu hash bcrypt (chuỗi ~60 ký tự, đã gồm salt), KHÔNG BAO GIỜ lưu mật khẩu gốc.
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Khóa ngoại: đơn mới phải thuộc về một user có thật.
--
-- NOT VALID: Postgres chỉ kiểm tra các dòng INSERT/UPDATE TỪ GIỜ, không quét dữ liệu cũ.
-- Cần vì DB dev đang có đơn user_id = 1 từ Stage 1-2, khi đó chưa có bảng users. Thêm FK
-- bình thường thì Postgres quét cả bảng orders, gặp đơn cũ không có user → migration lỗi.
-- Không được xóa dữ liệu cũ, nên chọn NOT VALID.
-- Sau này nếu đã dọn dữ liệu cũ thì chạy `ALTER TABLE orders VALIDATE CONSTRAINT
-- orders_user_id_fkey;` (trong một migration mới) để FK kiểm tra cả dòng cũ.
--
-- Không có ON DELETE CASCADE: chưa có chức năng xóa user; nếu có thì muốn DB chặn lại
-- (lỗi) chứ không âm thầm xóa luôn đơn hàng của user đó.
ALTER TABLE orders
    ADD CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) NOT VALID;
