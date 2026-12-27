package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
)

// Session là phiên đăng nhập. Mật khẩu đi qua đây; token thì không bao giờ trả về trang.
type Session struct{ b *Bridge }

// State trả về trạng thái hiện tại.
func (s *Session) State() State { return s.b.current() }

// Login mở phiên mới. Cùng người đăng nhập lại thì vẫn là lượt cũ, người khác thì là lượt mới.
func (s *Session) Login(ctx context.Context, username, password string) Result {
	b := s.b
	b.mu.Lock()
	address, changes := b.state.ServerURL, b.changes
	b.mu.Unlock()

	body, err := json.Marshal(map[string]string{"username": strings.TrimSpace(username), "password": password})
	if err != nil {
		return s.failed(errUnreadable)
	}
	var in struct {
		Token string `json:"token"`
		Staff Staff  `json:"staff"`
	}
	header := http.Header{"Content-Type": {"application/json"}}
	err = b.ask(ctx, request{method: http.MethodPost, address: address, path: "/v1/auth/login", header: header, body: body}, &in)
	if err == nil && (in.Token == "" || in.Staff.ID == "") {
		err = errUnreadable
	}
	b.observe(ctx, err)
	if err != nil {
		return s.failed(err)
	}
	now, ok := b.change(func() bool {
		// Đã đổi máy chủ hoặc đã có phiên khác trong lúc chờ.
		if b.changes != changes {
			return false
		}
		b.setTokenLocked(in.Token, &in.Staff)
		return true
	})
	if !ok {
		return s.failed(errChanged)
	}
	b.saveToken()
	return Result{State: now}
}

func (s *Session) failed(err error) Result {
	p := errUnreadable
	errors.As(err, &p)
	return Result{State: s.b.current(), Error: &Problem{p.Code, p.Message}}
}

// Logout bỏ phiên trên máy này ngay, để mất mạng vẫn đăng xuất được, rồi báo cho server ở phía sau.
func (s *Session) Logout() State {
	b := s.b
	var token, address string
	now, _ := b.change(func() bool {
		token, address = b.token, b.state.ServerURL
		b.setTokenLocked("", nil)
		return true
	})
	// Kho bí mật có thể chờ người dùng rất lâu, nên báo server trước.
	if token != "" {
		b.wait.Go(func() {
			ctx := context.Background()
			b.observe(ctx, b.ask(ctx, request{method: http.MethodPost, address: address, path: "/v1/auth/logout", token: token}, nil))
		})
	}
	b.saveToken()
	return now
}

// Refresh đọc lại quyền của nhân viên đang đăng nhập. Đọc lỗi thì giữ quyền cũ.
func (s *Session) Refresh(ctx context.Context) State {
	b := s.b
	b.mu.Lock()
	address, token, changes := b.state.ServerURL, b.token, b.changes
	b.mu.Unlock()
	if token == "" {
		return b.current()
	}
	var staff Staff
	err := b.ask(ctx, request{method: http.MethodGet, address: address, path: "/v1/me", token: token}, &staff)
	b.observe(ctx, err)
	var p *Problem
	if errors.As(err, &p) && p.Code == codeUnauthenticated {
		b.expire(token)
	}
	if err != nil {
		return b.current()
	}
	now, _ := b.change(func() bool {
		if b.changes != changes || staff.ID != b.owner {
			return false
		}
		b.state.Staff = &staff
		return true
	})
	return now
}

// SetServer đổi máy chủ và bỏ phiên với máy chủ cũ.
func (s *Session) SetServer(address string) Result {
	b := s.b
	address, err := normalizeURL(address)
	if err != nil {
		return s.failed(err)
	}
	old := b.current().ServerURL
	if address == old {
		return Result{State: b.current()}
	}
	if writeConfig(b.configPath, config{ServerURL: address}) != nil {
		return s.failed(&Problem{"config", "Không lưu được địa chỉ. Hãy kiểm tra dung lượng ổ đĩa rồi thử lại."})
	}
	now, _ := b.change(func() bool {
		b.setTokenLocked("", nil)
		b.restored = false
		b.state.ServerURL, b.state.Online, b.state.RequiredVersion, b.state.Starting = address, true, "", true
		if b.stopCheck != nil {
			b.stopCheck()
		}
		return true
	})
	b.checkSoon()
	b.saving.Lock()
	_ = b.secrets.Delete(secretKey(old))
	b.saving.Unlock()
	return Result{State: now}
}

// SetTyping báo màn đăng nhập đang có chữ. Khi đó phiên đã lưu không được mở, vì người đang gõ có thể không phải chủ của nó.
func (s *Session) SetTyping(typing bool) {
	b := s.b
	b.mu.Lock()
	defer b.mu.Unlock()
	b.typing = typing
	if typing && b.stopRestore != nil {
		b.stopRestore()
	}
}

// Window là việc của cửa sổ mà trang phải cùng quyết định.
type Window struct {
	b *Bridge
	// unsaved là trang có nội dung chưa lưu; leaving là người dùng vừa đồng ý bỏ nó.
	unsaved, leaving atomic.Bool
	again            atomic.Pointer[func()]
}

// SetUnsaved báo trang có nội dung chưa lưu hay không. Mỗi lần gọi chạy riêng, nên trang phải chờ lần trước xong.
func (w *Window) SetUnsaved(unsaved bool) { w.unsaved.Store(unsaved) }

// Leave đóng cửa sổ sau khi người dùng đồng ý bỏ nội dung chưa lưu.
func (w *Window) Leave() {
	if again := w.again.Load(); again != nil {
		w.leaving.Store(true)
		(*again)()
	}
}

// Closing chạy khi cửa sổ sắp đóng, kể cả vì thoát app. Có nội dung chưa lưu thì prevent giữ cửa sổ lại và trang hỏi
// người dùng; người dùng đồng ý thì again đóng lại lần nữa.
func (b *Bridge) Closing(prevent, again func()) {
	w := b.Window
	if w.leaving.Swap(false) || !w.unsaved.Load() {
		return
	}
	w.again.Store(&again)
	prevent()
	if b.onClosing != nil {
		b.onClosing()
	}
}

// PageGone báo trang đã hỏng hoặc được tải lại, nên không còn gì để hỏi khi đóng cửa sổ.
func (b *Bridge) PageGone() { b.Window.unsaved.Store(false) }
