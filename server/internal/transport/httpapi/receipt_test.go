package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const receiptToken = "hoadon-AAAAAAAAAAAAAA_" //nolint:gosec // mã giả cho test

// addReceipt thêm một đơn đã trả tiền mặt.
func (s server) addReceipt(t *testing.T) {
	t.Helper()
	user := s.addUser(t, "thungan-hoadon", "cashier")
	s.exec(t, "INSERT INTO shifts (opening_cash, opened_by) VALUES (0, $1)", user)
	s.exec(t, `INSERT INTO orders (business_day, number, status, payment_status, subtotal, total, receipt_token, created_by, created_at)
		VALUES ('2026-12-27', 1, 'PENDING_PAYMENT', 'UNPAID', 35000, 35000, $1, $2, '2026-12-27 01:00Z')`, receiptToken, user)
	s.exec(t, `INSERT INTO payments (order_id, shift_id, method, demo, amount, tendered, confirmed_by)
		SELECT o.id, s.id, 'cash', false, 35000, 35000, $1 FROM orders o, shifts s`, user)
	s.exec(t, "UPDATE orders SET status = 'PAID', payment_status = 'PAID'")
}

func TestReceiptIsPublic(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addReceipt(t)
	res := s.do(t, request{method: "GET", path: "/r/" + receiptToken}).want(t, http.StatusOK)
	if !strings.Contains(string(res.body), "35.000đ") || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Errorf("trang = %s", res.body)
	}
	s.do(t, request{method: "HEAD", path: "/r/" + receiptToken}).want(t, http.StatusOK)
	s.do(t, request{method: "GET", path: "/r/sai"}).want(t, http.StatusNotFound)
	s.do(t, request{method: "POST", path: "/r/" + receiptToken}).wantError(t, http.StatusMethodNotAllowed, "invalid_request", "")
	s.do(t, request{method: "GET", path: "/r/"}).wantError(t, http.StatusNotFound, "not_found", "")
}

// Đường hầm là proxy tin cậy, nên giới hạn phải đếm theo khách ở sau nó.
func TestReceiptLimitUsesClientIP(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	get := func(forwarded string) response {
		return s.do(t, request{method: "GET", path: "/r/khongco-AAAAAAAAAAAAA_", remote: proxyAddr, forwarded: forwarded})
	}
	for range 60 {
		// Phần bên trái do khách tự ghi, không được tính là IP mới.
		get("198.51.100.9, 192.0.2.1").want(t, http.StatusNotFound)
	}
	get("198.51.100.10, 192.0.2.1").want(t, http.StatusTooManyRequests)
	get("192.0.2.2").want(t, http.StatusNotFound)
}

func TestReceiptTokenNotLogged(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addReceipt(t)
	paths := []string{
		"/r/" + receiptToken, "/r/" + receiptToken + "/", "/r/" + receiptToken + "/x", "//r/" + receiptToken, "/r//" + receiptToken,
		"/x/../r/" + receiptToken, "/R/" + receiptToken, "/r%2F" + receiptToken, "/r/" + receiptToken + "?a=" + receiptToken,
		"/v1/r/" + receiptToken, "/r%252F" + receiptToken, "/r%5C" + receiptToken, "/r./" + receiptToken, "/r%20/" + receiptToken,
		"/r;/" + receiptToken, "/" + receiptToken, "/" + receiptToken + "/r/x", "/v1/orders/" + receiptToken,
		"/" + strings.Repeat("x/", 95) + receiptToken,
	}
	for _, path := range paths {
		s.do(t, request{method: "GET", path: path})
		s.do(t, request{method: "POST", path: path})
	}
	s.exec(t, "ALTER TABLE payments RENAME TO payments_moved")
	s.do(t, request{method: "GET", path: "/r/" + receiptToken}).want(t, http.StatusInternalServerError)

	out := s.logs.String()
	if strings.Contains(out, receiptToken) {
		t.Errorf("log có mã hóa đơn:\n%s", out)
	}
	// Đường dẫn dài bị cắt cũng không được để lại một phần mã.
	if strings.Contains(out, receiptToken[:8]) {
		t.Error("log có một phần mã hóa đơn")
	}
	if !strings.Contains(out, `"path":"/r/…"`) || !strings.Contains(out, "payments") {
		t.Errorf("log thiếu yêu cầu hoặc chi tiết lỗi:\n%s", out)
	}
	if got := strings.Count(out, `"msg":"yêu cầu"`); got != 2*len(paths)+1 {
		t.Errorf("log có %d yêu cầu, cần %d", got, 2*len(paths)+1)
	}
}

// ID của mục không phải bí mật, và cần để tìm lại việc đã làm.
func TestLogKeepsIDs(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	path := "/v1/products/" + uuid.NewString() + "/availability"
	s.do(t, request{method: "PATCH", path: path})
	if out := s.logs.String(); !strings.Contains(out, `"path":"`+path+`"`) {
		t.Errorf("log thiếu %s: %s", path, out)
	}
}
