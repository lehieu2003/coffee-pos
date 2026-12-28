package httpapi_test

import (
	"net/http"
	"testing"
)

// App cần biết chính header này sai, vì yêu cầu không có khóa thì không gửi lại an toàn được.
func TestIdempotencyKeyRequired(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "thungan", "cashier"))
	for name, key := range map[string]string{"thiếu": "", "sai dạng": "sai"} {
		t.Run(name, func(t *testing.T) {
			s.do(t, request{method: "POST", path: "/v1/shifts", token: token, body: `{"opening_cash":0}`, idempotencyKey: key}).
				wantError(t, http.StatusBadRequest, "invalid_request", "Idempotency-Key")
		})
	}
}
