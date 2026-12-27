package look_test

import (
	"fmt"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

// Phím đang giữ từ nút trước không được bấm nút vừa nhận focus. Bấm mới thì được.
func TestHeldKeyDoesNotPress(t *testing.T) {
	for name, build := range map[string]func(look.Action) ui.Element{
		"Primary": look.Primary, "Secondary": look.Secondary, "DangerOutline": look.DangerOutline,
		"IconButton": func(a look.Action) ui.Element { return look.IconButton(icon.X, a.Label, a.OnClick) },
	} {
		pressed := 0
		tt := uitest.New(t, func() {
			build(look.Action{Label: "Khóa", OnClick: func() { pressed++ }}).AutoFocus()
		})
		tt.Frame()
		for _, key := range []ui.Key{ui.KeyEnter, ui.KeySpace} {
			tt.KeyRepeat(0, key)
		}
		if pressed != 0 {
			t.Errorf("%s: giữ phím mà bấm %d lần", name, pressed)
		}
		tt.Key(0, ui.KeyEnter)
		if pressed != 1 {
			t.Errorf("%s: bấm Enter mà chạy %d lần", name, pressed)
		}
	}
}

func TestEscapeClosesDetail(t *testing.T) {
	closed, query := 0, ui.NewSignal("tra")
	tt := uitest.New(t, func() {
		ui.Row().Children(func() {
			look.Search("Tìm món", "Tên món", query)
			look.Detail("Sửa món", func() { closed++ }, func() { ui.TextInput(ui.NewSignal("")).Label("Tên món").Style(look.Control) }, nil)
		})
	})
	uitest.Click(t, tt, "Tìm món")
	tt.Key(0, ui.KeyEscape)
	if query.Peek() != "" || closed != 0 {
		t.Errorf("Esc đầu phải xóa ô tìm: ô tìm %q, đóng %d lần", query.Peek(), closed)
	}
	tt.Key(0, ui.KeyEscape)
	if closed != 1 {
		t.Errorf("ô tìm trống thì Esc đóng khung, đã đóng %d lần", closed)
	}
	uitest.Click(t, tt, "Tên món")
	tt.Key(0, ui.KeyEscape)
	tt.KeyRepeat(0, ui.KeyEscape)
	if closed != 2 {
		t.Errorf("đóng %d lần, muốn 2: giữ phím thì không hỏi lại", closed)
	}
}

// Lời báo không che nút thêm ở đầu danh sách, cũng không che nút đóng của khung chi tiết.
func TestToastLeavesButtonsFree(t *testing.T) {
	for _, size := range [][2]float32{{1280, 800}, {1024, 720}} {
		open, c := ui.NewSignal(false), (*ui.Context)(nil)
		tt := uitest.New(t, func() {
			c = ui.Current()
			look.Toasts()
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Box().Style(s.Width(look.SidebarWidth), s.NoShrink(true))
				ui.Column().Style(look.Screen, s.Grow(1), s.MinWidth(0)).Children(func() {
					look.Header("Nhân viên", func() { look.Secondary(look.Action{Label: "Thêm nhân viên", Icon: icon.Plus}) })
				})
				ui.Show(open, func() { look.Detail("Sửa nhân viên", func() {}, func() {}, nil) })
			})
		})
		tt.Resize(size[0], size[1])
		for i, detail := range []bool{false, true, false} {
			open.Set(detail)
			tt.Advance(time.Second)
			title := fmt.Sprintf("Đã khóa tài khoản Nguyễn Thị Phương Lan %d", i)
			c.AddToast(ui.Toast{Title: title, Description: "Vai trò vừa được người khác đổi, nay là Thu ngân, Pha chế"})
			tt.Advance(time.Second)
			toast, ok := tt.AccessByRole(ui.RoleStatus, title)
			if !ok {
				t.Fatalf("không thấy lời báo; đang có %q", tt.Texts())
			}
			for _, name := range []string{"Thêm nhân viên", "Đóng"} {
				a, ok := tt.AccessByRole(ui.RoleButton, name)
				if a, b := a.Bounds, toast.Bounds; ok && a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
					t.Errorf("%v, chi tiết mở = %v: lời báo %v đè %q %v", size, detail, b, name, a)
				}
			}
			tt.Advance(10 * time.Second)
		}
	}
}

func TestStale(t *testing.T) {
	busy, calls := ui.NewSignal(false), 0
	tt := uitest.New(t, func() { look.Stale(busy, func() { calls++ }) })
	if !tt.HasText("Chưa tải lại được danh sách. Thông tin có thể đã cũ.") {
		t.Errorf("đang có %q", tt.Texts())
	}
	uitest.Click(t, tt, "Thử lại")
	a, _ := tt.AccessByRole(ui.RoleButton, "Đang tải…")
	if calls != 1 || !a.Disabled {
		t.Errorf("gọi %d lần, nút %+v", calls, a)
	}
	busy.Set(false)
	tt.Frame()
	if !tt.Focused("Thử lại") {
		t.Error("tải lại vẫn lỗi thì focus phải còn ở nút")
	}
}
