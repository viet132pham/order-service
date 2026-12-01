#!/usr/bin/env bash
# smoke.sh — smoke test cho API orders (Stage 1).
#
# Smoke test = chạy nhanh vài request thật vào server đang chạy để chắc "luồng chính còn sống",
# không thay cho unit test. Cách dùng:
#   terminal 1: make run
#   terminal 2: make smoke            (hoặc BASE_URL=http://host:port make smoke)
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

# File tạm chứa body response; trap xoá file khi script kết thúc (kể cả khi exit 1).
BODY_FILE="$(mktemp)"
trap 'rm -f "$BODY_FILE"' EXIT

STEP=""    # tên bước đang chạy, để in ra khi fail
STATUS=""  # HTTP status code của request gần nhất

# fail: in bước bị lỗi, lý do và body response, rồi dừng script.
fail() {
  echo "FAIL [$STEP]: $1"
  echo "  response: $(cat "$BODY_FILE")"
  exit 1
}

# req METHOD PATH [JSON_BODY]: gửi request, lưu body vào $BODY_FILE và status vào $STATUS.
# -w '%{http_code}' in status code ra stdout, -o ghi body vào file → tách được hai thứ.
# Lỗi hay gặp: server chưa chạy → curl trả mã 7 (connection refused); bắt bằng "|| fail"
# để in tên bước, nếu không set -e sẽ dừng script mà không nói bước nào hỏng.
req() {
  local method="$1" path="$2" data="${3:-}"
  local args=(-sS -o "$BODY_FILE" -w '%{http_code}' -X "$method" "$BASE_URL$path")
  if [[ -n "$data" ]]; then
    args+=(-H 'Content-Type: application/json' -d "$data")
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

# ok: in OK cho bước hiện tại.
ok() { echo "OK   [$STEP]"; }

# --- Bước 1: tạo đơn. 2 x 50000 = 100000 VND; server phải tự tính total và đặt status pending.
STEP="1. POST /orders → 201"
req POST /orders '{"user_id":1,"items":[{"product_id":10,"quantity":2,"price":50000}]}'
expect_status 201
expect_json '.id > 0 and .status == "pending" and .total == 100000'
ORDER_ID="$(jq -r '.id' "$BODY_FILE")"
ok

# --- Bước 2: lấy lại đơn vừa tạo theo id.
STEP="2. GET /orders/$ORDER_ID → 200"
req GET "/orders/$ORDER_ID"
expect_status 200
expect_json ".id == $ORDER_ID"
ok

# --- Bước 3: list có phân trang, phải có ít nhất đơn vừa tạo.
STEP="3. GET /orders?limit=10&offset=0 → 200"
req GET '/orders?limit=10&offset=0'
expect_status 200
expect_json '(.data | type == "array" and length >= 1) and .limit == 10 and .offset == 0'
ok

# --- Bước 4: chuyển hợp lệ pending → paid.
STEP="4. PATCH /orders/$ORDER_ID/status paid → 200"
req PATCH "/orders/$ORDER_ID/status" '{"status":"paid"}'
expect_status 200
expect_json '.status == "paid"'
ok

# --- Bước 5: chuyển không hợp lệ paid → pending (không có trong luật chuyển) → 409.
STEP="5. PATCH /orders/$ORDER_ID/status pending → 409"
req PATCH "/orders/$ORDER_ID/status" '{"status":"pending"}'
expect_status 409
expect_json '.code == "INVALID_TRANSITION"'
ok

# --- Bước 6: id không tồn tại → 404. Dùng số rất lớn để chắc chắn chưa có đơn nào.
STEP="6. GET /orders/999999999 → 404"
req GET /orders/999999999
expect_status 404
expect_json '.code == "NOT_FOUND"'
ok

echo "SMOKE TEST PASS ($BASE_URL)"
