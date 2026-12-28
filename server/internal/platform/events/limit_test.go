package events_test

import (
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
)

func closed(s *events.Stream) bool {
	select {
	case <-s.Done():
		return true
	default:
		return false
	}
}

// Quá giới hạn thì luồng cũ nhất của chính máy đó đóng, vì nó thường là luồng chết của lần nối trước.
func TestSessionLimitClosesOwnOldest(t *testing.T) {
	t.Parallel()
	h := events.NewHub(dbtest.New(t), slog.New(slog.DiscardHandler))
	lan, till := uuid.New(), uuid.New()
	sameStaff, other := follow(t, h, lan), follow(t, h, uuid.New())
	streams := make([]*events.Stream, 0, events.MaxPerSession+1)
	for range events.MaxPerSession + 1 {
		streams = append(streams, followSession(t, h, lan, till))
	}
	for i, s := range streams {
		if closed(s) != (i == 0) {
			t.Errorf("luồng %d: đóng = %v", i, closed(s))
		}
	}
	if closed(sameStaff) || closed(other) {
		t.Error("luồng của máy khác bị đóng")
	}
	// Đóng rồi thì trả lại chỗ.
	streams[1].Close()
	followSession(t, h, lan, till)
	if closed(streams[2]) {
		t.Error("luồng đã đóng vẫn bị tính")
	}
}

// Nhiều máy dùng chung một tài khoản không được đá nhau; mức trần của tài khoản chỉ để chặn việc mở không giới hạn.
func TestStaffLimitLeavesRoomForManyMachines(t *testing.T) {
	t.Parallel()
	h := events.NewHub(dbtest.New(t), slog.New(slog.DiscardHandler))
	lan := uuid.New()
	other := follow(t, h, uuid.New())
	machines := make([]*events.Stream, 0, events.MaxPerStaff)
	for range events.MaxPerStaff {
		machines = append(machines, follow(t, h, lan))
	}
	if len(machines) < 30 {
		t.Errorf("chỉ cho %d máy một tài khoản", len(machines))
	}
	for i, s := range machines {
		if closed(s) {
			t.Errorf("máy %d bị đóng khi chưa quá mức trần", i)
		}
	}
	follow(t, h, lan)
	if !closed(machines[0]) || closed(machines[1]) || closed(other) {
		t.Error("quá mức trần thì chỉ luồng cũ nhất của tài khoản đó đóng")
	}
}
