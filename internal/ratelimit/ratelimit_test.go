package ratelimit

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Test với Redis THẬT (TEST_REDIS_URL), không có thì Skip. Prefix ngẫu nhiên, không FLUSHDB.
//
// Lưu ý fixed window: nếu test chạy đúng lúc chuyển phút thì bộ đếm reset giữa chừng và test
// "lần 11 bị chặn" có thể fail. Xác suất rất nhỏ (test mất vài ms); chạy lại là qua.

// testRedis mở client tới TEST_REDIS_URL, tự đóng khi test xong. Không có biến → Skip.
func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("bỏ qua test Redis: chưa đặt TEST_REDIS_URL")
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatalf("TEST_REDIS_URL không hợp lệ: %v", err)
	}
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { rdb.Close() })
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("không kết nối được TEST_REDIS_URL: %v", err)
	}
	return rdb
}

func newTestLimiter(rdb *redis.Client) *Limiter {
	return New(rdb, fmt.Sprintf("test-rl-%x:", rand.Uint64()), 10)
}

func TestLimitAndRetryAfter(t *testing.T) {
	ctx := context.Background()
	l := newTestLimiter(testRedis(t))

	for i := 1; i <= 10; i++ {
		ok, _, err := l.Allow(ctx, "login:1.1.1.1")
		if err != nil || !ok {
			t.Fatalf("lần %d phải được phép: ok=%v err=%v", i, ok, err)
		}
	}
	ok, retry, err := l.Allow(ctx, "login:1.1.1.1")
	if err != nil || ok {
		t.Fatalf("lần 11 phải bị chặn: ok=%v err=%v", ok, err)
	}
	if retry <= 0 || retry > window {
		t.Fatalf("retryAfter = %v, muốn trong (0, 60s]", retry)
	}

	// IP khác có bộ đếm riêng.
	if ok, _, err := l.Allow(ctx, "login:2.2.2.2"); err != nil || !ok {
		t.Fatalf("IP khác phải được phép: ok=%v err=%v", ok, err)
	}
}

func TestKeyHasTTL(t *testing.T) {
	ctx := context.Background()
	rdb := testRedis(t)
	l := newTestLimiter(rdb)

	if _, _, err := l.Allow(ctx, "login:3.3.3.3"); err != nil {
		t.Fatal(err)
	}
	keys, err := rdb.Keys(ctx, l.prefix+"ratelimit:login:3.3.3.3:*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatalf("muốn đúng 1 key, được %v (err %v)", keys, err)
	}
	ttl, err := rdb.TTL(ctx, keys[0]).Result()
	if err != nil || ttl <= 0 || ttl > window {
		t.Fatalf("TTL = %v (err %v), muốn trong (0, 60s]", ttl, err)
	}
}

// TestRedisDown: Redis tắt → Allow trả lỗi (quyết định fail-open là việc của middleware).
func TestRedisDown(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1, DialTimeout: time.Second})
	t.Cleanup(func() { rdb.Close() })

	if _, _, err := New(rdb, "x:", 10).Allow(context.Background(), "login:1.1.1.1"); err == nil {
		t.Fatal("Redis tắt phải trả lỗi")
	}
}
