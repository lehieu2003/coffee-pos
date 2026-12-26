package httpapi_test

import (
	"net/http"
	"testing"
)

// Task 5 thay test này bằng test của nghiệp vụ nhân viên.
func TestStaffNotImplemented(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	res := s.do(t, request{method: "GET", path: "/v1/staff", token: s.session(t, s.addUser(t, "quanly", "manager"))})
	res.wantError(t, http.StatusNotImplemented, "not_implemented", "")
}
