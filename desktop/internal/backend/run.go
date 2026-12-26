package backend

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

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
// call chỉ chạy một lần và phải dùng ngữ cảnh nó nhận được cho mọi yêu cầu. Yêu cầu bị từ chối vì hết phiên tự chờ
// đăng nhập lại rồi gửi lại chính nó, xem authorized; yêu cầu đã xong trong cùng call không bị gửi lần nữa. Nhờ vậy
// done không nhận ErrUnauthenticated.
//
// Khi phiên hết hạn, hộp đăng nhập lại phải nằm trên cùng, mà MyGo đặt hộp thoại mở sau lên trên. Vì vậy done
// chờ đến khi đăng nhập lại xong, kết quả nào cũng vậy.
//
// Đăng xuất hoặc người khác đăng nhập thì call bị bỏ và done không chạy, kể cả khi server đã ghi xong trước đó.
// Vì vậy màn hình phải tải lại dữ liệu từ server mỗi khi mở, không giữ kết quả của lần trước.
func Run[T any](c *ui.Context, call func(context.Context) (T, error), done func(T, error)) {
	screens.Lock()
	ctx := screens.open[c]
	screens.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	s := sessionOf(c)
	if s == nil || s.Staff.Peek() == nil {
		RunContext(ctx, c, call, done)
		return
	}
	w := &work{session: s, visit: s.visit}
	go func() {
		v, err := call(context.WithValue(ctx, workKey{}, w))
		c.Post(func() {
			s.whenSignedIn(func() {
				switch {
				case s.visit != w.visit:
				case ctx.Err() == nil:
					done(v, err)
				case w.refused.Load():
					s.Refused.Set(true)
				}
			})
		})
	}()
}

// work là một lần gọi Run, đi theo ngữ cảnh của call đến từng yêu cầu.
type work struct {
	session *Session
	visit   int
	// refused là một yêu cầu ghi được gửi lại sau khi đăng nhập và bị từ chối vì không còn quyền.
	refused atomic.Bool
}

type workKey struct{}

// errLeft là lỗi của yêu cầu bị bỏ vì người dùng đã đăng xuất hoặc người khác đã đăng nhập.
var errLeft = fmt.Errorf("người dùng đã rời phiên: %w", context.Canceled)

// authorized gửi một yêu cầu cần đăng nhập. current đọc token và trạng thái phiên cùng lúc.
//
// Yêu cầu nằm trong Run mà nhận 401 unauthenticated thì server chưa làm gì với nó, nên nó chờ đăng nhập lại rồi
// được gửi lại, một lần cho mỗi lần đăng nhập. Mọi lỗi khác trả về ngay, vì có thể server đã ghi. Thời gian chờ
// không tính vào thời hạn của yêu cầu. Màn hình đóng, đăng xuất hoặc người khác đăng nhập thì thôi chờ.
//
// Ngoài Run thì ErrUnauthenticated được trả về ngay. Login, Logout, GetMeta và Restore không đi qua đây.
func authorized[K, T any](
	ctx context.Context, s *Session, writes func() bool, current func() (K, loginState), send func(context.Context, K) (T, error),
) (T, error) {
	var zero T
	w, _ := ctx.Value(workKey{}).(*work)
	if w == nil || w.session != s {
		token, _ := current()
		return send(ctx, token)
	}
	waited := false
	for {
		token, now := current()
		if now.visit != w.visit {
			return zero, errLeft
		}
		if !now.live {
			waited = true
			if !wait(ctx, now.changed) {
				return zero, offline(ctx)
			}
			continue
		}
		if waited {
			// Mất quyền sau khi đăng nhập lại thì màn hình đóng ngay. Vẫn chờ câu trả lời, để biết việc có bị từ chối không.
			ctx = context.WithoutCancel(ctx)
		}
		v, err := send(ctx, token)
		if errors.Is(err, ErrUnauthenticated) {
			waited = true
			continue
		}
		var e *Error
		if waited && writes() && errors.As(err, &e) && e.Code == string(client.ErrorCodeForbidden) {
			w.refused.Store(true)
		}
		return v, err
	}
}

// wait trả về true khi changed đóng, false khi ctx bị hủy trước. Cả hai cùng xảy ra thì tính là changed đóng trước:
// đăng nhập lại mà mất quyền sẽ đóng màn hình ngay sau đó.
func wait(ctx context.Context, changed <-chan struct{}) bool {
	select {
	case <-changed:
		return true
	case <-ctx.Done():
	}
	select {
	case <-changed:
		return true
	default:
		return false
	}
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
