package events

import "time"

// SetCheckEvery đổi khoảng hỏi thăm kết nối. Gọi trước Run.
func (h *Hub) SetCheckEvery(d time.Duration) { h.checkEvery = d }
