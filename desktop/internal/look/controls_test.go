package look_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

func focused(t *testing.T, tt *ui.Tester) string {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return ""
}

// confirming là một màn có nút mở hộp xác nhận.
type confirming struct {
	open, busy *ui.Signal[bool]
	failure    *ui.Signal[string]
	clicks     int
}

func confirm(t *testing.T, change func(*look.Confirmation)) (*ui.Tester, *confirming) {
	t.Helper()
	x := &confirming{open: ui.NewSignal(false), busy: ui.NewSignal(false), failure: ui.NewSignal("")}
	tt := uitest.New(t, func() {
		ui.Column().Style(look.Screen, s.Align(s.Start)).Children(func() {
			look.DangerOutline(look.Action{Label: "Khóa", OnClick: func() { x.open.Set(true) }})
		})
		look.Confirm(x.open, func() look.Confirmation {
			c := look.Confirmation{
				Title: "Khóa tài khoản Lan?", Message: "Lan bị đăng xuất ngay trên mọi máy.", Dangerous: true, Failure: x.failure,
				Action: look.Action{Label: "Khóa tài khoản", Busy: x.busy, BusyLabel: "Đang khóa…", OnClick: func() { x.clicks++; x.busy.Set(true) }},
			}
			if change != nil {
				change(&c)
			}
			return c
		})
	})
	uitest.Click(t, tt, "Khóa")
	if !slices.ContainsFunc(tt.AccessAll(), func(a ui.AccessInfo) bool { return a.Role == ui.RoleDialog }) {
		t.Fatalf("hộp không mở, đang có %q", tt.Texts())
	}
	return tt, x
}

func TestConfirmFocus(t *testing.T) {
	tt, _ := confirm(t, nil)
	if got := focused(t, tt); got != "Hủy" {
		t.Errorf("việc nguy hiểm: focus ở %q", got)
	}
	tt, _ = confirm(t, func(c *look.Confirmation) { c.Dangerous = false })
	if got := focused(t, tt); got != "Khóa tài khoản" {
		t.Errorf("việc thường: focus ở %q", got)
	}
}

func TestConfirmCancel(t *testing.T) {
	for name, cancel := range map[string]func(*testing.T, *ui.Tester){
		"Esc":              func(_ *testing.T, tt *ui.Tester) { tt.Key(0, ui.KeyEscape) },
		"Hủy":              func(t *testing.T, tt *ui.Tester) { uitest.Click(t, tt, "Hủy") },
		"Enter khi mới mở": func(_ *testing.T, tt *ui.Tester) { tt.Key(0, ui.KeyEnter) },
	} {
		tt, x := confirm(t, nil)
		cancel(t, tt)
		tt.Frame()
		if x.open.Peek() || x.clicks != 0 || tt.HasText("Khóa tài khoản Lan?") {
			t.Errorf("%s: mở = %v, bấm %d lần", name, x.open.Peek(), x.clicks)
		}
		if got := focused(t, tt); got != "Khóa" {
			t.Errorf("%s: focus về %q", name, got)
		}
	}
}

// Đang gửi thì không hủy được nữa, vì yêu cầu có thể đã đến server.
func TestConfirmBusy(t *testing.T) {
	tt, x := confirm(t, nil)
	uitest.Click(t, tt, "Khóa tài khoản")
	tt.Key(0, ui.KeyEscape)
	_ = tt.Click("Hủy")
	_ = tt.Click("Đang khóa…")
	tt.ClickAt(ui.Point{X: 5, Y: 5})
	tt.Frame()
	if !x.open.Peek() || x.clicks != 1 || !tt.HasText("Đang khóa…") {
		t.Fatalf("mở = %v, bấm %d lần, đang có %q", x.open.Peek(), x.clicks, tt.Texts())
	}

	// Lỗi hiện trong hộp, và bàn phím vẫn dùng được.
	x.failure.Set("Không thể khóa quản lý cuối cùng")
	x.busy.Set(false)
	tt.Frame()
	if !tt.HasText("Không thể khóa quản lý cuối cùng") || focused(t, tt) != "Hủy" {
		t.Errorf("focus ở %q, đang có %q", focused(t, tt), tt.Texts())
	}
	uitest.Check(t, tt)

	x.busy.Set(true)
	tt.Frame()
	x.open.Set(false)
	x.busy.Set(false)
	tt.Frame()
	if tt.HasText("Khóa tài khoản Lan?") {
		t.Error("xong việc mà hộp không đóng")
	}
	if got := focused(t, tt); got != "Khóa" {
		t.Errorf("focus về %q", got)
	}
}

// Không có Busy thì việc xong ngay khi bấm, nên hộp tự đóng.
func TestConfirmWithoutBusyCloses(t *testing.T) {
	left := 0
	tt, x := confirm(t, func(c *look.Confirmation) {
		c.Action = look.Action{Label: "Bỏ thay đổi", OnClick: func() { left++ }}
		c.Failure = nil
	})
	uitest.Click(t, tt, "Bỏ thay đổi")
	if left != 1 || x.open.Peek() {
		t.Errorf("chạy %d lần, mở = %v", left, x.open.Peek())
	}
}

func TestConfirmFitsLongText(t *testing.T) {
	name := strings.TrimSpace(strings.Repeat("Nguyễn Thị ", 9))
	tt, _ := confirm(t, func(c *look.Confirmation) {
		c.Title, c.Message = "Khóa tài khoản "+name+"?", name+" bị đăng xuất ngay."
	})
	dialog, ok := tt.AccessByRole(ui.RoleDialog, "Khóa tài khoản "+name+"?")
	if !ok {
		t.Fatal("hộp không có tên cho trình đọc màn hình")
	}
	for _, label := range []string{"Hủy", "Khóa tài khoản"} {
		a, _ := tt.AccessByRole(ui.RoleButton, label)
		if b, d := a.Bounds, dialog.Bounds; b.X < d.X || b.X+b.W > d.X+d.W || b.Y+b.H > d.Y+d.H {
			t.Errorf("%q ở %v, ngoài hộp %v", label, b, d)
		}
	}
}

func TestSelect(t *testing.T) {
	names := map[int]string{0: "Chọn danh mục", 1: "Cà phê", 2: "Trà", 3: "Bánh"}
	selected, failure := ui.NewSignal(0), ui.NewSignal("")
	options := ui.NewSignalFunc([]int{1, 2}, nil)
	tt := uitest.New(t, func() {
		ui.Column().Style(look.Screen, s.Width(400)).Children(func() {
			look.Select("Danh mục", selected, failure, options.Get, func(v int) string { return names[v] })
		})
	})
	trigger := func() ui.AccessInfo {
		a, ok := tt.AccessByRole(ui.RolePopUpButton, "Danh mục")
		if !ok {
			t.Fatalf("không thấy ô chọn trong %q", tt.Texts())
		}
		return a
	}
	if a := trigger(); a.Value != "Chọn danh mục" || a.Bounds.H < look.Touch || a.Invalid {
		t.Errorf("lúc đầu: %+v", a)
	}

	// Danh sách đổi sau khi dựng màn thì lần mở sau có mục mới.
	options.Set([]int{1, 2, 3})
	uitest.Open(t, tt, "Danh mục")
	for _, name := range []string{"Cà phê", "Trà", "Bánh"} {
		if b := bounds(t, tt, name); b.H < look.Touch || b.W < trigger().Bounds.W-2*look.Space8 {
			t.Errorf("lựa chọn %q có khung %v", name, b)
		}
	}
	tt.Key(0, ui.KeyEscape)
	uitest.Choose(t, tt, "Danh mục", "Bánh")
	if selected.Peek() != 3 || tt.HasText("Trà") || trigger().Value != "Bánh" {
		t.Errorf("đã chọn %d, ô ghi %q, đang có %q", selected.Peek(), trigger().Value, tt.Texts())
	}

	// Bàn phím: mở ở mục đang chọn, đi lên một mục rồi chọn; Esc không đổi gì.
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyEnter)
	if selected.Peek() != 2 {
		t.Errorf("chọn bằng bàn phím được %d", selected.Peek())
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyEscape)
	if selected.Peek() != 2 || tt.HasText("Cà phê") {
		t.Errorf("Esc: đã chọn %d, đang có %q", selected.Peek(), tt.Texts())
	}

	failure.Set("Chọn danh mục cho món")
	tt.Frame()
	message, _ := tt.Find("Chọn danh mục cho món")
	if a := trigger(); !a.Invalid || message.Y < a.Bounds.Y+a.Bounds.H {
		t.Errorf("lỗi không gắn với ô: %+v, chữ lỗi ở %v", a, message)
	}
}

func TestSelectScrollsLongList(t *testing.T) {
	selected := ui.NewSignal(0)
	var all []int
	for i := range 60 {
		all = append(all, i)
	}
	tt := uitest.New(t, func() {
		ui.Column().Style(look.Screen, s.Width(300)).Children(func() {
			look.Select("Danh mục", selected, nil, func() []int { return all }, func(v int) string { return fmt.Sprint("Danh mục số ", v) })
		})
	})
	uitest.Open(t, tt, "Danh mục")
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if b := bounds(t, tt, "Danh mục số 59"); b.H < look.Touch-1 || b.Y+b.H > uitest.Height {
		t.Errorf("mục cuối ở %v", b)
	}
	tt.Key(0, ui.KeyEnter)
	if selected.Peek() != 59 {
		t.Errorf("đã chọn %d", selected.Peek())
	}
}

func TestSwitch(t *testing.T) {
	on, changed := ui.NewSignal(false), 0
	tt := uitest.New(t, func() {
		ui.Row().Style(s.Padding(24)).Children(func() {
			look.Switch(on, "Hết hàng: Bạc xỉu").OnChange(func() { changed++ })
		})
	})
	uitest.Click(t, tt, "Hết hàng: Bạc xỉu")
	if a, ok := tt.AccessByRole(ui.RoleSwitch, "Hết hàng: Bạc xỉu"); !ok || !a.Checked || !on.Peek() {
		t.Errorf("bấm mà không bật: %+v", a)
	}
	tt.Key(0, ui.KeySpace)
	tt.KeyUp(0, ui.KeySpace)
	if on.Peek() || changed != 2 {
		t.Errorf("phím cách: bật = %v, đổi %d lần", on.Peek(), changed)
	}
}
