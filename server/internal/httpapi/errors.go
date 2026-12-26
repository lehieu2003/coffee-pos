package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/db"
)

// APIError là lỗi mà service trả cho người dùng. Lỗi loại khác thành internal, chi tiết chỉ nằm trong log.
// Service dùng apierr.Error, là cùng một kiểu, vì httpapi đã import service.
type APIError = apierr.Error

func invalidRequest(message, field string) error {
	return APIError{Status: http.StatusBadRequest, Code: apierr.CodeInvalidRequest, Message: message, Field: field}
}

var (
	errUnavailable = APIError{
		Status: http.StatusServiceUnavailable, Code: apierr.CodeUnavailable,
		Message: "Máy chủ chưa phục vụ được, vui lòng thử lại sau ít giây",
	}
	errInternal = APIError{
		Status: http.StatusInternalServerError, Code: apierr.CodeInternal, Message: "Máy chủ gặp lỗi, vui lòng thử lại",
	}
	errNotImplemented = APIError{
		Status: http.StatusNotImplemented, Code: apierr.CodeNotImplemented, Message: "Chức năng này chưa có trên máy chủ",
	}
)

// errorWriter đổi lỗi sang JSON theo schema Error.
type errorWriter struct {
	logger *slog.Logger
}

func (e errorWriter) write(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	var apiErr APIError
	switch {
	case errors.As(err, &apiErr):
	case errors.Is(err, context.DeadlineExceeded):
		e.logger.WarnContext(ctx, "yêu cầu quá thời gian", "request_id", audit.RequestIDFrom(ctx), "error", err)
		apiErr = errUnavailable
	case errors.Is(err, context.Canceled):
		// App đã ngắt kết nối nên không ai đọc phản hồi này.
		apiErr = errUnavailable
	case db.IsUnavailable(err):
		e.logger.ErrorContext(ctx, "không dùng được database", "request_id", audit.RequestIDFrom(ctx), "error", err)
		apiErr = errUnavailable
	default:
		e.logger.ErrorContext(ctx, "lỗi server", "request_id", audit.RequestIDFrom(ctx), "error", err)
		apiErr = errInternal
	}

	body := Error{Code: ErrorCode(apiErr.Code), Message: apiErr.Message, RequestId: audit.RequestIDFrom(ctx)}
	if apiErr.Field != "" {
		body.Field = &apiErr.Field
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(body)
}

// requestError nhận lỗi đọc tham số và body của code sinh ra.
func (e errorWriter) requestError(w http.ResponseWriter, r *http.Request, err error) {
	field := ""
	var (
		format   *InvalidParamFormatError
		required *RequiredParamError
		tooMany  *TooManyValuesForParamError
	)
	switch {
	case errors.As(err, &format):
		field = format.ParamName
	case errors.As(err, &required):
		field = required.ParamName
	case errors.As(err, &tooMany):
		field = tooMany.ParamName
	}
	e.write(w, r, invalidRequest("Yêu cầu không hợp lệ", field))
}
