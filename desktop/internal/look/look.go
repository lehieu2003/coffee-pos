// Package look giữ kiểu dáng dùng chung của các màn hình.
package look

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// Control dành cho nút và ô nhập: vùng bấm cao tối thiểu 44.
	Control = s.Of(s.MinHeight(44), s.FontSize(16))
	// Title là tiêu đề màn hình hoặc hộp thoại.
	Title = s.Of(s.FontSize(24), s.FontWeight(s.Bold))
	// Muted là chữ phụ.
	Muted = s.TextColor(s.Palette.TextMuted)
	// Failure là câu báo lỗi.
	Failure = s.TextColor(s.Palette.Danger)
	// Banner là dải thông báo chiếm hết bề ngang.
	Banner = s.Of(s.Width(s.Fill), s.Padding(12, 24), s.FontSize(16), s.FontWeight(s.Semibold),
		s.Background(s.LightDark(s.Hex("#fde68a"), s.Hex("#713f12"))),
		s.TextColor(s.LightDark(s.Hex("#451a03"), s.Hex("#fef3c7"))))
)

// Theme đặt màu của quán cho cửa sổ, theo chế độ sáng, tối và cài đặt trợ năng của máy.
func Theme(c *ui.Context) {
	ui.Effect(func() {
		p := c.Preferences()
		p.Accent = s.Color{}
		light := ui.LightTheme().WithPreferences(p).WithAccent(s.Hex("#8a4b2a"))
		dark := ui.DarkTheme().WithPreferences(p).WithAccent(s.Hex("#e0a877"))
		c.SetThemes(light, dark)
	})
}
