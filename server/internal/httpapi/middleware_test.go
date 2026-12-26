package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPanicBecomesInternalError(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&out, nil))
	h := withRequestInfo(nil, logRequests(logger, recoverPanics(logger, http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { panic("hỏng") }))))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), `"code":"internal"`) {
		t.Errorf("phản hồi = %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "hỏng") {
		t.Error("phản hồi có chi tiết lỗi")
	}
	if !strings.Contains(out.String(), "hỏng") || !strings.Contains(out.String(), `"status":500`) {
		t.Errorf("log thiếu chi tiết: %s", out.String())
	}
}

func TestRequestsHaveDeadline(t *testing.T) {
	t.Parallel()
	called := false
	h := limitRequest(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		called = true
		deadline, ok := r.Context().Deadline()
		if left := time.Until(deadline); !ok || left <= 0 || left > 15*time.Second {
			t.Errorf("hạn của yêu cầu = %v, %v; cần tối đa 15 giây", left, ok)
		}
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if !called {
		t.Error("handler không được gọi")
	}
}
