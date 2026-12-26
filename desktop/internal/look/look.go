// Package look giữ kiểu dáng dùng chung của các màn hình.
package look

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// Control dành cho mọi vùng bấm đứng riêng: nút, ô nhập, ô đánh dấu, công tắc, tab, danh sách thả, thanh trượt.
	Control = s.Of(s.MinHeight(44), s.FontSize(16))
	// Option dành cho mục liền nhau: hàng bấm được, lựa chọn của ui.SelectBase, mục của menu vẽ trong cửa sổ.
	// ui.Select, ui.MultiSelect và ui.Combobox không cho đổi chiều cao lựa chọn, nên dùng bản ...Base.
	Option = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(44), s.Padding(0, 12), s.Gap(12), s.FontSize(16))
	// Title là tiêu đề màn hình hoặc hộp thoại.
	Title = s.Of(s.FontSize(24), s.FontWeight(s.Bold))
	// Muted là chữ phụ.
	Muted = s.TextColor(s.Palette.TextMuted)
	// Failure là câu báo lỗi.
	Failure = s.TextColor(s.Palette.Danger)
	// Banner là nhãn báo việc cần chú ý.
	Banner = s.Of(s.Radius(6), s.FontWeight(s.Semibold),
		s.Background(s.LightDark(s.Hex("#fde68a"), s.Hex("#713f12"))),
		s.TextColor(s.LightDark(s.Hex("#451a03"), s.Hex("#fef3c7"))))
)

// RowHeight là chiều cao hàng của ui.Table. Hàng có nút bên trong cần RowHeight+8 để nút của hai hàng không sát nhau.
// Cột không được Sortable: MyGo khóa tiêu đề cột ở chiều cao 32, quá thấp để bấm.
const RowHeight = 48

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
