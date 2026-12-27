package look

import (
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// closeSide là bề ngang mà nút "Đóng" ở đầu khung chi tiết chiếm, kèm khoảng cách với lời báo.
const closeSide = Space12 + Touch + Space16

// details đếm số khung chi tiết đang mở trong mỗi cửa sổ có lời báo.
var details = struct {
	sync.Mutex
	open map[*ui.Context]*ui.Signal[int]
}{open: map[*ui.Context]*ui.Signal[int]{}}

// toast vẽ một lời báo. Mẫu của MyGo làm mờ dòng phụ còn 75%, trên nền lỗi ở chế độ sáng chỉ đạt 4,16:1, và nút của nó
// thấp hơn 44; vì vậy ở đây dòng phụ giữ đủ màu, và lời báo không có nút (MASTER.md, mục 6).
func toast(t ui.ToastParts) {
	t.Root.Style(s.Padding(Space8, Space16), s.Gap(Space4), s.Radius(Radius), s.MaxWidth(480),
		s.Background(s.Palette.Inverse), s.TextColor(s.Palette.InverseText),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.2)}))
	if t.Type == "error" {
		t.Root.Style(s.Background(s.Palette.Danger), s.TextColor(OnDanger))
	}
	ui.Text(t.Title).Style(s.FontWeight(s.Semibold))
	if t.Description != "" {
		ui.Text(t.Description)
	}
}

// Toasts đặt chỗ hiện lời báo của cửa sổ: giữa mép trên, vì mép dưới có "Lưu" và "Thử lại". Khung chi tiết đang mở thì
// danh sách hẹp lại và lời báo ở giữa sẽ che nút thêm, nên nó chuyển sang tiêu đề của khung, bên trái nút "Đóng".
// shell gọi hàm này một lần khi dựng view.
func Toasts() {
	c, open := ui.Current(), ui.NewSignal(0)
	details.Lock()
	details.open[c] = open
	details.Unlock()
	ui.OnCleanup(func() {
		details.Lock()
		defer details.Unlock()
		if details.open[c] == open {
			delete(details.open, c)
		}
	})
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(s.Gap(Space8), s.Align(s.Center), s.AlignSelf(s.Center), s.Margin(Space16, 0, 0), s.When(func() bool { return open.Get() > 0 },
			s.AlignSelf(s.End), s.Margin(Space12, closeSide, 0, 0), s.MaxWidth(DetailWidth-Space24-closeSide)))
	}, toast)
}

// moveToasts báo cho Toasts rằng khung chi tiết đang được dựng còn mở. Signal không được ghi trong lúc dựng view.
func moveToasts(c *ui.Context) {
	details.Lock()
	open := details.open[c]
	details.Unlock()
	if open == nil {
		return
	}
	add := func(n int) { c.Post(func() { open.Update(func(v int) int { return v + n }) }) }
	add(1)
	ui.OnCleanup(func() { add(-1) })
}
