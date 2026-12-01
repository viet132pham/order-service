-- Migration 000001 (up): tạo bảng orders, order_items và 2 index.
-- Chạy bằng golang-migrate: `migrate -path migrations -database "$DATABASE_URL" up`.
-- golang-migrate chạy cả file này trong MỘT transaction của Postgres (DDL của Postgres
-- rollback được), nên lỗi giữa chừng thì không có bảng nào được tạo dở.
-- Lỗi hay gặp: sửa file migration ĐÃ chạy ở máy khác → DB các máy lệch nhau.
-- Muốn đổi schema thì tạo migration mới (000002_...), không sửa file cũ.

-- Bảng đơn hàng.
-- Chưa có khóa ngoại user_id → users: bảng users thêm ở Stage 3 (cùng register/login).
-- Thêm bây giờ thì POST /orders với user_id: 1 sẽ lỗi vì chưa có user nào.
CREATE TABLE orders (
    -- IDENTITY là cách chuẩn SQL để tạo cột tự tăng (thay cho BIGSERIAL kiểu cũ của Postgres).
    -- GENERATED ALWAYS: chặn INSERT tự ghi giá trị id (sẽ lỗi), tránh lệch bộ đếm.
    -- BIGSERIAL tạo sequence riêng "lỏng" hơn: INSERT tay id được, sau đó bộ đếm đụng id đã có.
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT NOT NULL CHECK (user_id > 0),
    -- CHECK là lớp bảo vệ thứ hai: handler đã validate, nhưng nếu code có bug thì DB vẫn chặn.
    status     TEXT   NOT NULL CHECK (status IN ('pending', 'paid', 'shipped', 'cancelled')),
    -- Tiền là số nguyên VND (BIGINT), không dùng NUMERIC/float.
    total      BIGINT NOT NULL CHECK (total >= 0),
    -- TIMESTAMPTZ lưu một thời điểm tuyệt đối (quy về UTC), không phụ thuộc múi giờ máy chủ.
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Bảng dòng sản phẩm của đơn. Mỗi đơn có 1..n dòng.
CREATE TABLE order_items (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- ON DELETE CASCADE: xóa đơn thì các dòng item của đơn đó bị xóa theo,
    -- không để lại item "mồ côi" trỏ tới đơn không tồn tại.
    order_id   BIGINT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL CHECK (product_id > 0),
    quantity   BIGINT NOT NULL CHECK (quantity > 0),
    price      BIGINT NOT NULL CHECK (price >= 0)
);

-- Index cho "đơn của một user, mới nhất trước" (Stage 3: mỗi user chỉ xem đơn của mình):
--   WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT n
-- Cột sắp xếp trong index trùng thứ tự với ORDER BY (DESC, DESC), nên Postgres đọc index
-- là ra đúng thứ tự, dừng sau n dòng, không cần bước Sort cả tập kết quả.
-- (Postgres đọc ngược được index ASC, nên ở đây DESC chủ yếu để khớp ORDER BY dễ đọc;
-- DESC thật sự bắt buộc khi trộn chiều, vd created_at DESC, id ASC.)
-- id DESC là khóa phụ: hai đơn trùng created_at vẫn có thứ tự cố định → phân trang không lặp/sót.
CREATE INDEX orders_user_created_idx ON orders (user_id, created_at DESC, id DESC);

-- Postgres KHÔNG tự tạo index cho cột khóa ngoại (chỉ tự tạo cho PRIMARY KEY và UNIQUE).
-- Thiếu index này thì "lấy items của các đơn" (WHERE order_id = ANY(...)) phải quét cả bảng,
-- và xóa một đơn (CASCADE) cũng phải quét cả order_items để tìm item cần xóa.
CREATE INDEX order_items_order_id_idx ON order_items (order_id);
