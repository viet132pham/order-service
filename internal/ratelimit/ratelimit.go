// Package ratelimit giới hạn số request trong một khoảng thời gian, đếm bằng Redis.
//
// Đếm trong Redis (không đếm trong RAM của từng process) để khi chạy nhiều bản api sau
// load balancer, mọi bản dùng CHUNG một bộ đếm. Đếm trong RAM thì chạy 3 bản = giới hạn x3.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// window là độ dài một cửa sổ đếm (fixed window: khung 60s cố định theo đồng hồ, vd
// 10:00:00–10:00:59, 10:01:00–10:01:59...).
const window = 60 * time.Second

// Limiter cho phép tối đa limit request mỗi cửa sổ 60s cho mỗi key.
//
// ponytail: fixed window cho phép tối đa 2× limit quanh ranh giới hai cửa sổ (10 request
// cuối 10:00:59 + 10 request đầu 10:01:00 = 20 request trong 2 giây). Đủ để chặn dò mật khẩu
// hàng loạt. Cần chặt hơn thì đổi sang sliding window (vd sorted set ZADD/ZREMRANGEBYSCORE
// theo timestamp, hoặc ước lượng từ 2 cửa sổ liền kề).
type Limiter struct {
	rdb    *redis.Client
	prefix string // vd "order-service:"
	limit  int64
}

// New tạo Limiter. limit là số request tối đa mỗi cửa sổ 60s cho mỗi key.
func New(rdb *redis.Client, prefix string, limit int) *Limiter {
	return &Limiter{rdb: rdb, prefix: prefix, limit: int64(limit)}
}

// Allow tăng bộ đếm của key trong cửa sổ hiện tại và cho biết request này có được phép không.
// key do người gọi đặt, vd "login:1.2.3.4" → key Redis "<prefix>ratelimit:login:1.2.3.4:<số cửa sổ>".
//
// Trả về:
//   - allowed: false khi đã vượt limit trong cửa sổ này.
//   - retryAfter: thời gian còn lại tới cửa sổ kế tiếp (> 0), để client biết khi nào thử lại.
//   - err: Redis lỗi. Người gọi tự chọn fail-open (cho qua) hay fail-closed (chặn).
//
// Số thứ tự cửa sổ = unix time / 60 nằm TRONG key: sang phút mới là key mới, đếm lại từ 0,
// không cần xóa gì. Key cũ tự mất nhờ EXPIRE.
//
// INCR và EXPIRE gửi chung trong MỘT transaction (MULTI/EXEC qua TxPipelined): một lượt mạng,
// và không bao giờ có chuyện INCR chạy xong mà EXPIRE thì không (vd process chết giữa hai lệnh)
// → key không TTL, bộ đếm nằm mãi, IP bị chặn vĩnh viễn. Lỗi hay gặp nhất khi tự viết rate limit.
// EXPIRE gọi lại mỗi lần cũng không sao: key thuộc về một cửa sổ, hết cửa sổ là hết dùng.
func (l *Limiter) Allow(ctx context.Context, key string) (bool, time.Duration, error) {
	now := time.Now()
	n := now.Unix() / int64(window.Seconds())
	redisKey := fmt.Sprintf("%sratelimit:%s:%d", l.prefix, key, n)

	var incr *redis.IntCmd
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		incr = p.Incr(ctx, redisKey)
		p.Expire(ctx, redisKey, window)
		return nil
	})
	if err != nil {
		return false, 0, fmt.Errorf("ratelimit: %w", err)
	}

	// Cửa sổ hiện tại kết thúc lúc (n+1)*60 giây unix.
	retryAfter := time.Unix((n+1)*int64(window.Seconds()), 0).Sub(now)
	return incr.Val() <= l.limit, retryAfter, nil
}
