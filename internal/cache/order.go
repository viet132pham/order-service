// Package cache chứa lớp cache Redis cho repository đơn hàng.
//
// Cache-aside (đọc cache trước; không có thì đọc DB rồi tự ghi vào cache): app tự quản lý
// cache, Redis không biết gì về Postgres. Đây là kiểu phổ biến nhất vì đơn giản và Redis
// chết thì app vẫn chạy được (chỉ chậm hơn).
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/viet132pham/order-service/internal/repository"
)

// orderTTL là thời gian sống của một đơn trong cache. Đây cũng là GIỚI HẠN TRÊN của khoảng
// thời gian client có thể đọc phải dữ liệu cũ (khi xóa key lỗi, hoặc gặp race bên dưới).
const orderTTL = 60 * time.Second

// CachedOrderRepository BỌC một repository.OrderRepository khác và cài lại đúng interface
// đó (decorator: lớp vỏ thêm hành vi mà không sửa lớp bên trong). Handler nhận nó như một
// OrderRepository bình thường, không biết có cache.
//
// Chỉ cache GetByID. Create/List đi thẳng xuống repo bên trong: list đổi mỗi khi có đơn mới
// hoặc đổi trạng thái, cache list rất dễ cũ và khó xóa đúng.
//
// Redis lỗi (tắt, timeout) KHÔNG làm hỏng API: đọc lỗi → đọc DB; ghi/xóa lỗi → chỉ log.
type CachedOrderRepository struct {
	inner  repository.OrderRepository
	rdb    *redis.Client
	prefix string // vd "order-service:"; test dùng prefix ngẫu nhiên để không đụng nhau
}

// Kiểm tra lúc biên dịch: phải cài đủ OrderRepository.
var _ repository.OrderRepository = (*CachedOrderRepository)(nil)

// NewCachedOrderRepository tạo lớp cache bọc inner. prefix đứng đầu mọi key.
func NewCachedOrderRepository(inner repository.OrderRepository, rdb *redis.Client, prefix string) *CachedOrderRepository {
	return &CachedOrderRepository{inner: inner, rdb: rdb, prefix: prefix}
}

// key trả key Redis của một đơn: "<prefix>order:<id>".
// Key KHÔNG chứa userID: một đơn chỉ có một bản trong cache; phân quyền kiểm ở GetByID.
func (c *CachedOrderRepository) key(id int64) string {
	return c.prefix + "order:" + strconv.FormatInt(id, 10)
}

// Create đi thẳng xuống repo bên trong (không cache).
func (c *CachedOrderRepository) Create(ctx context.Context, o repository.Order) (repository.Order, error) {
	return c.inner.Create(ctx, o)
}

// List đi thẳng xuống repo bên trong (không cache, xem chú thích ở struct).
func (c *CachedOrderRepository) List(ctx context.Context, userID int64, limit, offset int) ([]repository.Order, error) {
	return c.inner.List(ctx, userID, limit, offset)
}

// GetByID: đọc cache → hit thì kiểm chủ đơn rồi trả; miss thì đọc repo bên trong và ghi cache.
//
// Phân quyền khi hit: cache lưu đơn theo id, không theo user, nên PHẢI so order.UserID với
// userID. Quên bước này thì user B đọc được đơn của A ngay khi đơn đó đang nằm trong cache
// (lỗi rất dễ lọt vì test không có cache vẫn xanh). Khác chủ → ErrNotFound như Stage 3.
//
// KHÔNG cache ErrNotFound: lỗi trả về ngay, không ghi gì. Nếu cache "không có" thì đơn vừa
// tạo có thể bị báo 404 tới hết TTL; và user B gọi đơn của A sẽ ghi nhầm "không có" cho A.
//
// Race còn lại của cache-aside (xóa key khi cập nhật cũng không chặn được):
//  1. Request A miss cache, đọc DB ra trạng thái CŨ (pending).
//  2. Request B cập nhật DB sang paid rồi xóa key.
//  3. A lúc này mới ghi giá trị cũ (pending) vào cache.
//
// Cache giữ "pending" tới khi hết TTL. Hiếm (A phải chậm đúng lúc), và TTL 60s là giới hạn
// trên của khoảng cũ này. Muốn chặt hơn thì cần versioning hoặc khóa, chưa cần ở đây.
func (c *CachedOrderRepository) GetByID(ctx context.Context, userID, id int64) (repository.Order, error) {
	key := c.key(id)

	b, err := c.rdb.Get(ctx, key).Bytes()
	switch {
	case err == nil:
		var o repository.Order
		jerr := json.Unmarshal(b, &o)
		if jerr == nil {
			if o.UserID != userID {
				return repository.Order{}, repository.ErrNotFound
			}
			return o, nil
		}
		// Giá trị hỏng (vd format cũ sau khi đổi struct): coi như miss, lần ghi sau đè lên.
		slog.Warn("cache: giá trị đơn trong Redis không đọc được, đọc DB", "key", key, "err", jerr)
	case errors.Is(err, redis.Nil):
		// redis.Nil = key không tồn tại (miss). Đây KHÔNG phải lỗi, đừng log.
	default:
		// Redis tắt/timeout: không làm hỏng request, đọc thẳng DB.
		slog.Warn("cache: đọc Redis lỗi, đọc DB", "key", key, "err", err)
	}

	o, err := c.inner.GetByID(ctx, userID, id)
	if err != nil {
		return o, err // gồm ErrNotFound: không cache
	}
	if b, err := json.Marshal(o); err != nil {
		slog.Warn("cache: mã hóa JSON đơn lỗi, bỏ qua ghi cache", "key", key, "err", err)
	} else if err := c.rdb.Set(ctx, key, b, orderTTL).Err(); err != nil {
		slog.Warn("cache: ghi Redis lỗi, bỏ qua", "key", key, "err", err)
	}
	return o, nil
}

// UpdateStatus cập nhật ở repo bên trong; thành công thì XÓA key (DEL), không ghi giá trị mới.
//
// Vì sao xóa chứ không ghi đè: hai request cập nhật song song, X đổi DB sang paid rồi Y đổi
// sang cancelled, nhưng lệnh SET của Y có thể tới Redis TRƯỚC SET của X → cache giữ "paid"
// (cũ) trong khi DB là "cancelled". DEL thì thứ tự không quan trọng: xóa mấy lần cũng ra
// "không có", lần GET sau đọc DB lấy giá trị mới nhất.
//
// Xóa lỗi (Redis tắt) → chỉ log, vẫn trả thành công vì DB đã đổi thật; cache cũ tối đa TTL.
// Lỗi thường gặp: xóa key TRƯỚC khi cập nhật DB → request khác chen vào giữa, đọc DB cũ và
// ghi lại vào cache ngay.
func (c *CachedOrderRepository) UpdateStatus(ctx context.Context, userID, id int64, to repository.Status) (repository.Order, error) {
	o, err := c.inner.UpdateStatus(ctx, userID, id, to)
	if err != nil {
		return o, err
	}
	if err := c.rdb.Del(ctx, c.key(id)).Err(); err != nil {
		slog.Warn("cache: xóa key Redis lỗi, cache có thể cũ tới hết TTL", "key", c.key(id), "err", err)
	}
	return o, nil
}
