package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
)

// APIError là lỗi mà service trả cho người dùng. Lỗi loại khác thành internal, chi tiết chỉ nằm trong log.
// Service dùng apierr.Error, là cùng một kiểu, vì httpapi đã import service.
type APIError = apierr.Error

func invalidRequest(message, field string) error {
	return APIError{Code: apierr.CodeInvalidRequest, Message: message, Field: field}
}

var (
	errUnavailable = APIError{Code: apierr.CodeUnavailable, Message: "Máy chủ chưa phục vụ được, vui lòng thử lại sau ít giây"}
	errInternal    = APIError{Code: apierr.CodeInternal, Message: "Máy chủ gặp lỗi, vui lòng thử lại"}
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
	case db.IsLockFailure(err):
		e.logger.WarnContext(ctx, "không lấy được khóa trong database", "request_id", audit.RequestIDFrom(ctx), "error", err)
		apiErr = errUnavailable
	case db.IsUnavailable(err):
		e.logger.ErrorContext(ctx, "không dùng được database", "request_id", audit.RequestIDFrom(ctx), "error", err)
		apiErr = errUnavailable
	default:
		e.logger.ErrorContext(ctx, "lỗi server", "request_id", audit.RequestIDFrom(ctx), "error", err)
		apiErr = errInternal
	}

	e.send(w, r, statusOf(apiErr), apiErr)
}

// send trả apiErr với mã HTTP cho trước.
func (e errorWriter) send(w http.ResponseWriter, r *http.Request, status int, apiErr APIError) {
	body := Error{Code: ErrorCode(apiErr.Code), Message: apiErr.Message, RequestId: audit.RequestIDFrom(r.Context())}
	if apiErr.Field != "" {
		body.Field = &apiErr.Field
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// requestError nhận lỗi đọc tham số và body của code sinh ra.
func (e errorWriter) requestError(w http.ResponseWriter, r *http.Request, err error) {
	field := ""
	var (
		format   *InvalidParamFormatError
		required *RequiredParamError
		header   *RequiredHeaderError
		tooMany  *TooManyValuesForParamError
	)
	switch {
	case errors.As(err, &format):
		field = format.ParamName
	case errors.As(err, &required):
		field = required.ParamName
	case errors.As(err, &header):
		field = header.ParamName
	case errors.As(err, &tooMany):
		field = tooMany.ParamName
	}
	e.write(w, r, invalidRequest("Yêu cầu không hợp lệ", field))
}
