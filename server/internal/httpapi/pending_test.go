package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Operation đã có trong hợp đồng nhưng chưa viết. Viết xong operation nào thì bỏ dòng đó.
func TestPendingOperationsReturnNotImplemented(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "quanly", "manager"))
	lines := []any{object{"variant_id": uuid.New(), "modifier_ids": []any{}, "quantity": 1, "note": ""}}

	for route, body := range map[string]any{
		"POST /v1/orders/quote":          object{"lines": lines},
		"POST /v1/orders":                object{"lines": lines, "expected_total": 0},
		"POST /v1/orders/{id}/payment":   object{"method": "cash", "tendered": 0},
		"POST /v1/orders/{id}/cancel":    object{"reason": "Khách đổi ý"},
		"GET /v1/orders":                 nil,
		"GET /v1/orders/{id}":            nil,
		"GET /v1/settings":               nil,
		"GET /v1/shifts/current":         nil,
		"POST /v1/shifts":                object{"opening_cash": 0},
		"POST /v1/shifts/{id}/movements": object{"kind": "in", "amount": 1, "reason": "Thêm tiền lẻ"},
		"POST /v1/shifts/{id}/counts":    object{"counted_cash": 0},
		"POST /v1/shifts/{id}/close":     object{"count_id": uuid.New()},
		"GET /v1/shifts":                 nil,
		"GET /v1/events":                 nil,
		"PUT /v1/settings": object{
			"shop_name": "Quán", "address": "", "phone": "", "receipt_footer": "", "public_url": "", "version": 1,
		},
	} {
		method, path, _ := strings.Cut(route, " ")
		in := request{method: method, path: strings.ReplaceAll(path, "{id}", uuid.NewString()), token: token, idempotencyKey: uuid.NewString()}
		if body != nil {
			in.body = toJSON(t, body)
		}
		t.Run(route, func(t *testing.T) {
			s.do(t, in).wantError(t, http.StatusNotImplemented, "not_implemented", "")
		})
	}
}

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
