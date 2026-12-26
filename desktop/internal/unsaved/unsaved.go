// Package unsaved hỏi người dùng trước khi một việc làm mất nội dung chưa lưu.
//
// Màn hình có form gọi Declare một lần khi dựng view. Việc nào rời khỏi nội dung đó thì đi qua Ask: shell làm thế khi
// chuyển màn và đăng xuất, main khi đóng cửa sổ và thoát app, và chính màn hình khi đóng form hoặc mở mục khác.
package unsaved

import (
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

// Question là câu hỏi trước khi bỏ nội dung chưa lưu. Title rỗng nghĩa là không có gì chưa lưu.
type Question struct {
	// Title có tên đối tượng, như "Bỏ thay đổi của Bạc xỉu?".
	Title string
	// Message nói điều sẽ mất, rỗng thì là "Nội dung chưa lưu sẽ mất.". Action là nút đồng ý, rỗng thì là "Bỏ thay đổi".
	Message, Action string
}

// host là hộp hỏi của một cửa sổ. Chỉ dùng trên luồng chính.
type host struct {
	session *backend.Session
	// question là khai báo của màn hình đang mở, nil khi không có.
	question *func() Question
	asking   *ui.Signal[bool]
	asked    Question
	next     func()
}

var hosts = struct {
	sync.Mutex
	open map[*ui.Context]*host
}{open: map[*ui.Context]*host{}}

func hostOf(c *ui.Context) *host {
	hosts.Lock()
	defer hosts.Unlock()
	return hosts.open[c]
}

// Host đặt hộp hỏi vào cửa sổ đang dựng. shell gọi hàm này trước khi dựng màn hình; màn hình không gọi.
func Host(session *backend.Session) {
	c := ui.Current()
	h := &host{session: session, asking: ui.NewSignal(false)}
	hosts.Lock()
	hosts.open[c] = h
	hosts.Unlock()
	ui.OnCleanup(func() {
		hosts.Lock()
		defer hosts.Unlock()
		if hosts.open[c] == h {
			delete(hosts.open, c)
		}
	})
	look.Confirm(h.asking, func() look.Confirmation {
		q := h.asked
		if q.Message == "" {
			q.Message = "Nội dung chưa lưu sẽ mất."
		}
		if q.Action == "" {
			q.Action = "Bỏ thay đổi"
		}
		return look.Confirmation{Title: q.Title, Message: q.Message, Dangerous: true, Action: look.Action{Label: q.Action, OnClick: func() { h.next() }}}
	})
}

// Declare khai báo nội dung chưa lưu của màn hình đang dựng, có hiệu lực đến khi màn hình đóng. question đọc signal
// bằng Get, để hộp đang hỏi tự đóng khi câu hỏi không còn đúng, như khi vừa lưu xong hoặc vừa mất quyền sửa.
func Declare(question func() Question) {
	h := hostOf(ui.Current())
	if h == nil {
		return
	}
	h.question = &question
	ui.Watch(question, func(now, _ Question) {
		if now != h.asked {
			h.asking.Set(false)
		}
	})
	ui.OnCleanup(func() {
		if h.question == &question {
			h.question = nil
			h.asking.Set(false)
		}
	})
}

func (h *host) current() Question {
	if h == nil || h.question == nil {
		return Question{}
	}
	return ui.Untrack(*h.question)
}

// Pending cho biết màn hình đang mở trong cửa sổ c có nội dung chưa lưu, kể cả khi phiên đã hết hạn.
func Pending(c *ui.Context) bool { return hostOf(c).current().Title != "" }

// Ask chạy next ngay khi không có gì chưa lưu, hoặc sau khi người dùng đồng ý bỏ. Người dùng bấm "Hủy" thì next không
// chạy; gọi lại trong lúc đang hỏi thì next mới thay next cũ. Hết phiên thì không hỏi, vì hộp hỏi sẽ nằm trên hộp đăng
// nhập lại. Chỉ gọi từ handler, vì nó mở hộp thoại.
func Ask(c *ui.Context, next func()) {
	h := hostOf(c)
	q := h.current()
	if q.Title == "" || h.session.NeedsLogin.Peek() {
		next()
		return
	}
	h.asked, h.next = q, next
	h.asking.Set(true)
}
