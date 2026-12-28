package bridge

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// topics là mọi nhóm dữ liệu mà app này biết. Server mới hơn có thể báo thêm nhóm khác.
var topics = []string{
	string(client.ChangeTopicMenu), string(client.ChangeTopicOrders),
	string(client.ChangeTopicSettings), string(client.ChangeTopicShifts),
}

// Change báo cho trang những nhóm dữ liệu cần tải lại. Nó không mang dữ liệu.
type Change struct {
	// Topics là các nhóm đã đổi: menu, orders, settings, shifts. Vừa nối lại thì có đủ mọi nhóm, vì có thể đã lỡ.
	Topics []string `json:"topics"`
	// Visit là lượt dùng nhận lời báo; trang bỏ qua lời báo của lượt khác.
	Visit int `json:"visit"`
}

// pace là nhịp của luồng sự kiện, đổi được trong test.
type pace struct {
	// first và longest là thời gian chờ nối lại lần đầu và tối đa. Luồng sống quá steady thì tính lại từ đầu.
	first, longest, steady time.Duration
	// quiet là khoảng im lặng cho biết luồng đã chết; server gửi chú thích mỗi 8 giây.
	quiet time.Duration
	// gap là khoảng cách giữa hai lần báo cho trang.
	gap time.Duration
}

var defaultPace = pace{
	first: time.Second, longest: 30 * time.Second, steady: 30 * time.Second, quiet: 30 * time.Second, gap: 300 * time.Millisecond,
}

// delay là thời gian chờ trước lần nối kế tiếp, sau failures lần hỏng liên tiếp. Nó ngẫu nhiên, để các máy trong quán
// không cùng nối lại một lúc khi server vừa chạy lại.
func (p pace) delay(failures int) time.Duration {
	most := p.longest
	if failures < 16 { // Dịch xa hơn thì tràn số.
		most = min(most, p.first<<failures)
	}
	return most/2 + rand.N(most/2+1) //nolint:gosec // Không phải bí mật.
}

// follow giữ một luồng sự kiện trong lúc có phiên, đến khi ctx bị hủy.
func (b *Bridge) follow(ctx context.Context) {
	failures := 0
	for ctx.Err() == nil {
		streaming, stop := context.WithCancel(ctx)
		b.mu.Lock()
		select { // Từ đây, phiên đổi thì có tín hiệu mới.
		case <-b.renewed:
		default:
		}
		address, token, visit := b.state.ServerURL, b.token, b.state.Visit
		b.stopStream = stop
		b.mu.Unlock()

		var wait <-chan time.Time // nil là chờ đến khi có phiên mới
		if token != "" {
			start := time.Now()
			err := b.stream(streaming, address, token, visit)
			if streaming.Err() == nil {
				var p *Problem
				if errors.As(err, &p) && p.Code == codeUnauthenticated {
					b.expire(token)
				} else {
					b.checkSoon() // Đứt luồng thường là dấu hiệu đầu tiên của mất mạng.
				}
			}
			if time.Since(start) >= b.pace.steady {
				failures = 0
			}
			wait = time.After(b.pace.delay(failures))
			failures++
		}
		stop()
		select {
		case <-ctx.Done():
		case <-b.renewed:
			failures = 0
		case <-wait:
		}
	}
}

// sessionChangedLocked báo rằng token hoặc máy chủ vừa đổi: luồng của phiên cũ ngừng ngay.
func (b *Bridge) sessionChangedLocked() {
	b.changes++
	if b.stopStream != nil {
		b.stopStream()
	}
	select {
	case b.renewed <- struct{}{}:
	default:
	}
}

// announce báo cho trang, trừ khi phiên của luồng đã hết.
func (b *Bridge) announce(token string, visit int, changed []string) {
	b.mu.Lock()
	current := b.token == token && b.state.Visit == visit
	b.mu.Unlock()
	if current && b.onChange != nil {
		b.onChange(Change{Topics: slices.Clone(changed), Visit: visit})
	}
}
