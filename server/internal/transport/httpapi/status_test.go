package httpapi

import (
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
)

// wantStatuses là mã HTTP mà app đang dựa vào. Đổi một dòng ở đây là đổi hành vi của API.
var wantStatuses = map[string]int{
	"invalid_request":          http.StatusBadRequest,
	"unauthenticated":          http.StatusUnauthorized,
	"invalid_credentials":      http.StatusUnauthorized,
	"too_many_attempts":        http.StatusTooManyRequests,
	"forbidden":                http.StatusForbidden,
	"not_found":                http.StatusNotFound,
	"duplicate_name":           http.StatusConflict,
	"version_conflict":         http.StatusConflict,
	"last_manager":             http.StatusConflict,
	"internal":                 http.StatusInternalServerError,
	"payload_too_large":        http.StatusRequestEntityTooLarge,
	"not_implemented":          http.StatusNotImplemented,
	"unavailable":              http.StatusServiceUnavailable,
	"shift_required":           http.StatusConflict,
	"shift_already_open":       http.StatusConflict,
	"shift_has_pending_orders": http.StatusConflict,
	"note_required":            http.StatusBadRequest,
	"idempotency_conflict":     http.StatusConflict,
	"total_changed":            http.StatusConflict,
	"item_unavailable":         http.StatusConflict,
	"transfer_disabled":        http.StatusConflict,
	"invalid_state":            http.StatusConflict,
	"already_paid":             http.StatusConflict,
}

func contractCodes(t *testing.T) []string {
	t.Helper()
	spec, err := GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, value := range spec.Components.Schemas["ErrorCode"].Value.Enum {
		codes = append(codes, value.(string))
	}
	slices.Sort(codes)
	return codes
}

func TestEveryContractCodeHasStatus(t *testing.T) {
	t.Parallel()
	codes := contractCodes(t)
	if known := slices.Sorted(slices.Values(apierr.Codes())); !slices.Equal(known, codes) {
		t.Errorf("apierr có %v, hợp đồng có %v", known, codes)
	}
	if want := slices.Sorted(maps.Keys(wantStatuses)); !slices.Equal(want, codes) {
		t.Errorf("test biết %v, hợp đồng có %v", want, codes)
	}
	if mapped := slices.Sorted(maps.Keys(statuses)); !slices.Equal(mapped, codes) {
		t.Errorf("bảng có %v, hợp đồng có %v", mapped, codes)
	}
	for code, want := range wantStatuses {
		if got := statusOf(APIError{Code: code}); got != want {
			t.Errorf("%s: mã HTTP = %d, cần %d", code, got, want)
		}
	}
}

// 401 làm app hiểu là hết phiên, nên mật khẩu hiện tại sai phải là 400.
func TestWrongCurrentPasswordIsBadRequest(t *testing.T) {
	t.Parallel()
	err := APIError{Code: apierr.CodeInvalidCredentials, Field: "current_password"}
	if got := statusOf(err); got != http.StatusBadRequest {
		t.Errorf("mã HTTP = %d, cần 400", got)
	}
}

func TestUnknownCodeIsInternal(t *testing.T) {
	t.Parallel()
	if got := statusOf(APIError{Code: "la"}); got != http.StatusInternalServerError {
		t.Errorf("mã HTTP = %d, cần 500", got)
	}
}

// Mô tả của mỗi phản hồi trong hợp đồng ghi các mã lỗi của nó trong dấu nháy ngược.
func TestStatusesMatchContractDescriptions(t *testing.T) {
	t.Parallel()
	spec, err := GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	codes, quoted, checked := contractCodes(t), regexp.MustCompile("`([a-z_]+)`"), 0
	for path, item := range spec.Paths.Map() {
		for method, operation := range item.Operations() {
			for status, response := range operation.Responses.Map() {
				if n, err := strconv.Atoi(status); err != nil || n < 400 {
					continue
				}
				for _, match := range quoted.FindAllStringSubmatch(*response.Value.Description, -1) {
					code := match[1]
					// Hai mã HTTP của invalid_credentials được test ở trên.
					if !slices.Contains(codes, code) || code == apierr.CodeInvalidCredentials {
						continue
					}
					checked++
					if got := strconv.Itoa(statusOf(APIError{Code: code})); got != status {
						t.Errorf("%s %s: %s là %s, hợp đồng ghi %s", method, path, code, got, status)
					}
				}
			}
		}
	}
	if checked < 50 {
		t.Errorf("chỉ đọc được %d mã trong mô tả, có thể cách ghi đã đổi", checked)
	}
}
