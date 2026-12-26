package backend

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"
	"golang.org/x/mod/semver"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// Session là trạng thái đăng nhập và kết nối mà giao diện theo dõi.
// Signal chỉ được ghi trên luồng chính, nên cửa sổ phải gọi Attach.
type Session struct {
	// Staff là nhân viên đang đăng nhập, nil khi chưa đăng nhập. Hết phiên vẫn giữ giá trị này.
	Staff *ui.Signal[*client.Staff]
	// Online là false khi lần liên lạc gần nhất với server thất bại.
	Online *ui.Signal[bool]
	// NeedsLogin là true khi phiên đã hết hạn và phải đăng nhập lại.
	NeedsLogin *ui.Signal[bool]
	// RequiredVersion là phiên bản desktop tối thiểu khi app này đã cũ, rỗng khi còn dùng được.
	RequiredVersion *ui.Signal[string]
	// AppVersion là phiên bản app này, rỗng khi không biết. Gán trước lần gọi API đầu tiên.
	AppVersion string

	logout func(context.Context) error

	mu      sync.Mutex
	post    func(func())
	pending []func()
}

func newSession(logout func(context.Context) error) *Session {
	return &Session{
		Staff:           ui.NewSignal[*client.Staff](nil),
		Online:          ui.NewSignal(true),
		NeedsLogin:      ui.NewSignal(false),
		RequiredVersion: ui.NewSignal(""),
		logout:          logout,
	}
}

// Attach cho phép phiên cập nhật signal của mình trên luồng chính của cửa sổ c.
func (s *Session) Attach(c *ui.Context) { s.attach(c.Post) }

func (s *Session) attach(post func(func())) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.post = post
	for _, fn := range s.pending {
		post(fn)
	}
	s.pending = nil
}

// Logout đăng xuất trên máy này ngay, rồi báo cho server.
func (s *Session) Logout(ctx context.Context) error { return s.logout(ctx) }

// Can cho biết nhân viên đang đăng nhập có quyền permission không. Quyền rỗng thì ai cũng có.
func (s *Session) Can(permission string) bool {
	if permission == "" {
		return true
	}
	staff := s.Staff.Get()
	return staff != nil && slices.Contains(staff.Permissions, client.Permission(permission))
}

// update chạy fn trên luồng chính; trước Attach thì để dành.
func (s *Session) update(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.post == nil {
		s.pending = append(s.pending, fn)
		return
	}
	s.post(fn)
}

func (s *Session) signedIn(staff client.Staff) {
	s.update(func() {
		s.Staff.Set(&staff)
		s.NeedsLogin.Set(false)
	})
}

func (s *Session) signedOut() {
	s.update(func() {
		s.Staff.Set(nil)
		s.NeedsLogin.Set(false)
	})
}

func (s *Session) expired() { s.update(func() { s.NeedsLogin.Set(true) }) }

func (s *Session) setOnline(online bool) { s.update(func() { s.Online.Set(online) }) }

// observe cập nhật Online theo kết quả một yêu cầu. Yêu cầu bị hủy hoặc phản hồi lạ không nói lên điều gì.
func (s *Session) observe(err error) {
	if errors.Is(err, ErrOffline) {
		s.setOnline(false)
	} else if err == nil {
		s.setOnline(true)
	}
}

// observeMeta cập nhật Online và RequiredVersion theo kết quả của getMeta, là phép thử kết nối:
// proxy trả lời thay cho server đã dừng cũng là mất kết nối.
func (s *Session) observeMeta(meta client.Meta, err error) {
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			s.setOnline(false)
		}
		return
	}
	required := ""
	if older(s.AppVersion, meta.MinDesktopVersion) {
		required = meta.MinDesktopVersion
	}
	s.update(func() {
		s.Online.Set(true)
		s.RequiredVersion.Set(required)
	})
}

// older cho biết phiên bản app có cũ hơn minimum không. Phiên bản không đọc được thì không chặn.
func older(app, minimum string) bool {
	a, m := "v"+app, "v"+minimum
	return semver.IsValid(a) && semver.IsValid(m) && semver.Compare(a, m) < 0
}
