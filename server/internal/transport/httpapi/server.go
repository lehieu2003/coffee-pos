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
	settingsbiz "github.com/lehieu2003/coffee-pos/server/internal/modules/settings/business"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
	"github.com/lehieu2003/coffee-pos/server/internal/receipt"
)

// Services là các use case mà API gọi, do cmd tạo. Module chưa chuyển sang modules/ thì handler còn tự tạo service từ pool.
type Services struct {
	Settings *settingsbiz.Service
}

// handlers ghép các nhóm operation. Mỗi nhóm nằm ở một file riêng.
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
func New(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger, hub *events.Hub, services Services) http.Handler {
	return newHandler(pool, cfg, logger, auth.DefaultHasher(), hub, services)
}

func newHandler(
	pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger, hasher *auth.Hasher, hub *events.Hub, services Services,
) http.Handler {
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
		settingsHandlers: settingsHandlers{services.Settings, cfg.TransferMode},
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
	var body *openapi3.Schema
	if operation.RequestBody != nil {
		body = operation.RequestBody.Value.Content["application/json"].Schema.Value
	}

	rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !rule.public {
			session, err := rt.authenticate(r)
			if err != nil {
				rt.fail.write(w, r, err)
				return
			}
			if rule.permission != "" && !session.Principal.Can(rule.permission) {
				rt.fail.write(w, r, APIError{Code: apierr.CodeForbidden, Message: "Bạn không có quyền làm việc này"})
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
		// Lỗi của HTTP, không phải của nghiệp vụ, nên không lấy mã HTTP theo mã lỗi.
		rt.fail.send(w, r, http.StatusMethodNotAllowed,
			APIError{Code: apierr.CodeInvalidRequest, Message: "Đường dẫn này không nhận phương thức đã gửi"})
		return
	}
	rt.fail.write(w, r, APIError{Code: apierr.CodeNotFound, Message: "Không có đường dẫn này"})
}

// headerProbe giữ trạng thái và header, bỏ nội dung.
type headerProbe struct {
	header http.Header
	status int
}

func (p *headerProbe) Header() http.Header            { return p.header }
func (p *headerProbe) WriteHeader(status int)         { p.status = status }
func (p *headerProbe) Write(data []byte) (int, error) { return len(data), nil }
