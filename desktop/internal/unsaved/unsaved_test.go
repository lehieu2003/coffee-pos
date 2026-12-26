package unsaved

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

// window là một cửa sổ có màn hình khai báo câu hỏi question, và nút "Rời" gọi Ask.
type window struct {
	tt       *ui.Tester
	c        *ui.Context
	f        *backend.Fake
	question *ui.Signal[Question]
	open     *ui.Signal[bool]
	left     int
}

func newWindow(t *testing.T, q Question) *window {
	t.Helper()
	w := &window{f: backend.NewFake(), question: ui.NewSignal(q), open: ui.NewSignal(true)}
	w.f.SignIn(w.f.AddStaff("lan", "mat-khau-dai", "Lan", client.RoleManager))
	w.tt = uitest.New(t, func() {
		w.c = ui.Current()
		Host(w.f.Session)
		ui.Show(w.open, func() { Declare(w.question.Get) })
		look.Secondary(look.Action{Label: "Rời", OnClick: func() { Ask(w.c, func() { w.left++ }) }})
	})
	return w
}

func (w *window) leave(t *testing.T) {
	t.Helper()
	uitest.Click(t, w.tt, "Rời")
}

func (w *window) expect(t *testing.T, asking bool, left int) {
	t.Helper()
	w.tt.Frame()
	if got := w.tt.HasText("Bỏ thay đổi của Trà?"); got != asking {
		t.Errorf("đang hỏi = %v, muốn %v; đang có %q", got, asking, w.tt.Texts())
	}
	if w.left != left {
		t.Errorf("rời %d lần, muốn %d", w.left, left)
	}
}

var tra = Question{Title: "Bỏ thay đổi của Trà?"}

func TestNothingUnsavedLeavesAtOnce(t *testing.T) {
	w := newWindow(t, Question{})
	if Pending(w.c) {
		t.Error("không có gì mà báo chưa lưu")
	}
	w.leave(t)
	w.expect(t, false, 1)

	w.question.Set(tra)
	w.tt.Frame()
	if !Pending(w.c) {
		t.Error("có nội dung mà không báo chưa lưu")
	}
	w.open.Set(false) // Màn hình đóng thì khai báo của nó hết hiệu lực.
	w.tt.Frame()
	if Pending(w.c) {
		t.Error("màn hình đã đóng mà vẫn báo chưa lưu")
	}
	w.leave(t)
	w.expect(t, false, 2)
}

func TestAsksBeforeLeaving(t *testing.T) {
	w := newWindow(t, tra)
	w.leave(t)
	w.expect(t, true, 0)
	if !w.tt.HasText("Nội dung chưa lưu sẽ mất.") || !w.tt.Focused("Hủy") {
		t.Errorf("đang có %q", w.tt.Texts())
	}
	uitest.Click(t, w.tt, "Hủy")
	w.expect(t, false, 0)

	w.leave(t)
	uitest.Click(t, w.tt, "Bỏ thay đổi")
	w.expect(t, false, 1)
}

func TestOwnWords(t *testing.T) {
	w := newWindow(t, Question{Title: "Rời đi khi đang lưu?", Message: "Chưa rõ kết quả.", Action: "Vẫn rời đi"})
	w.leave(t)
	uitest.WaitText(t, w.tt, "Chưa rõ kết quả.")
	uitest.Click(t, w.tt, "Vẫn rời đi")
	w.expect(t, false, 1)
}

// Câu hỏi không còn đúng thì hộp tự đóng và việc đang chờ bị bỏ: vừa lưu xong, vừa mất quyền, màn hình vừa đóng.
func TestStaleQuestionCloses(t *testing.T) {
	for name, change := range map[string]func(*window){
		"hết nội dung":  func(w *window) { w.question.Set(Question{}) },
		"câu hỏi khác":  func(w *window) { w.question.Set(Question{Title: "Rời đi khi đang lưu?"}) },
		"màn hình đóng": func(w *window) { w.open.Set(false) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWindow(t, tra)
			w.leave(t)
			w.expect(t, true, 0)
			change(w)
			w.tt.Frame()
			w.expect(t, false, 0)
			if w.tt.HasText("Hủy") {
				t.Error("hộp còn mở")
			}
		})
	}
}

// Hết phiên thì không hỏi: không hộp thoại nào được nằm trên hộp đăng nhập lại.
func TestExpiredSessionDoesNotAsk(t *testing.T) {
	w := newWindow(t, tra)
	w.f.Session.NeedsLogin.Set(true)
	if !Pending(w.c) {
		t.Error("hộp đăng nhập lại phải biết có nội dung chưa lưu")
	}
	w.leave(t)
	w.expect(t, false, 1)
}

// Không có màn hình nào khai báo, hoặc không có Host, thì Ask chạy ngay.
func TestWithoutHost(t *testing.T) {
	left := 0
	var c *ui.Context
	tt := uitest.New(t, func() {
		c = ui.Current()
		Declare(func() Question { return tra })
	})
	tt.Frame()
	Ask(c, func() { left++ })
	if left != 1 || Pending(c) {
		t.Errorf("rời %d lần, chưa lưu = %v", left, Pending(c))
	}
}

// Đang hỏi mà có việc khác, như bấm Cmd+Q khi đang đổi màn: việc sau thay việc trước.
func TestLastRequestWins(t *testing.T) {
	w := newWindow(t, tra)
	w.leave(t)
	w.expect(t, true, 0)
	quit := false
	Ask(w.c, func() { quit = true })
	w.tt.Frame()
	uitest.Click(t, w.tt, "Bỏ thay đổi")
	w.expect(t, false, 0)
	if !quit {
		t.Error("việc sau không chạy")
	}
}
