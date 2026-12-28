// Package apierr là lỗi nghiệp vụ hiện cho người dùng. Nó không biết HTTP: httpapi chọn mã HTTP theo mã lỗi.
package apierr

import "slices"

// Mã lỗi trong api/openapi.yaml.
const (
	CodeInvalidRequest     = "invalid_request"
	CodeUnauthenticated    = "unauthenticated"
	CodeInvalidCredentials = "invalid_credentials" //nolint:gosec // mã lỗi, không phải bí mật
	CodeTooManyAttempts    = "too_many_attempts"
	CodeForbidden          = "forbidden"
	CodeNotFound           = "not_found"
	CodeDuplicateName      = "duplicate_name"
	CodeVersionConflict    = "version_conflict"
	CodeLastManager        = "last_manager"
	CodeInternal           = "internal"
	CodePayloadTooLarge    = "payload_too_large"
	CodeNotImplemented     = "not_implemented"
	CodeUnavailable        = "unavailable"

	CodeShiftRequired         = "shift_required"
	CodeShiftAlreadyOpen      = "shift_already_open"
	CodeShiftHasPendingOrders = "shift_has_pending_orders"
	CodeNoteRequired          = "note_required"
	CodeIdempotencyConflict   = "idempotency_conflict"
	CodeTotalChanged          = "total_changed"
	CodeItemUnavailable       = "item_unavailable"
	CodeTransferDisabled      = "transfer_disabled"
	CodeInvalidState          = "invalid_state"
	CodeAlreadyPaid           = "already_paid"
)

// Codes trả về mọi mã lỗi.
func Codes() []string {
	return slices.Clone([]string{
		CodeInvalidRequest, CodeUnauthenticated, CodeInvalidCredentials, CodeTooManyAttempts, CodeForbidden,
		CodeNotFound, CodeDuplicateName, CodeVersionConflict, CodeLastManager, CodeInternal, CodePayloadTooLarge,
		CodeNotImplemented, CodeUnavailable,
		CodeShiftRequired, CodeShiftAlreadyOpen, CodeShiftHasPendingOrders, CodeNoteRequired, CodeIdempotencyConflict,
		CodeTotalChanged, CodeItemUnavailable, CodeTransferDisabled, CodeInvalidState, CodeAlreadyPaid,
	})
}

// Error là lỗi hiện cho người dùng. Trả về dạng giá trị, không phải con trỏ.
type Error struct {
	Code    string // một trong các hằng số Code
	Message string // tiếng Việt, cho người dùng
	Field   string // như variants[0].price; rỗng khi không xác định được
	// Status chỉ còn package menu đặt và httpapi không đọc. Xóa khi chuyển menu.
	Status int
}

func (e Error) Error() string { return e.Code + ": " + e.Message }
