// Package audit ghi nhật ký thao tác. Nhật ký chỉ được ghi thêm.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type (
	actorKey     struct{}
	requestIDKey struct{}
)

// WithActor đặt người thực hiện. auth.WithSession đã gọi hàm này.
func WithActor(ctx context.Context, staffID uuid.UUID) context.Context {
	return context.WithValue(ctx, actorKey{}, staffID)
}

// WithRequestID đặt mã yêu cầu. Middleware của httpapi đã gọi hàm này.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFrom trả về mã yêu cầu, hoặc chuỗi rỗng khi không có.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// Entry là một thao tác. Before và After được lưu dạng JSON, không được chứa mật khẩu hay mã băm;
// để nil khi không có.
type Entry struct {
	Action     string // như staff.create
	EntityType string // như staff
	EntityID   uuid.UUID
	Before     any
	After      any
	Reason     string
}

// Record ghi e trong tx, để nhật ký và thay đổi cùng được lưu hoặc cùng bị hủy.
// Người thực hiện và mã yêu cầu lấy từ ctx; không có người thực hiện nghĩa là lệnh chạy trên server.
func Record(ctx context.Context, tx pgx.Tx, e Entry) error {
	before, err := toJSON(e.Before)
	if err != nil {
		return err
	}
	after, err := toJSON(e.After)
	if err != nil {
		return err
	}
	var actor *uuid.UUID
	if id, ok := ctx.Value(actorKey{}).(uuid.UUID); ok {
		actor = &id
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_logs
		(actor_id, action, entity_type, entity_id, before, after, reason, request_id)
		VALUES ($1, $2, $3, $4, $5, $6, nullif($7, ''), nullif($8, ''))`,
		actor, e.Action, e.EntityType, e.EntityID, before, after, e.Reason, RequestIDFrom(ctx))
	if err != nil {
		return fmt.Errorf("ghi nhật ký %s: %w", e.Action, err)
	}
	return nil
}

// toJSON trả về nil, tức NULL trong database, khi v là nil.
func toJSON(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("đổi nhật ký sang JSON: %w", err)
	}
	if string(data) == "null" {
		return nil, nil
	}
	return data, nil
}
