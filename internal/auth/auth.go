// Package auth chứa logic xác thực: hash/kiểm tra mật khẩu (bcrypt) và tạo/kiểm tra
// JWT (JSON Web Token). Package này KHÔNG biết gì về HTTP: handler gọi vào đây.
package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// TokenTTL là thời gian sống của access token. Hằng số, không đưa vào cấu hình (theo spec).
// Ngắn (15 phút) để token bị lộ thì cũng chỉ dùng được trong thời gian ngắn.
const TokenTTL = 15 * time.Minute

// ErrInvalidToken là lỗi chung cho mọi token không dùng được (sai chữ ký, hết hạn, sai
// thuật toán, sub hỏng...). Handler chỉ cần errors.Is(err, ErrInvalidToken) → 401;
// lý do chi tiết nằm trong chuỗi lỗi bọc bên ngoài (để log, không trả cho client).
var ErrInvalidToken = errors.New("invalid token")

// HashPassword băm mật khẩu bằng bcrypt với bcrypt.DefaultCost (10).
//
// bcrypt cố ý CHẬM (~50-100ms mỗi lần) và tự sinh salt ngẫu nhiên, nhét salt vào chuỗi kết
// quả. Nhờ vậy kẻ lấy được bảng users cũng không dò nhanh mật khẩu bằng bảng tra sẵn.
// Lỗi hay gặp: mật khẩu > 72 byte. bcrypt chỉ dùng 72 byte đầu; bản x/crypto mới trả
// bcrypt.ErrPasswordTooLong thay vì cắt âm thầm. Handler đã chặn > 72 byte trước đó.
func HashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(h), nil
}

// CheckPassword trả true nếu password khớp với hash (do HashPassword tạo).
// bcrypt so sánh theo thời gian hằng (constant time), không lộ "đúng được mấy ký tự".
// hash hỏng hay sai định dạng cũng trả false (không phân biệt với sai mật khẩu).
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// TokenManager tạo và kiểm tra JWT ký bằng HS256 (HMAC-SHA256 với một secret chung).
//
// HS256 = cùng một secret dùng để ký và để kiểm tra. Ai có secret là ký được token cho
// bất kỳ user nào, nên JWT_SECRET phải giữ kín và đủ dài (config bắt buộc ≥ 32 byte).
type TokenManager struct {
	secret []byte
}

// NewTokenManager tạo TokenManager với secret cho trước.
// Không kiểm tra độ dài ở đây: config.Load() đã chặn secret < 32 byte lúc khởi động.
func NewTokenManager(secret []byte) *TokenManager {
	return &TokenManager{secret: secret}
}

// Issue tạo access token cho userID. Claims:
//   - sub: user id dạng chuỗi số (chuẩn JWT quy định sub là chuỗi),
//   - iat: thời điểm tạo, exp: iat + 15 phút.
//
// Trả thêm expiresIn để handler điền "expires_in" (giây) trong response login.
func (m *TokenManager) Issue(userID int64) (string, time.Duration, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(TokenTTL)),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", 0, fmt.Errorf("sign token: %w", err)
	}
	return token, TokenTTL, nil
}

// Parse kiểm tra token và trả user id trong claim "sub". Mọi lỗi đều bọc ErrInvalidToken.
//
// Các lớp kiểm tra (đều BẮT BUỘC, thiếu cái nào là có lỗ hổng):
//   - WithValidMethods(HS256): chỉ nhận đúng thuật toán HS256. Chặn "alg: none" (token
//     không chữ ký) và chặn token dùng thuật toán khác (vd HS512, RS256) mà server không định.
//   - WithExpirationRequired: token KHÔNG có exp bị từ chối. Mặc định thư viện chỉ kiểm tra
//     exp NẾU có, nên token không có exp sẽ sống mãi mãi.
//   - Chữ ký và exp do thư viện kiểm tra; sub phải parse ra số nguyên > 0.
func (m *TokenManager) Parse(tokenString string) (int64, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(tokenString, &claims,
		// keyFunc: trả secret để thư viện kiểm tra chữ ký.
		func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userID <= 0 {
		return 0, fmt.Errorf("%w: sub %q is not a positive integer", ErrInvalidToken, claims.Subject)
	}
	return userID, nil
}
