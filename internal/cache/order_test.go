package cache

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/viet132pham/order-service/internal/repository"
)

// Test tích hợp với Redis THẬT (đọc TEST_REDIS_URL, dev là redis://localhost:6379/1).
// Không có biến này thì Skip, để `go test ./...` vẫn xanh trên máy không có Docker.
// Mỗi test dùng prefix ngẫu nhiên: không đụng key của test khác / của api dev, và không cần
// FLUSHDB (lệnh xóa cả DB Redis, rất nguy hiểm nếu lỡ trỏ nhầm DB). Key tự hết hạn sau TTL.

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

// randomPrefix trả prefix key riêng cho một test, vd "test-cache-8f3a...:".
func randomPrefix() string {
	return fmt.Sprintf("test-cache-%x:", rand.Uint64())
}

// countingRepo bọc MemoryRepository và đếm số lần GetByID chạm tới "DB" (repo bên trong).
// Test chạy tuần tự nên đếm bằng int thường là đủ.
type countingRepo struct {
	*repository.MemoryRepository
	gets int
}

func (r *countingRepo) GetByID(ctx context.Context, userID, id int64) (repository.Order, error) {
	r.gets++
	return r.MemoryRepository.GetByID(ctx, userID, id)
}

// setup tạo repo bên trong có sẵn một đơn pending của user 1, bọc bằng cache.
func setup(t *testing.T, rdb *redis.Client) (*CachedOrderRepository, *countingRepo, repository.Order) {
	t.Helper()
	inner := &countingRepo{MemoryRepository: repository.NewMemoryRepository()}
	o, err := inner.Create(context.Background(), repository.Order{
		UserID: 1,
		Status: repository.StatusPending,
		Items:  []repository.OrderItem{{ProductID: 1, Quantity: 2, Price: 50000}},
		Total:  100000,
	})
	if err != nil {
		t.Fatal(err)
	}
	return NewCachedOrderRepository(inner, rdb, randomPrefix()), inner, o
}

func TestSecondGetHitsCache(t *testing.T) {
	ctx := context.Background()
	c, inner, o := setup(t, testRedis(t))

	for i := 0; i < 2; i++ {
		got, err := c.GetByID(ctx, 1, o.ID)
		if err != nil || got.ID != o.ID || got.Total != o.Total || len(got.Items) != 1 || !got.CreatedAt.Equal(o.CreatedAt) {
			t.Fatalf("lần %d: got %+v, err %v", i+1, got, err)
		}
	}
	if inner.gets != 1 {
		t.Fatalf("repo bên trong bị gọi %d lần, muốn 1 (lần 2 phải lấy từ cache)", inner.gets)
	}
}

func TestOtherUserCachedOrderNotFound(t *testing.T) {
	ctx := context.Background()
	c, inner, o := setup(t, testRedis(t))

	if _, err := c.GetByID(ctx, 1, o.ID); err != nil { // đưa đơn vào cache
		t.Fatal(err)
	}
	if _, err := c.GetByID(ctx, 2, o.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("user 2 đọc đơn của user 1: muốn ErrNotFound, được %v", err)
	}
	if inner.gets != 1 {
		t.Fatalf("lần đọc của user 2 phải đi qua cache (hit), repo bị gọi %d lần", inner.gets)
	}
}

func TestUpdateStatusDeletesKey(t *testing.T) {
	ctx := context.Background()
	rdb := testRedis(t)
	c, _, o := setup(t, rdb)

	if _, err := c.GetByID(ctx, 1, o.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := rdb.Exists(ctx, c.key(o.ID)).Result(); n != 1 {
		t.Fatal("sau GET key phải có trong Redis")
	}
	if _, err := c.UpdateStatus(ctx, 1, o.ID, repository.StatusPaid); err != nil {
		t.Fatal(err)
	}
	if n, _ := rdb.Exists(ctx, c.key(o.ID)).Result(); n != 0 {
		t.Fatal("sau UpdateStatus key phải bị xóa")
	}
	got, err := c.GetByID(ctx, 1, o.ID)
	if err != nil || got.Status != repository.StatusPaid {
		t.Fatalf("GET sau cập nhật: status %q, err %v; muốn paid", got.Status, err)
	}
}

func TestNotFoundIsNotCached(t *testing.T) {
	ctx := context.Background()
	rdb := testRedis(t)
	c, inner, o := setup(t, rdb)

	// Đơn không tồn tại, và đơn có thật nhưng của user khác (miss cache).
	for _, tc := range []struct{ user, id int64 }{{1, 999}, {2, o.ID}} {
		if _, err := c.GetByID(ctx, tc.user, tc.id); !errors.Is(err, repository.ErrNotFound) {
			t.Fatalf("user %d id %d: muốn ErrNotFound, được %v", tc.user, tc.id, err)
		}
		if n, _ := rdb.Exists(ctx, c.key(tc.id)).Result(); n != 0 {
			t.Fatalf("id %d: ErrNotFound không được ghi vào cache", tc.id)
		}
	}
	// Chủ đơn vẫn đọc được (không bị "không có" từ lần user 2 ở trên).
	if _, err := c.GetByID(ctx, 1, o.ID); err != nil {
		t.Fatal(err)
	}
	if inner.gets != 3 {
		t.Fatalf("repo bên trong bị gọi %d lần, muốn 3", inner.gets)
	}
}

func TestKeyHasTTL(t *testing.T) {
	ctx := context.Background()
	rdb := testRedis(t)
	c, _, o := setup(t, rdb)

	if _, err := c.GetByID(ctx, 1, o.ID); err != nil {
		t.Fatal(err)
	}
	ttl, err := rdb.TTL(ctx, c.key(o.ID)).Result()
	if err != nil || ttl <= 0 || ttl > orderTTL {
		t.Fatalf("TTL = %v (err %v), muốn trong (0, 60s]", ttl, err)
	}
}

// TestRedisDown: client trỏ tới cổng không ai nghe (127.0.0.1:1) → mọi lệnh Redis lỗi,
// nhưng API vẫn trả đúng dữ liệu từ repo bên trong. Không cần TEST_REDIS_URL nên luôn chạy.
func TestRedisDown(t *testing.T) {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1, DialTimeout: time.Second})
	t.Cleanup(func() { rdb.Close() })
	c, inner, o := setup(t, rdb)

	got, err := c.GetByID(ctx, 1, o.ID)
	if err != nil || got.ID != o.ID {
		t.Fatalf("GetByID khi Redis tắt: got %+v, err %v", got, err)
	}
	if _, err := c.GetByID(ctx, 2, o.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("phân quyền khi Redis tắt: muốn ErrNotFound, được %v", err)
	}
	upd, err := c.UpdateStatus(ctx, 1, o.ID, repository.StatusPaid)
	if err != nil || upd.Status != repository.StatusPaid {
		t.Fatalf("UpdateStatus khi Redis tắt: got %+v, err %v", upd, err)
	}
	list, err := c.List(ctx, 1, 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v, err %v", list, err)
	}
	if inner.gets != 2 {
		t.Fatalf("repo bên trong bị gọi %d lần, muốn 2", inner.gets)
	}
}
