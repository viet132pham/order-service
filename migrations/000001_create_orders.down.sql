-- Migration 000001 (down): xóa đúng những gì file up đã tạo, theo thứ tự ngược lại.
-- Chạy bằng: `migrate -path migrations -database "$DATABASE_URL" down 1`.
-- CẢNH BÁO: lệnh phá hủy, XÓA HẾT dữ liệu đơn hàng. Chỉ dùng ở máy dev.
--
-- order_items xóa trước vì nó có khóa ngoại trỏ tới orders: xóa orders trước thì Postgres
-- báo lỗi "cannot drop table orders because other objects depend on it".
-- Index nằm trong bảng nên DROP TABLE xóa luôn index, không cần DROP INDEX riêng.
-- Không dùng CASCADE: nếu có thứ khác (view, bảng mới) phụ thuộc vào bảng này thì muốn
-- thấy lỗi để biết, chứ không âm thầm xóa luôn thứ đó.
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
