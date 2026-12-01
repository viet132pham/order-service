# Câu hỏi phỏng vấn theo từng stage

Mỗi stage có 3 câu, kèm đáp án ngắn. Hãy tự trả lời bằng lời của mình trước, rồi mới xem đáp án.

## Stage 3: Đăng nhập JWT, cấu hình, graceful shutdown

**1. Vì sao đăng nhập sai email và sai mật khẩu đều trả cùng một lỗi 401, và vì sao vẫn chạy bcrypt khi email không tồn tại?**

Để kẻ tấn công không dò được email nào đã đăng ký (user enumeration). Nếu hai trường hợp trả lỗi khác nhau thì lộ ngay qua nội dung lỗi. Nếu trả cùng lỗi nhưng nhánh "email không tồn tại" trả về ngay, còn nhánh "sai mật khẩu" mất khoảng 50ms cho bcrypt, thì vẫn lộ qua thời gian phản hồi. Vì vậy nhánh không tồn tại cũng so với một hash giả (`dummyHash`) để tốn đúng ngần ấy thời gian. Xem `internal/handler/auth.go`, hàm `login`.

**2. Khi parse JWT, vì sao phải có `WithValidMethods([]string{"HS256"})`? Còn JWT có thu hồi được không?**

Header của token do client gửi lên, nên client tự chọn được `alg`. Không ép thuật toán thì có thể gặp:
- `alg: none` (token không chữ ký).
- Nhầm thuật toán: server dùng RSA nhưng kẻ tấn công ký HS256 bằng chính public key.

JWT là token "tự chứa": server không lưu gì, nên không thu hồi được trước khi hết hạn. Vì vậy TTL để ngắn (15 phút). Muốn thu hồi thì cần thêm refresh token lưu trong DB, hoặc danh sách token bị chặn (vd trong Redis).

**3. Graceful shutdown làm gì, và vì sao thứ tự là "tắt HTTP server trước, đóng DB sau"?**

Khi nhận SIGTERM (Docker/Kubernetes gửi trước khi dừng container), `srv.Shutdown` ngừng nhận kết nối mới và đợi request đang chạy xong (tối đa 10s), rồi mới thoát. Request đang dở không bị cắt ngang.

DB phải đóng sau, vì các request đang chạy vẫn cần pool. Đóng pool trước thì chúng lỗi 500 giữa chừng. Trong code, `defer pool.Close()` chạy khi `run()` trả về, tức là sau `Shutdown`.
