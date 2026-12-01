package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/viet132pham/order-service/internal/auth"
	"github.com/viet132pham/order-service/internal/repository"
)

// testSecret là JWT secret chỉ dùng trong test (≥ 32 byte như config yêu cầu).
var testSecret = []byte("handler-test-secret-0123456789abcdef")

// testTokens là TokenManager dùng chung cho mọi test handler.
var testTokens = auth.NewTokenManager(testSecret)

// Hai user trong test. Bản in-memory không kiểm khóa ngoại, nên chỉ cần cấp token cho
// id 1 và 2, không phải đăng ký thật.
const (
	userA int64 = 1 // chủ của 2 đơn trong seededRepo
	userB int64 = 2 // không có đơn nào
)

// bearer cấp token thật cho userID và trả giá trị header Authorization.
func bearer(t *testing.T, userID int64) string {
	t.Helper()
	token, _, err := testTokens.Issue(userID)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + token
}

// signedBearer ký token với claims tùy ý (để tạo token hết hạn, sai secret...).
func signedBearer(t *testing.T, secret []byte, claims jwt.RegisteredClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + token
}

// newTestRouter dựng router thật (NewRouter) với repo đơn cho trước; users là repo rỗng.
func newTestRouter(orders repository.OrderRepository) http.Handler {
	return NewRouter(orders, repository.NewMemoryRepository(), testTokens, allowAll, okDB)
}

// seededRepo tạo repo in-memory có sẵn 2 đơn của userA:
//   - id 1: pending
//   - id 2: shipped (trạng thái cuối, dùng để thử 409)
func seededRepo(t *testing.T) *repository.MemoryRepository {
	t.Helper()
	ctx := context.Background()
	repo := repository.NewMemoryRepository()
	for i := 0; i < 2; i++ {
		_, err := repo.Create(ctx, repository.Order{
			UserID: userA,
			Status: repository.StatusPending,
			Items:  []repository.OrderItem{{ProductID: 10, Quantity: 2, Price: 50000}},
			Total:  100000,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	repo.UpdateStatus(ctx, userA, 2, repository.StatusPaid)
	repo.UpdateStatus(ctx, userA, 2, repository.StatusShipped)
	return repo
}

// failingRepo là repo giả luôn trả lỗi "nội bộ", dùng để thử nhánh 500.
// Nhúng (embed) interface để không phải viết lại mọi hàm; ghi đè 4 hàm đơn + 2 hàm user.
type failingRepo struct{ repository.OrderRepository }

var errDBDown = errors.New("db down: connection refused 10.0.0.5:5432")

func (failingRepo) Create(context.Context, repository.Order) (repository.Order, error) {
	return repository.Order{}, errDBDown
}
func (failingRepo) GetByID(context.Context, int64, int64) (repository.Order, error) {
	return repository.Order{}, errDBDown
}
func (failingRepo) List(context.Context, int64, int, int) ([]repository.Order, error) {
	return nil, errDBDown
}
func (failingRepo) UpdateStatus(context.Context, int64, int64, repository.Status) (repository.Order, error) {
	return repository.Order{}, errDBDown
}
func (failingRepo) CreateUser(context.Context, string, string) (repository.User, error) {
	return repository.User{}, errDBDown
}
func (failingRepo) GetUserByEmail(context.Context, string) (repository.User, error) {
	return repository.User{}, errDBDown
}

// nilListRepo trả nil cho List (giả lập bản Postgres quên khởi tạo slice):
// handler vẫn phải trả "data": [].
type nilListRepo struct{ repository.OrderRepository }

func (nilListRepo) List(context.Context, int64, int, int) ([]repository.Order, error) {
	return nil, nil
}

const validBody = `{"items":[{"product_id":10,"quantity":2,"price":50000},{"product_id":11,"quantity":1,"price":0}]}`

// Giá trị đặc biệt cho field authz trong bảng test.
const (
	authA    = ""        // mặc định: token hợp lệ của userA
	authB    = "user-b"  // token hợp lệ của userB
	authNone = "no-auth" // không gửi header Authorization
)

// TestOrderAPI chạy mọi dòng trong bảng "Định dạng response (CHỐT)" của TASKS.md và mục
// "API mới" (Stage 3) qua router thật (NewRouter), kiểm tra status, Content-Type, code lỗi,
// và header WWW-Authenticate với mọi 401.
func TestOrderAPI(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	expired := signedBearer(t, testSecret, jwt.RegisteredClaims{
		Subject: "1", IssuedAt: jwt.NewNumericDate(past), ExpiresAt: jwt.NewNumericDate(past.Add(auth.TokenTTL)),
	})
	otherSecret := signedBearer(t, []byte("secret-khac-hoan-toan-dai-hon-32-byte"), jwt.RegisteredClaims{
		Subject: "1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	})

	tests := []struct {
		name     string
		repo     repository.OrderRepository // nil → dùng seededRepo
		authz    string                     // header Authorization: authA (mặc định), authB, authNone hoặc giá trị thô
		method   string
		path     string
		body     string
		wantCode int
		wantErr  string                          // code lỗi mong đợi; rỗng = thành công
		check    func(t *testing.T, body []byte) // kiểm tra thêm body thành công (có thể nil)
	}{
		// ---- Xác thực (requireAuth) ----
		{name: "GET list không token", authz: authNone, method: "GET", path: "/orders", wantCode: 401, wantErr: codeUnauthorized},
		{name: "POST không token", authz: authNone, method: "POST", path: "/orders", body: validBody, wantCode: 401, wantErr: codeUnauthorized},
		{name: "GET đơn không token", authz: authNone, method: "GET", path: "/orders/1", wantCode: 401, wantErr: codeUnauthorized},
		{name: "PATCH không token", authz: authNone, method: "PATCH", path: "/orders/1/status", body: `{"status":"paid"}`, wantCode: 401, wantErr: codeUnauthorized},
		{name: "scheme Basic", authz: "Basic dXNlcjpwYXNz", method: "GET", path: "/orders", wantCode: 401, wantErr: codeUnauthorized},
		{name: "Bearer rỗng", authz: "Bearer ", method: "GET", path: "/orders", wantCode: 401, wantErr: codeUnauthorized},
		{name: "chỉ có chữ Bearer", authz: "Bearer", method: "GET", path: "/orders", wantCode: 401, wantErr: codeUnauthorized},
		{name: "token rác", authz: "Bearer abc.def.ghi", method: "GET", path: "/orders", wantCode: 401, wantErr: codeUnauthorized},
		{name: "token hết hạn", authz: expired, method: "GET", path: "/orders", wantCode: 401, wantErr: codeUnauthorized},
		{name: "token ký bằng secret khác", authz: otherSecret, method: "GET", path: "/orders", wantCode: 401, wantErr: codeUnauthorized},

		// ---- Phân quyền: user B và đơn của A ----
		{name: "B đọc đơn của A → 404", authz: authB, method: "GET", path: "/orders/1", wantCode: 404, wantErr: codeNotFound},
		{name: "B PATCH đơn của A → 404", authz: authB, method: "PATCH", path: "/orders/1/status", body: `{"status":"paid"}`, wantCode: 404, wantErr: codeNotFound},
		{name: "B list → chỉ đơn của B (rỗng)", authz: authB, method: "GET", path: "/orders", wantCode: 200, check: wantList(20, 0)},
		{name: "B tạo đơn → user_id của B", authz: authB, method: "POST", path: "/orders", body: validBody, wantCode: 201,
			check: func(t *testing.T, b []byte) {
				if o := decodeOrder(t, b); o.UserID != userB {
					t.Fatalf("user_id phải lấy từ token (2), được %d", o.UserID)
				}
			}},

		// ---- POST /orders ----
		{name: "tạo đơn hợp lệ", method: "POST", path: "/orders", body: validBody, wantCode: 201,
			check: func(t *testing.T, b []byte) {
				o := decodeOrder(t, b)
				if o.ID != 3 || o.UserID != userA || o.Status != repository.StatusPending || o.Total != 100000 || len(o.Items) != 2 {
					t.Fatalf("đơn tạo ra sai: %+v", o)
				}
			}},
		{name: "gửi user_id trong body → 400", method: "POST", path: "/orders", body: `{"user_id":1,"items":[{"product_id":1,"quantity":1,"price":1}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "JSON sai cú pháp", method: "POST", path: "/orders", body: `{"items":`, wantCode: 400, wantErr: codeValidation},
		{name: "body rỗng", method: "POST", path: "/orders", body: ``, wantCode: 400, wantErr: codeValidation},
		{name: "field lạ", method: "POST", path: "/orders", body: `{"userId":1,"items":[{"product_id":1,"quantity":1,"price":1}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "client tự gửi status", method: "POST", path: "/orders", body: `{"status":"paid","items":[{"product_id":1,"quantity":1,"price":1}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "dữ liệu thừa sau object", method: "POST", path: "/orders", body: validBody + `{}`, wantCode: 400, wantErr: codeValidation},
		{name: "sai kiểu dữ liệu", method: "POST", path: "/orders", body: `{"items":[{"product_id":"1","quantity":1,"price":1}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "body > 1MB", method: "POST", path: "/orders", body: `{` + strings.Repeat(" ", 1<<20) + `"items":[{"product_id":1,"quantity":1,"price":1}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "items rỗng", method: "POST", path: "/orders", body: `{"items":[]}`, wantCode: 400, wantErr: codeValidation},
		{name: "thiếu items", method: "POST", path: "/orders", body: `{}`, wantCode: 400, wantErr: codeValidation},
		{name: "product_id = 0", method: "POST", path: "/orders", body: `{"items":[{"product_id":0,"quantity":1,"price":1}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "quantity = 0", method: "POST", path: "/orders", body: `{"items":[{"product_id":1,"quantity":0,"price":1}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "price âm", method: "POST", path: "/orders", body: `{"items":[{"product_id":1,"quantity":1,"price":-1}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "total tràn int64", method: "POST", path: "/orders", body: `{"items":[{"product_id":1,"quantity":2,"price":9000000000000000000}]}`, wantCode: 400, wantErr: codeValidation},
		{name: "POST lỗi nội bộ", repo: failingRepo{}, method: "POST", path: "/orders", body: validBody, wantCode: 500, wantErr: codeInternal},

		// ---- GET /orders/{id} ----
		{name: "lấy đơn có sẵn", method: "GET", path: "/orders/1", wantCode: 200,
			check: func(t *testing.T, b []byte) {
				if o := decodeOrder(t, b); o.ID != 1 || o.Status != repository.StatusPending {
					t.Fatalf("đơn sai: %+v", o)
				}
			}},
		{name: "id không tồn tại", method: "GET", path: "/orders/999", wantCode: 404, wantErr: codeNotFound},
		{name: "id chữ", method: "GET", path: "/orders/abc", wantCode: 400, wantErr: codeValidation},
		{name: "id = 0", method: "GET", path: "/orders/0", wantCode: 400, wantErr: codeValidation},
		{name: "id âm", method: "GET", path: "/orders/-1", wantCode: 400, wantErr: codeValidation},
		{name: "GET lỗi nội bộ", repo: failingRepo{}, method: "GET", path: "/orders/1", wantCode: 500, wantErr: codeInternal},

		// ---- GET /orders ----
		{name: "list mặc định", method: "GET", path: "/orders", wantCode: 200, check: wantList(20, 0, 2, 1)},
		{name: "list phân trang", method: "GET", path: "/orders?limit=1&offset=1", wantCode: 200, check: wantList(1, 1, 1)},
		{name: "list limit=100 (biên trên)", method: "GET", path: "/orders?limit=100", wantCode: 200, check: wantList(100, 0, 2, 1)},
		{name: "list offset vượt quá → []", method: "GET", path: "/orders?offset=50", wantCode: 200, check: wantList(20, 50)},
		{name: "list repo rỗng → []", repo: repository.NewMemoryRepository(), method: "GET", path: "/orders", wantCode: 200, check: wantList(20, 0)},
		{name: "list repo trả nil → []", repo: nilListRepo{}, method: "GET", path: "/orders", wantCode: 200, check: wantList(20, 0)},
		{name: "limit chữ", method: "GET", path: "/orders?limit=abc", wantCode: 400, wantErr: codeValidation},
		{name: "limit = 0", method: "GET", path: "/orders?limit=0", wantCode: 400, wantErr: codeValidation},
		{name: "limit = 101", method: "GET", path: "/orders?limit=101", wantCode: 400, wantErr: codeValidation},
		{name: "offset chữ", method: "GET", path: "/orders?offset=x", wantCode: 400, wantErr: codeValidation},
		{name: "offset âm", method: "GET", path: "/orders?offset=-1", wantCode: 400, wantErr: codeValidation},
		{name: "list lỗi nội bộ", repo: failingRepo{}, method: "GET", path: "/orders", wantCode: 500, wantErr: codeInternal},

		// ---- PATCH /orders/{id}/status ----
		{name: "pending → paid", method: "PATCH", path: "/orders/1/status", body: `{"status":"paid"}`, wantCode: 200,
			check: func(t *testing.T, b []byte) {
				if o := decodeOrder(t, b); o.ID != 1 || o.Status != repository.StatusPaid {
					t.Fatalf("đơn sau cập nhật sai: %+v", o)
				}
			}},
		{name: "PATCH id chữ", method: "PATCH", path: "/orders/abc/status", body: `{"status":"paid"}`, wantCode: 400, wantErr: codeValidation},
		{name: "PATCH JSON sai", method: "PATCH", path: "/orders/1/status", body: `{status:paid}`, wantCode: 400, wantErr: codeValidation},
		{name: "PATCH field lạ", method: "PATCH", path: "/orders/1/status", body: `{"status":"paid","note":"x"}`, wantCode: 400, wantErr: codeValidation},
		{name: "status không thuộc 4 giá trị", method: "PATCH", path: "/orders/1/status", body: `{"status":"done"}`, wantCode: 400, wantErr: codeValidation},
		{name: "status rỗng", method: "PATCH", path: "/orders/1/status", body: `{}`, wantCode: 400, wantErr: codeValidation},
		{name: "PATCH id không tồn tại", method: "PATCH", path: "/orders/999/status", body: `{"status":"paid"}`, wantCode: 404, wantErr: codeNotFound},
		{name: "shipped → paid (sai luật)", method: "PATCH", path: "/orders/2/status", body: `{"status":"paid"}`, wantCode: 409, wantErr: codeInvalidTransition},
		{name: "pending → pending (chuyển sang chính nó)", method: "PATCH", path: "/orders/1/status", body: `{"status":"pending"}`, wantCode: 409, wantErr: codeInvalidTransition},
		{name: "PATCH lỗi nội bộ", repo: failingRepo{}, method: "PATCH", path: "/orders/1/status", body: `{"status":"paid"}`, wantCode: 500, wantErr: codeInternal},

		// ---- Route sai ----
		{name: "route không tồn tại", method: "GET", path: "/nope", wantCode: 404, wantErr: codeNotFound},
		{name: "sai method trên /orders", method: "DELETE", path: "/orders", wantCode: 405, wantErr: codeMethodNotAllowed},
		{name: "sai method trên /orders/{id}", method: "PUT", path: "/orders/1", wantCode: 405, wantErr: codeMethodNotAllowed},
		{name: "route lạ dưới /auth", method: "POST", path: "/auth/nope", wantCode: 404, wantErr: codeNotFound},
		{name: "GET /auth/login → 405", method: "GET", path: "/auth/login", wantCode: 405, wantErr: codeMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := tt.repo
			if repo == nil {
				repo = seededRepo(t)
			}
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			switch tt.authz {
			case authA:
				req.Header.Set("Authorization", bearer(t, userA))
			case authB:
				req.Header.Set("Authorization", bearer(t, userB))
			case authNone:
			default:
				req.Header.Set("Authorization", tt.authz)
			}
			rec := httptest.NewRecorder()
			newTestRouter(repo).ServeHTTP(rec, req)

			if rec.Code != tt.wantCode {
				t.Fatalf("muốn status %d, được %d, body=%s", tt.wantCode, rec.Code, rec.Body)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("muốn Content-Type application/json, được %q", ct)
			}
			// Mọi 401 phải kèm WWW-Authenticate: Bearer (chuẩn HTTP); response khác thì không.
			wantWWW := ""
			if rec.Code == 401 {
				wantWWW = "Bearer"
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != wantWWW {
				t.Fatalf("muốn WWW-Authenticate %q, được %q", wantWWW, got)
			}
			if tt.wantErr != "" {
				checkErrorBody(t, rec.Body.Bytes(), tt.wantErr)
				return
			}
			if tt.check != nil {
				tt.check(t, rec.Body.Bytes())
			}
		})
	}
}

// checkErrorBody: body lỗi phải có ĐÚNG 2 field error + code, code đúng như mong đợi.
// Lỗi 500 thì error phải là "internal error" và không lộ chi tiết lỗi gốc.
func checkErrorBody(t *testing.T, b []byte, wantCode string) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("body lỗi không phải JSON: %v (%s)", err, b)
	}
	msg, _ := got["error"].(string)
	if len(got) != 2 || got["code"] != wantCode || msg == "" {
		t.Fatalf("muốn {error, code=%s}, được %s", wantCode, b)
	}
	if wantCode == codeInternal && (msg != internalErrorMsg || strings.Contains(string(b), "10.0.0.5")) {
		t.Fatalf("lỗi 500 lộ chi tiết: %s", b)
	}
}

// decodeOrder giải mã body thành Order và kiểm tra created_at/updated_at là UTC
// (chuỗi kết thúc bằng "Z" theo RFC 3339).
func decodeOrder(t *testing.T, b []byte) repository.Order {
	t.Helper()
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("body không phải JSON: %v", err)
	}
	for _, k := range []string{"created_at", "updated_at"} {
		if s, _ := raw[k].(string); !strings.HasSuffix(s, "Z") {
			t.Fatalf("%s phải là RFC 3339 UTC, được %v", k, raw[k])
		}
	}
	var o repository.Order
	json.Unmarshal(b, &o)
	return o
}

// wantList trả hàm kiểm tra body list: đúng limit, offset, đúng danh sách id theo thứ tự
// (mới nhất trước: seededRepo có id 1, 2 → mặc định ra [2, 1]),
// và "data" phải là mảng JSON (kể cả khi rỗng phải là [], không được là null).
func wantList(limit, offset int, ids ...int64) func(*testing.T, []byte) {
	return func(t *testing.T, b []byte) {
		t.Helper()
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("body không phải JSON: %v", err)
		}
		if len(raw) != 3 {
			t.Fatalf("list phải có đúng 3 field data/limit/offset, được %s", b)
		}
		if string(raw["data"]) == "null" {
			t.Fatalf(`"data" là null, phải là []`)
		}
		var got listResponse
		json.Unmarshal(b, &got)
		if got.Limit != limit || got.Offset != offset || len(got.Data) != len(ids) {
			t.Fatalf("muốn limit=%d offset=%d %d đơn, được %s", limit, offset, len(ids), b)
		}
		for i, o := range got.Data {
			if o.ID != ids[i] {
				t.Fatalf("vị trí %d: muốn id %d, được %d", i, ids[i], o.ID)
			}
		}
	}
}
