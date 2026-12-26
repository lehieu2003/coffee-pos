package look

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
)

var (
	confirmPanel = s.Of(s.Width(440), s.Padding(Space24), s.Gap(Space16), s.Radius(RadiusLarge))

	selectTrigger = s.Of(Control, s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(0, Space12), s.Gap(Space8), s.Radius(Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(FieldBorder),
		s.Hover(s.BorderColor(s.Palette.Text)), s.Focused(s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus})),
		s.Invalid(s.BorderColor(s.Palette.Danger)))
	selectPanel = s.Of(s.Padding(Space4), s.Radius(Radius), s.Overflow(s.Scroll), s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.2)}))
	switchBox    = s.Of(s.Width(Touch), s.Height(Touch), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(Radius))
	switchTrack  = s.Of(s.Width(Touch), s.Height(Space24), s.Padding(Space4), s.Align(s.Center), s.Radius(RadiusLarge), s.Background(FieldBorder))
	switchKnob   = s.Of(s.Width(Space16), s.Height(Space16), s.Radius(Space8), s.Background(s.Palette.Background))
	selectOption = s.Of(Option, s.NoShrink(true), s.Radius(Radius), s.Checked(s.TextColor(s.Palette.Accent)), s.Focused(s.Background(s.Palette.SurfaceHover)))
)

// Confirmation là nội dung của một hộp xác nhận.
type Confirmation struct {
	// Title là câu hỏi có tên đối tượng, như "Khóa tài khoản Lan?". Message nói điều sẽ xảy ra, rỗng thì không có.
	Title, Message string
	// Action là nút làm việc đó; Label ghi đúng việc, như "Khóa tài khoản". Có Busy thì hộp mở đến khi màn hình
	// đặt open thành false trong done; không có thì hộp đóng ngay khi bấm.
	Action Action
	// Dangerous cho nút màu nguy hiểm, và focus nằm sẵn ở "Hủy".
	Dangerous bool
	// Failure là lỗi của lần gửi vừa rồi, hiện trong hộp; nil thì không có.
	Failure *ui.Signal[string]
}

// Confirm hiện hộp xác nhận khi open là true. content được gọi mỗi lần hộp mở, nên đọc signal bằng Peek.
// Esc và bấm ra ngoài là "Hủy"; đang gửi thì không hủy được, vì yêu cầu có thể đã đến server.
// Dùng thay ui.AlertDialog, có nút thấp hơn 44.
func Confirm(open *ui.Signal[bool], content func() Confirmation) {
	busy := func() bool { return false }
	// shown là open với hộp thoại. Tách ra để phân biệt người dùng bấm Esc, bị từ chối khi đang gửi, với màn hình tự đóng hộp.
	shown := ui.NewSignal(open.Peek())
	ui.Watch(open.Get, func(on, _ bool) { shown.Set(on) })
	ui.Watch(shown.Get, func(on, _ bool) {
		switch {
		case on || !open.Peek():
		case busy():
			shown.Set(true)
		default:
			open.Set(false)
		}
	})
	ui.Dialog(shown, func(panel ui.Element) {
		c := content()
		busy = func() bool { return c.Action.Busy != nil && c.Action.Busy.Peek() }
		panel.Label(c.Title).Style(confirmPanel)
		ui.Text(c.Title).Role(ui.RoleHeading).Level(2).Style(Heading)
		if c.Message != "" {
			panel.DescribedBy(ui.Text(c.Message).Style(Body))
		}
		if c.Failure != nil {
			ui.Show(func() bool { return c.Failure.Get() != "" }, func() { Notice(Critical, icon.WarningCircle, c.Failure) })
		}
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(Space12), s.Padding(Space8, 0, 0)).Children(func() {
			cancel := Secondary(Action{Label: "Hủy", OnClick: func() { open.Set(false) }})
			action := c.Action
			if action.Busy == nil {
				action.OnClick = func() {
					open.Set(false)
					c.Action.OnClick()
				}
			}
			first := cancel
			if c.Dangerous {
				action.build(ui.Button(""), danger)
			} else {
				first = Primary(action)
			}
			first.AutoFocus()
			if action.Busy != nil {
				cancel.Disabled(action.Busy).DimDisabled(true)
				// Nút bị khóa mất focus, nên gửi xong phải trả lại.
				ui.Watch(action.Busy.Get, func(now, _ bool) {
					if !now {
						first.Focus()
					}
				})
			}
		})
	})
}

// Select là ô chọn một trong nhiều giá trị, có nhãn ở trên và lỗi ngay dưới như Field. options được đọc mỗi lần mở.
// name là chữ của một giá trị, gồm cả giá trị ban đầu khi chưa chọn gì, như "Chọn danh mục". failure nil thì ô không
// báo lỗi. Ô rộng bằng chỗ chứa nó; phần tử trả về để khóa hoặc đưa focus.
// Dùng thay ui.Select, có lựa chọn cao 28.
func Select[T comparable](label string, selected *ui.Signal[T], failure *ui.Signal[string], options func() []T, name func(T) string) ui.Element {
	if failure == nil {
		failure = ui.NewSignal("")
	}
	var trigger ui.Element
	Field(label, failure, func() ui.Element {
		sel := ui.SelectBase(selected)
		chosen := func() string { return name(selected.Get()) }
		trigger = sel.Trigger.Value(chosen).Style(selectTrigger).Children(func() {
			ui.Text(chosen).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			Icon(icon.CaretDown)
		})
		sel.Popup(func(panel ui.Element) {
			panel.Style(selectPanel)
			for _, v := range ui.Untrack(options) {
				sel.Item(v).Label(name(v)).Style(selectOption).Children(func() {
					ui.Text(name(v)).Style(s.Grow(1), s.MinWidth(0))
					ui.Show(func() bool { return selected.Get() == v }, func() { Icon(icon.CheckCircle) })
				})
			}
		}, ui.Placement{Offset: Space4, MatchWidth: true, SwallowOutside: true})
		return trigger
	})
	return trigger
}

// Switch là công tắc có tác dụng ngay khi bấm; lựa chọn chờ bấm "Lưu" thì dùng ui.Checkbox. label dành cho trình đọc
// màn hình, nên đặt cạnh chữ nói rõ trạng thái. Bắt lần bấm của người dùng bằng OnChange.
// Dùng thay ui.Switch, có rãnh lúc tắt không đủ 3:1.
func Switch[V s.StringValue](on *ui.Signal[bool], label V) ui.Element {
	return ui.SwitchBase(on).Label(label).Style(switchBox).Children(func() {
		ui.Row().Style(switchTrack, s.When(on, s.Background(s.Palette.Accent), s.Justify(s.End))).Children(func() {
			ui.Box().Style(switchKnob)
		})
	})
}
