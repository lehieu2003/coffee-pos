package staff

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

// longToast là thời gian hiện lời báo có thêm một câu phải đọc.
const longToast = 8 * time.Second

// lock là việc khóa hoặc mở khóa người đang mở trong f. Cả hai đều hỏi lại trước khi làm.
type lock struct {
	x      *screen
	f      *form
	staff  *ui.Signal[client.Staff]
	asking *ui.Signal[bool]
	busy   *ui.Signal[bool]
	// failure là lỗi hiện trong hộp đang hỏi.
	failure *ui.Signal[string]
	// lost là trạng thái của lần gửi không rõ kết quả; nil thì không có. Lần tải lại sau đó cho biết đã xong chưa.
	lost *bool
}

func (x *screen) newLock(f *form, staff *ui.Signal[client.Staff]) *lock {
	return &lock{x: x, f: f, staff: staff, asking: ui.NewSignal(false), busy: ui.NewSignal(false), failure: ui.NewSignal("")}
}

func (l *lock) button() {
	ask := func() {
		l.failure.Set("")
		l.lost = nil
		l.asking.Set(true)
	}
	ui.Show(func() bool { return l.staff.Get().Active }, func() {
		look.DangerOutline(look.Action{Label: "Khóa tài khoản", Icon: icon.Lock, OnClick: ask}).Disabled(l.f.busy)
	}, func() {
		look.Secondary(look.Action{Label: "Mở khóa tài khoản", Icon: icon.LockOpen, OnClick: ask}).Disabled(l.f.busy)
	})
}

func (l *lock) dialog() {
	look.Confirm(l.asking, func() look.Confirmation {
		v := l.staff.Peek()
		if !v.Active {
			return look.Confirmation{
				Title:   "Mở khóa tài khoản " + named(v) + "?",
				Message: v.DisplayName + " đăng nhập lại được bằng mật khẩu đang có.",
				Action:  look.Action{Label: "Mở khóa tài khoản", Busy: l.busy, BusyLabel: "Đang mở khóa…", OnClick: func() { l.set(true) }},
				Failure: l.failure,
			}
		}
		c := look.Confirmation{
			Title:     "Khóa tài khoản " + named(v) + "?",
			Message:   v.DisplayName + " bị đăng xuất ngay trên mọi máy và không đăng nhập được cho đến khi được mở khóa.",
			Action:    look.Action{Label: "Khóa tài khoản", Busy: l.busy, BusyLabel: "Đang khóa…", OnClick: func() { l.set(false) }},
			Dangerous: true, Failure: l.failure,
		}
		if l.x.self(v.Id) {
			c.Title = "Khóa tài khoản của chính bạn?"
			c.Message = "Bạn bị đăng xuất ngay trên mọi máy, kể cả máy này, và chỉ đăng nhập lại được sau khi một quản lý khác mở khóa."
		}
		return c
	})
}

// verb là cách gọi việc đưa Active thành active.
func verb(active bool) string {
	if active {
		return "mở khóa"
	}
	return "khóa"
}

// set gửi trạng thái mới. Chỉ gửi Active, nên không đụng đến thay đổi của người khác.
func (l *lock) set(active bool) {
	x, id := l.x, l.f.id
	l.failure.Set("")
	l.lost = nil
	send(l.f, l.busy, func(ctx context.Context) (client.Staff, error) {
		return x.api.UpdateStaff(ctx, id, client.StaffUpdate{Active: &active})
	}, func(v client.Staff, err error) {
		if err != nil {
			if backend.Unclear(err) {
				l.lost = &active
			}
			l.failure.Set(explain(err, "Chưa rõ đã "+verb(active)+" hay chưa. Đang đọc lại từ máy chủ; đã xong thì hộp này tự đóng."))
			return
		}
		x.saved(v)
		l.f.received(v)
		l.finish(v)
		if !active && x.self(id) {
			// Server đã hủy phiên này. Đăng xuất luôn, thay vì để lần gọi sau đòi đăng nhập lại mà không được.
			backend.Run(x.c, func(ctx context.Context) (bool, error) { return true, x.session.Logout(ctx) }, func(bool, error) {})
			return
		}
		x.load()
	})
}

// finish đóng hộp và báo đã xong. Focus về hàng trong bảng, không về nút: nút vừa đổi thành việc ngược lại, và bấm Enter
// lần nữa sẽ làm luôn việc đó.
func (l *lock) finish(v client.Staff) {
	l.asking.Set(false)
	x := l.x
	if v.Active {
		x.c.Toast("Đã mở khóa tài khoản " + v.DisplayName)
	} else {
		x.c.Toast("Đã khóa tài khoản " + v.DisplayName)
	}
	x.reveal(v.Id.String()) // Hàng vừa chuyển sang nhóm khác.
	x.focusTable()
}

// received nhận dữ liệu mới của người đang mở, và biết được lần gửi không rõ kết quả đã xong chưa.
func (l *lock) received(v client.Staff) {
	if l.lost == nil || l.busy.Peek() || !l.asking.Peek() {
		return
	}
	if v.Active != *l.lost {
		l.failure.Set("Máy chủ chưa " + verb(*l.lost) + " tài khoản này. Hãy bấm lại.")
		return
	}
	l.lost = nil
	l.finish(v)
}
