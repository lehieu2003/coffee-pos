package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/config"
)

// handlers ghép các nhóm operation. Mỗi nhóm nằm ở một file riêng và tự tạo service từ pool.
type handlers struct {
	metaHandlers
	authHandlers
	staffHandlers
	menuHandlers
}

var _ StrictServerInterface = handlers{}

// New tạo handler cho toàn bộ API, cùng /healthz và /readyz.
func New(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger) http.Handler {
	spec, err := GetSpec()
	if err != nil {
		panic(fmt.Sprintf("hợp đồng nhúng trong server bị hỏng: %v", err))
	}
	service := auth.NewService(pool)
	fail := errorWriter{logger}
	routes := &router{mux: http.NewServeMux(), spec: spec, auth: service, fail: fail}

	api := NewStrictHandlerWithOptions(handlers{
		metaHandlers:  metaHandlers{minDesktopVersion: cfg.MinDesktopVersion},
		authHandlers:  authHandlers{service},
		staffHandlers: newStaffHandlers(pool),
		menuHandlers:  newMenuHandlers(pool),
	}, nil, StrictHTTPServerOptions{RequestErrorHandlerFunc: fail.requestError, ResponseErrorHandlerFunc: fail.write})
	HandlerWithOptions(api, StdHTTPServerOptions{BaseRouter: routes, ErrorHandlerFunc: fail.requestError})

	routes.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	routes.mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			logger.WarnContext(ctx, "database không sẵn sàng", "error", err)
			fail.write(w, r, errUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	})

	return withRequestInfo(cfg.TrustedProxies, logRequests(logger, recoverPanics(logger, limitRequest(routes))))
}

// router đặt bước xác thực, kiểm tra quyền và kiểm tra body trước handler sinh ra, theo hợp đồng.
// Middleware của code sinh ra không dùng được, vì nó chạy sau khi đã đọc tham số.
type router struct {
	mux  *http.ServeMux
	spec *openapi3.T
	auth *auth.Service
	fail errorWriter
}

// HandleFunc nhận route từ code sinh ra. Route không có trong hợp đồng là lỗi lập trình.
func (rt *router) HandleFunc(pattern string, next func(http.ResponseWriter, *http.Request)) {
	method, path, _ := strings.Cut(pattern, " ")
	var operation *openapi3.Operation
	if item := rt.spec.Paths.Value(path); item != nil {
		operation = item.GetOperation(method)
	}
	if operation == nil {
		panic("hợp đồng không có " + pattern)
	}
	public := operation.Security != nil && len(*operation.Security) == 0
	permission, hasPermission := operation.Extensions["x-permission"].(string)
	var body *openapi3.Schema
	if operation.RequestBody != nil {
		body = operation.RequestBody.Value.Content["application/json"].Schema.Value
	}

	rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !public {
			session, err := rt.authenticate(r)
			if err != nil {
				rt.fail.write(w, r, err)
				return
			}
			if hasPermission && !session.Principal.Can(auth.Permission(permission)) {
				rt.fail.write(w, r, APIError{
					Status: http.StatusForbidden, Code: apierr.CodeForbidden, Message: "Bạn không có quyền làm việc này",
				})
				return
			}
			r = r.WithContext(auth.WithSession(r.Context(), session))
		}
		if body != nil {
			if err := validateBody(r, body); err != nil {
				rt.fail.write(w, r, err)
				return
			}
		}
		next(w, r)
	})
}

func (rt *router) authenticate(r *http.Request) (auth.Session, error) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return auth.Session{}, auth.ErrUnauthenticated
	}
	return rt.auth.Authenticate(r.Context(), token)
}

// ServeHTTP đổi phản hồi 404 và 405 dạng chữ của ServeMux sang JSON.
func (rt *router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	handler, pattern := rt.mux.Handler(r)
	if pattern != "" {
		rt.mux.ServeHTTP(w, r)
		return
	}
	probe := &headerProbe{header: http.Header{}}
	handler.ServeHTTP(probe, r)
	if probe.status == http.StatusMethodNotAllowed {
		w.Header().Set("Allow", probe.header.Get("Allow"))
		rt.fail.write(w, r, APIError{
			Status: http.StatusMethodNotAllowed, Code: apierr.CodeInvalidRequest, Message: "Đường dẫn này không nhận phương thức đã gửi",
		})
		return
	}
	rt.fail.write(w, r, APIError{Status: http.StatusNotFound, Code: apierr.CodeNotFound, Message: "Không có đường dẫn này"})
}

// headerProbe giữ trạng thái và header, bỏ nội dung.
type headerProbe struct {
	header http.Header
	status int
}

func (p *headerProbe) Header() http.Header            { return p.header }
func (p *headerProbe) WriteHeader(status int)         { p.status = status }
func (p *headerProbe) Write(data []byte) (int, error) { return len(data), nil }
