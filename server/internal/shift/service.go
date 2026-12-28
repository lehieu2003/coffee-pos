// Package shift quản lý ca làm việc: mở ca, thu chi khác, đếm két và chốt ca.
//
// Số tiền đáng có trong két chỉ được trả về từ lần đếm đầu tiên, với mọi vai trò. Vì vậy readShifts không tính nó cho ca đang mở,
// và không lỗi, log hay nhật ký nào trước lúc đó được nhắc đến nó.
package shift

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/idempotency"
)

// Trạng thái ca và loại thu chi trong hợp đồng.
const (
	StatusOpen     = "OPEN"
	StatusCounting = "COUNTING"
	StatusClosed   = "CLOSED"

	KindIn  = "in"
	KindOut = "out"
)

// StaffRef là nhân viên đã làm một việc.
type StaffRef struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
}

// Movement là một khoản thu khác hoặc chi khác.
type Movement struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Amount    int64     `json:"amount"`
	Reason    string    `json:"reason"`
	CreatedBy StaffRef  `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// Count là một lần đếm két.
type Count struct {
	ID          uuid.UUID `json:"id"`
	CountedCash int64     `json:"counted_cash"`
	CountedBy   StaffRef  `json:"counted_by"`
	CountedAt   time.Time `json:"counted_at"`
}

// Result là kết quả đếm két. Difference là lần đếm cuối cùng trừ ExpectedCash: âm là thiếu, dương là thừa.
type Result struct {
	CashSales    int64 `json:"cash_sales"`
	TransferDemo int64 `json:"transfer_demo"`
	ExpectedCash int64 `json:"expected_cash"`
	Difference   int64 `json:"difference"`
}

// Shift là một ca làm việc. Movements và Counts xếp cũ nhất trước và không bao giờ là nil. Thẻ json là dạng lưu trong
// idempotency_keys.
type Shift struct {
	ID          uuid.UUID  `json:"id"`
	Status      string     `json:"status"`
	OpenedBy    StaffRef   `json:"opened_by"`
	OpenedAt    time.Time  `json:"opened_at"`
	OpeningCash int64      `json:"opening_cash"`
	Movements   []Movement `json:"movements"`
	Counts      []Count    `json:"counts"`
	ClosedBy    *StaffRef  `json:"closed_by,omitempty"` // chỉ có khi đã chốt, như ClosedAt
	ClosedAt    *time.Time `json:"closed_at,omitempty"`
	Note        string     `json:"note,omitempty"`
	Result      *Result    `json:"result,omitempty"` // nil khi ca đang mở
}

// MovementInput là khoản thu chi cần ghi. Các kiểu Input đã được kiểm tra theo hợp đồng về độ dài và khoảng giá trị, và đã
// cắt khoảng trắng hai đầu. Thẻ json dùng để so nội dung của các yêu cầu cùng Idempotency-Key.
type MovementInput struct {
	Kind   string `json:"kind"`
	Amount int64  `json:"amount"`
	Reason string `json:"reason"`
}

// CloseInput chốt ca theo lần đếm CountID, là lần cuối cùng mà người chốt đang thấy.
type CloseInput struct {
	CountID uuid.UUID `json:"count_id"`
	Note    string    `json:"note"`
}

// Filter lọc lịch sử ca. Giá trị rỗng hoặc nil là không lọc.
type Filter struct {
	From, To *time.Time // ngày mở ca theo giờ Việt Nam, dạng 0 giờ UTC, tính cả hai đầu
	Cursor   string
}

// Page là một trang ca. NextCursor rỗng khi hết. Shifts không bao giờ là nil.
type Page struct {
	Shifts     []Shift
	NextCursor string
}

// Service quản lý ca. Quyền của từng operation do httpapi kiểm tra.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time // thay được trong test
}

// NewService tạo Service dùng pool.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, now: time.Now} }

// clock đọc giờ, làm tròn xuống như PostgreSQL lưu. Gọi sau khi đã lấy được khóa ca.
func (s *Service) clock() time.Time { return s.now().UTC().Truncate(time.Microsecond) }

func invalid(code, field, message string) error {
	return apierr.Error{Status: http.StatusBadRequest, Code: code, Message: message, Field: field}
}

func conflict(code, message string) error {
	return apierr.Error{Status: http.StatusConflict, Code: code, Message: message}
}

var (
	errNotFound      = apierr.Error{Status: http.StatusNotFound, Code: apierr.CodeNotFound, Message: "Không tìm thấy ca"}
	errAlreadyOpen   = conflict(apierr.CodeShiftAlreadyOpen, "Đã có ca chưa chốt, hãy tải lại để xem ca đó")
	errClosed        = conflict(apierr.CodeInvalidState, "Ca này đã chốt")
	errCounting      = conflict(apierr.CodeInvalidState, "Ca đang đếm két, không ghi thu chi được nữa")
	errNotCounted    = conflict(apierr.CodeInvalidState, "Cần đếm két trước khi chốt ca")
	errRecounted     = conflict(apierr.CodeInvalidState, "Két vừa được đếm lại, hãy xem kết quả mới rồi chốt")
	errPendingOrders = conflict(apierr.CodeShiftHasPendingOrders, "Còn đơn chờ thanh toán, hãy thu tiền hoặc hủy trước khi đếm két")
)

// Open mở ca mới. Cả quán chỉ có một ca chưa chốt.
func (s *Service) Open(ctx context.Context, key uuid.UUID, openingCash int64) (Shift, error) {
	request := struct {
		OpeningCash int64 `json:"opening_cash"`
	}{openingCash}
	return s.write(ctx, key, "openShift", request, func(tx pgx.Tx, staff uuid.UUID) (uuid.UUID, error) {
		id, err := insertShift(ctx, tx, openingCash, staff, s.clock())
		if err != nil {
			return id, err
		}
		return id, audit.Record(ctx, tx, audit.Entry{
			Action: "shift.open", EntityType: "shift", EntityID: id,
			After: map[string]any{"status": StatusOpen, "opening_cash": openingCash},
		})
	})
}

// AddMovement ghi một khoản thu chi vào ca đang mở. Khoản chi nhiều hơn tiền trong két vẫn được ghi, vì từ chối sẽ làm lộ số
// đáng có. Bảng shift_movements chỉ ghi thêm, đã có người ghi, giờ và lý do, nên không cần nhật ký riêng.
func (s *Service) AddMovement(ctx context.Context, key, id uuid.UUID, in MovementInput) (Shift, error) {
	request := struct {
		ID uuid.UUID `json:"id"`
		MovementInput
	}{id, in}
	return s.write(ctx, key, "addCashMovement", request, func(tx pgx.Tx, staff uuid.UUID) (uuid.UUID, error) {
		status, err := lockShift(ctx, tx, id, "FOR SHARE")
		switch {
		case err != nil:
			return id, err
		case status == StatusClosed:
			return id, errClosed
		case status != StatusOpen:
			return id, errCounting
		}
		_, err = tx.Exec(ctx, `INSERT INTO shift_movements (shift_id, kind, amount, reason, created_by, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, in.Kind, in.Amount, in.Reason, staff, s.clock())
		return id, err
	})
}

// Count ghi một lần đếm két. Lần đầu chuyển ca sang đang đếm: từ đó không bán và không thu chi được nữa, nên số đáng có không đổi.
func (s *Service) Count(ctx context.Context, key, id uuid.UUID, countedCash int64) (Shift, error) {
	request := struct {
		ID          uuid.UUID `json:"id"`
		CountedCash int64     `json:"counted_cash"`
	}{id, countedCash}
	return s.write(ctx, key, "countShift", request, func(tx pgx.Tx, staff uuid.UUID) (uuid.UUID, error) {
		status, err := lockShift(ctx, tx, id, "FOR NO KEY UPDATE")
		if err != nil {
			return id, err
		}
		if status == StatusClosed {
			return id, errClosed
		}
		// Tạo đơn cũng khóa ca, nên sau khi có khóa thì không đơn chờ nào chen vào được nữa.
		var pending bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM orders WHERE status = 'PENDING_PAYMENT')").Scan(&pending); err != nil {
			return id, err
		}
		if pending {
			return id, errPendingOrders
		}
		count, err := insertCount(ctx, tx, id, countedCash, staff, s.clock())
		if err != nil {
			return id, err
		}
		if status == StatusOpen {
			if _, err := tx.Exec(ctx, "UPDATE shifts SET status = $2 WHERE id = $1", id, StatusCounting); err != nil {
				return id, err
			}
		}
		return id, audit.Record(ctx, tx, audit.Entry{
			Action: "shift.count", EntityType: "shift", EntityID: id,
			Before: map[string]any{"status": status},
			After:  map[string]any{"status": StatusCounting, "count_id": count, "counted_cash": countedCash},
		})
	})
}

// Close chốt ca theo lần đếm cuối cùng. Có chênh lệch thì phải có ghi chú.
func (s *Service) Close(ctx context.Context, key, id uuid.UUID, in CloseInput) (Shift, error) {
	request := struct {
		ID uuid.UUID `json:"id"`
		CloseInput
	}{id, in}
	return s.write(ctx, key, "closeShift", request, func(tx pgx.Tx, staff uuid.UUID) (uuid.UUID, error) {
		status, err := lockShift(ctx, tx, id, "FOR NO KEY UPDATE")
		switch {
		case err != nil:
			return id, err
		case status == StatusClosed:
			return id, errClosed
		case status != StatusCounting:
			return id, errNotCounted
		}
		shift, err := readShift(ctx, tx, id)
		if err != nil {
			return id, err
		}
		last := shift.Counts[len(shift.Counts)-1]
		if in.CountID != last.ID {
			for _, count := range shift.Counts {
				if count.ID == in.CountID {
					return id, errRecounted
				}
			}
			return id, invalid(apierr.CodeInvalidRequest, "count_id", "Lần đếm này không thuộc ca đang chốt")
		}
		if shift.Result.Difference != 0 && in.Note == "" {
			return id, invalid(apierr.CodeNoteRequired, "note", "Tiền trong két bị chênh lệch, hãy ghi chú lý do")
		}
		_, err = tx.Exec(ctx, "UPDATE shifts SET status = $2, closed_by = $3, closed_at = $4, note = $5 WHERE id = $1",
			id, StatusClosed, staff, s.clock(), in.Note)
		if err != nil {
			return id, err
		}
		return id, audit.Record(ctx, tx, audit.Entry{
			Action: "shift.close", EntityType: "shift", EntityID: id, Reason: in.Note,
			Before: map[string]any{"status": StatusCounting},
			After: map[string]any{
				"status": StatusClosed, "count_id": last.ID, "counted_cash": last.CountedCash,
				"expected_cash": shift.Result.ExpectedCash, "difference": shift.Result.Difference,
			},
		})
	})
}

// write chạy một việc ghi đúng một lần cho mỗi khóa, báo cho các máy khác rồi trả ca mà fn đã đổi. fn khóa ca trước khi đụng đến đơn: xem THỨ TỰ KHÓA
// trong 00004_orders.sql.
func (s *Service) write(
	ctx context.Context, key uuid.UUID, operation string, request any, fn func(tx pgx.Tx, staff uuid.UUID) (uuid.UUID, error),
) (Shift, error) {
	return idempotency.Do(ctx, s.pool, key, operation, request, func(tx pgx.Tx) (Shift, error) {
		principal, ok := auth.PrincipalFrom(ctx)
		if !ok {
			return Shift{}, auth.ErrUnauthenticated
		}
		id, err := fn(tx, principal.StaffID)
		if err != nil {
			return Shift{}, err
		}
		if err := events.Notify(ctx, tx, events.Shifts); err != nil {
			return Shift{}, err
		}
		return readShift(ctx, tx, id)
	})
}
