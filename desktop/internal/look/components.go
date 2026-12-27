package look

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
)

// loadingDelay là thời gian chờ trước khi báo đang tải, để việc nhanh không làm màn hình nhấp nháy.
const loadingDelay = 300 * time.Millisecond

// Action là một nút. Label là việc nó làm.
type Action struct {
	Label string
	// Icon đứng trước chữ; nil thì chỉ có chữ.
	Icon *ui.SVG
	// Busy là true trong lúc gửi: nút bị khóa và đổi chữ thành BusyLabel, bề rộng giữ nguyên. Nil thì không có.
	Busy      *ui.Signal[bool]
	BusyLabel string
	OnClick   func()
}

var (
	button = s.Of(Control, s.Radius(Radius), s.Padding(0, Space16), s.Gap(Space8), s.FontWeight(s.Semibold))
	// danger là nút nền đặc, chỉ có trong Confirm.
	danger = s.Of(button, s.Background(s.Palette.Danger), s.TextColor(OnDanger), s.BorderColor(s.Palette.Danger),
		s.Hover(s.Background(DangerHover)), s.Pressed(s.Background(DangerPressed)))
	dangerOutline = s.Of(button, s.Background(s.Transparent), s.TextColor(s.Palette.Danger), s.BorderWidth(1), s.BorderColor(s.Palette.Danger),
		s.Hover(s.Background(DangerTint)), s.Pressed(s.Background(s.Palette.Danger), s.TextColor(OnDanger)))
	center = s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(Space24), s.Gap(Space16))
)

// Primary là nút chính. Mỗi màn hình có đúng một nút: khung chi tiết đang mở thì đó là "Lưu", và nút ở đầu màn hình
// chuyển sang Secondary.
func Primary(a Action) ui.Element { return a.build(ui.PrimaryButton(""), button) }

// Secondary là nút phụ.
func Secondary(a Action) ui.Element { return a.build(ui.Button(""), button) }

// DangerOutline là nút mở việc nguy hiểm, như "Khóa tài khoản", đặt cách xa nút chính. Bấm nó thì hỏi lại bằng Confirm;
// chỉ nút xác nhận ở đó mới có nền đặc màu nguy hiểm.
func DangerOutline(a Action) ui.Element { return a.build(ui.Button(""), dangerOutline) }

func (a Action) build(el ui.Element, st s.Attr) ui.Element {
	c := ui.Current()
	busy := func() bool { return a.Busy != nil && a.Busy.Get() }
	label := func() string {
		if busy() {
			return a.BusyLabel
		}
		return a.Label
	}
	return IgnoreHeld(el, ui.KeyEnter, ui.KeySpace).Style(st).Disabled(busy).DimDisabled(false).OnClick(a.OnClick).Label(label).Children(func() {
		if a.Icon != nil {
			Icon(a.Icon)
		}
		ui.ZStack().Children(func() {
			// Giữ chỗ cho câu dài hơn trong hai câu, để đổi chữ không làm nút đổi bề rộng.
			ui.Box().Measure(func(float32, float32) (w, h float32) {
				for _, text := range []string{a.Label, a.BusyLabel} {
					w = max(w, c.ShapeText(text, Strong, 1e30).Width)
				}
				return w, 0
			})
			ui.Text(label).Style(s.NoWrap(true))
		})
	})
}

// IgnoreHeld làm el bỏ qua keys khi phím đang được giữ. Việc của phím vừa bấm có thể đưa focus sang el, và phím còn giữ
// thì không được làm luôn việc của el. Nút trong package này đã có sẵn; ô một dòng mà Enter là "Lưu" và bảng mà Enter mở
// hàng thì màn hình tự gọi.
func IgnoreHeld(el ui.Element, keys ...ui.Key) ui.Element {
	return el.OnKey(func(k ui.KeyEvent) bool { return k.Repeat && slices.Contains(keys, k.Key) })
}

// Icon hiện một biểu tượng theo màu chữ. Trình đọc màn hình bỏ qua nó, nên luôn đặt cạnh chữ
// hoặc trong phần tử có Label.
func Icon[V ui.SVGValue](svg V) ui.Element {
	return ui.Icon(svg).AccessHidden(true).Style(s.Width(IconSize), s.Height(IconSize), s.NoShrink(true))
}

// IconButton là nút chỉ có biểu tượng; label dành cho trình đọc màn hình và chú thích khi rê chuột.
func IconButton[I ui.SVGValue, V s.StringValue](svg I, label V, onClick func()) ui.Element {
	return IgnoreHeld(ui.ButtonBase(), ui.KeyEnter, ui.KeySpace).Label(label).Tooltip(label).OnClick(onClick).
		Style(s.Width(Touch), s.Height(Touch), s.Radius(Radius), s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed))).
		Children(func() { Icon(svg) })
}

// Tone là ý nghĩa của một nhãn trạng thái hoặc thông báo.
type Tone int

// Các ý nghĩa.
const (
	Neutral Tone = iota
	Success
	Warning
	Critical
)

// colors đặt màu chữ và nền nhạt của t.
func (t Tone) colors() s.Attr {
	switch t {
	case Success:
		return s.Of(s.TextColor(s.Palette.Success), s.Background(SuccessTint))
	case Warning:
		return s.Of(s.TextColor(s.Palette.Warning), s.Background(WarningTint))
	case Critical:
		return s.Of(s.TextColor(s.Palette.Danger), s.Background(DangerTint))
	default:
		return s.Of(s.TextColor(s.Palette.TextMuted), s.Background(s.Palette.Surface))
	}
}

// Status là nhãn trạng thái trong bảng và form, như "Hết hàng". Nó thấp và không có viền để không giống nút. Thiếu chỗ
// thì chữ xuống dòng.
func Status[V s.StringValue](tone Tone, text V) ui.Element {
	// Nằm trong một hàng để nhãn không bị kéo dài trong cột hoặc dồn lên trên trong ô của bảng.
	return ui.Row().Style(s.Align(s.Center)).Children(func() {
		ui.Text(text).Style(s.FontSize(14), s.FontWeight(s.Medium), s.MinWidth(0),
			s.Padding(Space4, Space8), s.Radius(Radius), tone.colors())
	})
}

// Notice là một dòng báo tình trạng kèm biểu tượng, chiếm hết bề ngang và cao cố định khi chữ vừa một dòng.
func Notice[V s.StringValue](tone Tone, svg *ui.SVG, text V) ui.Element {
	return ui.Row().Style(s.Width(s.Fill), s.MinHeight(Touch), s.Align(s.Center), s.Padding(Space8), s.Gap(Space8),
		s.Radius(Radius), tone.colors()).Children(func() {
		Icon(svg)
		ui.Text(text).Role(ui.RoleStatus).Style(Body, s.FontWeight(s.Medium), s.Grow(1), s.MinWidth(0))
	})
}

// Header là đầu màn hình: tiêu đề bên trái, nút chính bên phải. action nil thì không có nút.
func Header(title string, action func()) ui.Element {
	return ui.Row().Style(s.Width(s.Fill), s.MinHeight(Touch), s.Align(s.Center), s.Gap(Space16), s.NoShrink(true)).Children(func() {
		ui.Text(title).Role(ui.RoleHeading).Level(1).Style(Title, s.Grow(1), s.MinWidth(0))
		if action != nil {
			action()
		}
	})
}

// Empty là trạng thái trống: một câu và một nút. action nil khi người dùng không có quyền thêm.
func Empty(text string, action func()) ui.Element {
	return ui.Column().Style(center).Children(func() {
		ui.Text(text).Style(Body, s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		if action != nil {
			action()
		}
	})
}

// LoadError là lỗi tải lần đầu, kèm "Thử lại". Đã có dữ liệu cũ thì giữ lại dữ liệu đó, đừng thay bằng màn này.
func LoadError(message string, retry func()) ui.Element {
	return ui.Column().Style(center).Children(func() {
		ui.Row().Style(s.Gap(Space8), s.Align(s.Center), s.MaxWidth(480), s.TextColor(s.Palette.Danger)).Children(func() {
			Icon(icon.WarningCircle)
			ui.Text(message).Role(ui.RoleAlert).Style(Body, s.MinWidth(0))
		})
		Secondary(Action{Label: "Thử lại", OnClick: retry})
	})
}

// Stale là lời báo dưới danh sách khi lần tải lại gần nhất bị lỗi, kèm "Thử lại". busy là true từ lúc người dùng bấm
// nút đến khi tải xong; lần tự tải lại không được bật nó, vì nút bị khóa sẽ mất focus.
func Stale(busy *ui.Signal[bool], retry func()) ui.Element {
	c := ui.Current()
	return ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(Space12)).Children(func() {
		Notice(Warning, icon.WarningCircle, "Chưa tải lại được danh sách. Thông tin có thể đã cũ.").Style(s.Grow(1), s.MinWidth(0), s.Width(s.Auto))
		button := Secondary(Action{Label: "Thử lại", Busy: busy, BusyLabel: "Đang tải…", OnClick: func() {
			busy.Set(true)
			retry()
		}}).Style(s.NoShrink(true))
		ui.Watch(busy.Get, func(now, was bool) {
			// Vẫn lỗi thì trả focus về nút, trừ khi người dùng đã sang chỗ khác.
			if was && !now && !ui.Untrack(c.Root().FocusWithin) {
				button.Focus()
			}
		})
	})
}

// Loading giữ chỗ cho nội dung đang tải, và báo "Đang tải" sau 300 ms.
func Loading() ui.Element {
	late := ui.NewSignal(false)
	ui.OnCleanup(ui.Current().After(loadingDelay, func() { late.Set(true) }))
	return ui.Column().Style(center).Children(func() {
		ui.Show(late, func() { ui.Spinner().Label("Đang tải").Style(s.FontSize(24)) })
	})
}

// Detail là khung chi tiết bên phải danh sách. body cuộn dọc, footer luôn nhìn thấy; footer nil thì không có. Lời báo
// chung của form nằm trong footer, ngay trên Buttons. Esc là "Đóng", khi không có hộp thoại nào và ô đang có focus
// không dùng phím đó.
func Detail(title string, onClose, body, footer func()) ui.Element {
	c := ui.Current()
	ui.Shortcut(0, ui.KeyEscape, func() {
		// Esc đang giữ thì đã làm việc của nó, như đóng hộp hỏi mà chính nó vừa mở.
		if !c.ShortcutRepeated() {
			onClose()
		}
	})
	moveToasts(c)
	line := s.BorderColor(s.Palette.Border)
	return ui.Column().Role(ui.RoleGroup).Label(title).Style(s.Width(DetailWidth), s.NoShrink(true), s.Height(s.Fill),
		s.Background(s.Palette.Background), s.BorderWidth(0, 0, 0, 1), line).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(Space8), s.Padding(Space12, Space12, Space12, Space24)).Children(func() {
			ui.Text(title).Role(ui.RoleHeading).Level(2).Style(Heading, s.Grow(1), s.MinWidth(0))
			IconButton(icon.X, "Đóng", onClose)
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(Space4, Space24, Space24), s.Gap(Space16)).Children(body)
		})
		if footer != nil {
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.End), s.Gap(Space12), s.Padding(Space16, Space24),
				s.BorderWidth(1, 0, 0, 0), line).Children(footer)
		}
	})
}

// Buttons là hàng nút cuối khung chi tiết: nút hủy bên trái, nút chính bên phải.
func Buttons(content func()) ui.Element {
	return ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(Space12)).Children(content)
}

// Search là ô tìm trên danh sách. Esc xóa chữ trong ô; ô trống thì Esc làm việc khác, như đóng khung chi tiết.
func Search(label, placeholder string, query *ui.Signal[string]) ui.Element {
	return Field(label, ui.NewSignal(""), func() ui.Element {
		in := ui.TextInput(query).Placeholder(placeholder).Search().Autocorrect(false)
		in.OnKey(func(k ui.KeyEvent) bool {
			if k.Key != ui.KeyEscape || query.Peek() == "" {
				return false
			}
			query.Set("")
			return true
		})
		in.Style(Input)
		return in.Element
	})
}

// Field là một ô có nhãn ở trên và lỗi ngay dưới. control dựng ô và trả về phần tử nhận lỗi.
// Ô nhận focus thì cả nhãn và lỗi được cuộn vào chỗ nhìn thấy.
// Dùng thay ui.Field, vì ui.Field cố định chữ báo lỗi ở cỡ 12.
func Field(label string, failure *ui.Signal[string], control func() ui.Element) ui.Element {
	field := ui.Column()
	ui.Watch(field.FocusWithin, func(on, _ bool) {
		if on {
			field.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
	return field.Style(s.Width(s.Fill), s.Gap(Space8)).Children(func() {
		var el ui.Element
		ui.Field(label, func() { el = control() }).Style(Body, s.Width(s.Fill))
		message := ui.Text(failure).Style(s.FontSize(14), s.TextColor(s.Palette.Danger)).
			Hidden(func() bool { return failure.Get() == "" })
		el.Label(label).ErrorMessage(message).Invalid(func() bool { return failure.Get() != "" })
	})
}

// Password là ô mật khẩu có nút hiện/ẩn. Ô trả về để gắn thêm Autofill, OnSubmit, ReadOnly...
func Password(label string, value, failure *ui.Signal[string]) *ui.TextInputElement {
	shown := ui.NewSignal(false)
	var in *ui.TextInputElement
	Field(label, failure, func() ui.Element {
		ui.Row().Style(s.Width(s.Fill), s.Gap(Space8)).Children(func() {
			in = ui.TextInput(value).Password(func() bool { return !shown.Get() })
			in.Style(Input, s.Grow(1), s.MinWidth(0))
			IconButton(func() *ui.SVG {
				if shown.Get() {
					return icon.EyeSlash
				}
				return icon.Eye
			}, func() string {
				if shown.Get() {
					return "Ẩn mật khẩu"
				}
				return "Hiện mật khẩu"
			}, func() { shown.Update(func(v bool) bool { return !v }) })
		})
		return in.Element
	})
	return in
}
