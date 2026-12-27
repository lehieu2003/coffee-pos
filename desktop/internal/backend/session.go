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
	// Online là false khi getMeta, là phép kiểm tra kết nối, thất bại.
	Online *ui.Signal[bool]
	// NeedsLogin là true khi phiên đã hết hạn và phải đăng nhập lại.
	NeedsLogin *ui.Signal[bool]
	// RequiredVersion là phiên bản desktop tối thiểu khi app này đã cũ, rỗng khi còn dùng được.
	RequiredVersion *ui.Signal[string]
	// Refused là true khi một việc ghi bị từ chối vì người dùng vừa mất quyền, mà màn hình của nó đóng theo nên không
	// báo được hoặc lời báo mất ngay. shell hiện lời báo và đặt lại thành false khi người dùng đóng nó.
	Refused *ui.Signal[bool]
	// AppVersion là phiên bản app này, rỗng khi không biết. Gán trước lần gọi API đầu tiên.
	AppVersion string

	logout func(context.Context) error
	// probe hỏi getMeta và báo kết quả qua observeMeta.
	probe func(context.Context)
	// me đọc nhân viên của phiên, với quyền hiện tại.
	me func(context.Context) (client.Staff, error)

	mu      sync.Mutex
	post    func(func())
	pending []func()
	probing bool
	// asking là đang đọc lại quyền, xem checkPermissions.
	asking bool
	// owner là người của phiên, giữ nguyên khi phiên hết hạn. login.visit tăng mỗi khi đổi owner.
	owner client.ID
	login loginState
	// changed được đóng và thay mới mỗi khi login đổi.
	changed chan struct{}

	// Chỉ dùng trên luồng chính: visit là lượt mà giao diện đang hiện, có thể chậm hơn login.visit;
	// waiting là các việc chờ đăng nhập lại xong; justRefused là vừa có việc ghi bị từ chối mà quyền chưa đọc lại xong.
	visit       int
	waiting     []func()
	justRefused bool
}

// loginState là trạng thái phiên cho các yêu cầu đang chạy ngoài luồng chính.
type loginState struct {
	// visit là số thứ tự lượt dùng app của một người, từ lúc đăng nhập đến lúc đăng xuất hoặc người khác đăng nhập.
	// Đăng nhập lại khi hết phiên thì vẫn là lượt cũ.
	visit int
	// live là false khi phiên đã hết hạn hoặc chưa đăng nhập.
	live bool
	// changed đóng khi trạng thái này không còn đúng.
	changed <-chan struct{}
}

func newSession(logout func(context.Context) error, probe func(context.Context), me func(context.Context) (client.Staff, error)) *Session {
	return &Session{
		Staff:           ui.NewSignal[*client.Staff](nil),
		Online:          ui.NewSignal(true),
		NeedsLogin:      ui.NewSignal(false),
		RequiredVersion: ui.NewSignal(""),
		Refused:         ui.NewSignal(false),
		changed:         make(chan struct{}),
		logout:          logout,
		probe:           probe,
		me:              me,
	}
}

// Attach cho phép phiên cập nhật signal của mình trên luồng chính của cửa sổ c, và cho Run biết
// phiên của cửa sổ đó. Gọi trong lúc dựng view.
func (s *Session) Attach(c *ui.Context) {
	s.attach(c.Post)
	bindSession(c, s)
}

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
	s.updateLocked(fn)
}

func (s *Session) updateLocked(fn func()) {
	if s.post == nil {
		s.pending = append(s.pending, fn)
		return
	}
	s.post(fn)
}

// signedIn, signedOut và expired đổi login rồi báo cho giao diện trong cùng một khóa. Tách ra thì một yêu cầu vừa
// chờ xong có thể đưa kết quả đến luồng chính trước khi giao diện biết đã đổi người.
func (s *Session) signedIn(staff client.Staff) {
	s.mu.Lock()
	defer s.mu.Unlock()
	visit := s.turnLocked(staff.Id, true)
	s.updateLocked(func() { s.setStaff(&staff, visit) })
}

func (s *Session) signedOut() {
	s.mu.Lock()
	defer s.mu.Unlock()
	visit := s.turnLocked(client.ID{}, false)
	s.updateLocked(func() { s.setStaff(nil, visit) })
}

func (s *Session) expired() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turnLocked(s.owner, false)
	s.updateLocked(func() { s.NeedsLogin.Set(true) })
}

func (s *Session) turnLocked(owner client.ID, live bool) (visit int) {
	if owner != s.owner {
		s.owner = owner
		s.login.visit++
	}
	s.login.live = live
	close(s.changed)
	s.changed = make(chan struct{})
	return s.login.visit
}

func (s *Session) currentLogin() loginState {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.login
	now.changed = s.changed
	return now
}

// setStaff chạy trên luồng chính.
func (s *Session) setStaff(staff *client.Staff, visit int) {
	s.visit = visit
	s.Staff.Set(staff)
	s.NeedsLogin.Set(false)
	s.Refused.Set(false)
	s.justRefused = false
	waiting := s.waiting
	s.waiting = nil
	for _, fn := range waiting {
		fn()
	}
}

// whenSignedIn chạy fn ngay, hoặc khi đăng nhập lại xong nếu phiên đang hết hạn. Gọi trên luồng chính.
func (s *Session) whenSignedIn(fn func()) {
	if s.NeedsLogin.Peek() {
		s.waiting = append(s.waiting, fn)
		return
	}
	fn()
}

func (s *Session) setOnline(online bool) { s.update(func() { s.Online.Set(online) }) }

// observe cập nhật Online theo kết quả một yêu cầu thường. Lỗi có mã của server nghĩa là vẫn có mạng.
// Một yêu cầu thất bại chưa phải là mất mạng: hỏi getMeta ngay để biết chắc. Bị từ chối vì thiếu quyền thì quyền mà app
// đang giữ đã cũ, nên đọc lại.
func (s *Session) observe(err error) {
	if errors.Is(err, ErrOffline) {
		s.checkConnection()
	} else if answered(err) {
		s.setOnline(true)
	}
	if Forbidden(err) {
		s.checkPermissions()
	}
}

// answered cho biết err là câu trả lời của chính server, không phải của mạng hay proxy.
func answered(err error) bool {
	if err == nil || errors.Is(err, ErrUnauthenticated) {
		return true
	}
	var e *Error
	return errors.As(err, &e) && !e.unreadable
}

// checkConnection hỏi getMeta ở goroutine khác. Đang hỏi rồi thì không hỏi thêm.
func (s *Session) checkConnection() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.probing {
		return
	}
	s.probing = true
	go func() {
		s.probe(context.Background())
		s.mu.Lock()
		defer s.mu.Unlock()
		s.probing = false
	}()
}

// checkPermissions đọc lại nhân viên đang đăng nhập ở goroutine khác rồi cập nhật Staff. Đang đọc rồi thì không đọc thêm,
// kể cả khi chính lần đọc đó bị từ chối. Đọc lỗi thì thôi; yêu cầu bị từ chối lần sau sẽ đọc lại.
func (s *Session) checkPermissions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asking || !s.login.live {
		return
	}
	s.asking = true
	visit, owner := s.login.visit, s.owner
	go func() {
		staff, err := s.me(context.Background())
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asking = false
		if err != nil || staff.Id != owner {
			return
		}
		s.updateLocked(func() {
			// Đăng nhập lại xong thì có quyền mới hơn câu trả lời này.
			if s.visit != visit || s.Staff.Peek() == nil || s.NeedsLogin.Peek() {
				return
			}
			s.Staff.Set(&staff)
			if s.justRefused {
				s.justRefused = false
				s.Refused.Set(true)
			}
		})
	}()
}

// observeMeta cập nhật Online và RequiredVersion theo kết quả của getMeta. Proxy trả lời thay cho
// server đã dừng cũng là mất kết nối.
func (s *Session) observeMeta(meta client.Meta, err error) {
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			s.setOnline(answered(err))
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
