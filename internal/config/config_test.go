package config

import (
	"strings"
	"testing"
)

const goodSecret = "0123456789abcdef0123456789abcdef" // đúng 32 byte

// TestLoad: t.Setenv đặt biến môi trường chỉ trong test này rồi tự khôi phục khi xong.
// Đặt chuỗi rỗng = coi như thiếu (Load dùng os.Getenv, rỗng và không có là như nhau).
func TestLoad(t *testing.T) {
	tests := []struct {
		name       string
		port, db   string
		secret     string
		wantErrHas []string // rỗng = không lỗi
		wantPort   string
	}{
		{name: "đủ biến, PORT mặc định", db: "postgres://x", secret: goodSecret, wantPort: "8080"},
		{name: "PORT tự đặt", port: "9000", db: "postgres://x", secret: goodSecret, wantPort: "9000"},
		{name: "thiếu DATABASE_URL", secret: goodSecret, wantErrHas: []string{"DATABASE_URL"}},
		{name: "thiếu JWT_SECRET", db: "postgres://x", wantErrHas: []string{"JWT_SECRET"}},
		{name: "thiếu cả hai → báo cả hai", wantErrHas: []string{"DATABASE_URL", "JWT_SECRET"}},
		{name: "JWT_SECRET 31 byte", db: "postgres://x", secret: goodSecret[:31], wantErrHas: []string{"JWT_SECRET", "32"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PORT", tt.port)
			t.Setenv("DATABASE_URL", tt.db)
			t.Setenv("JWT_SECRET", tt.secret)

			cfg, err := Load()
			if len(tt.wantErrHas) == 0 {
				if err != nil {
					t.Fatalf("không muốn lỗi, được %v", err)
				}
				if cfg.Port != tt.wantPort || cfg.DatabaseURL != tt.db || string(cfg.JWTSecret) != tt.secret {
					t.Fatalf("cấu hình sai: %+v", cfg)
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
		})
	}
}
