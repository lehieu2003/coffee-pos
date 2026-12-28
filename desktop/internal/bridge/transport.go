package bridge

import (
	"net/http"
	"time"
)

const (
	// pingAfter là khoảng im lặng trước khi hỏi xem kết nối HTTP/2 còn sống không, và pingWait là thời gian chờ trả lời. Tổng
	// của chúng cộng thời gian chờ nối lại phải dưới 30 giây.
	pingAfter = 15 * time.Second
	pingWait  = 5 * time.Second
)

// newTransport trả về đường gửi mà luồng sự kiện và API dùng chung.
//
// Mạng mất im lặng, như khi đổi Wi-Fi, thì hệ điều hành lâu mới báo đứt. HTTP/2 gộp mọi yêu cầu vào một kết nối, nên hủy một
// yêu cầu không bỏ kết nối đó, và yêu cầu sau lại được gửi vào kết nối đã chết. Có ping thì nó bị bỏ và lần sau nối mới.
func newTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // Không ai trong app thay nó.
	transport.HTTP2 = &http.HTTP2Config{SendPingTimeout: pingAfter, PingTimeout: pingWait}
	return transport
}
