-- Câu SQL cho đơn hàng. sqlc sinh mỗi câu thành một hàm Go trong internal/db.
-- Dòng "-- name: TênHàm :kiểu" quy định tên hàm và kiểu kết quả:
--   :one  = trả đúng 1 dòng (không có dòng → pgx.ErrNoRows)
--   :many = trả slice nhiều dòng
--   :exec = không trả dòng nào, chỉ trả lỗi

-- name: CreateOrder :one
-- Tạo đơn. id, created_at, updated_at do DB tự sinh (IDENTITY, DEFAULT now()).
-- RETURNING * trả lại dòng vừa tạo để khỏi phải SELECT thêm một lần.
-- Lưu ý: trong transaction, now() là thời điểm BẮT ĐẦU transaction (cố định suốt transaction).
INSERT INTO orders (user_id, status, total)
VALUES ($1, $2, $3)
RETURNING *;

-- name: CreateOrderItem :exec
-- Thêm một dòng item. Repository gọi câu này trong CÙNG transaction với CreateOrder.
-- ponytail: mỗi item một câu INSERT; đơn có vài chục item thì đủ nhanh. Đơn rất nhiều
-- item thì đổi sang :copyfrom (COPY của Postgres, gửi một lần cả lô).
INSERT INTO order_items (order_id, product_id, quantity, price)
VALUES ($1, $2, $3, $4);

-- name: GetOrder :one
-- Lấy một đơn theo id, CHỈ khi đơn thuộc user_id cho trước.
-- Không có, hoặc đơn của user khác → pgx.ErrNoRows (repository đổi thành ErrNotFound).
-- Vì sao lọc ngay trong SQL: handler không thể "quên" kiểm tra chủ đơn, và user khác
-- nhận 404 giống hệt đơn không tồn tại (không lộ việc đơn đó có thật).
SELECT * FROM orders
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id');

-- name: ListOrders :many
-- Một trang đơn CỦA MỘT USER, mới nhất trước.
-- WHERE user_id + ORDER BY created_at DESC, id DESC khớp đúng index orders_user_created_idx
-- (user_id, created_at DESC, id DESC): Postgres đọc index là ra đúng thứ tự, không cần Sort.
-- id DESC là khóa phụ: hai đơn trùng created_at vẫn có thứ
-- tự cố định, nên phân trang không lặp và không sót đơn.
-- ponytail: OFFSET lớn thì chậm dần (DB vẫn đọc qua các dòng bị bỏ). Cần thì đổi sang
-- keyset: WHERE (created_at, id) < ($1, $2).
-- ::bigint: không ép thì sqlc sinh tham số int32; offset lớn hơn ~2,1 tỷ (handler cho phép
-- tới MaxInt) bị tràn thành số âm → Postgres báo lỗi → API trả 500 thay vì [].
SELECT * FROM orders
WHERE user_id = sqlc.arg('user_id')
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit')::bigint OFFSET sqlc.arg('offset')::bigint;

-- name: ListItemsByOrderIDs :many
-- Lấy items của NHIỀU đơn bằng MỘT câu, tránh lỗi N+1 query (20 đơn → 21 câu SQL).
-- ANY(mảng) = "order_id nằm trong mảng". Dùng index order_items_order_id_idx.
-- ORDER BY id: item trả theo đúng thứ tự client gửi lên (id cấp tăng dần khi INSERT).
SELECT * FROM order_items
WHERE order_id = ANY(sqlc.arg('order_ids')::bigint[])
ORDER BY order_id, id;

-- name: GetOrderStatusForUpdate :one
-- Đọc trạng thái hiện tại VÀ khóa dòng (FOR UPDATE) cho tới khi transaction kết thúc.
-- Chỉ khóa đơn của đúng user_id: đơn của user khác → pgx.ErrNoRows → ErrNotFound (404).
-- Transaction khác muốn đổi đơn này phải chờ, nên không có chuyện hai request cùng thấy
-- "pending" rồi cùng ghi đè. Phải gọi BÊN TRONG transaction, gọi ngoài thì khóa nhả ngay.
SELECT status FROM orders
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id')
FOR UPDATE;

-- name: UpdateOrderStatus :one
-- Ghi trạng thái mới, cập nhật updated_at và trả lại cả dòng.
-- Luật chuyển trạng thái KHÔNG nằm ở đây: repository kiểm tra CanTransition trước khi gọi.
-- Vẫn lọc user_id dù GetOrderStatusForUpdate đã lọc: lỡ ai gọi câu này một mình thì cũng
-- không sửa được đơn của người khác.
UPDATE orders
SET status = sqlc.arg('status'), updated_at = now()
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id')
RETURNING *;
