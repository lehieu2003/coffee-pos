package events

import (
	"errors"
	"slices"

	"github.com/google/uuid"
)

// MaxPerStaff là số luồng cùng lúc của một nhân viên. Mỗi máy đang đăng nhập dùng một luồng.
const MaxPerStaff = 10

// ErrClosed nghĩa là server đang dừng nên không mở thêm luồng.
var ErrClosed = errors.New("server đang dừng")

// Stream là lời báo dành cho một app.
type Stream struct {
	hub     *Hub
	staff   uuid.UUID
	pending map[string]bool // hub.mu giữ
	ready   chan struct{}
	done    chan struct{}
}

// Ready nhận khi có topic để Take.
func (s *Stream) Ready() <-chan struct{} { return s.ready }

// Done đóng khi luồng không còn nhận gì nữa.
func (s *Stream) Done() <-chan struct{} { return s.done }

// Take lấy các topic đã đổi từ lần gọi trước, mỗi topic một lần.
func (s *Stream) Take() []string {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	var changed []string
	for _, topic := range topics {
		if s.pending[topic] {
			changed = append(changed, topic)
		}
	}
	clear(s.pending)
	// Lời gọi dậy cho những gì vừa lấy thì không cần nữa.
	select {
	case <-s.ready:
	default:
	}
	return changed
}

// Close trả lại chỗ của luồng. Gọi nhiều lần cũng được.
func (s *Stream) Close() {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	s.hub.removeLocked(s)
}

// announce không bao giờ chờ: mỗi luồng chỉ nhớ những topic nào đã đổi.
func (h *Hub) announce(changed ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, streams := range h.streams {
		for _, s := range streams {
			for _, topic := range changed {
				s.pending[topic] = true
			}
			select {
			case s.ready <- struct{}{}:
			default:
			}
		}
	}
}

func (h *Hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, streams := range h.streams {
		for _, s := range streams {
			close(s.done)
		}
	}
	clear(h.streams)
}

// Subscribe mở một luồng cho nhân viên; người gọi phải Close. Quá MaxPerStaff thì luồng cũ nhất của người đó đóng: từ chối
// luồng mới thì một máy vừa đứt mạng vài lần sẽ bị chính các luồng chết của nó chặn lại.
func (h *Hub) Subscribe(staff uuid.UUID) (*Stream, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrClosed
	}
	if streams := h.streams[staff]; len(streams) >= MaxPerStaff {
		h.removeLocked(streams[0])
	}
	s := &Stream{hub: h, staff: staff, pending: map[string]bool{}, ready: make(chan struct{}, 1), done: make(chan struct{})}
	h.streams[staff] = append(h.streams[staff], s)
	return s, nil
}

func (h *Hub) removeLocked(s *Stream) {
	streams := h.streams[s.staff]
	i := slices.Index(streams, s)
	if i < 0 {
		return
	}
	if streams = slices.Delete(streams, i, i+1); len(streams) == 0 {
		delete(h.streams, s.staff)
	} else {
		h.streams[s.staff] = streams
	}
	close(s.done)
}
