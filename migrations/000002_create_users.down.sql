-- Migration 000002 (down): gỡ những gì file up đã tạo, theo thứ tự NGƯỢC lại.
-- Chạy bằng: `make migrate-down` (lùi đúng 1 migration).
-- CẢNH BÁO: lệnh phá hủy, XÓA HẾT tài khoản người dùng. Chỉ dùng ở máy dev.
--
-- Bỏ FK trước: FK trên orders phụ thuộc vào bảng users, DROP TABLE users trước thì
-- Postgres báo lỗi "cannot drop table users because other objects depend on it".
-- Không dùng CASCADE (cùng lý do như 000001): muốn thấy lỗi nếu có thứ khác phụ thuộc.
-- Bảng orders và dữ liệu đơn hàng GIỮ NGUYÊN, chỉ mất ràng buộc.
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_user_id_fkey;
DROP TABLE IF EXISTS users;
