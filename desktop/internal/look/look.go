// Package look giữ màu, chữ, khoảng cách và thành phần dùng chung của các màn hình,
// theo design-system/coffee-pos/MASTER.md. Màn hình không tự viết mã hex, cỡ chữ hay khoảng cách khác.
package look

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Bậc khoảng cách. Lề màn hình và khoảng giữa các nhóm là Space24, trong nhóm là Space12.
const (
	Space4  = 4
	Space8  = 8
	Space12 = 12
	Space16 = 16
	Space24 = 24
	Space32 = 32
)

// Kích thước.
const (
	// Touch là chiều cao tối thiểu của vùng bấm; TouchLarge dành cho nút thu tiền, ô món và nút của màn pha chế.
	Touch      = 44
	TouchLarge = 56
	// RowHeight là chiều cao hàng của ui.Table. Hàng có nút bên trong cần RowHeight+Space8 để nút của hai hàng
	// không sát nhau. Cột không được Sortable: MyGo khóa tiêu đề cột ở chiều cao 32, quá thấp để bấm.
	RowHeight    = 48
	SidebarWidth = 220
	DetailWidth  = 400
	IconSize     = 20
	// Radius bo nút và ô nhập, RadiusLarge bo thẻ và hộp thoại.
	Radius      = 6
	RadiusLarge = 12
)

// Màu ngoài s.Palette. Nhấn, nguy hiểm, cảnh báo, thành công, nền, bề mặt, viền và chữ thì dùng s.Palette,
// đã được Theme đổi theo MASTER.md.
var (
	// AccentTint là nền của mục đang chọn; ba màu Tint còn lại là nền của nhãn trạng thái và thông báo.
	AccentTint  = s.LightDark(s.Hex("#f0e4dc"), s.Hex("#453a33"))
	SuccessTint = s.LightDark(s.Hex("#dcfce7"), s.Hex("#14361f"))
	WarningTint = s.LightDark(s.Hex("#fef3c7"), s.Hex("#45300a"))
	DangerTint  = s.LightDark(s.Hex("#fee2e2"), s.Hex("#4c1d1d"))

	// OnDanger là chữ trên nền nguy hiểm.
	OnDanger      = s.LightDark(s.Hex("#ffffff"), s.Hex("#1c1917"))
	DangerHover   = s.LightDark(s.Hex("#991b1b"), s.Hex("#fdbaba"))
	DangerPressed = s.LightDark(s.Hex("#7f1d1d"), s.Hex("#f08c8c"))

	// FieldBorder là viền ô nhập, ô đánh dấu và nút chọn; đậm hơn s.Palette.Border của đường kẻ.
	FieldBorder = s.Palette.BorderStrong
	// Scrim che app phía sau hộp thoại.
	Scrim = s.RGBA(0, 0, 0, 0.5)
)

// Chữ. Không có cỡ nào nhỏ hơn 14.
var (
	// Title là tiêu đề màn hình.
	Title = s.Of(s.FontSize(24), s.FontWeight(s.Bold))
	// Heading là tiêu đề hộp thoại, khung chi tiết và nhóm.
	Heading = s.Of(s.FontSize(18), s.FontWeight(s.Semibold))
	// Body là nội dung thường; Strong là nội dung cần nổi, như tên món.
	Body   = s.FontSize(16)
	Strong = s.Of(s.FontSize(16), s.FontWeight(s.Semibold))
	// Small là chữ phụ.
	Small = s.Of(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
	// Total là tổng tiền.
	Total = s.Of(s.FontSize(28), s.FontWeight(s.Bold), Digits)
	// Digits cho chữ số cùng độ rộng, dùng cho tiền và số lượng xếp cột.
	Digits = s.FontFeatures("tnum")
)

// Kiểu của vùng bấm và khung.
var (
	// Control dành cho mọi vùng bấm đứng riêng: ô đánh dấu, công tắc, tab, danh sách thả, thanh trượt.
	// Nút thì dùng Primary, Secondary, DangerOutline; ô nhập thì dùng Input; ô chọn thì dùng Select.
	Control = s.Of(s.MinHeight(Touch), s.FontSize(16))
	// Input dành cho ô nhập, đặt trong Field. Ô đang nhập có viền focus cả khi mở bằng chuột và khi đang báo lỗi.
	Input = s.Of(Control, s.Radius(Radius), s.BorderColor(FieldBorder), s.Hover(s.BorderColor(s.Palette.Text)),
		s.Focused(s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus})), s.Invalid(s.BorderColor(s.Palette.Danger)))
	// Option dành cho mục liền nhau: hàng bấm được, lựa chọn của ui.ComboboxBase, mục của menu vẽ trong cửa sổ.
	// ui.MultiSelect và ui.Combobox không cho đổi chiều cao lựa chọn, nên dùng bản ...Base.
	Option = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(Touch), s.Padding(0, Space12), s.Gap(Space12), s.FontSize(16))
	// Card là thẻ và hộp thoại. Không lồng thẻ trong thẻ.
	Card = s.Of(s.Padding(Space32), s.Gap(Space16), s.Radius(RadiusLarge), s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	// Screen là lề và khoảng cách giữa các nhóm của một màn hình.
	Screen = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(Space24), s.Gap(Space24))
)

// Theme đặt màu của quán cho cửa sổ, theo chế độ sáng, tối và cài đặt trợ năng của máy.
func Theme(c *ui.Context) {
	ui.Effect(func() { c.SetThemes(Themes(c.Preferences())) })
}

// Themes là hai bộ màu sáng và tối theo cài đặt p của máy, trừ màu nhấn: app luôn dùng màu của quán.
func Themes(p ui.Preferences) (light, dark *ui.Theme) {
	light, dark = ui.LightTheme(), ui.DarkTheme()

	light.TextMuted = s.Hex("#52525b")
	light.BorderStrong = s.Hex("#71717a")
	light.Success, light.Warning, light.Danger = s.Hex("#166534"), s.Hex("#92400e"), s.Hex("#b91c1c")

	dark.TextMuted = s.Hex("#b8b8c0")
	dark.BorderStrong = s.Hex("#8e8e98")
	dark.Success, dark.Warning, dark.Danger = s.Hex("#86efac"), s.Hex("#fcd34d"), s.Hex("#fca5a5")

	p.Accent = s.Color{}
	light, dark = light.WithAccent(s.Hex("#8a4b2a")), dark.WithAccent(s.Hex("#e0a877"))
	dark.AccentText = s.Hex("#1c1917")
	for _, theme := range []*ui.Theme{light, dark} {
		// Chữ mặc định cỡ 16, để phần MyGo tự vẽ, như tiêu đề cột của bảng, không nhỏ hơn 14.
		theme.FontSize = 16
		// Viền focus đặc, vì bản mờ của MyGo không đủ 3:1.
		theme.Focus = theme.Accent
		// Không đổi màu nút chính khi cửa sổ mất focus: máy bán hàng thường có cửa sổ khác ở trên.
		theme.InactiveAccent = s.Color{}
	}
	return light.WithPreferences(p), dark.WithPreferences(p)
}
