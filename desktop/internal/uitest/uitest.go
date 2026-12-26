// Package uitest có các bước dùng chung cho test màn hình.
package uitest

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Cửa sổ nhỏ nhất mà giao diện phải dùng tốt.
const (
	Width  = 1280
	Height = 800
	// minTouch là chiều cao tối thiểu của vùng bấm, minGap là khoảng cách tối thiểu giữa hai vùng bấm.
	minTouch = 44
	minGap   = 8
)

// New dựng view trong cửa sổ 1280×800 và khi test xong kiểm tra các lỗi chung bằng Check.
func New(t *testing.T, view func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(view, Width, Height)
	t.Cleanup(func() {
		Check(t, tt)
		tt.Close()
	})
	return tt
}

// Check báo lỗi khi view đọc signal ngoài binding, hoặc có vùng bấm thấp hơn 44, không có tên hay sát nhau.
// Menu của hệ điều hành không nằm trong cửa sổ nên không kiểm tra được.
func Check(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signal đọc một lần, ngoài binding, tại %v", u)
	}
	if u := tt.StaticEffects(); len(u) > 0 {
		t.Errorf("effect không theo dõi signal nào tại %v", u)
	}
	if u := tt.OwnedWrites(); len(u) > 0 {
		t.Errorf("signal bị ghi trong lúc dựng view tại %v", u)
	}
	checkTouch(t, tt)
}

func checkTouch(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for _, p := range problems(tt) {
		t.Error(p)
	}
}

// standalone là các vùng bấm đứng riêng, phải cách nhau.
var standalone = []ui.AccessRole{
	ui.RoleButton, ui.RoleTextField, ui.RoleCheckBox, ui.RoleSwitch, ui.RoleLink, ui.RoleRadio, ui.RoleToggleButton,
	ui.RoleMenuButton, ui.RolePopUpButton, ui.RoleComboBox, ui.RoleSlider, ui.RoleStepper, ui.RoleDisclosure, ui.RoleColorWell,
}

// items là các mục liền nhau của một danh sách, bảng hoặc menu.
var items = []ui.AccessRole{
	ui.RoleTab, ui.RoleTreeItem, ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio,
}

// containers nhận focus để cuộn hoặc để phím mũi tên chọn mục bên trong, bản thân chúng không phải vùng bấm.
var containers = []ui.AccessRole{
	ui.RoleScroll, ui.RoleList, ui.RoleTable, ui.RoleTree, ui.RoleGrid, ui.RoleTreeGrid, ui.RoleTabPanel, ui.RoleMenu,
	ui.RoleDialog, ui.RoleAlertDialog, ui.RolePopup, ui.RoleSplitter,
}

// touchable cho biết a có phải vùng bấm không: vai trò bấm được, mục chọn được, hoặc phần tử nhận focus.
// MyGo không cho test biết phần tử có OnClick, và OnClick không tự làm phần tử nhận focus. Vì vậy hàng hoặc
// thẻ bấm được phải gọi thêm Focusable(): vừa dùng được bằng bàn phím, vừa được kiểm tra ở đây.
func touchable(a ui.AccessInfo) bool {
	if slices.Contains(standalone, a.Role) || slices.Contains(items, a.Role) {
		return true
	}
	return !slices.Contains(containers, a.Role) && (a.Focusable || a.Selectable)
}

func problems(tt *ui.Tester) []string {
	var out []string
	all := tt.AccessAll()
	parents, layers := map[uint64]uint64{}, map[uint64]bool{}
	for _, a := range all {
		parents[a.ID] = a.ParentID
		layers[a.ID] = slices.Contains([]ui.AccessRole{ui.RolePopup, ui.RoleDialog, ui.RoleAlertDialog, ui.RoleMenu}, a.Role)
	}
	// layer là lớp nổi chứa phần tử, 0 khi nó nằm ngay trong cửa sổ.
	layer := func(id uint64) uint64 {
		for id != 0 && !layers[id] {
			id = parents[id]
		}
		return id
	}
	inside := func(id, ancestor uint64) bool {
		for ; id != 0; id = parents[id] {
			if id == ancestor {
				return true
			}
		}
		return false
	}
	var apart []ui.AccessInfo
	for _, a := range all {
		if !touchable(a) {
			continue
		}
		if a.Name == "" {
			out = append(out, fmt.Sprintf("vùng bấm %v không có tên", a.UnclippedBounds))
		}
		// Bố cục có thể lẻ một phần rất nhỏ của điểm.
		if a.UnclippedBounds.H < minTouch-0.01 {
			out = append(out, fmt.Sprintf("%q cao %v, cần ít nhất %d", a.Name, a.UnclippedBounds.H, minTouch))
		}
		if slices.Contains(standalone, a.Role) && !a.Segment && !a.Offscreen {
			apart = append(apart, a)
		}
	}
	for i, a := range apart {
		for _, b := range apart[i+1:] {
			// Chỉ so phần đang thấy: nút bị vùng cuộn che thì không bấm nhầm được.
			// Lớp nổi nằm đè lên nội dung bên dưới; nút trong ô nhập thuộc về ô đó.
			if layer(a.ID) != layer(b.ID) || inside(a.ID, b.ID) || inside(b.ID, a.ID) {
				continue
			}
			if gap, ok := gapBetween(a.Bounds, b.Bounds); ok && gap < minGap-0.01 {
				out = append(out, fmt.Sprintf("%q và %q cách nhau %v, cần ít nhất %d", a.Name, b.Name, gap, minGap))
			}
		}
	}
	return out
}

// gapBetween là khoảng cách giữa hai khung, âm khi chúng đè lên nhau; ok là false khi một khung nằm trọn trong khung kia.
func gapBetween(a, b ui.Rect) (gap float32, ok bool) {
	holds := func(a, b ui.Rect) bool {
		return a.X <= b.X && a.Y <= b.Y && a.X+a.W >= b.X+b.W && a.Y+a.H >= b.Y+b.H
	}
	if holds(a, b) || holds(b, a) {
		return 0, false
	}
	return max(a.X-(b.X+b.W), b.X-(a.X+a.W), a.Y-(b.Y+b.H), b.Y-(a.Y+a.H)), true
}

// WaitFor chạy các việc nền đã xong đến khi cond đúng. Đồng hồ của tt không bị đẩy đi thêm.
func WaitFor(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("chờ mãi không thấy %s; đang có %q", what, tt.Texts())
		}
		if tt.FrameRequested() {
			tt.Frame()
		}
	}
}

// WaitText chờ đến khi màn hình có text.
func WaitText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	WaitFor(t, tt, text, func() bool { return tt.HasText(text) })
}

// Click bấm vào phần tử có chữ hoặc nhãn label.
func Click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("bấm %q: %v; đang có %q", label, err, tt.Texts())
	}
	checkTouch(t, tt) // Menu và danh sách thả chỉ có trong lúc mở.
}

// Open mở ô chọn label.
func Open(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	// Không dùng Click: nó bấm vào nhãn phía trên, còn danh sách chỉ mở khi bấm đúng ô.
	a, ok := tt.AccessByRole(ui.RolePopUpButton, label)
	if !ok {
		t.Fatalf("không có ô chọn %q; đang có %q", label, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
	checkTouch(t, tt)
}

// Choose chọn option trong ô chọn label.
func Choose(t *testing.T, tt *ui.Tester, label, option string) {
	t.Helper()
	Open(t, tt, label)
	for _, a := range tt.AccessAll() {
		if a.Selectable && a.Name == option {
			tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			return
		}
	}
	t.Fatalf("ô %q không có lựa chọn %q; đang có %q", label, option, tt.Texts())
}

// Fill thay nội dung ô nhập label bằng text.
func Fill(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	Click(t, tt, label)
	tt.Command("selectAll")
	tt.Key(0, ui.KeyBackspace)
	tt.Type(text)
}

// Value trả về nội dung ô nhập label.
func Value(t *testing.T, tt *ui.Tester, label string) string {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleTextField, label)
	if !ok {
		t.Fatalf("không có ô %q; đang có %q", label, tt.Texts())
	}
	return a.Value
}
