package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
)

const (
	// Phiên bị thu hồi thì luồng đóng sau tối đa streamCheckEvery + streamCheckTimeout, phải dưới 15 giây.
	streamCheckEvery   = 8 * time.Second
	streamCheckTimeout = 5 * time.Second
	// streamWriteTimeout là thời gian chờ một app không đọc.
	streamWriteTimeout = 5 * time.Second
)

type eventHandlers struct {
	hub     *events.Hub
	service *auth.Service
	logger  *slog.Logger
}

func (h eventHandlers) StreamEvents(ctx context.Context, _ StreamEventsRequestObject) (StreamEventsResponseObject, error) {
	session, ok := auth.SessionFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	stream, err := h.hub.Subscribe(session.Principal.StaffID, session.ID)
	if errors.Is(err, events.ErrClosed) {
		return nil, errUnavailable
	}
	if err != nil {
		return nil, err
	}
	return eventStream{h, ctx, session.Principal, stream}, nil
}

// eventStream là một luồng SSE đang mở. Kiểu do code sinh ra không dùng được, vì nó không đặt hạn cho từng lần ghi.
type eventStream struct {
	eventHandlers
	ctx       context.Context
	principal auth.Principal
	stream    *events.Stream
}

// VisitStreamEventsResponse gửi sự kiện đến khi app ngắt, app không đọc, phiên hết hiệu lực hoặc server dừng.
func (s eventStream) VisitStreamEventsResponse(w http.ResponseWriter) error {
	defer s.stream.Close()
	ctx, stop := withoutRequestTimeout(s.ctx)
	defer stop()
	control := http.NewResponseController(w)
	// Mỗi lần ghi đặt lại hạn, nên WriteTimeout của http.Server không còn tác dụng.
	send := func(text string) bool {
		if control.SetWriteDeadline(time.Now().Add(streamWriteTimeout)) != nil {
			return false
		}
		if _, err := io.WriteString(w, text); err != nil {
			return false
		}
		return control.Flush() == nil
	}
	// Để phần cuối của phản hồi còn gửi được, và để net/http không chờ mãi một thân chưa đến khi nó dọn yêu cầu.
	defer func() {
		_ = control.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
		_ = control.SetReadDeadline(time.Now().Add(streamWriteTimeout))
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	// Có nội dung ngay thì app và proxy biết luồng đã mở.
	if !send(":\n\n") {
		return nil
	}
	// ReadTimeout của http.Server làm hỏng cả yêu cầu đang trả lời, nên luồng phải bỏ nó. Chỉ bỏ sau lần ghi đầu: yêu cầu khai
	// có thân mà không gửi thì lần ghi đó chờ thân, và không có hạn thì chờ mãi, kể cả khi phiên bị thu hồi hay server dừng.
	if err := control.SetReadDeadline(time.Time{}); err != nil {
		return err
	}
	check := time.NewTicker(streamCheckEvery)
	defer check.Stop()
	for {
		text := ":\n\n" // chú thích giữ kết nối
		select {
		case <-ctx.Done():
			return nil
		case <-s.stream.Done():
			return nil
		case <-s.stream.Ready():
			var b strings.Builder
			for _, topic := range s.stream.Take() {
				data, err := json.Marshal(ChangeEvent{Topic: ChangeTopic(topic)})
				if err != nil {
					return nil
				}
				b.WriteString("event: changed\ndata: " + string(data) + "\n\n")
			}
			text = b.String()
		case <-check.C:
			if !s.allowed(ctx) {
				return nil
			}
		}
		if !send(text) {
			return nil
		}
	}
}

// allowed cho biết phiên còn hiệu lực với đúng vai trò lúc mở luồng. Vai trò đổi thì đóng để app nối lại theo quyền mới.
// Không hỏi được database cũng là không: thà để app nối lại còn hơn giữ luồng của một phiên có thể đã bị thu hồi.
func (s eventStream) allowed(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, streamCheckTimeout)
	defer cancel()
	now, err := s.service.Recheck(ctx)
	if err != nil {
		if !errors.Is(err, auth.ErrUnauthenticated) && !errors.Is(err, context.Canceled) {
			s.logger.WarnContext(ctx, "không kiểm tra được phiên của luồng sự kiện", "request_id", audit.RequestIDFrom(ctx), "error", err)
		}
		return false
	}
	return slices.Equal(now.Roles, s.principal.Roles)
}
