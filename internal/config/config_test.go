package config

import (
	"strings"
	"testing"
)

const goodSecret = "0123456789abcdef0123456789abcdef" // đúng 32 byte

const (
	goodRedis     = "redis://localhost:6379/2"
	redisPassword = "matkhau-redis-bi-mat"
)

// TestLoad: t.Setenv đặt biến môi trường chỉ trong test này rồi tự khôi phục khi xong.
// Đặt chuỗi rỗng = coi như thiếu (Load dùng os.Getenv, rỗng và không có là như nhau).
func TestLoad(t *testing.T) {
	tests := []struct {
		name       string
		port, db   string
		secret     string
		redis      string   // rỗng = thiếu REDIS_URL
		wantErrHas []string // rỗng = không lỗi
		wantPort   string
	}{
		{name: "đủ biến, PORT mặc định", db: "postgres://x", secret: goodSecret, redis: goodRedis, wantPort: "8080"},
		{name: "PORT tự đặt", port: "9000", db: "postgres://x", secret: goodSecret, redis: goodRedis, wantPort: "9000"},
		{name: "thiếu DATABASE_URL", secret: goodSecret, redis: goodRedis, wantErrHas: []string{"DATABASE_URL"}},
		{name: "thiếu JWT_SECRET", db: "postgres://x", redis: goodRedis, wantErrHas: []string{"JWT_SECRET"}},
		{name: "thiếu cả ba → báo cả ba", wantErrHas: []string{"DATABASE_URL", "JWT_SECRET", "REDIS_URL"}},
		{name: "JWT_SECRET 31 byte", db: "postgres://x", secret: goodSecret[:31], redis: goodRedis, wantErrHas: []string{"JWT_SECRET", "32"}},
		{name: "thiếu REDIS_URL", db: "postgres://x", secret: goodSecret, wantErrHas: []string{"REDIS_URL"}},
		{name: "REDIS_URL sai scheme", db: "postgres://x", secret: goodSecret, redis: "http://localhost:6379/0", wantErrHas: []string{"REDIS_URL"}},
		{name: "REDIS_URL sai cú pháp, không lộ mật khẩu", db: "postgres://x", secret: goodSecret, redis: "redis://:" + redisPassword + "@host:abc/0", wantErrHas: []string{"REDIS_URL"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PORT", tt.port)
			t.Setenv("DATABASE_URL", tt.db)
			t.Setenv("JWT_SECRET", tt.secret)
			t.Setenv("REDIS_URL", tt.redis)

			cfg, err := Load()
			if len(tt.wantErrHas) == 0 {
				if err != nil {
					t.Fatalf("không muốn lỗi, được %v", err)
				}
				if cfg.Port != tt.wantPort || cfg.DatabaseURL != tt.db || string(cfg.JWTSecret) != tt.secret {
					t.Fatalf("cấu hình sai: %+v", cfg)
				}
				if cfg.Redis == nil || cfg.Redis.Addr != "localhost:6379" || cfg.Redis.DB != 2 {
					t.Fatalf("Redis options sai: %+v", cfg.Redis)
				}
				return
			}
			if err == nil {
				t.Fatal("muốn lỗi, được nil")
			}
			for _, s := range tt.wantErrHas {
				if !strings.Contains(err.Error(), s) {
					t.Fatalf("lỗi phải nhắc %q, được %q", s, err)
				}
			}
			// Không bao giờ in giá trị secret ra lỗi.
			if tt.secret != "" && strings.Contains(err.Error(), tt.secret) {
				t.Fatalf("lỗi lộ giá trị JWT_SECRET: %q", err)
			}
			if strings.Contains(err.Error(), redisPassword) {
				t.Fatalf("lỗi lộ mật khẩu trong REDIS_URL: %q", err)
			}
		})
	}
}
