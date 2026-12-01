package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/viet132pham/order-service/internal/auth"
	"github.com/viet132pham/order-service/internal/repository"
)

// Tài khoản có sẵn trong mọi case của TestAuthAPI.
const (
	seedEmail    = "an@example.com"
	seedPassword = "matkhau123"
)

// TestAuthAPI chạy mọi dòng về /auth trong mục "API mới" qua router thật (NewRouter).
// Mỗi case có repo mới với đúng 1 user (seedEmail / seedPassword).
func TestAuthAPI(t *testing.T) {
	// Hash một lần (bcrypt ~60ms, chạy -race còn chậm hơn) rồi dùng lại cho mọi case.
	seedHash, err := auth.HashPassword(seedPassword)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		users    repository.UserRepository // nil → repo mới có user seed
		path     string
		body     string
		wantCode int
		wantErr  string
		check    func(t *testing.T, body []byte)
	}{
		// ---- POST /auth/register ----
		{name: "đăng ký hợp lệ", path: "/auth/register", body: `{"email":"binh@example.com","password":"12345678"}`, wantCode: 201,
			check: wantUser("binh@example.com")},
		{name: "email được chuẩn hóa", path: "/auth/register", body: `{"email":"  Binh@Example.COM ","password":"12345678"}`, wantCode: 201,
			check: wantUser("binh@example.com")},
		{name: "mật khẩu đúng 72 byte", path: "/auth/register", body: `{"email":"c@example.com","password":"` + strings.Repeat("a", 72) + `"}`, wantCode: 201,
			check: wantUser("c@example.com")},
		{name: "email đã có → 409", path: "/auth/register", body: `{"email":"an@example.com","password":"12345678"}`, wantCode: 409, wantErr: codeEmailTaken},
		{name: "email đã có, khác hoa thường → 409", path: "/auth/register", body: `{"email":"AN@Example.com","password":"12345678"}`, wantCode: 409, wantErr: codeEmailTaken},
		{name: "email không có @", path: "/auth/register", body: `{"email":"khong-phai-email","password":"12345678"}`, wantCode: 400, wantErr: codeValidation},
		{name: "email có tên hiển thị", path: "/auth/register", body: `{"email":"An <an2@example.com>","password":"12345678"}`, wantCode: 400, wantErr: codeValidation},
		{name: "email rỗng", path: "/auth/register", body: `{"email":"","password":"12345678"}`, wantCode: 400, wantErr: codeValidation},
		{name: "email 255 ký tự", path: "/auth/register", body: `{"email":"` + strings.Repeat("a", 243) + `@example.com","password":"12345678"}`, wantCode: 400, wantErr: codeValidation},
		{name: "mật khẩu 7 byte", path: "/auth/register", body: `{"email":"d@example.com","password":"1234567"}`, wantCode: 400, wantErr: codeValidation},
		{name: "mật khẩu 73 byte", path: "/auth/register", body: `{"email":"d@example.com","password":"` + strings.Repeat("a", 73) + `"}`, wantCode: 400, wantErr: codeValidation},
		{name: "register JSON sai", path: "/auth/register", body: `{"email":`, wantCode: 400, wantErr: codeValidation},
		{name: "register field lạ", path: "/auth/register", body: `{"email":"d@example.com","password":"12345678","role":"admin"}`, wantCode: 400, wantErr: codeValidation},
		{name: "register lỗi nội bộ", users: failingRepo{}, path: "/auth/register", body: `{"email":"d@example.com","password":"12345678"}`, wantCode: 500, wantErr: codeInternal},

		// ---- POST /auth/login ----
		{name: "login đúng", path: "/auth/login", body: `{"email":"an@example.com","password":"matkhau123"}`, wantCode: 200, check: wantToken},
		{name: "login email khác hoa thường + khoảng trắng", path: "/auth/login", body: `{"email":" AN@example.com","password":"matkhau123"}`, wantCode: 200, check: wantToken},
		{name: "login sai mật khẩu", path: "/auth/login", body: `{"email":"an@example.com","password":"matkhau124"}`, wantCode: 401, wantErr: codeInvalidCredentials},
		{name: "login email không tồn tại", path: "/auth/login", body: `{"email":"khongco@example.com","password":"matkhau123"}`, wantCode: 401, wantErr: codeInvalidCredentials},
		{name: "login JSON sai", path: "/auth/login", body: `nope`, wantCode: 400, wantErr: codeValidation},
		{name: "login field lạ", path: "/auth/login", body: `{"email":"an@example.com","password":"matkhau123","x":1}`, wantCode: 400, wantErr: codeValidation},
		{name: "login lỗi nội bộ", users: failingRepo{}, path: "/auth/login", body: `{"email":"an@example.com","password":"matkhau123"}`, wantCode: 500, wantErr: codeInternal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := tt.users
			if users == nil {
				repo := repository.NewMemoryRepository()
				if _, err := repo.CreateUser(context.Background(), seedEmail, seedHash); err != nil {
					t.Fatal(err)
				}
				users = repo
			}
			req := httptest.NewRequest("POST", tt.path, strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			NewRouter(repository.NewMemoryRepository(), users, testTokens, allowAll, okDB).ServeHTTP(rec, req)

			if rec.Code != tt.wantCode {
				t.Fatalf("muốn status %d, được %d, body=%s", tt.wantCode, rec.Code, rec.Body)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("muốn Content-Type application/json, được %q", ct)
			}
			if tt.wantErr != "" {
				checkErrorBody(t, rec.Body.Bytes(), tt.wantErr)
				// Sai email và sai mật khẩu phải cùng MỘT câu lỗi (không lộ email nào đã đăng ký).
				if tt.wantErr == codeInvalidCredentials && !strings.Contains(rec.Body.String(), invalidCredentialsMsg) {
					t.Fatalf("câu lỗi phải là %q, được %s", invalidCredentialsMsg, rec.Body)
				}
				return
			}
			if tt.check != nil {
				tt.check(t, rec.Body.Bytes())
			}
		})
	}
}

// wantUser kiểm tra body register: đúng 3 field id, email, created_at (KHÔNG có
// password_hash hay bất kỳ field nào chứa hash), email đã chuẩn hóa.
func wantUser(email string) func(*testing.T, []byte) {
	return func(t *testing.T, b []byte) {
		t.Helper()
		var raw map[string]any
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("body không phải JSON: %v", err)
		}
		if _, ok := raw["password_hash"]; ok || len(raw) != 3 || strings.Contains(string(b), "$2a$") {
			t.Fatalf("response register phải có đúng id, email, created_at và không lộ hash: %s", b)
		}
		if raw["email"] != email || raw["id"] == nil {
			t.Fatalf("muốn email %q, được %s", email, b)
		}
		if s, _ := raw["created_at"].(string); !strings.HasSuffix(s, "Z") {
			t.Fatalf("created_at phải là RFC 3339 UTC, được %v", raw["created_at"])
		}
	}
}

// wantToken kiểm tra body login: token_type Bearer, expires_in 900, và access_token parse
// được ra đúng id của user seed (id 1).
func wantToken(t *testing.T, b []byte) {
	t.Helper()
	var got loginResponse
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("body không phải JSON: %v", err)
	}
	if got.TokenType != "Bearer" || got.ExpiresIn != 900 {
		t.Fatalf("muốn token_type Bearer, expires_in 900, được %s", b)
	}
	id, err := testTokens.Parse(got.AccessToken)
	if err != nil || id != 1 {
		t.Fatalf("access_token phải parse ra user 1, được %d, err=%v", id, err)
	}
}

// TestLoginThenUseToken: luồng đầy đủ qua router thật: register → login → dùng token gọi
// POST /orders → đơn mang user_id của chính user đó.
func TestLoginThenUseToken(t *testing.T) {
	repo := repository.NewMemoryRepository()
	router := NewRouter(repo, repo, testTokens, allowAll, okDB)
	do := func(method, path, body, authz string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	if rec := do("POST", "/auth/register", `{"email":"an@example.com","password":"matkhau123"}`, ""); rec.Code != 201 {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	rec := do("POST", "/auth/login", `{"email":"an@example.com","password":"matkhau123"}`, "")
	var login loginResponse
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &login) != nil {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	rec = do("POST", "/orders", validBody, "Bearer "+login.AccessToken)
	if rec.Code != 201 {
		t.Fatalf("tạo đơn: %d %s", rec.Code, rec.Body)
	}
	if o := decodeOrder(t, rec.Body.Bytes()); o.UserID != 1 {
		t.Fatalf("đơn phải thuộc user 1, được %d", o.UserID)
	}
	// Scheme viết thường vẫn được nhận (tên scheme không phân biệt hoa thường).
	if rec := do("GET", "/orders", "", "bearer "+login.AccessToken); rec.Code != 200 {
		t.Fatalf("scheme viết thường: %d %s", rec.Code, rec.Body)
	}
}
