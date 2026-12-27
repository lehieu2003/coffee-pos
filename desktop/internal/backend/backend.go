// Package backend nối app desktop với server: gọi API, giữ phiên đăng nhập và trạng thái mạng.
package backend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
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

	// unreadable là phản hồi không theo hợp đồng, như trang lỗi của proxy.
	unreadable bool
	// gateway là lỗi 502 hoặc 504: proxy không chuyển được câu trả lời, còn server có thể đã nhận yêu cầu.
	gateway bool
}

func (e *Error) Error() string { return e.Message }

var (
	// ErrOffline là không nhận được phản hồi: mất mạng, sai địa chỉ hoặc quá thời gian chờ.
	ErrOffline = errors.New("Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.") //nolint:staticcheck // Câu hiện cho người dùng.
	// ErrUnauthenticated là phiên đã hết hạn. Session.NeedsLogin được bật cùng lúc.
	ErrUnauthenticated = errors.New("Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại.") //nolint:staticcheck // Câu hiện cho người dùng.
)

// Unclear cho biết sau lỗi err của một việc ghi thì không rõ server đã ghi hay chưa: mất trả lời, trả lời không đọc
// được, proxy báo 502 hoặc 504, hoặc server lỗi giữa chừng (mã internal). Màn hình phải nói "chưa rõ", đọc lại từ server,
// và không tự gửi lại.
func Unclear(err error) bool {
	var e *Error
	return errors.Is(err, ErrOffline) || errors.As(err, &e) && (e.unreadable || e.gateway || e.Code == string(client.ErrorCodeInternal))
}

// Forbidden cho biết err là server từ chối vì người dùng không có quyền. Session tự đọc lại quyền ngay lúc đó, và shell
// đóng màn không còn được dùng, nên màn hình không cần hẹn tải lại.
func Forbidden(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == string(client.ErrorCodeForbidden)
}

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

	// mu giữ token và thứ tự báo cho Session khớp với thứ tự đổi token.
	mu    sync.Mutex
	token string
	// changes đếm số lần đổi token, để việc đang chờ biết phiên đã khác.
	changes int
	// saving để các lần ghi kho bí mật không chồng nhau. Kho có thể chờ người dùng rất lâu,
	// nên không bao giờ giữ mu trong lúc gọi kho.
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
	b.Session = newSession(b.Logout, func(ctx context.Context) { _, _ = b.GetMeta(ctx) }, b.GetMe)
	b.http = &http.Client{
		Timeout: requestTimeout,
		// Đi theo chuyển hướng có thể gửi mật khẩu hoặc token đến nơi khác.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	b.client, err = client.NewClient(address, client.WithHTTPClient(b.http))
	return b, err
}

func normalizeURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(s, "?#") {
		return "", errors.New("Địa chỉ máy chủ không đúng. Hãy nhập dạng https://ten-may-chu.") //nolint:staticcheck // Câu hiện cho người dùng.
	}
	host := strings.ToLower(u.Hostname())
	local := host == "localhost" || host == "127.0.0.1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", errors.New("Địa chỉ máy chủ phải bắt đầu bằng https://") //nolint:staticcheck // Câu hiện cho người dùng.
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("Địa chỉ máy chủ chỉ gồm tên máy chủ, không có đường dẫn phía sau.") //nolint:staticcheck // Câu hiện cho người dùng.
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", errors.New("Cổng của máy chủ phải từ 1 đến 65535.") //nolint:staticcheck // Câu hiện cho người dùng.
		}
		port = strconv.Itoa(n)
	}
	if port == map[string]string{"https": "443", "http": "80"}[u.Scheme] {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]" // IPv6
	}
	if port != "" {
		host += ":" + port
	}
	return u.Scheme + "://" + host, nil
}

// URL là địa chỉ server đã chuẩn hóa.
func (b *Backend) URL() string { return b.url }

func (b *Backend) secretKey() string { return "session:" + b.url }

func (b *Backend) currentToken() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.token
}

// setToken đổi token và báo cho Session trong cùng khóa. Tách ra thì hai việc của hai lần đổi
// có thể xen nhau, và giao diện dừng ở trạng thái của lần cũ. Gọi saveToken sau đó.
func (b *Backend) setToken(token string, notify func()) (previous string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.setTokenLocked(token, notify)
}

func (b *Backend) setTokenLocked(token string, notify func()) (previous string) {
	previous, b.token = b.token, token
	b.changes++
	notify()
	return previous
}

// expire kết thúc phiên của token. Trả false khi token không còn là token đang dùng.
func (b *Backend) expire(token string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if token == "" || b.token != token {
		return false
	}
	b.setTokenLocked("", b.Session.expired)
	return true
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
// Chưa hỏi được server thì trả lỗi và giữ phiên đã lưu, để gọi lại sau.
// Người dùng đăng nhập trong lúc chờ, hoặc ctx bị hủy, thì phiên đã lưu không được mở.
func (b *Backend) Restore(ctx context.Context) error {
	b.mu.Lock()
	changes := b.changes
	b.mu.Unlock()
	unchanged := func() bool { return b.changes == changes && b.token == "" }

	token, err := b.secrets.Get(b.secretKey())
	if err != nil || token == "" {
		return nil //nolint:nilerr // Không đọc được kho thì coi như chưa đăng nhập.
	}
	b.mu.Lock()
	ok := unchanged()
	b.mu.Unlock()
	if !ok {
		return nil
	}
	staff, err := send[client.Staff](ctx, b, token, 200, b.client.GetMe)
	if errors.Is(err, ErrUnauthenticated) {
		b.saveToken() // Token đang dùng rỗng thì kho được xóa.
		return nil
	}
	if err != nil {
		return err
	}
	if staff.Id == (client.ID{}) {
		return unreadable()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if ctx.Err() == nil && unchanged() {
		b.setTokenLocked(token, func() { b.Session.signedIn(staff) })
	}
	return ctx.Err()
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
	if errors.Is(err, ErrUnauthenticated) && b.expire(token) {
		b.saveToken()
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
		return v, unreadable()
	}
	return v, nil
}

func unreadable() error {
	return &Error{Code: string(client.ErrorCodeInternal), Message: serverTrouble, unreadable: true}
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
		return unreadable()
	}
	if status == http.StatusUnauthorized && e.Code == client.ErrorCodeUnauthenticated {
		return ErrUnauthenticated
	}
	out := &Error{Code: string(e.Code), Message: e.Message, gateway: status == http.StatusBadGateway || status == http.StatusGatewayTimeout}
	if e.Field != nil {
		out.Field = *e.Field
	}
	return out
}

// call gửi yêu cầu bằng phiên hiện tại. Trong Run, yêu cầu gặp lúc hết phiên được gửi lại, xem authorized.
func call[T any](ctx context.Context, b *Backend, status int, request func(context.Context, ...client.RequestEditorFn) (*http.Response, error)) (T, error) {
	var first outgoing
	return authorized(ctx, b.Session, func() bool { return first.method != http.MethodGet }, func() (string, loginState) {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.token, b.Session.currentLogin()
	}, func(ctx context.Context, token string) (T, error) {
		return send[T](ctx, b, token, status, func(ctx context.Context, editors ...client.RequestEditorFn) (*http.Response, error) {
			return request(ctx, append(editors, first.repeat)...)
		})
	})
}

// outgoing giữ lần gửi đầu của một yêu cầu, để lần gửi lại có đúng nội dung đó dù màn hình đã sửa dữ liệu của nó.
type outgoing struct {
	method string
	length int64
	body   func() (io.ReadCloser, error)
}

// repeat ghi nhớ r ở lần đầu, và thay nội dung của r bằng nội dung đã nhớ ở các lần sau.
func (o *outgoing) repeat(_ context.Context, r *http.Request) error {
	if o.method == "" {
		o.method, o.length, o.body = r.Method, r.ContentLength, r.GetBody
		return nil
	}
	if o.body == nil {
		return nil
	}
	body, err := o.body()
	r.Body, r.ContentLength, r.GetBody = body, o.length, o.body
	return err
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
	if err == nil && meta.Version == "" {
		// Trang chào của Wi-Fi hoặc máy chủ khác cũng có thể trả JSON hợp lệ.
		meta, err = client.Meta{}, unreadable()
	}
	b.Session.observeMeta(meta, err)
	return meta, err
}

// Login mở phiên mới và lưu token vào kho bí mật.
func (b *Backend) Login(ctx context.Context, username, password string) (client.Staff, error) {
	result, err := receive[client.LoginResult](ctx, 200, func() (*http.Response, error) {
		return b.client.Login(ctx, client.LoginRequest{Username: username, Password: password})
	})
	if err == nil && (result.Token == "" || result.Staff.Id == (client.ID{})) {
		err = unreadable()
	}
	b.Session.observe(err)
	if err != nil {
		return client.Staff{}, err
	}
	b.setToken(result.Token, func() { b.Session.signedIn(result.Staff) })
	b.saveToken()
	return result.Staff, nil
}

// Logout bỏ phiên trên máy này trước, để mất mạng vẫn đăng xuất được, rồi báo cho server.
// Hủy ctx không dừng lời báo đó, vì màn hình gọi nó đóng ngay khi đăng xuất.
func (b *Backend) Logout(ctx context.Context) error {
	token := b.setToken("", b.Session.signedOut)
	var saved sync.WaitGroup
	saved.Go(b.saveToken) // Kho đang chờ người dùng thì vẫn báo được cho server.
	defer saved.Wait()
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
