package backend

import (
	"context"
	"sync"

	"github.com/egoist/mygo/ui"
)

// screens giữ vòng đời của màn hình đang mở trong mỗi cửa sổ. Cần nó vì ui.OnCleanup
// không có tác dụng trong handler, là nơi hầu hết yêu cầu bắt đầu.
var screens = struct {
	sync.Mutex
	open map[*ui.Context]context.Context
}{open: map[*ui.Context]context.Context{}}

// BindScreen gắn các lần gọi Run sau đó của cửa sổ c với thành phần đang được dựng:
// thành phần đó đóng thì yêu cầu bị hủy. shell gọi hàm này cho mỗi màn hình.
func BindScreen(c *ui.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	screens.Lock()
	screens.open[c] = ctx
	screens.Unlock()
	ui.OnCleanup(func() {
		cancel()
		screens.Lock()
		defer screens.Unlock()
		if screens.open[c] == ctx {
			delete(screens.open, c)
		}
	})
}

// Run chạy call ngoài luồng chính rồi chạy done với kết quả trên luồng chính của cửa sổ c.
// Gọi được từ handler. Màn hình đóng thì ngữ cảnh của call bị hủy và done không chạy.
func Run[T any](c *ui.Context, call func(context.Context) (T, error), done func(T, error)) {
	screens.Lock()
	ctx := screens.open[c]
	screens.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	RunContext(ctx, c, call, done)
}

// RunContext như Run nhưng theo vòng đời của ctx thay cho màn hình đang mở.
func RunContext[T any](ctx context.Context, c *ui.Context, call func(context.Context) (T, error), done func(T, error)) {
	go func() {
		v, err := call(ctx)
		c.Post(func() {
			if ctx.Err() == nil {
				done(v, err)
			}
		})
	}()
}
