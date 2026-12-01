-- Tạo database riêng cho test tích hợp (TEST_DATABASE_URL).
-- Vì sao tách: test TRUNCATE bảng; dùng chung DB "orders" sẽ xoá mất dữ liệu dev.
-- Image postgres chạy file này bằng user POSTGRES_USER, nên user đó là owner của DB mới.
-- CHỈ chạy lần đầu khi volume pgdata trống; thêm/sửa file sau đó thì phải "make db-reset" mới chạy.
CREATE DATABASE orders_test;
