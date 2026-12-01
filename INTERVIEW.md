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

## Stage 4: Redis, cache-aside và rate limit

**1. Cache-aside là gì? Khi cập nhật đơn, vì sao XÓA key chứ không ghi giá trị mới vào cache?**

Cache-aside: app đọc cache trước. Có (hit) thì trả luôn; không có (miss) thì đọc DB rồi ghi vào cache với TTL.

Khi cập nhật thì xóa key, vì ghi đè dễ sai khi có nhiều request song song. Ví dụ: request A và B cùng cập nhật, A ghi DB trước nhưng ghi cache sau B. Cache giữ giá trị cũ của A trong khi DB có giá trị của B. Xóa key thì lần đọc sau tự lấy giá trị đúng từ DB.

Vẫn còn một race nhỏ: A đọc DB ra giá trị cũ → B cập nhật và xóa key → A ghi giá trị cũ vào cache. TTL 60s giới hạn thời gian dữ liệu cũ này tồn tại. Xem `internal/cache/order.go`.

**2. Redis sập thì API ra sao? Vì sao timeout của Redis phải nhỏ hơn WriteTimeout?**

Cache: đọc lỗi thì đọc thẳng DB, ghi/xóa lỗi thì chỉ log. Rate limit: lỗi thì cho qua (fail-open). Đánh đổi của fail-open: lúc Redis sập thì mất lớp chống dò mật khẩu, nhưng người dùng vẫn đăng nhập được.

Fail-open chỉ có ý nghĩa nếu lỗi đến NHANH. Nếu client Redis chờ dial 5s × nhiều lần retry, request treo lâu hơn `WriteTimeout` 10s, server cắt kết nối, client không nhận được gì. Vì vậy dial 1s, đọc/ghi 500ms, không retry. Quy tắc chung: timeout của mọi phụ thuộc < timeout của cả request.

**3. Rate limit fixed window hoạt động thế nào, nhược điểm là gì, và vì sao không tin `X-Forwarded-For`?**

Mỗi IP có một bộ đếm cho từng khung 60s: `INCR` + `EXPIRE` trong một pipeline. Vượt 10 thì trả 429 kèm `Retry-After`.

Nhược điểm: quanh ranh giới hai khung có thể lọt tới 2× giới hạn (10 request cuối phút này + 10 request đầu phút sau). Sliding window khắc phục được, đổi lại phức tạp hơn.

`X-Forwarded-For` do client tự gửi, nên mỗi request giả một IP là vượt giới hạn. Chỉ tin header này khi đứng sau reverse proxy của mình và proxy ghi đè header (Stage 8).
