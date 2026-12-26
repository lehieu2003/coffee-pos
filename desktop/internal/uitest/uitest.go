// Package uitest có các bước dùng chung cho test màn hình.
package uitest

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Cửa sổ nhỏ nhất mà giao diện phải dùng tốt.
const (
	Width  = 1280
	Height = 800
	// minTouch là chiều cao tối thiểu của vùng bấm.
	minTouch = 44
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

// Check báo lỗi khi view đọc signal ngoài binding, hoặc có vùng bấm thấp hơn 44 hay không có tên.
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
	for _, a := range tt.AccessAll() {
		switch a.Role {
		case ui.RoleButton, ui.RoleTextField, ui.RoleTreeItem, ui.RoleCheckBox, ui.RoleSwitch, ui.RoleLink:
			if a.Name == "" {
				t.Errorf("vùng bấm %v không có tên", a.UnclippedBounds)
			}
			if a.UnclippedBounds.H < minTouch {
				t.Errorf("%q cao %v, cần ít nhất %d", a.Name, a.UnclippedBounds.H, minTouch)
			}
		}
	}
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
