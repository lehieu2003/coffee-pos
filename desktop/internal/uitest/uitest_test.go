package uitest

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

// controls dựng từng loại vùng bấm; style rỗng thì giữ kiểu mặc định thấp của MyGo.
func controls(styled bool, control, option s.Attr) map[string]func() {
	yes, one, text := ui.NewSignal(true), ui.NewSignal(0), ui.NewSignal("M")
	number := ui.NewSignal(1.0)
	sizes := []string{"M", "L"}
	return map[string]func(){
		"nút":           func() { ui.Button("Lưu").Style(control) },
		"nút chính":     func() { ui.PrimaryButton("Lưu").Style(control) },
		"nút bật tắt":   func() { ui.Toggle(yes, "Đậm").Style(control) },
		"nút mở menu":   func() { ui.MenuButton("Thêm", func(*ui.Menu) {}).Style(control) },
		"ô nhập":        func() { ui.TextInput(text).Label("Tên").Style(control) },
		"ô đánh dấu":    func() { ui.Checkbox(yes, "Đang dùng").Style(control) },
		"công tắc":      func() { ui.Switch(yes, "Hết hàng").Style(control) },
		"ô chọn một":    func() { ui.RadioGroup(func() { ui.Radio(text, "M", "M").Style(control) }).Label("Size") },
		"tab":           func() { ui.Tabs(one, "Món").Choice(0).Style(control) },
		"danh sách thả": func() { ui.Select(text, sizes).Label("Size").Style(control) },
		"ô tìm và chọn": func() { ui.Combobox(text, sizes).Label("Size").Style(control) },
		"thanh trượt":   func() { ui.Slider(number, 0, 10).Label("Số").Style(control) },
		"nút tăng giảm": func() { ui.Stepper(number, 0, 10, 1).Label("Số").Style(control) },
		"hàng bấm được": func() {
			ui.Row().Role(ui.RoleRow).Label("Bạc xỉu").OnClick(func() {}).Focusable().Style(option).Children(func() { ui.Text("Bạc xỉu") })
		},
		"bảng": func() {
			table := ui.Table([]string{"Bạc xỉu"}, func(v string) string { return v },
				[]ui.TableColumn{{Title: "Tên", Sortable: !styled}}, func(v string, _ int) { ui.Text(v) }).Select(text).Label("Món")
			if styled {
				table.RowHeight(look.RowHeight)
			}
		},
		"thẻ bấm được": func() {
			ui.Row().Label("Bạc xỉu").OnClick(func() {}).Focusable().Style(option).Children(func() { ui.Text("Bạc xỉu") })
		},
	}
}

func open(t *testing.T, view func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() { ui.Column().Style(s.Align(s.Start), s.Padding(24)).Children(view) }, Width, Height)
	t.Cleanup(tt.Close)
	return tt
}

func TestFindsLowControls(t *testing.T) {
	for name, view := range controls(false, s.Attr{}, s.Attr{}) {
		if p := problems(open(t, view)); len(p) == 0 {
			t.Errorf("%s thấp hơn 44 mà không bị báo", name)
		}
	}
	for name, view := range controls(true, look.Control, look.Option) {
		if p := problems(open(t, view)); len(p) != 0 {
			t.Errorf("%s: %q", name, p)
		}
	}
}

func popup(option s.Attr) func() {
	size := ui.NewSignal("M")
	return func() {
		sel := ui.SelectBase(size)
		sel.Trigger.Label("Size").Style(look.Control).Children(func() { ui.Text(size) })
		sel.Popup(func(panel ui.Element) {
			for _, v := range []string{"M", "L"} {
				sel.Item(v).Label(v).Style(option).Children(func() { ui.Text("Size " + v) })
			}
		})
	}
}

// Danh sách thả chỉ có trong lúc mở, nên mỗi lần bấm cũng kiểm tra.
func TestFindsLowOptions(t *testing.T) {
	for want, option := range map[int]s.Attr{0: look.Option, 2: {}} {
		tt := open(t, popup(option))
		if err := tt.Click("Size"); err != nil {
			t.Fatal(err)
		}
		if p := problems(tt); len(p) != want {
			t.Errorf("muốn %d lỗi, có %q", want, p)
		}
	}
}

func TestFindsUnnamedControls(t *testing.T) {
	tt := open(t, func() { ui.Button("").Style(look.Control) })
	if p := problems(tt); len(p) != 1 || !strings.Contains(p[0], "không có tên") {
		t.Errorf("%q", p)
	}
}

func TestFindsCrowdedControls(t *testing.T) {
	pair := func(gap float32) func() {
		return func() {
			ui.Row().Style(s.Gap(gap)).Children(func() {
				ui.Button("Sửa").Style(look.Control)
				ui.Button("Khóa").Style(look.Control)
			})
		}
	}
	if p := problems(open(t, pair(4))); len(p) != 1 || !strings.Contains(p[0], "cách nhau 4") {
		t.Errorf("%q", p)
	}
	if p := problems(open(t, pair(8))); len(p) != 0 {
		t.Errorf("%q", p)
	}
	// Các mục của danh sách được liền nhau, nhưng nút bên trong chúng thì không.
	tt := open(t, func() {
		ui.Column().Role(ui.RoleList).Children(func() {
			for _, name := range []string{"Một", "Hai"} {
				ui.Row().Role(ui.RoleListItem).Style(look.Option).Children(func() { ui.Button("Sửa " + name).Style(look.Control) })
			}
		})
	})
	if p := problems(tt); len(p) != 1 || !strings.Contains(p[0], "Sửa Một") {
		t.Errorf("hai nút của hai hàng sát nhau phải bị báo một lần: %q", p)
	}
}

// Nút cuộn khuất dưới chân form không bấm nhầm được, nên không bị coi là sát nút ở chân.
func TestIgnoresCoveredControls(t *testing.T) {
	tt := open(t, func() {
		ui.ScrollView().Style(s.Width(200), s.Height(130)).Children(func() {
			for range 4 {
				ui.Button("Bỏ").Style(look.Control, s.Margin(0, 0, look.Space8), s.NoShrink(true))
			}
		})
		ui.Button("Lưu").Style(look.Control, s.Margin(look.Space8, 0, 0))
	})
	if p := problems(tt); len(p) != 0 {
		t.Errorf("%q", p)
	}
}
