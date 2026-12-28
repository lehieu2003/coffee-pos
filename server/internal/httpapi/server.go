package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/config"
	"github.com/lehieu2003/coffee-pos/server/internal/events"
	"github.com/lehieu2003/coffee-pos/server/internal/receipt"
)

// handlers ghép các nhóm operation. Mỗi nhóm nằm ở một file riêng và tự tạo service từ pool.
type handlers struct {
	metaHandlers
	authHandlers
	staffHandlers
	menuHandlers
	orderHandlers
	settingsHandlers
	shiftHandlers
	eventHandlers
}

var _ StrictServerInterface = handlers{}

// New tạo handler cho toàn bộ API, cùng /healthz và /readyz. Người gọi chạy hub.Run; hub dừng thì mọi luồng sự kiện đóng. Nó panic khi hợp đồng có operation chưa rõ quyền.
func New(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger, hub *events.Hub) http.Handler {
	return newHandler(pool, cfg, logger, auth.DefaultHasher(), hub)
}

func newHandler(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger, hasher *auth.Hasher, hub *events.Hub) http.Handler {
	spec, err := GetSpec()
	if err != nil {
		panic(fmt.Sprintf("hợp đồng nhúng trong server bị hỏng: %v", err))
	}
	service := auth.NewService(pool, hasher)
	fail := errorWriter{logger}
	routes := &router{mux: http.NewServeMux(), spec: spec, auth: service, fail: fail}

	api := NewStrictHandlerWithOptions(handlers{
		metaHandlers:     metaHandlers{minDesktopVersion: cfg.MinDesktopVersion},
		authHandlers:     authHandlers{service},
		staffHandlers:    newStaffHandlers(pool, hasher),
		menuHandlers:     newMenuHandlers(pool),
		orderHandlers:    newOrderHandlers(pool, cfg.TransferMode),
		settingsHandlers: newSettingsHandlers(pool, cfg.TransferMode),
		shiftHandlers:    newShiftHandlers(pool),
		eventHandlers:    eventHandlers{hub, service, logger},
	}, nil, StrictHTTPServerOptions{RequestErrorHandlerFunc: fail.requestError, ResponseErrorHandlerFunc: fail.write})
	HandlerWithOptions(api, StdHTTPServerOptions{BaseRouter: routes, ErrorHandlerFunc: fail.requestError})

	// Trang HTML cho khách, không cần đăng nhập và không nằm trong hợp đồng API. GET của ServeMux gồm cả HEAD.
	routes.mux.Handle("GET "+receiptPrefix+"{token}", receipt.Handler(pool, logger, clientIP))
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

// withoutPermission là những operation được phép không có x-permission; true là công khai, false là chỉ cần
// đăng nhập. Thêm vào đây phải có chủ đích.
var withoutPermission = map[string]bool{
	"GET /v1/meta":         true,
	"POST /v1/auth/login":  true,
	"POST /v1/auth/logout": false,
	"GET /v1/me":           false,
	"POST /v1/me/password": false,
	"GET /v1/events":       false,
}

// access là điều kiện để gọi một operation. permission rỗng nghĩa là chỉ cần đăng nhập.
type access struct {
	public     bool
	permission auth.Permission
}

// accessRule đọc điều kiện từ hợp đồng, và báo lỗi khi hợp đồng thiếu x-permission hoặc ghi sai tên quyền.
func accessRule(pattern string, operation *openapi3.Operation) (access, error) {
	public := operation.Security != nil && len(*operation.Security) == 0
	value, ok := operation.Extensions["x-permission"]
	if !ok {
		if wantPublic, listed := withoutPermission[pattern]; !listed || wantPublic != public {
			return access{}, fmt.Errorf("%s: hợp đồng thiếu x-permission", pattern)
		}
		return access{public: public}, nil
	}
	name, _ := value.(string)
	permission := auth.Permission(name)
	if public || !slices.Contains(auth.PermissionsFor([]string{"manager"}), permission) {
		return access{}, fmt.Errorf("%s: x-permission %v không dùng được", pattern, value)
	}
	return access{permission: permission}, nil
}

// router đặt bước xác thực, kiểm tra quyền và kiểm tra body trước handler sinh ra, theo hợp đồng.
// Middleware của code sinh ra không dùng được, vì nó chạy sau khi đã đọc tham số.
type router struct {
	mux  *http.ServeMux
	spec *openapi3.T
	auth *auth.Service
	fail errorWriter
}

// HandleFunc nhận route từ code sinh ra. Route không có trong hợp đồng hoặc chưa rõ quyền là lỗi lập trình.
func (rt *router) HandleFunc(pattern string, next func(http.ResponseWriter, *http.Request)) {
	method, path, _ := strings.Cut(pattern, " ")
	var operation *openapi3.Operation
	if item := rt.spec.Paths.Value(path); item != nil {
		operation = item.GetOperation(method)
	}
	if operation == nil {
		panic("hợp đồng không có " + pattern)
	}
	rule, err := accessRule(pattern, operation)
	if err != nil {
		panic(err.Error())
	}
	body, maxSize := requestBody(operation)

	rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !rule.public {
			session, err := rt.authenticate(r)
			if err != nil {
				rt.fail.write(w, r, err)
				return
			}
			if rule.permission != "" && !session.Principal.Can(rule.permission) {
				rt.fail.write(w, r, APIError{
					Status: http.StatusForbidden, Code: apierr.CodeForbidden, Message: "Bạn không có quyền làm việc này",
				})
				return
			}
			r = r.WithContext(auth.WithSession(r.Context(), session))
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxSize)
		if body != nil {
			if err := validateBody(r, body); err != nil {
				rt.fail.write(w, r, err)
				return
			}
		}
		next(w, r)
	})
}

// requestBody trả về schema của body JSON, nil khi không có, và số byte nhiều nhất được đọc. Body nhị phân ghi giới hạn
// riêng trong hợp đồng, và handler tự kiểm tra nội dung.
func requestBody(operation *openapi3.Operation) (*openapi3.Schema, int64) {
	if operation.RequestBody == nil {
		return nil, maxBodySize
	}
	content := operation.RequestBody.Value.Content
	if media := content["application/json"]; media != nil {
		return media.Schema.Value, maxBodySize
	}
	for _, media := range content {
		if limit := media.Schema.Value.MaxLength; limit != nil {
			return nil, int64(*limit) //nolint:gosec // giới hạn trong hợp đồng, luôn nhỏ
		}
	}
	return nil, maxBodySize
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
