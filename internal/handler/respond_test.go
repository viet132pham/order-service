package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestWriteJSON: status, header Content-Type và body đúng như dữ liệu truyền vào.
func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder() // ResponseWriter giả, ghi lại mọi thứ để kiểm tra
	writeJSON(rec, http.StatusCreated, map[string]int{"id": 1})

	if rec.Code != http.StatusCreated {
		t.Fatalf("muốn status 201, được %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("muốn Content-Type application/json, được %q", ct)
	}
	var got map[string]int
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body không phải JSON hợp lệ: %v (%s)", err, rec.Body)
	}
	if got["id"] != 1 {
		t.Fatalf("body sai: %v", got)
	}
}

// TestWriteError: mỗi loại lỗi ra đúng status và đúng format {"error","code"}.
func TestWriteError(t *testing.T) {
	tests := []struct {
		status int
		code   string
		msg    string
	}{
		{http.StatusBadRequest, codeValidation, "user_id phải > 0"},
		{http.StatusNotFound, codeNotFound, "không tìm thấy đơn"},
		{http.StatusConflict, codeInvalidTransition, "không thể chuyển shipped sang paid"},
		{http.StatusMethodNotAllowed, codeMethodNotAllowed, "method not allowed"},
		{http.StatusUnauthorized, codeUnauthorized, "missing or invalid access token"},
		{http.StatusUnauthorized, codeInvalidCredentials, invalidCredentialsMsg},
		{http.StatusConflict, codeEmailTaken, "email already registered"},
		{http.StatusTooManyRequests, codeRateLimited, "too many login attempts, try again later"},
		{http.StatusServiceUnavailable, codeUnavailable, "database unavailable"},
		{http.StatusInternalServerError, codeInternal, internalErrorMsg},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeError(rec, tt.status, tt.code, tt.msg)

			if rec.Code != tt.status {
				t.Fatalf("muốn status %d, được %d", tt.status, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("muốn Content-Type application/json, được %q", ct)
			}
			// Giải mã vào map để chắc body có ĐÚNG 2 field, không thừa không thiếu.
			var got map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("body không phải JSON hợp lệ: %v", err)
			}
			want := map[string]string{"error": tt.msg, "code": tt.code}
			if len(got) != 2 || got["error"] != want["error"] || got["code"] != want["code"] {
				t.Fatalf("muốn %v, được %v", want, got)
			}
		})
	}
}

// TestWriteJSONEncodeFail: dữ liệu không mã hóa được (channel) → 500 INTERNAL,
// không được gửi status gốc (200) kèm body hỏng.
func TestWriteJSONEncodeFail(t *testing.T) {
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, make(chan int))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("muốn status 500, được %d", rec.Code)
	}
	var got errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Code != codeInternal || got.Error != internalErrorMsg {
		t.Fatalf("muốn body lỗi INTERNAL, được %s (err=%v)", rec.Body, err)
	}
}

// TestWriteInternalError: chi tiết lỗi KHÔNG được lọt ra body, client chỉ thấy "internal error".
func TestWriteInternalError(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/orders", nil)
	writeInternalError(rec, req, errors.New("pq: password authentication failed"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("muốn status 500, được %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("lộ chi tiết lỗi ra client: %s", rec.Body)
	}
	var got errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Error != internalErrorMsg || got.Code != codeInternal {
		t.Fatalf("body sai: %s", rec.Body)
	}
}
