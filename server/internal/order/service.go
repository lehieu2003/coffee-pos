// Package order tính tiền, tạo đơn, thu tiền, hủy và tra cứu đơn hàng.
package order

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/idempotency"
)

// Trạng thái đơn, trạng thái thanh toán và phương thức thanh toán trong hợp đồng.
const (
	StatusPending   = "PENDING_PAYMENT"
	StatusPaid      = "PAID"
	StatusCancelled = "CANCELLED"

	Unpaid = "UNPAID"
	Paid   = "PAID"

	MethodCash     = "cash"
	MethodTransfer = "transfer"
)

// LineInput là một dòng gửi lên. Các kiểu Input đã được kiểm tra theo hợp đồng về độ dài, số lượng và khoảng giá trị,
// và đã cắt khoảng trắng hai đầu. Thẻ json dùng để so nội dung của các yêu cầu cùng Idempotency-Key.
type LineInput struct {
	VariantID   uuid.UUID   `json:"variant_id"`
	ModifierIDs []uuid.UUID `json:"modifier_ids"`
	Quantity    int32       `json:"quantity"`
	Note        string      `json:"note"`
}

// PaymentInput là cách khách trả tiền.
type PaymentInput struct {
	Method   string `json:"method"`
	Tendered *int64 `json:"tendered,omitempty"`
}

// CreateInput là đơn cần tạo. Payment là nil thì đơn chờ thanh toán.
type CreateInput struct {
	Lines         []LineInput   `json:"lines"`
	ExpectedTotal int64         `json:"expected_total"`
	Payment       *PaymentInput `json:"payment,omitempty"`
}

// StaffRef là nhân viên đã làm một việc.
type StaffRef struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
}

// Modifier là một tùy chọn đã chọn.
type Modifier struct {
	GroupName string `json:"group_name"`
	Name      string `json:"name"`
	Price     int64  `json:"price"`
}

// Line là một dòng của đơn hoặc của báo giá. Modifiers không bao giờ là nil.
type Line struct {
	ID          uuid.UUID  `json:"id"` // uuid.Nil trong báo giá
	ProductName string     `json:"product_name"`
	VariantName string     `json:"variant_name"`
	UnitPrice   int64      `json:"unit_price"`
	Quantity    int32      `json:"quantity"`
	Modifiers   []Modifier `json:"modifiers"`
	Note        string     `json:"note"`
	Discount    int64      `json:"discount"`
	Total       int64      `json:"total"`
}

// Quote là giá hiện tại của giỏ hàng.
type Quote struct {
	Lines                     []Line
	Subtotal, Discount, Total int64
}

// Payment là lần thu tiền của đơn. Tendered chỉ có với tiền mặt.
type Payment struct {
	Method      string    `json:"method"`
	Demo        bool      `json:"demo"`
	Amount      int64     `json:"amount"`
	Tendered    *int64    `json:"tendered,omitempty"`
	ConfirmedBy StaffRef  `json:"confirmed_by"`
	PaidAt      time.Time `json:"paid_at"`
}

// Order là một đơn hàng. Thẻ json là dạng lưu trong idempotency_keys.
type Order struct {
	ID            uuid.UUID `json:"id"`
	BusinessDay   time.Time `json:"business_day"` // 0 giờ UTC của ngày đó
	Number        int32     `json:"number"`
	Status        string    `json:"status"`
	PaymentStatus string    `json:"payment_status"`
	Lines         []Line    `json:"lines"`
	Subtotal      int64     `json:"subtotal"`
	Discount      int64     `json:"discount"`
	Total         int64     `json:"total"`
	Payment       *Payment  `json:"payment,omitempty"`
	CreatedBy     StaffRef  `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
	CancelReason  string    `json:"cancel_reason,omitempty"`
	// ReceiptToken chỉ có khi đơn đã thanh toán. Ai có nó đều xem được hóa đơn, nên không ghi vào log, lỗi hay nhật ký.
	ReceiptToken string `json:"receipt_token,omitempty"`
	// DemoQR chỉ có khi đơn chờ thanh toán và server nhận chuyển khoản demo.
	DemoQR string `json:"demo_qr,omitempty"`
}

// DisplayNumber là mã gọi khách, như 042.
func (o Order) DisplayNumber() string { return fmt.Sprintf("%03d", o.Number) }

// Filter lọc đơn khi tra cứu. Giá trị rỗng hoặc nil là không lọc.
type Filter struct {
	From, To      *time.Time // ngày bán hàng, tính cả hai đầu
	Number        *int32
	Status        string
	PaymentStatus string
	Cursor        string
}

// Page là một trang đơn. NextCursor rỗng khi hết. Orders không bao giờ là nil.
type Page struct {
	Orders     []Order
	NextCursor string
}

// Service bán hàng. Quyền của từng operation do httpapi kiểm tra.
type Service struct {
	pool     *pgxpool.Pool
	transfer config.TransferMode
	now      func() time.Time // thay được trong test
}

// NewService tạo Service dùng pool.
func NewService(pool *pgxpool.Pool, transfer config.TransferMode) *Service {
	return &Service{pool: pool, transfer: transfer, now: time.Now}
}

// vietnam cố định UTC+7, nên không cần dữ liệu múi giờ trên máy chạy server.
var vietnam = time.FixedZone("Asia/Ho_Chi_Minh", 7*60*60)

// businessDay là ngày bán hàng của t, dạng 0 giờ UTC.
func businessDay(t time.Time) time.Time {
	year, month, day := t.In(vietnam).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// clock đọc giờ một lần, làm tròn xuống như PostgreSQL lưu.
func (s *Service) clock() time.Time { return s.now().UTC().Truncate(time.Microsecond) }

func invalid(field, message string) error {
	return apierr.Error{Status: http.StatusBadRequest, Code: apierr.CodeInvalidRequest, Message: message, Field: field}
}

func conflict(code, field, message string) error {
	return apierr.Error{Status: http.StatusConflict, Code: code, Message: message, Field: field}
}

var (
	errNotFound      = apierr.Error{Status: http.StatusNotFound, Code: apierr.CodeNotFound, Message: "Không tìm thấy đơn"}
	errShiftRequired = conflict(apierr.CodeShiftRequired, "", "Cần mở ca trước khi bán hàng và thu tiền")
	errTotalChanged  = conflict(apierr.CodeTotalChanged, "expected_total", "Giá vừa thay đổi, hãy xem lại tổng tiền mới")
)

// Quote báo giá các dòng theo menu hiện tại, không lưu gì.
func (s *Service) Quote(ctx context.Context, lines []LineInput) (Quote, error) {
	var quote Quote
	// Các truy vấn phải thấy cùng một bản menu.
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		priced, err := priceLines(ctx, tx, lines)
		quote = priced.Quote
		return err
	})
	return quote, err
}

// Create tạo đơn theo menu hiện tại, và thu tiền luôn khi có in.Payment.
//
// Khóa theo thứ tự: ca, menu, bộ đếm mã, rồi mới thêm đơn. Lỗi của ca chỉ được báo sau lỗi của món và tổng, vì nó cũng là
// lỗi của việc thu tiền.
func (s *Service) Create(ctx context.Context, key uuid.UUID, in CreateInput) (Order, error) {
	return idempotency.Do(ctx, s.pool, key, "createOrder", in, func(tx pgx.Tx) (Order, error) {
		staff, ok := auth.PrincipalFrom(ctx)
		if !ok {
			return Order{}, auth.ErrUnauthenticated
		}
		// Kể cả khi chưa thu tiền: nếu không, đơn chờ mới có thể chen vào lúc đếm két.
		shift, shiftErr := lockOpenShift(ctx, tx)
		if shiftErr != nil && !errors.Is(shiftErr, errShiftRequired) {
			return Order{}, shiftErr
		}
		if err := lockMenu(ctx, tx, in.Lines); err != nil {
			return Order{}, err
		}
		priced, err := priceLines(ctx, tx, in.Lines)
		if err != nil {
			return Order{}, err
		}
		if priced.Total != in.ExpectedTotal {
			return Order{}, errTotalChanged
		}
		if shiftErr != nil {
			return Order{}, shiftErr
		}
		if in.Payment != nil {
			if err := s.checkPayment(*in.Payment, priced.Total, "payment."); err != nil {
				return Order{}, err
			}
		}

		now := s.clock()
		id, err := insertOrder(ctx, tx, priced, staff.StaffID, now)
		if err != nil {
			return Order{}, err
		}
		if in.Payment != nil {
			if err := s.insertPayment(ctx, tx, id, shift, staff.StaffID, *in.Payment, priced.Total, now); err != nil {
				return Order{}, err
			}
		}
		return s.changed(ctx, tx, id)
	})
}

// Pay thu đủ tiền cho đơn đang chờ.
func (s *Service) Pay(ctx context.Context, key, id uuid.UUID, in PaymentInput) (Order, error) {
	request := struct {
		ID uuid.UUID `json:"id"`
		PaymentInput
	}{id, in}
	return idempotency.Do(ctx, s.pool, key, "payOrder", request, func(tx pgx.Tx) (Order, error) {
		staff, ok := auth.PrincipalFrom(ctx)
		if !ok {
			return Order{}, auth.ErrUnauthenticated
		}
		// Khóa ca trước đơn, nhưng báo trạng thái của đơn trước: đơn đã trả thì mở ca cũng không thu được nữa.
		shift, shiftErr := lockOpenShift(ctx, tx)
		if shiftErr != nil && !errors.Is(shiftErr, errShiftRequired) {
			return Order{}, shiftErr
		}
		total, err := lockPending(ctx, tx, id)
		if err != nil {
			return Order{}, err
		}
		if shiftErr != nil {
			return Order{}, shiftErr
		}
		if err := s.checkPayment(in, total, ""); err != nil {
			return Order{}, err
		}
		if err := s.insertPayment(ctx, tx, id, shift, staff.StaffID, in, total, s.clock()); err != nil {
			return Order{}, err
		}
		return s.changed(ctx, tx, id)
	})
}

// Cancel hủy đơn chưa thanh toán và ghi nhật ký. Không đụng đến ca.
func (s *Service) Cancel(ctx context.Context, key, id uuid.UUID, reason string) (Order, error) {
	request := struct {
		ID     uuid.UUID `json:"id"`
		Reason string    `json:"reason"`
	}{id, reason}
	return idempotency.Do(ctx, s.pool, key, "cancelOrder", request, func(tx pgx.Tx) (Order, error) {
		if _, err := lockPending(ctx, tx, id); err != nil {
			return Order{}, err
		}
		_, err := tx.Exec(ctx, "UPDATE orders SET status = $2, cancel_reason = $3 WHERE id = $1", id, StatusCancelled, reason)
		if err != nil {
			return Order{}, err
		}
		err = audit.Record(ctx, tx, audit.Entry{
			Action: "order.cancel", EntityType: "order", EntityID: id, Reason: reason,
			Before: map[string]string{"status": StatusPending}, After: map[string]string{"status": StatusCancelled},
		})
		if err != nil {
			return Order{}, err
		}
		return s.changed(ctx, tx, id)
	})
}

// changed báo cho các máy khác rồi đọc lại đơn vừa ghi.
func (s *Service) changed(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Order, error) {
	if err := events.Notify(ctx, tx, events.Orders); err != nil {
		return Order{}, err
	}
	return s.readOrder(ctx, tx, id)
}

// checkPayment kiểm tra cách trả tiền cho đơn có tổng là total. prefix là phần đầu của field trong lỗi.
func (s *Service) checkPayment(in PaymentInput, total int64, prefix string) error {
	switch in.Method {
	case MethodCash:
		if in.Tendered == nil {
			return invalid(prefix+"tendered", "Cần nhập số tiền khách đưa")
		}
		if *in.Tendered < total {
			return invalid(prefix+"tendered", "Tiền khách đưa ít hơn tổng của đơn")
		}
		return nil
	case MethodTransfer:
		if s.transfer != config.TransferDemo {
			return conflict(apierr.CodeTransferDisabled, "", "Máy chủ không nhận chuyển khoản")
		}
		if in.Tendered != nil {
			return invalid(prefix+"tendered", "Chuyển khoản không có tiền khách đưa")
		}
		return nil
	default:
		return invalid(prefix+"method", "Phương thức thanh toán không hợp lệ")
	}
}

// newReceiptToken tạo mã 128 bit của trang hóa đơn.
func newReceiptToken() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
