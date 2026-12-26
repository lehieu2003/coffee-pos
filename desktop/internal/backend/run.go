package backend

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// screens giữ vòng đời của màn hình đang mở trong mỗi cửa sổ. Cần nó vì ui.OnCleanup
// không có tác dụng trong handler, là nơi hầu hết yêu cầu bắt đầu.
var screens = struct {
	sync.Mutex
	open map[*ui.Context]context.Context
}{open: map[*ui.Context]context.Context{}}

// sessions giữ các phiên đã Attach vào mỗi cửa sổ. Phiên cuối là phiên đang dùng; khi đổi máy chủ,
// giao diện mới có thể được dựng trước khi giao diện cũ đóng.
var sessions = struct {
	sync.Mutex
	open map[*ui.Context][]*Session
}{open: map[*ui.Context][]*Session{}}

func bindSession(c *ui.Context, s *Session) {
	sessions.Lock()
	defer sessions.Unlock()
	sessions.open[c] = append(sessions.open[c], s)
	ui.OnCleanup(func() {
		sessions.Lock()
		defer sessions.Unlock()
		list := sessions.open[c]
		if i := slices.Index(list, s); i >= 0 {
			list = slices.Delete(list, i, i+1)
		}
		if sessions.open[c] = list; len(list) == 0 {
			delete(sessions.open, c)
		}
	})
}

func sessionOf(c *ui.Context) *Session {
	sessions.Lock()
	defer sessions.Unlock()
	if list := sessions.open[c]; len(list) > 0 {
		return list[len(list)-1]
	}
	return nil
}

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
//
// Khi phiên hết hạn, hộp đăng nhập lại phải nằm trên cùng, mà MyGo đặt hộp thoại mở sau lên trên.
// Vì vậy done chờ đến khi đăng nhập lại xong, kết quả nào cũng vậy. Yêu cầu bị từ chối vì hết phiên thì được
// gửi lại, server chưa làm gì với lần trước; done không bao giờ nhận ErrUnauthenticated của phiên đang mở.
// Người khác đăng nhập thì yêu cầu của người trước bị bỏ.
func Run[T any](c *ui.Context, call func(context.Context) (T, error), done func(T, error)) {
	screens.Lock()
	ctx := screens.open[c]
	screens.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	s := sessionOf(c)
	if s == nil || s.staffID() == (client.ID{}) {
		RunContext(ctx, c, call, done)
		return
	}
	staff := s.staffID()
	var attempt func()
	attempt = func() {
		RunContext(ctx, c, call, func(v T, err error) {
			s.whenSignedIn(func() {
				switch {
				case ctx.Err() != nil || s.staffID() != staff:
				case errors.Is(err, ErrUnauthenticated):
					attempt()
				default:
					done(v, err)
				}
			})
		})
	}
	attempt()
}

// RunContext chạy done ngay khi có kết quả, theo vòng đời của ctx thay cho màn hình đang mở.
// Chỉ dành cho màn đăng nhập; màn hình khác dùng Run.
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
