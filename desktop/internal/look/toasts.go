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
	ui.ToastViewport(func(v ui.Element) {
		v.Style(s.AlignSelf(s.Center), s.Margin(Space16, 0, 0), s.When(func() bool { return open.Get() > 0 },
			s.AlignSelf(s.End), s.Margin(Space12, closeSide, 0, 0), s.MaxWidth(DetailWidth-Space24-closeSide)))
	})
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
