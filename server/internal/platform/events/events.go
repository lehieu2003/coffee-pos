// Package events báo cho các máy bán rằng một nhóm dữ liệu vừa đổi. Việc ghi gọi Notify trong transaction của nó;
// PostgreSQL chuyển lời báo đến Hub của mọi tiến trình server sau khi commit; httpapi gửi tiếp cho app qua SSE.
//
// Lời báo chỉ có tên topic, không có nội dung. Nó có thể bị lỡ khi đứt kết nối, nên bên nhận phải tải lại mọi thứ mỗi khi
// nối lại.
package events

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/lehieu2003/coffee-pos/server/internal/work"
)

// Các topic của work, cho những package còn gọi thẳng Notify.
const (
	Menu     = work.TopicMenu
	Orders   = work.TopicOrders
	Settings = work.TopicSettings
	Shifts   = work.TopicShifts
)

var topics = []string{Menu, Orders, Settings, Shifts}

const channel = "coffee_changes"

// Notify báo topic vừa đổi, khi và chỉ khi tx commit. Gọi trong chính transaction ghi dữ liệu.
//
// PostgreSQL cho các transaction có NOTIFY commit lần lượt trên cả cụm database. Vì vậy chỉ gọi khi dữ liệu thật sự đổi, và
// không làm việc gì lâu giữa lúc này và lúc commit.
func Notify(ctx context.Context, tx pgx.Tx, topic string) error {
	if !slices.Contains(topics, topic) {
		return fmt.Errorf("không có topic %q", topic)
	}
	_, err := tx.Exec(ctx, "SELECT pg_notify($1, $2)", channel, topic)
	return err
}
