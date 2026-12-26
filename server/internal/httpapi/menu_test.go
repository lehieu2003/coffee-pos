package httpapi_test

import (
	"net/http"
	"testing"
)

// Task 6 thay test này bằng test của nghiệp vụ menu.
func TestMenuNotImplemented(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	res := s.do(t, request{method: "GET", path: "/v1/menu", token: s.session(t, s.addUser(t, "thungan", "cashier"))})
	res.wantError(t, http.StatusNotImplemented, "not_implemented", "")
}
