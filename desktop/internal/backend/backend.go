// Package backend nối app desktop với server: gọi API, giữ phiên đăng nhập và trạng thái mạng.
package backend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/lehieu2003/coffee-pos/api/client"
)

const (
	requestTimeout  = 10 * time.Second
	maxResponseSize = 16 << 20

	serverTrouble = "Máy chủ đang gặp sự cố. Hãy thử lại sau ít phút."
)

// API có một phương thức cho mỗi operation trong api/openapi.yaml.
// Phương thức trả về *Error, ErrOffline, ErrUnauthenticated hoặc lỗi của ctx.
type API interface {
	GetMeta(ctx context.Context) (client.Meta, error)

	Login(ctx context.Context, username, password string) (client.Staff, error)
	Logout(ctx context.Context) error
	GetMe(ctx context.Context) (client.Staff, error)
	ChangeMyPassword(ctx context.Context, current, password string) error

	ListStaff(ctx context.Context) ([]client.Staff, error)
	CreateStaff(ctx context.Context, body client.StaffCreate) (client.Staff, error)
	UpdateStaff(ctx context.Context, id client.ID, body client.StaffUpdate) (client.Staff, error)
	ResetStaffPassword(ctx context.Context, id client.ID, password string) error

	GetMenu(ctx context.Context, includeInactive bool) (client.Menu, error)
	CreateCategory(ctx context.Context, body client.CategoryCreate) (client.Category, error)
	UpdateCategory(ctx context.Context, id client.ID, body client.CategoryUpdate) (client.Category, error)
	CreateProduct(ctx context.Context, body client.ProductCreate) (client.Product, error)
	UpdateProduct(ctx context.Context, id client.ID, body client.ProductUpdate) (client.Product, error)
	SetProductAvailability(ctx context.Context, id client.ID, soldOut bool) (client.Product, error)
	CreateModifierGroup(ctx context.Context, body client.ModifierGroupCreate) (client.ModifierGroup, error)
	UpdateModifierGroup(ctx context.Context, id client.ID, body client.ModifierGroupUpdate) (client.ModifierGroup, error)
	SetModifierAvailability(ctx context.Context, id client.ID, soldOut bool) (client.Modifier, error)
}

// Error là lỗi server trả về. Message là câu tiếng Việt hiện được cho người dùng.
type Error struct {
	Code, Message, Field string
}

func (e *Error) Error() string { return e.Message }

var (
	// ErrOffline là không nhận được phản hồi: mất mạng, sai địa chỉ hoặc quá thời gian chờ.
	ErrOffline = errors.New("Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.") //nolint:staticcheck // Câu hiện cho người dùng.
	// ErrUnauthenticated là phiên đã hết hạn. Session.NeedsLogin được bật cùng lúc.
	ErrUnauthenticated = errors.New("Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại.") //nolint:staticcheck // Câu hiện cho người dùng.
)

// SecretStore giữ bí mật ngoài file thường. Get trả lỗi khi không có key.
type SecretStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

// Backend gọi API của một server.
type Backend struct {
	Session *Session

	url     string
	secrets SecretStore
	http    *http.Client
	client  *client.Client

	mu    sync.Mutex
	token string
	// saving để các lần ghi kho bí mật không chồng nhau.
	saving sync.Mutex
}

var _ API = (*Backend)(nil)

// New trả về Backend cho server ở serverURL. Chỉ nhận https, trừ http đến chính máy này.
func New(serverURL string, secrets SecretStore) (*Backend, error) {
	address, err := normalizeURL(serverURL)
	if err != nil {
		return nil, err
	}
	b := &Backend{url: address, secrets: secrets}
	b.Session = newSession(b.Logout)
	b.http = &http.Client{
		Timeout: requestTimeout,
		// Đi theo chuyển hướng có thể gửi mật khẩu hoặc token đến nơi khác.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	b.client, err = client.NewClient(address, client.WithHTTPClient(b.http))
	return b, err
}

func normalizeURL(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("Địa chỉ máy chủ không đúng. Hãy nhập dạng https://ten-may-chu.") //nolint:staticcheck // Câu hiện cho người dùng.
	}
	u.Host = strings.ToLower(u.Host)
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", errors.New("Địa chỉ máy chủ phải bắt đầu bằng https://") //nolint:staticcheck // Câu hiện cho người dùng.
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/"), nil
}

// URL là địa chỉ server đã chuẩn hóa.
func (b *Backend) URL() string { return b.url }

func (b *Backend) secretKey() string { return "session:" + b.url }

func (b *Backend) currentToken() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.token
}

// replaceToken đổi token đang dùng từ from sang to. Trả false khi token đã bị đổi trước đó.
func (b *Backend) replaceToken(from, to string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.token != from {
		return false
	}
	b.token = to
	return true
}

func (b *Backend) setToken(token string) (previous string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	previous, b.token = b.token, token
	return previous
}

// saveToken làm kho bí mật khớp với token đang dùng. Kho lỗi thì phiên vẫn dùng được
// đến khi đóng app; khi đó xóa token cũ để lần sau không mở nhầm phiên trước.
func (b *Backend) saveToken() {
	b.saving.Lock()
	defer b.saving.Unlock()
	if token := b.currentToken(); token != "" && b.secrets.Set(b.secretKey(), token) == nil {
		return
	}
	_ = b.secrets.Delete(b.secretKey())
}

// Restore mở lại phiên đã lưu. Không có phiên, hoặc phiên đã hết hạn, thì không phải lỗi.
// Trả ErrOffline khi chưa hỏi được server; phiên vẫn được giữ để gọi lại sau.
func (b *Backend) Restore(ctx context.Context) error {
	token := b.currentToken()
	if token == "" {
		saved, err := b.secrets.Get(b.secretKey())
		if err != nil || saved == "" {
			return nil //nolint:nilerr // Không đọc được kho thì coi như chưa đăng nhập.
		}
		if !b.replaceToken("", saved) {
			return nil // Vừa đăng nhập trong lúc đọc kho.
		}
		token = saved
	}
	staff, err := b.GetMe(ctx)
	if errors.Is(err, ErrUnauthenticated) {
		return nil
	}
	if err != nil {
		return err
	}
	if b.currentToken() == token {
		b.Session.signedIn(staff)
	}
	return nil
}

// send gửi một yêu cầu và đọc phản hồi. Mọi phương thức của API đi qua đây.
func send[T any](ctx context.Context, b *Backend, token string, status int, request func(context.Context, ...client.RequestEditorFn) (*http.Response, error)) (T, error) {
	v, err := receive[T](ctx, status, func() (*http.Response, error) {
		return request(ctx, func(_ context.Context, r *http.Request) error {
			if token != "" {
				r.Header.Set("Authorization", "Bearer "+token)
			}
			return nil
		})
	})
	b.Session.observe(err)
	if errors.Is(err, ErrUnauthenticated) && b.replaceToken(token, "") {
		b.saveToken()
		b.Session.expired()
	}
	return v, err
}

func receive[T any](ctx context.Context, status int, request func() (*http.Response, error)) (T, error) {
	var v T
	resp, err := request()
	if err != nil {
		return v, offline(ctx)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return v, offline(ctx)
	}
	if resp.StatusCode != status {
		return v, responseError(resp.StatusCode, body)
	}
	if status == http.StatusNoContent {
		return v, nil
	}
	if json.Unmarshal(body, &v) != nil {
		return v, &Error{Code: string(client.ErrorCodeInternal), Message: serverTrouble}
	}
	return v, nil
}

func offline(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	return ErrOffline
}

// responseError đọc lỗi theo schema Error, kể cả ở trạng thái ngoài hợp đồng.
func responseError(status int, body []byte) error {
	var e client.Error
	if json.Unmarshal(body, &e) != nil || e.Code == "" || e.Message == "" {
		return &Error{Code: string(client.ErrorCodeInternal), Message: serverTrouble}
	}
	if status == http.StatusUnauthorized && e.Code == client.ErrorCodeUnauthenticated {
		return ErrUnauthenticated
	}
	out := &Error{Code: string(e.Code), Message: e.Message}
	if e.Field != nil {
		out.Field = *e.Field
	}
	return out
}

// call gửi yêu cầu bằng phiên hiện tại.
func call[T any](ctx context.Context, b *Backend, status int, request func(context.Context, ...client.RequestEditorFn) (*http.Response, error)) (T, error) {
	return send[T](ctx, b, b.currentToken(), status, request)
}

// none là kết quả của operation trả về 204.
type none struct{}

// list đổi nil thành danh sách rỗng, vì server không nhận null.
func list[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// GetMeta hỏi phiên bản server, cũng là phép kiểm tra kết nối.
func (b *Backend) GetMeta(ctx context.Context) (client.Meta, error) {
	meta, err := receive[client.Meta](ctx, 200, func() (*http.Response, error) { return b.client.GetMeta(ctx) })
	b.Session.observeMeta(meta, err)
	return meta, err
}

// Login mở phiên mới và lưu token vào kho bí mật.
func (b *Backend) Login(ctx context.Context, username, password string) (client.Staff, error) {
	result, err := receive[client.LoginResult](ctx, 200, func() (*http.Response, error) {
		return b.client.Login(ctx, client.LoginRequest{Username: username, Password: password})
	})
	b.Session.observe(err)
	if err != nil {
		return client.Staff{}, err
	}
	b.setToken(result.Token)
	b.Session.signedIn(result.Staff)
	b.saveToken()
	return result.Staff, nil
}

// Logout bỏ phiên trên máy này trước, để mất mạng vẫn đăng xuất được, rồi báo cho server.
// Hủy ctx không dừng lời báo đó, vì màn hình gọi nó đóng ngay khi đăng xuất.
func (b *Backend) Logout(ctx context.Context) error {
	token := b.setToken("")
	b.saveToken()
	b.Session.signedOut()
	if token == "" {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	_, err := receive[none](ctx, 204, func() (*http.Response, error) {
		return b.client.Logout(ctx, func(_ context.Context, r *http.Request) error {
			r.Header.Set("Authorization", "Bearer "+token)
			return nil
		})
	})
	b.Session.observe(err)
	if errors.Is(err, ErrUnauthenticated) {
		return nil // Phiên đã hết hạn sẵn.
	}
	return err
}

// GetMe đọc nhân viên của phiên hiện tại.
func (b *Backend) GetMe(ctx context.Context) (client.Staff, error) {
	return call[client.Staff](ctx, b, 200, b.client.GetMe)
}

// ChangeMyPassword đổi mật khẩu của nhân viên đang đăng nhập.
func (b *Backend) ChangeMyPassword(ctx context.Context, current, password string) error {
	_, err := call[none](ctx, b, 204, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.ChangeMyPassword(ctx, client.ChangePasswordRequest{CurrentPassword: current, NewPassword: password}, e...)
	})
	return err
}

// ListStaff đọc mọi nhân viên, kể cả đã khóa.
func (b *Backend) ListStaff(ctx context.Context) ([]client.Staff, error) {
	l, err := call[client.StaffList](ctx, b, 200, b.client.ListStaff)
	return l.Staff, err
}

// CreateStaff thêm nhân viên.
func (b *Backend) CreateStaff(ctx context.Context, body client.StaffCreate) (client.Staff, error) {
	body.Roles = list(body.Roles)
	return call[client.Staff](ctx, b, 201, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.CreateStaff(ctx, body, e...)
	})
}

// UpdateStaff sửa, khóa hoặc mở khóa nhân viên.
func (b *Backend) UpdateStaff(ctx context.Context, id client.ID, body client.StaffUpdate) (client.Staff, error) {
	if body.Roles != nil {
		roles := list(*body.Roles)
		body.Roles = &roles
	}
	return call[client.Staff](ctx, b, 200, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.UpdateStaff(ctx, id, body, e...)
	})
}

// ResetStaffPassword đặt lại mật khẩu cho một nhân viên.
func (b *Backend) ResetStaffPassword(ctx context.Context, id client.ID, password string) error {
	_, err := call[none](ctx, b, 204, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.ResetStaffPassword(ctx, id, client.ResetPasswordRequest{Password: password}, e...)
	})
	return err
}

// GetMenu đọc menu. Form sửa phải dùng includeInactive, nếu không sẽ làm mất liên kết với mục ngừng dùng.
func (b *Backend) GetMenu(ctx context.Context, includeInactive bool) (client.Menu, error) {
	return call[client.Menu](ctx, b, 200, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.GetMenu(ctx, &client.GetMenuParams{IncludeInactive: &includeInactive}, e...)
	})
}

// CreateCategory thêm danh mục.
func (b *Backend) CreateCategory(ctx context.Context, body client.CategoryCreate) (client.Category, error) {
	return call[client.Category](ctx, b, 201, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.CreateCategory(ctx, body, e...)
	})
}

// UpdateCategory thay nội dung danh mục.
func (b *Backend) UpdateCategory(ctx context.Context, id client.ID, body client.CategoryUpdate) (client.Category, error) {
	return call[client.Category](ctx, b, 200, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.UpdateCategory(ctx, id, body, e...)
	})
}

// CreateProduct thêm món.
func (b *Backend) CreateProduct(ctx context.Context, body client.ProductCreate) (client.Product, error) {
	body.Variants, body.ModifierGroupIds = list(body.Variants), list(body.ModifierGroupIds)
	return call[client.Product](ctx, b, 201, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.CreateProduct(ctx, body, e...)
	})
}

// UpdateProduct thay nội dung món.
func (b *Backend) UpdateProduct(ctx context.Context, id client.ID, body client.ProductUpdate) (client.Product, error) {
	body.Variants, body.ModifierGroupIds = list(body.Variants), list(body.ModifierGroupIds)
	return call[client.Product](ctx, b, 200, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.UpdateProduct(ctx, id, body, e...)
	})
}

// SetProductAvailability đánh dấu món hết hàng hoặc còn hàng.
func (b *Backend) SetProductAvailability(ctx context.Context, id client.ID, soldOut bool) (client.Product, error) {
	return call[client.Product](ctx, b, 200, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.SetProductAvailability(ctx, id, client.Availability{SoldOut: soldOut}, e...)
	})
}

// CreateModifierGroup thêm nhóm tùy chọn.
func (b *Backend) CreateModifierGroup(ctx context.Context, body client.ModifierGroupCreate) (client.ModifierGroup, error) {
	body.Modifiers = list(body.Modifiers)
	return call[client.ModifierGroup](ctx, b, 201, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.CreateModifierGroup(ctx, body, e...)
	})
}

// UpdateModifierGroup thay nội dung nhóm tùy chọn.
func (b *Backend) UpdateModifierGroup(ctx context.Context, id client.ID, body client.ModifierGroupUpdate) (client.ModifierGroup, error) {
	body.Modifiers = list(body.Modifiers)
	return call[client.ModifierGroup](ctx, b, 200, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.UpdateModifierGroup(ctx, id, body, e...)
	})
}

// SetModifierAvailability đánh dấu tùy chọn hết hàng hoặc còn hàng.
func (b *Backend) SetModifierAvailability(ctx context.Context, id client.ID, soldOut bool) (client.Modifier, error) {
	return call[client.Modifier](ctx, b, 200, func(ctx context.Context, e ...client.RequestEditorFn) (*http.Response, error) {
		return b.client.SetModifierAvailability(ctx, id, client.Availability{SoldOut: soldOut}, e...)
	})
}
