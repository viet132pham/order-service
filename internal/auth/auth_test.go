package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var testSecret = []byte("test-secret-it-nhat-32-byte-0123456789")

// TestPassword: hash rồi kiểm tra đúng/sai; hai lần hash cùng mật khẩu ra chuỗi khác nhau
// (có salt ngẫu nhiên); mật khẩu > 72 byte bị từ chối thay vì cắt âm thầm.
func TestPassword(t *testing.T) {
	h1, err := HashPassword("matkhau123")
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := HashPassword("matkhau123")
	if h1 == h2 {
		t.Fatal("hai lần hash phải khác nhau (salt ngẫu nhiên)")
	}
	if strings.Contains(h1, "matkhau123") {
		t.Fatal("hash chứa mật khẩu gốc")
	}
	if !CheckPassword(h1, "matkhau123") {
		t.Fatal("mật khẩu đúng mà CheckPassword trả false")
	}
	if CheckPassword(h1, "matkhau124") || CheckPassword("hash-hong", "matkhau123") {
		t.Fatal("mật khẩu sai / hash hỏng mà CheckPassword trả true")
	}
	if _, err := HashPassword(strings.Repeat("a", 73)); err == nil {
		t.Fatal("mật khẩu 73 byte phải bị từ chối")
	}
}

// sign ký claims bằng method + key cho trước, dùng để tạo các token "xấu" trong test.
func sign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.Claims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// claimsFor tạo claims hợp lệ (còn hạn) với sub cho trước.
func claimsFor(sub string) jwt.RegisteredClaims {
	now := time.Now()
	return jwt.RegisteredClaims{
		Subject:   sub,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
	}
}

// TestIssueThenParse: token vừa cấp parse ra đúng user id, TTL 15 phút, exp - iat = 15 phút.
func TestIssueThenParse(t *testing.T) {
	m := NewTokenManager(testSecret)
	token, ttl, err := m.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if ttl != 15*time.Minute {
		t.Fatalf("muốn TTL 15 phút, được %v", ttl)
	}
	id, err := m.Parse(token)
	if err != nil || id != 42 {
		t.Fatalf("muốn id 42, được %d, err=%v", id, err)
	}

	var c jwt.RegisteredClaims
	if _, _, err := jwt.NewParser().ParseUnverified(token, &c); err != nil {
		t.Fatal(err)
	}
	if c.Subject != "42" || c.ExpiresAt.Sub(c.IssuedAt.Time) != 15*time.Minute {
		t.Fatalf("claims sai: sub=%q iat=%v exp=%v", c.Subject, c.IssuedAt, c.ExpiresAt)
	}
}

// TestParseRejects: mọi loại token xấu đều bị từ chối với ErrInvalidToken.
func TestParseRejects(t *testing.T) {
	m := NewTokenManager(testSecret)
	past := time.Now().Add(-time.Hour)

	tests := []struct {
		name  string
		token string
	}{
		{"sai chữ ký (secret khác)", sign(t, jwt.SigningMethodHS256, []byte("secret-khac-cung-dai-hon-32-byte-xxxxx"), claimsFor("1"))},
		{"hết hạn", sign(t, jwt.SigningMethodHS256, testSecret, jwt.RegisteredClaims{
			Subject: "1", IssuedAt: jwt.NewNumericDate(past), ExpiresAt: jwt.NewNumericDate(past.Add(TokenTTL)),
		})},
		{"không có exp", sign(t, jwt.SigningMethodHS256, testSecret, jwt.RegisteredClaims{Subject: "1"})},
		{"alg none", sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, claimsFor("1"))},
		// Ký bằng CÙNG secret nhưng HS512: chữ ký đúng về mặt toán, vẫn phải bị chặn vì sai thuật toán.
		{"HS512 cùng secret", sign(t, jwt.SigningMethodHS512, testSecret, claimsFor("1"))},
		{"sub chữ", sign(t, jwt.SigningMethodHS256, testSecret, claimsFor("abc"))},
		{"sub rỗng", sign(t, jwt.SigningMethodHS256, testSecret, claimsFor(""))},
		{"sub = 0", sign(t, jwt.SigningMethodHS256, testSecret, claimsFor("0"))},
		{"sub âm", sign(t, jwt.SigningMethodHS256, testSecret, claimsFor("-1"))},
		{"chuỗi rác", "khong.phai.jwt"},
		{"rỗng", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := m.Parse(tt.token)
			if !errors.Is(err, ErrInvalidToken) || id != 0 {
				t.Fatalf("muốn ErrInvalidToken và id 0, được id=%d err=%v", id, err)
			}
		})
	}
}
