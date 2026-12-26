package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
