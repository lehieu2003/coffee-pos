//go:build e2e

package e2e

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/app"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

// waitTimeout dài hơn hai lần kiểm tra kết nối của app, mỗi lần cách nhau 10 giây và chờ trả lời tối đa 10 giây.
const waitTimeout = 45 * time.Second

// secrets thay kho khóa của hệ điều hành bằng bộ nhớ. App gọi nó từ nhiều goroutine.
type secrets struct{ values sync.Map }

func (m *secrets) Get(key string) (string, error) {
	if v, ok := m.values.Load(key); ok {
		return v.(string), nil
	}
	return "", errors.New("không có")
}
func (m *secrets) Set(key, value string) error { m.values.Store(key, value); return nil }
func (m *secrets) Delete(key string) error     { m.values.Delete(key); return nil }

// window là một cửa sổ app của một máy: view thật của main, gọi server thật.
type window struct {
	tt      *ui.Tester
	name    string
	secrets *secrets
	last    time.Time
}

// windows là mọi cửa sổ đang mở. Đồng hồ của chúng cùng chạy theo giờ thật.
var windows []*window

// open mở app trên một máy mới, đang dùng server ở url. store là kho khóa của máy đó.
func open(t *testing.T, name, url string, store *secrets) *window {
	t.Helper()
	a, err := app.New(url, filepath.Join(t.TempDir(), "config.json"), store, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	w := &window{name: name, secrets: store, tt: uitest.New(t, a.View), last: time.Now()}
	windows = append(windows, w)
	t.Cleanup(func() {
		windows = slices.DeleteFunc(windows, func(o *window) bool { return o == w })
		if t.Failed() {
			t.Logf("cửa sổ %s đang có %q", name, w.tt.Texts())
		}
	})
	return w
}

// waitFor chờ đến khi cond đúng, trong lúc đó mọi cửa sổ chạy tiếp theo giờ thật.
func (w *window) waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(waitTimeout); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: chờ mãi không thấy %s; đang có %q", w.name, what, w.tt.Texts())
		}
		for _, o := range windows {
			now := time.Now()
			o.tt.Advance(now.Sub(o.last))
			o.last = now
		}
	}
}

func (w *window) waitText(t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		w.waitFor(t, text, func() bool { return w.tt.HasText(text) })
	}
}

func (w *window) has(role ui.AccessRole, name string) bool {
	_, ok := w.tt.AccessByRole(role, name)
	return ok
}

// click chờ đến khi có phần tử bấm được, cuộn đến nó nếu cần rồi bấm.
func (w *window) click(t *testing.T, role ui.AccessRole, name string) {
	t.Helper()
	find := func() (found ui.AccessInfo, ok bool) {
		for _, a := range w.tt.AccessAll() {
			if a.Role == role && a.Name == name && !a.Disabled {
				found, ok = a, true // Hộp thoại nằm sau cùng, và nút của nó có thể trùng tên với nút bên dưới.
			}
		}
		return found, ok
	}
	w.waitFor(t, "phần tử "+name+" bấm được", func() bool { _, ok := find(); return ok })
	a, _ := find()
	if b := a.UnclippedBounds; a.Bounds.H < b.H {
		w.tt.Scroll(ui.Point{X: b.X + b.W/2, Y: uitest.Height / 2}, 0, b.Y+b.H/2-uitest.Height/2)
		w.waitFor(t, name+" sau khi cuộn", func() bool { a, _ = find(); return a.Bounds.H >= a.UnclippedBounds.H-0.5 })
	}
	w.tt.ClickAt(ui.Point{X: a.Bounds.X + min(a.Bounds.W/2, 100), Y: a.Bounds.Y + a.Bounds.H/2})
	uitest.Check(t, w.tt)
}

func (w *window) button(t *testing.T, name string) { t.Helper(); w.click(t, ui.RoleButton, name) }

func (w *window) fill(t *testing.T, name, text string) {
	t.Helper()
	w.click(t, ui.RoleTextField, name)
	w.tt.Command("selectAll")
	w.tt.Key(0, ui.KeyBackspace)
	w.tt.Type(text)
	if got := uitest.Value(t, w.tt, name); got != text && !strings.Contains(name, "Mật khẩu") {
		t.Fatalf("%s: ô %q có %q, muốn %q", w.name, name, got, text)
	}
}

func (w *window) login(t *testing.T, username, password string) {
	t.Helper()
	w.fill(t, "Tên đăng nhập", username)
	w.fill(t, "Mật khẩu", password)
	w.button(t, "Đăng nhập")
}

// soldOut là trạng thái công tắc "Hết hàng" của món name.
func (w *window) soldOut(name string) bool {
	a, _ := w.tt.AccessByRole(ui.RoleSwitch, "Hết hàng: "+name)
	return a.Checked
}

// shot lưu ảnh cửa sổ vào thư mục E2E_SCREENSHOTS; không đặt biến đó thì không làm gì.
func (w *window) shot(t *testing.T, name string) {
	t.Helper()
	dir := os.Getenv("E2E_SCREENSHOTS")
	if dir == "" {
		return
	}
	for _, theme := range []string{"sang", "toi"} {
		w.tt.SetDark(theme == "toi")
		w.tt.Frame()
		f, err := os.Create(filepath.Join(dir, name+"-"+theme+".png")) //nolint:gosec // Thư mục do người chạy test chọn.
		if err != nil {
			t.Fatal(err)
		}
		err = errors.Join(png.Encode(f, w.tt.Image()), f.Close())
		if err != nil {
			t.Fatal(err)
		}
	}
	w.tt.SetDark(false)
	w.tt.Frame()
}
