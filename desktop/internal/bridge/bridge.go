// Package bridge nối giao diện React với server: giữ phiên đăng nhập, chuyển tiếp API và lưu file trên máy.
//
// Token chỉ nằm ở đây và trong kho bí mật của hệ điều hành. Trang không bao giờ nhận được nó: không trong phản hồi,
// lỗi, sự kiện hay log. Package này không dùng MyGo, nên chạy được cả trong bộ chạy test bằng trình duyệt; package
// window gắn nó vào cửa sổ thật.
package bridge

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

const (
	requestTimeout = 10 * time.Second
	// checkEvery là khoảng nghỉ giữa hai lần kiểm tra kết nối.
	checkEvery = 10 * time.Second

	maxRequestSize  = 2 << 20
	maxResponseSize = 16 << 20
)

// SecretStore giữ bí mật ngoài file thường. Get trả lỗi khi không có key.
type SecretStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

// Options là những gì bridge cần từ app.
type Options struct {
	// DefaultURL là máy chủ dùng khi máy này chưa chọn máy chủ nào.
	DefaultURL string
	// Dir là thư mục dữ liệu của app trên máy này.
	Dir     string
	Secrets SecretStore
	// Version là phiên bản app, rỗng khi không biết.
	Version string
	// OnState nhận trạng thái mới mỗi khi nó đổi, có thể từ nhiều goroutine và không đúng thứ tự: State.Seq lớn hơn là
	// mới hơn.
	OnState func(State)
	// OnChange nhận những nhóm dữ liệu vừa đổi trên server, để trang tải lại.
	OnChange func(Change)
	// OnClosing báo trang hỏi người dùng vì cửa sổ sắp đóng mà còn nội dung chưa lưu.
	OnClosing func()
}

// Staff là nhân viên của phiên.
type Staff struct {
	ID          string   `json:"id"`
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
}

// State là trạng thái đăng nhập và kết nối mà giao diện hiện.
type State struct {
	// Seq tăng mỗi khi trạng thái đổi, để trang bỏ bản cũ đến muộn.
	Seq       int    `json:"seq"`
	ServerURL string `json:"server_url"`
	Version   string `json:"version"`
	// Starting là true đến khi kiểm tra xong phiên đã lưu lần đầu.
	Starting bool `json:"starting"`
	// Staff là nhân viên đang dùng app, null khi chưa đăng nhập. Hết phiên vẫn giữ giá trị này.
	Staff *Staff `json:"staff"`
	// Visit là số thứ tự lượt dùng app của một người, từ lúc đăng nhập đến lúc đăng xuất hoặc người khác đăng nhập.
	// Đăng nhập lại khi hết phiên thì vẫn là lượt cũ. Mọi yêu cầu API phải mang số này trong VisitHeader.
	Visit int `json:"visit"`
	// NeedsLogin là true khi phiên đã hết hạn và phải đăng nhập lại.
	NeedsLogin bool `json:"needs_login"`
	// Online là false khi phép kiểm tra kết nối thất bại.
	Online bool `json:"online"`
	// RequiredVersion là phiên bản tối thiểu khi app này đã cũ, rỗng khi còn dùng được.
	RequiredVersion string `json:"required_version"`
}

// Problem là lỗi hiện được cho người dùng.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Result là kết quả của một việc về phiên. Error là null khi xong.
type Result struct {
	State State    `json:"state"`
	Error *Problem `json:"error"`
}

// Bridge là phần Go phía sau giao diện React. Session, Files và Window được bind cho trang gọi.
type Bridge struct {
	Session *Session
	Files   *Files
	Window  *Window

	images     imageCache
	configPath string
	secrets    SecretStore
	http       *http.Client
	onState    func(State)
	onClosing  func()
	onChange   func(Change)
	every      time.Duration
	pace       pace
	// recheck đánh thức vòng kiểm tra kết nối.
	recheck chan struct{}
	// renewed báo cho follow rằng token hoặc máy chủ vừa đổi.
	renewed chan struct{}
	// wait đếm các việc chạy nền mà không ai chờ.
	wait sync.WaitGroup

	mu    sync.Mutex
	state State
	token string
	// changes tăng mỗi khi token hoặc máy chủ đổi, để việc đang chờ biết phiên đã khác.
	changes int
	// owner là người của lượt hiện tại, giữ nguyên khi phiên hết hạn.
	owner string
	// restored là không còn phải mở lại phiên đã lưu.
	restored, typing bool
	stopRestore      context.CancelFunc
	// stopCheck hủy lần kiểm tra kết nối đang chạy.
	stopCheck context.CancelFunc
	// stopStream ngắt luồng sự kiện đang mở.
	stopStream context.CancelFunc

	// saving để các lần ghi kho bí mật không chồng nhau. Kho có thể chờ người dùng rất lâu, nên không giữ mu khi gọi kho.
	saving sync.Mutex
}

// New trả về Bridge nối đến máy chủ đã lưu trong Dir, hoặc DefaultURL khi chưa lưu máy chủ nào dùng được.
func New(o Options) (*Bridge, error) {
	b := &Bridge{
		configPath: filepath.Join(o.Dir, "config.json"),
		secrets:    o.Secrets,
		onState:    o.OnState,
		onClosing:  o.OnClosing,
		onChange:   o.OnChange,
		every:      checkEvery,
		pace:       defaultPace,
		recheck:    make(chan struct{}, 1),
		renewed:    make(chan struct{}, 1),
	}
	address, err := normalizeURL(readConfig(b.configPath).ServerURL)
	if err != nil {
		if address, err = normalizeURL(o.DefaultURL); err != nil {
			return nil, err
		}
	}
	b.state = State{ServerURL: address, Version: o.Version, Starting: true, Online: true}
	b.http = &http.Client{
		Transport: newTransport(),
		Timeout:   requestTimeout,
		// Đi theo chuyển hướng có thể gửi mật khẩu hoặc token đến nơi khác.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	b.images = imageCache{dir: filepath.Join(o.Dir, "images"), limit: maxImageCache}
	b.Session, b.Files, b.Window = &Session{b}, &Files{dir: filepath.Join(o.Dir, "files")}, &Window{b: b}
	return b, nil
}

// Start kiểm tra kết nối ngay rồi lặp lại đến khi ctx bị hủy. Lần đầu liên lạc được thì mở lại phiên đã lưu. Trong lúc có
// phiên, nó cũng giữ luồng sự kiện của server.
func (b *Bridge) Start(ctx context.Context) {
	b.wait.Go(func() { b.follow(ctx) })
	b.wait.Go(func() {
		for {
			b.check(ctx)
			select {
			case <-ctx.Done():
				return
			case <-b.recheck:
			case <-time.After(b.every):
			}
		}
	})
}

// checkSoon gọi vòng kiểm tra kết nối dậy; đang có lời gọi chờ thì thôi.
func (b *Bridge) checkSoon() {
	select {
	case b.recheck <- struct{}{}:
	default:
	}
}

// change sửa trạng thái rồi báo cho trang. fn chạy trong khóa và trả false khi trạng thái không đổi.
func (b *Bridge) change(fn func() bool) (State, bool) {
	b.mu.Lock()
	ok := fn()
	if ok {
		b.state.Seq++
	}
	now := b.state
	b.mu.Unlock()
	if ok && b.onState != nil {
		b.onState(now)
	}
	return now, ok
}

func (b *Bridge) current() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}

func (b *Bridge) setOnline(online bool) {
	b.change(func() bool {
		changed := b.state.Online != online
		b.state.Online = online
		return changed
	})
}

// setTokenLocked đổi token và người dùng cùng lúc. staff nil là đăng xuất.
func (b *Bridge) setTokenLocked(token string, staff *Staff) {
	owner := ""
	if staff != nil {
		owner = staff.ID
	}
	if owner != b.owner || staff == nil {
		b.owner = owner
		b.state.Visit++
	}
	b.token, b.restored = token, true
	b.sessionChangedLocked()
	b.state.Staff, b.state.NeedsLogin, b.state.Starting = staff, false, false
}

// expire kết thúc phiên của token. Token không còn là token đang dùng thì không làm gì.
func (b *Bridge) expire(token string) {
	if _, ok := b.change(func() bool {
		if token == "" || b.token != token {
			return false
		}
		b.token = ""
		b.sessionChangedLocked()
		b.state.NeedsLogin = true
		return true
	}); ok {
		b.saveToken()
	}
}

func secretKey(address string) string { return "session:" + address }

// saveToken làm kho bí mật khớp với token đang dùng. Kho lỗi thì phiên vẫn dùng được đến khi đóng app; khi đó xóa token
// cũ để lần sau không mở nhầm phiên trước.
func (b *Bridge) saveToken() {
	b.saving.Lock()
	defer b.saving.Unlock()
	b.mu.Lock()
	token, key := b.token, secretKey(b.state.ServerURL)
	b.mu.Unlock()
	if token != "" && b.secrets.Set(key, token) == nil {
		return
	}
	_ = b.secrets.Delete(key)
}

// check hỏi server còn đó không, rồi mở lại phiên đã lưu nếu chưa làm. Người đang gõ ở màn đăng nhập có thể không phải
// chủ của phiên cũ, nên khi đó không mở.
func (b *Bridge) check(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	b.mu.Lock()
	address, changes := b.state.ServerURL, b.changes
	b.stopCheck = cancel // Đổi máy chủ thì không chờ máy chủ cũ trả lời.
	b.mu.Unlock()

	var meta struct {
		Version           string `json:"version"`
		MinDesktopVersion string `json:"min_desktop_version"`
	}
	err := b.ask(ctx, request{method: http.MethodGet, address: address, path: "/v1/meta"}, &meta)
	if err == nil && meta.Version == "" {
		err = errUnreadable // Trang chào của Wi-Fi hoặc máy chủ khác cũng có thể trả JSON hợp lệ.
	}
	if ctx.Err() != nil {
		return
	}
	same := false
	b.change(func() bool {
		if same = b.state.ServerURL == address; !same {
			return false
		}
		before := b.state
		b.state.Online = answered(err)
		if err == nil {
			b.state.RequiredVersion = ""
			if older(b.state.Version, meta.MinDesktopVersion) {
				b.state.RequiredVersion = meta.MinDesktopVersion
			}
		}
		return b.state != before
	})
	if same && err == nil {
		b.restore(ctx, address, changes)
	}
	b.change(func() bool {
		was := b.state.Starting
		if b.state.ServerURL == address {
			b.state.Starting = false
		}
		return was != b.state.Starting
	})
}

// restore mở lại phiên đã lưu. Chưa hỏi được server thì giữ phiên đó cho lần sau. Người dùng đăng nhập, bắt đầu gõ hoặc
// đổi máy chủ trong lúc chờ thì phiên không được mở.
func (b *Bridge) restore(ctx context.Context, address string, changes int) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	b.mu.Lock()
	wanted := !b.restored && !b.typing && b.state.RequiredVersion == "" && b.changes == changes
	if wanted {
		b.stopRestore = cancel
	}
	b.mu.Unlock()
	if !wanted {
		return
	}
	token, err := b.secrets.Get(secretKey(address))
	var staff Staff
	if err == nil && token != "" {
		err = b.ask(ctx, request{method: http.MethodGet, address: address, path: "/v1/me", token: token}, &staff)
		if err == nil && staff.ID == "" {
			err = errUnreadable
		}
		var p *Problem
		if err != nil && (!errors.As(err, &p) || p.Code != codeUnauthenticated) {
			return
		}
	}
	valid := err == nil && token != ""
	done := false
	b.change(func() bool {
		// SetTyping và SetServer hủy ctx.
		if ctx.Err() != nil || b.changes != changes {
			return false
		}
		b.restored, done = true, true
		if valid {
			b.setTokenLocked(token, &staff)
		}
		return valid
	})
	if done && !valid {
		b.saveToken() // Token đang dùng rỗng thì kho được xóa.
	}
}

// older cho biết phiên bản app có cũ hơn minimum không. Phiên bản không đọc được thì không chặn.
func older(app, minimum string) bool {
	a, m := "v"+app, "v"+minimum
	return semver.IsValid(a) && semver.IsValid(m) && semver.Compare(a, m) < 0
}
