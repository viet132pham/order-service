package repository

import "testing"

// TestMemoryRepository chạy bộ test chung (repotest_test.go) trên bản in-memory.
// Mỗi lần newRepo được gọi trả một repo mới tinh, ID bắt đầu từ 1.
func TestMemoryRepository(t *testing.T) {
	runRepositoryTests(t, func(*testing.T) OrderRepository {
		return NewMemoryRepository()
	})
}

// TestMemoryUserRepository chạy bộ test chung của UserRepository trên bản in-memory.
func TestMemoryUserRepository(t *testing.T) {
	runUserRepositoryTests(t, func(*testing.T) UserRepository {
		return NewMemoryRepository()
	})
}

// TestStatusValid: 4 trạng thái hợp lệ, chuỗi lạ thì không.
// Không phụ thuộc bản cài đặt nào nên không nằm trong bộ test chung.
func TestStatusValid(t *testing.T) {
	for _, s := range []Status{StatusPending, StatusPaid, StatusShipped, StatusCancelled} {
		if !s.Valid() {
			t.Errorf("%s phải hợp lệ", s)
		}
	}
	for _, s := range []Status{"", "done", "PAID"} {
		if s.Valid() {
			t.Errorf("%q không được hợp lệ", s)
		}
	}
}
