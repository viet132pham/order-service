// Package config đọc cấu hình của api từ biến môi trường (theo 12-factor app: cấu hình
// nằm ở môi trường, không viết cứng trong code, để cùng một bản build chạy được ở dev,
// CI, production chỉ bằng cách đổi biến môi trường).
package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/redis/go-redis/v9"
)

// MinJWTSecretLen là độ dài tối thiểu (byte) của JWT_SECRET. HS256 dùng khóa 256 bit
// = 32 byte; secret ngắn hơn thì dò (brute-force) được, kẻ tấn công tự ký token cho bất kỳ ai.
const MinJWTSecretLen = 32

// Config là cấu hình đã đọc và kiểm tra xong.
// KHÔNG log nguyên struct này: DatabaseURL chứa mật khẩu DB, JWTSecret là khóa ký token,
// Redis.Password là mật khẩu Redis.
type Config struct {
	Port        string         // cổng HTTP, mặc định "8080"
	DatabaseURL string         // bắt buộc
	JWTSecret   []byte         // bắt buộc, ≥ 32 byte
	Redis       *redis.Options // từ REDIS_URL (bắt buộc), đã parse sẵn để main tạo client
}

// Load đọc PORT, DATABASE_URL, JWT_SECRET, REDIS_URL và kiểm tra.
//
// Thiếu/sai nhiều biến thì báo HẾT trong một lỗi (errors.Join), để người chạy sửa một lần
// thay vì sửa xong biến này mới thấy lỗi biến kia.
// Câu lỗi chỉ nêu TÊN biến và độ dài, không bao giờ in giá trị (có thể là secret).
func Load() (Config, error) {
	cfg := Config{
		Port:        os.Getenv("PORT"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   []byte(os.Getenv("JWT_SECRET")),
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}

	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("thiếu biến môi trường DATABASE_URL"))
	}
	switch {
	case len(cfg.JWTSecret) == 0:
		errs = append(errs, errors.New("thiếu biến môi trường JWT_SECRET (tạo bằng: openssl rand -hex 32)"))
	case len(cfg.JWTSecret) < MinJWTSecretLen:
		errs = append(errs, fmt.Errorf("JWT_SECRET phải dài ít nhất %d byte, hiện có %d byte", MinJWTSecretLen, len(cfg.JWTSecret)))
	}
	// REDIS_URL dạng redis://[:mật_khẩu@]host:port/số_db, vd redis://localhost:6379/0.
	// KHÔNG bọc lỗi của redis.ParseURL: khi URL sai cú pháp, lỗi của net/url in NGUYÊN chuỗi
	// URL, kể cả mật khẩu (đã thử: `parse "redis://u:MẬT_KHẨU@host:abc/0": invalid port`).
	if redisURL := os.Getenv("REDIS_URL"); redisURL == "" {
		errs = append(errs, errors.New("thiếu biến môi trường REDIS_URL"))
	} else if opt, err := redis.ParseURL(redisURL); err != nil {
		errs = append(errs, errors.New("REDIS_URL không hợp lệ (dạng đúng: redis://[:password@]host:port/db)"))
	} else {
		cfg.Redis = opt
	}
	// errors.Join(nil...) trả nil khi không có lỗi nào.
	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
