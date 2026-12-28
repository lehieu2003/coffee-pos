package events

import (
	"errors"
	"slices"

	"github.com/google/uuid"
)

const (
	// MaxPerSession là số luồng cùng lúc của một phiên. Mỗi máy có phiên riêng và cần một luồng; chỗ thứ hai để máy vừa đứt
	// mạng nối lại được trong khi luồng cũ của nó chưa đóng.
	MaxPerSession = 2
	// MaxPerStaff là mức trần của một nhân viên trên mọi phiên. Nó cao hơn nhiều số máy của một quán, và chỉ để một tài khoản
	// không mở được số luồng không giới hạn bằng cách đăng nhập nhiều lần.
	MaxPerStaff = 50
)

// ErrClosed nghĩa là server đang dừng nên không mở thêm luồng.
var ErrClosed = errors.New("server đang dừng")

// Stream là lời báo dành cho một app.
type Stream struct {
	hub     *Hub
	staff   uuid.UUID
	session uuid.UUID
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

// Subscribe mở một luồng cho một phiên của nhân viên; người gọi phải Close. Quá MaxPerSession thì luồng cũ nhất của phiên đó
// đóng, quá MaxPerStaff thì luồng cũ nhất của người đó đóng: từ chối luồng mới thì một máy vừa đứt mạng vài lần sẽ bị chính
// các luồng chết của nó chặn lại.
func (h *Hub) Subscribe(staff, session uuid.UUID) (*Stream, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrClosed
	}
	var own []*Stream
	for _, s := range h.streams[staff] {
		if s.session == session {
			own = append(own, s)
		}
	}
	if len(own) >= MaxPerSession {
		h.removeLocked(own[0])
	}
	if streams := h.streams[staff]; len(streams) >= MaxPerStaff {
		h.removeLocked(streams[0])
	}
	s := &Stream{
		hub: h, staff: staff, session: session,
		pending: map[string]bool{}, ready: make(chan struct{}, 1), done: make(chan struct{}),
	}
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
