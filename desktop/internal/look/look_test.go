package look_test

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

func luminance(c s.Color) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func contrast(a, b s.Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// drawn trả tương phản của chữ trong vùng r của ảnh, đo trên màu đã vẽ nên tính cả độ mờ. Nền là màu nhiều nhất,
// chữ là màu khác nền nhất.
func drawn(img *image.RGBA, r ui.Rect, scale float32) float64 {
	count := map[s.Color]int{}
	for y := int(r.Y * scale); y < int((r.Y+r.H)*scale); y++ {
		for x := int(r.X * scale); x < int((r.X+r.W)*scale); x++ {
			c := img.RGBAAt(x, y)
			count[s.RGB(c.R, c.G, c.B)]++
		}
	}
	var bg s.Color
	for c, n := range count {
		if n > count[bg] {
			bg = c
		}
	}
	best := 1.0
	for c := range count {
		best = max(best, contrast(c, bg))
	}
	return best
}

func TestContrast(t *testing.T) {
	const text, graphic = 4.5, 3
	t.Run("lời báo", func(t *testing.T) {
		// Phóng to để nét chữ có điểm ảnh đủ màu, không chỉ có viền đã khử răng cưa.
		const scale = 4
		for _, kind := range []string{"", "error"} {
			var c *ui.Context
			tt := uitest.New(t, func() {
				c = ui.Current()
				look.Theme(c)
				look.Toasts()
			})
			tt.SetScale(scale)
			c.AddToast(ui.Toast{Title: "Chưa đổi được Bạc xỉu", Description: "Không kết nối được máy chủ", Type: kind, Timeout: -1})
			for _, contrasty := range []bool{false, true} {
				tt.SetPreferences(ui.Preferences{HighContrast: contrasty})
				for _, dark := range []bool{false, true} {
					tt.SetDark(dark)
					tt.Advance(time.Second)
					for _, line := range []string{"Chưa đổi được Bạc xỉu", "Không kết nối được máy chủ"} {
						r, ok := tt.Find(line)
						if !ok {
							t.Fatalf("không thấy %q trong %q", line, tt.Texts())
						}
						got := drawn(tt.Image(), r, scale)
						name := fmt.Sprintf("loại %q, tối: %v, tương phản cao: %v, %q", kind, dark, contrasty, line)
						t.Logf("%s: %.2f", name, got)
						if got < text {
							t.Errorf("%s: %.2f, cần %.1f", name, got, text)
						}
					}
				}
			}
		}
	})
	p := s.Palette
	surfaces := map[string]s.Color{"nền": p.Background, "bề mặt": p.Surface, "bề mặt khi rê": p.SurfaceHover, "bề mặt khi nhấn": p.SurfacePressed}
	type pair struct {
		name   string
		fg, bg s.Color
		min    float64
	}
	pairs := []pair{
		{"nút chính", p.AccentText, p.Accent, text},
		{"nút chính khi rê", p.AccentText, p.AccentHover, text},
		{"nút chính khi nhấn", p.AccentText, p.AccentPressed, text},
		{"nút nguy hiểm", look.OnDanger, p.Danger, text},
		{"nút nguy hiểm khi rê", look.OnDanger, look.DangerHover, text},
		{"nút nguy hiểm khi nhấn", look.OnDanger, look.DangerPressed, text},
		{"nhãn thành công", p.Success, look.SuccessTint, text},
		{"nhãn cảnh báo", p.Warning, look.WarningTint, text},
		{"nhãn nguy hiểm", p.Danger, look.DangerTint, text},
		{"lựa chọn đang có", p.Accent, p.Background, text},
		{"lựa chọn đang có khi focus", p.Accent, p.SurfaceHover, text},
		{"mục đang chọn", p.Accent, look.AccentTint, text},
		{"chữ trên hàng đang chọn", p.Text, look.AccentTint, text},
		{"mục đang chọn khi nhấn", p.Accent, p.SurfacePressed, text},
		{"chú thích", p.InverseText, p.Inverse, text},
		{"chữ của hàng đang chọn", p.Text, look.AccentTint, text},
		{"chữ phụ của hàng đang chọn", p.TextMuted, look.AccentTint, text},
		{"công tắc tắt trên hàng đang chọn", look.FieldBorder, look.AccentTint, graphic},
		{"công tắc bật trên hàng đang chọn", p.Accent, look.AccentTint, graphic},
		{"núm công tắc tắt", p.Background, look.FieldBorder, graphic},
		{"núm công tắc bật", p.Background, p.Accent, graphic},
	}
	for name, bg := range surfaces {
		pairs = append(pairs, pair{"chữ trên " + name, p.Text, bg, text}, pair{"chữ phụ trên " + name, p.TextMuted, bg, text})
	}
	// Chữ màu chỉ nằm trên nền và bề mặt đứng yên. Ô nhập có nền là bề mặt, đặt trên một trong hai nền.
	// Nút viền nguy hiểm và ô chọn cũng đặt trên hai nền này.
	for _, name := range []string{"nền", "bề mặt"} {
		bg := surfaces[name]
		pairs = append(pairs,
			pair{"lỗi trên " + name, p.Danger, bg, text}, pair{"cảnh báo trên " + name, p.Warning, bg, text},
			pair{"thành công trên " + name, p.Success, bg, text}, pair{"nhấn trên " + name, p.Accent, bg, text},
			pair{"viền ô nhập trên " + name, look.FieldBorder, bg, graphic}, pair{"viền focus trên " + name, p.Focus, bg, graphic})
	}
	for _, contrasty := range []bool{false, true} {
		light, dark := look.Themes(ui.Preferences{HighContrast: contrasty, Accent: s.Hex("#ffff00")})
		for mode, theme := range map[string]*ui.Theme{"sáng": light, "tối": dark} {
			for _, x := range pairs {
				bg := theme.Resolve(x.bg)
				if got := contrast(theme.Resolve(x.fg).Over(bg), bg); got < x.min {
					t.Errorf("%s, %s (tương phản cao: %v): %.2f, cần %.1f", mode, x.name, contrasty, got, x.min)
				}
			}
		}
	}
}

func bounds(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	a, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatalf("không thấy %q trong %q", name, tt.Texts())
	}
	return a.Bounds
}

func TestActionKeepsWidthWhileBusy(t *testing.T) {
	for name, button := range map[string]func(look.Action) ui.Element{
		"chính": look.Primary, "phụ": look.Secondary, "nguy hiểm": look.DangerOutline,
	} {
		busy, clicks := ui.NewSignal(false), 0
		tt := uitest.New(t, func() {
			ui.Column().Style(s.Align(s.Start), s.Padding(24)).Children(func() {
				button(look.Action{Label: "Lưu", Busy: busy, BusyLabel: "Đang lưu…", OnClick: func() { clicks++ }})
			})
		})
		uitest.Check(t, tt)
		before := bounds(t, tt, "Lưu")
		uitest.Click(t, tt, "Lưu")
		busy.Set(true)
		tt.Frame()
		if tt.HasText("Lưu") || !tt.HasText("Đang lưu…") {
			t.Errorf("nút %s: đang có %q", name, tt.Texts())
		}
		if after := bounds(t, tt, "Đang lưu…"); after != before {
			t.Errorf("nút %s đổi cỡ từ %v thành %v", name, before, after)
		}
		_ = tt.Click("Đang lưu…")
		if clicks != 1 {
			t.Errorf("nút %s: bấm %d lần khi đang gửi", name, clicks)
		}
	}
}

func TestLoadingShowsLate(t *testing.T) {
	tt := uitest.New(t, func() { look.Loading() })
	shown := func() bool { _, ok := tt.AccessNamed("Đang tải"); return ok }
	tt.Advance(250 * time.Millisecond)
	if shown() {
		t.Error("hiện trước 300 ms")
	}
	tt.Advance(100 * time.Millisecond)
	if !shown() {
		t.Error("không hiện sau 300 ms")
	}
}

func TestStates(t *testing.T) {
	retried, added := 0, 0
	tt := uitest.New(t, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			look.Header("Nhân viên", func() { look.Primary(look.Action{Label: "Thêm nhân viên", OnClick: func() { added++ }}) })
			look.LoadError("Không kết nối được máy chủ.", func() { retried++ })
			look.Empty("Chưa có nhân viên", func() { look.Secondary(look.Action{Label: "Thêm", OnClick: func() { added++ }}) })
			look.Status(look.Warning, "Hết hàng")
		})
	})
	uitest.Check(t, tt)
	uitest.Click(t, tt, "Thử lại")
	uitest.Click(t, tt, "Thêm nhân viên")
	uitest.Click(t, tt, "Thêm")
	if retried != 1 || added != 2 || !tt.HasText("Hết hàng") {
		t.Errorf("thử lại %d, thêm %d, đang có %q", retried, added, tt.Texts())
	}
	if a, ok := tt.AccessByRole(ui.RoleHeading, "Nhân viên"); !ok || a.Name == "" {
		t.Error("tiêu đề màn hình không phải là tiêu đề với trình đọc màn hình")
	}
}

func TestHeaderWrapsLongTitle(t *testing.T) {
	title := strings.TrimSpace(strings.Repeat("Nguyễn Thị ", 9))
	tt := uitest.New(t, func() {
		look.Header(title, func() { look.Primary(look.Action{Label: "Thêm", OnClick: func() {}}) })
	})
	if b := bounds(t, tt, "Thêm"); b.X+b.W > uitest.Width {
		t.Errorf("nút bị đẩy ra ngoài: %v", b)
	}
}

func TestPassword(t *testing.T) {
	value, failure := ui.NewSignal(""), ui.NewSignal("")
	tt := uitest.New(t, func() {
		ui.Column().Style(s.Width(320), s.Padding(24)).Children(func() { look.Password("Mật khẩu", value, failure) })
	})
	uitest.Check(t, tt)
	uitest.Fill(t, tt, "Mật khẩu", "bi-mat-123")
	if tt.HasText("bi-mat-123") {
		t.Error("mật khẩu hiện ngay khi gõ")
	}
	uitest.Click(t, tt, "Hiện mật khẩu")
	if !tt.HasText("bi-mat-123") {
		t.Errorf("bấm hiện mà không thấy: %q", tt.Texts())
	}
	uitest.Click(t, tt, "Ẩn mật khẩu")
	if tt.HasText("bi-mat-123") {
		t.Error("bấm ẩn mà vẫn thấy")
	}
	failure.Set("Nhập mật khẩu")
	tt.Frame()
	a, _ := tt.AccessByRole(ui.RoleTextField, "Mật khẩu")
	if !tt.HasText("Nhập mật khẩu") || !a.Invalid {
		t.Errorf("lỗi không gắn với ô: %+v", a)
	}
}

// Nút lưu của form dài luôn nhìn thấy, và danh sách bên trái vẫn còn chỗ.
func TestDetailKeepsFooter(t *testing.T) {
	closed := 0
	tt := uitest.New(t, func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() { ui.Text("Danh sách") })
			look.Detail("Sửa món", func() { closed++ }, func() {
				for range 40 {
					ui.Text("Dòng").Style(s.Height(44))
				}
			}, func() { look.Primary(look.Action{Label: "Lưu", OnClick: func() {}}) })
		})
	})
	uitest.Check(t, tt)
	if b := bounds(t, tt, "Lưu"); b.Y+b.H > uitest.Height || b.X < uitest.Width/2 {
		t.Errorf("nút Lưu ở %v", b)
	}
	uitest.Click(t, tt, "Đóng")
	if closed != 1 || !slices.Contains(tt.Texts(), "Danh sách") {
		t.Errorf("đóng %d lần, đang có %q", closed, tt.Texts())
	}
}
