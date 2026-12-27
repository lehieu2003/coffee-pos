package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"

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
	errNotImplemented = APIError{
		Status: http.StatusNotImplemented, Code: apierr.CodeNotImplemented, Message: "Chức năng này chưa có trên máy chủ",
	}
	errInternal = APIError{
		Status: http.StatusInternalServerError, Code: apierr.CodeInternal, Message: "Máy chủ gặp lỗi, vui lòng thử lại",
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
	case isLockFailure(err):
		e.logger.WarnContext(ctx, "không lấy được khóa trong database", "request_id", audit.RequestIDFrom(ctx), "error", err)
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

// isLockFailure cho biết PostgreSQL đã hủy câu lệnh vì deadlock (40P01) hoặc quá lock_timeout (55P03). Transaction đã
// bị hủy và gửi lại sau có thể được.
func isLockFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "55P03")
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
