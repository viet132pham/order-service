#!/usr/bin/env bash
# smoke.sh — smoke test cho API orders có đăng nhập JWT (Stage 3) + cache Redis (Stage 4).
#
# Smoke test = chạy nhanh vài request thật vào server đang chạy để chắc "luồng chính còn sống",
# không thay cho unit test. Cách dùng:
#   terminal 1: make run
#   terminal 2: make smoke            (hoặc BASE_URL=http://host:port make smoke)
#
# Luồng: register A → login A lấy token → thao tác đơn kèm header Authorization
#        → register + login B → B không xem được đơn của A.
# Mỗi lần chạy dùng email mới (hậu tố ngẫu nhiên) nên chạy bao nhiêu lần cũng không trùng.
# Mỗi lần chạy gọi /auth/login 3 lần (giới hạn 10 lần/phút/IP), nên chạy liền 3 lần trong một phút
# vẫn qua. CỐ Ý không có bước "login tới khi bị 429": bước đó làm cạn giới hạn, lần chạy ngay sau sẽ fail.
# Mật khẩu trong file này là giá trị test, không phải secret.
#
# Cần: curl, jq. Sai ở bước nào thì in tên bước + response rồi exit 1.

# -e: lệnh lỗi là dừng; -u: dùng biến chưa gán là lỗi (bắt lỗi gõ sai tên biến);
# -o pipefail: lỗi ở giữa pipe (a | b) cũng tính là lỗi, không bị lệnh cuối che mất.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"

# Kiểm tra công cụ trước, để báo lỗi rõ ràng thay vì "command not found" giữa chừng.
for tool in curl jq; do
  command -v "$tool" >/dev/null || { echo "THIẾU công cụ: $tool"; exit 1; }
done

# File tạm chứa body và header response; trap xoá khi script kết thúc (kể cả khi exit 1).
BODY_FILE="$(mktemp)"
HEADER_FILE="$(mktemp)"
trap 'rm -f "$BODY_FILE" "$HEADER_FILE"' EXIT

STEP=""    # tên bước đang chạy, để in ra khi fail
STATUS=""  # HTTP status code của request gần nhất

# Email ngẫu nhiên: giây hiện tại + $RANDOM. Nếu dùng email cố định thì lần chạy thứ hai
# bước register trả 409 thay vì 201 và smoke fail dù server đúng.
SUFFIX="$(date +%s)-$RANDOM"
EMAIL_A="smoke-a-$SUFFIX@example.com"
EMAIL_B="smoke-b-$SUFFIX@example.com"
PASSWORD="smoke-test-password"  # ≥ 8 byte theo luật của API; chỉ là giá trị test

# fail: in bước bị lỗi, lý do và body response, rồi dừng script.
fail() {
  echo "FAIL [$STEP]: $1"
  echo "  response: $(cat "$BODY_FILE")"
  exit 1
}

# req METHOD PATH [JSON_BODY] [TOKEN]: gửi request, lưu body vào $BODY_FILE, header vào
# $HEADER_FILE và status vào $STATUS. Có TOKEN thì gửi kèm "Authorization: Bearer <TOKEN>".
# Không có body mà cần token thì truyền '' ở vị trí thứ 3: req GET /orders '' "$TOKEN".
# -w '%{http_code}' in status code ra stdout, -o ghi body vào file → tách được hai thứ.
# Lỗi hay gặp: server chưa chạy → curl trả mã 7 (connection refused); bắt bằng "|| fail"
# để in tên bước, nếu không set -e sẽ dừng script mà không nói bước nào hỏng.
req() {
  local method="$1" path="$2" data="${3:-}" token="${4:-}"
  local args=(-sS -o "$BODY_FILE" -D "$HEADER_FILE" -w '%{http_code}' -X "$method" "$BASE_URL$path")
  if [[ -n "$data" ]]; then
    args+=(-H 'Content-Type: application/json' -d "$data")
  fi
  if [[ -n "$token" ]]; then
    args+=(-H "Authorization: Bearer $token")
  fi
  : >"$BODY_FILE"  # xoá body cũ, tránh in nhầm response của bước trước
  STATUS="$(curl "${args[@]}")" || fail "không gọi được $BASE_URL (server đã chạy chưa?)"
}

# expect_status CODE: status thực tế phải bằng CODE.
expect_status() {
  [[ "$STATUS" == "$1" ]] || fail "mong đợi HTTP $1, nhận $STATUS"
}

# expect_json FILTER: biểu thức jq phải trả true. jq -e trả mã lỗi khi kết quả là false/null,
# nên cũng bắt được trường hợp body không phải JSON hoặc thiếu field.
expect_json() {
  jq -e "$1" "$BODY_FILE" >/dev/null 2>&1 || fail "body không thoả: $1"
}

# creds EMAIL [PASSWORD]: tạo body {"email","password"} bằng jq thay vì nối chuỗi tay,
# để jq tự escape (nối tay dễ hỏng JSON nếu giá trị có dấu " hoặc \).
creds() {
  jq -nc --arg e "$1" --arg p "${2:-$PASSWORD}" '{email: $e, password: $p}'
}

# login EMAIL: đăng nhập, kiểm tra 200 và đủ field token. Token nằm trong $BODY_FILE,
# người gọi tự lấy bằng jq. KHÔNG viết dạng TOKEN="$(login ...)": khi đó login chạy trong
# subshell, thông báo FAIL bị nuốt vào biến TOKEN và người chạy không thấy bước nào hỏng.
login() {
  req POST /auth/login "$(creds "$1")"
  expect_status 200
  expect_json '(.access_token | type == "string" and length > 0) and .token_type == "Bearer" and .expires_in == 900'
}

# ok: in OK cho bước hiện tại.
ok() { echo "OK   [$STEP]"; }

# --- Bước 1: đăng ký user A. Response KHÔNG được chứa password_hash.
STEP="1. POST /auth/register A → 201"
req POST /auth/register "$(creds "$EMAIL_A")"
expect_status 201
expect_json ".id > 0 and .email == \"$EMAIL_A\" and (has(\"password_hash\") | not)"
USER_A_ID="$(jq -r '.id' "$BODY_FILE")"
ok

# --- Bước 2: đăng ký lại cùng email → 409.
STEP="2. POST /auth/register A lần nữa → 409"
req POST /auth/register "$(creds "$EMAIL_A")"
expect_status 409
expect_json '.code == "EMAIL_TAKEN"'
ok

# --- Bước 3: sai mật khẩu → 401 INVALID_CREDENTIALS (cùng mã với sai email, không lộ email nào tồn tại).
STEP="3. POST /auth/login sai mật khẩu → 401"
req POST /auth/login "$(creds "$EMAIL_A" wrong-password)"
expect_status 401
expect_json '.code == "INVALID_CREDENTIALS"'
ok

# --- Bước 4: login đúng → 200, lấy token dùng cho các bước sau.
STEP="4. POST /auth/login A → 200"
login "$EMAIL_A"
TOKEN_A="$(jq -r '.access_token' "$BODY_FILE")"
ok

# --- Bước 5: gọi /orders không token → 401 UNAUTHORIZED kèm header WWW-Authenticate: Bearer.
# grep -i vì tên header không phân biệt hoa thường.
STEP="5. GET /orders không token → 401"
req GET /orders
expect_status 401
expect_json '.code == "UNAUTHORIZED"'
grep -qi '^www-authenticate: bearer' "$HEADER_FILE" || fail "thiếu header WWW-Authenticate: Bearer"
ok

# --- Bước 6: tạo đơn, body KHÔNG có user_id (server lấy từ token). 2 x 50000 = 100000 VND.
STEP="6. POST /orders → 201"
req POST /orders '{"items":[{"product_id":10,"quantity":2,"price":50000}]}' "$TOKEN_A"
expect_status 201
expect_json ".id > 0 and .user_id == $USER_A_ID and .status == \"pending\" and .total == 100000"
ORDER_ID="$(jq -r '.id' "$BODY_FILE")"
ok

# --- Bước 7: lấy lại đơn vừa tạo theo id.
STEP="7. GET /orders/$ORDER_ID → 200"
req GET "/orders/$ORDER_ID" '' "$TOKEN_A"
expect_status 200
expect_json ".id == $ORDER_ID"
ok

# --- Bước 8: list. A là user mới nên chỉ có đúng 1 đơn vừa tạo; thấy đơn khác là lọc theo user hỏng.
STEP="8. GET /orders?limit=10&offset=0 → 200"
req GET '/orders?limit=10&offset=0' '' "$TOKEN_A"
expect_status 200
expect_json "(.data | length == 1 and .[0].id == $ORDER_ID) and .limit == 10 and .offset == 0"
ok

# --- Bước 9: chuyển hợp lệ pending → paid.
STEP="9. PATCH /orders/$ORDER_ID/status paid → 200"
req PATCH "/orders/$ORDER_ID/status" '{"status":"paid"}' "$TOKEN_A"
expect_status 200
expect_json '.status == "paid"'
ok

# --- Bước 10: đọc lại đơn sau khi PATCH → phải thấy paid. Bước 7 đã GET đơn này lúc còn pending,
# nên (từ Stage 4) bản pending đang nằm trong cache Redis. Nếu PATCH quên xóa key cache thì
# bước này nhận "pending" cũ (tới 60s, theo TTL) → bắt được lỗi cache không bị xóa.
STEP="10. GET /orders/$ORDER_ID sau PATCH → status paid"
req GET "/orders/$ORDER_ID" '' "$TOKEN_A"
expect_status 200
expect_json ".id == $ORDER_ID and .status == \"paid\""
ok

# --- Bước 11: chuyển không hợp lệ paid → pending (không có trong luật chuyển) → 409.
STEP="11. PATCH /orders/$ORDER_ID/status pending → 409"
req PATCH "/orders/$ORDER_ID/status" '{"status":"pending"}' "$TOKEN_A"
expect_status 409
expect_json '.code == "INVALID_TRANSITION"'
ok

# --- Bước 12: id không tồn tại → 404. Dùng số rất lớn để chắc chắn chưa có đơn nào.
STEP="12. GET /orders/999999999 → 404"
req GET /orders/999999999 '' "$TOKEN_A"
expect_status 404
expect_json '.code == "NOT_FOUND"'
ok

# --- Bước 13: user B đọc đơn của A → 404 (không phải 403, để không lộ đơn đó có tồn tại).
STEP="13. register + login B; B GET /orders/$ORDER_ID → 404"
req POST /auth/register "$(creds "$EMAIL_B")"
expect_status 201
login "$EMAIL_B"
TOKEN_B="$(jq -r '.access_token' "$BODY_FILE")"
req GET "/orders/$ORDER_ID" '' "$TOKEN_B"
expect_status 404
expect_json '.code == "NOT_FOUND"'
ok

echo "SMOKE TEST PASS ($BASE_URL)"
