package httpapi

import (
	"net/http"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
)

// statuses là mã HTTP của từng mã lỗi trong hợp đồng. Lỗi nghiệp vụ chỉ mang mã lỗi; đây là nơi duy nhất đổi sang HTTP.
var statuses = map[string]int{
	apierr.CodeInvalidRequest: http.StatusBadRequest,
	apierr.CodeNoteRequired:   http.StatusBadRequest,

	apierr.CodeUnauthenticated:    http.StatusUnauthorized,
	apierr.CodeInvalidCredentials: http.StatusUnauthorized,
	apierr.CodeForbidden:          http.StatusForbidden,
	apierr.CodeNotFound:           http.StatusNotFound,

	apierr.CodeDuplicateName:         http.StatusConflict,
	apierr.CodeVersionConflict:       http.StatusConflict,
	apierr.CodeLastManager:           http.StatusConflict,
	apierr.CodeIdempotencyConflict:   http.StatusConflict,
	apierr.CodeInvalidState:          http.StatusConflict,
	apierr.CodeShiftRequired:         http.StatusConflict,
	apierr.CodeShiftAlreadyOpen:      http.StatusConflict,
	apierr.CodeShiftHasPendingOrders: http.StatusConflict,
	apierr.CodeTotalChanged:          http.StatusConflict,
	apierr.CodeItemUnavailable:       http.StatusConflict,
	apierr.CodeTransferDisabled:      http.StatusConflict,
	apierr.CodeAlreadyPaid:           http.StatusConflict,

	apierr.CodePayloadTooLarge: http.StatusRequestEntityTooLarge,
	apierr.CodeTooManyAttempts: http.StatusTooManyRequests,
	apierr.CodeInternal:        http.StatusInternalServerError,
	apierr.CodeNotImplemented:  http.StatusNotImplemented,
	apierr.CodeUnavailable:     http.StatusServiceUnavailable,
}

// statusOf trả mã HTTP của err. Mã lỗi lạ là lỗi lập trình, nên thành 500.
func statusOf(err APIError) int {
	if err.Code == apierr.CodeInvalidCredentials && err.Field == "current_password" {
		// Người dùng đã đăng nhập; 401 sẽ làm app hiểu nhầm là hết phiên.
		return http.StatusBadRequest
	}
	if status, ok := statuses[err.Code]; ok {
		return status
	}
	return http.StatusInternalServerError
}
