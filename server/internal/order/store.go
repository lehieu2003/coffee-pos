package order

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
)

const pageSize = 50

// lockOpenShift khóa ca đang mở FOR SHARE đến hết tx và trả ID của nó, hoặc errShiftRequired. Việc đếm két khóa mạnh hơn, nên
// hai bên chờ nhau. Phải gọi trước khi khóa đơn: xem THỨ TỰ KHÓA trong 00004_orders.sql.
func lockOpenShift(ctx context.Context, tx pgx.Tx) (uuid.UUID, error) {
	var id uuid.UUID
	// Phải chờ khóa thì PostgreSQL xem lại điều kiện trên bản mới nhất của dòng.
	err := tx.QueryRow(ctx, "SELECT id FROM shifts WHERE status = 'OPEN' FOR SHARE").Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, errShiftRequired
	}
	return id, err
}

// lockPending khóa đơn đến hết tx và trả tổng của nó. Đơn không còn chờ thanh toán thì trả lỗi.
func lockPending(ctx context.Context, tx pgx.Tx, id uuid.UUID) (total int64, err error) {
	var status, paymentStatus string
	err = tx.QueryRow(ctx, "SELECT status, payment_status, total FROM orders WHERE id = $1 FOR NO KEY UPDATE", id).
		Scan(&status, &paymentStatus, &total)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, errNotFound
	case err != nil:
		return 0, err
	case paymentStatus == Paid:
		return 0, conflict(apierr.CodeAlreadyPaid, "", "Đơn này đã được thu tiền")
	case status != StatusPending:
		return 0, conflict(apierr.CodeInvalidState, "", "Đơn này đã hủy")
	}
	return total, nil
}

// insertOrder cấp mã và lưu đơn ở trạng thái chờ thanh toán. Bộ đếm bị khóa đến hết tx, nên các đơn mới xếp hàng từ đây:
// mọi việc có thể bị từ chối hoặc phải chờ khóa khác nên làm trước khi gọi.
func insertOrder(ctx context.Context, tx pgx.Tx, in pricedQuote, staff uuid.UUID, now time.Time) (uuid.UUID, error) {
	token, err := newReceiptToken()
	if err != nil {
		return uuid.Nil, err
	}
	day := businessDay(now)
	var number int32
	err = tx.QueryRow(ctx, `INSERT INTO order_counters AS c (business_day, last_number) VALUES ($1, 1)
		ON CONFLICT (business_day) DO UPDATE SET last_number = c.last_number + 1 RETURNING last_number`, day).Scan(&number)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO orders
		(business_day, number, status, payment_status, subtotal, discount, total, receipt_token, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		day, number, StatusPending, Unpaid, in.Subtotal, in.Discount, in.Total, token, staff, now).Scan(&id)
	if err != nil {
		return uuid.Nil, err
	}

	var items, modifiers [][]any
	for i, line := range in.Lines {
		item, err := uuid.NewV7()
		if err != nil {
			return uuid.Nil, err
		}
		items = append(items, []any{
			item, id, i, in.variants[i], line.ProductName, line.VariantName, line.UnitPrice, line.Quantity, line.Note, line.Discount, line.Total,
		})
		for j, m := range line.Modifiers {
			modifiers = append(modifiers, []any{item, j, in.modifiers[i][j], m.GroupName, m.Name, m.Price})
		}
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"order_items"}, []string{
		"id", "order_id", "position", "variant_id", "product_name", "variant_name", "unit_price", "quantity", "note", "discount", "total",
	}, pgx.CopyFromRows(items))
	if err != nil || len(modifiers) == 0 {
		return id, err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"order_item_modifiers"},
		[]string{"order_item_id", "position", "modifier_id", "group_name", "name", "price"}, pgx.CopyFromRows(modifiers))
	return id, err
}

// insertPayment ghi thanh toán đủ tổng rồi đổi đơn sang đã trả. Ca phải đang được khóa bằng lockOpenShift, đơn phải đang chờ
// thanh toán, và in đã qua checkPayment. Trigger của database kiểm tra lại, nhưng lỗi của nó chỉ thành lỗi server.
func (s *Service) insertPayment(
	ctx context.Context, tx pgx.Tx, id, shift, staff uuid.UUID, in PaymentInput, total int64, now time.Time,
) error {
	demo := in.Method == MethodTransfer && s.transfer == config.TransferDemo
	_, err := tx.Exec(ctx, `INSERT INTO payments (order_id, shift_id, method, demo, amount, tendered, confirmed_by, paid_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, id, shift, in.Method, demo, total, in.Tendered, staff, now)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE orders SET status = $2, payment_status = $3 WHERE id = $1", id, StatusPaid, Paid)
	return err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Get trả về một đơn.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Order, error) {
	return s.readOrder(ctx, s.pool, id)
}

func (s *Service) readOrder(ctx context.Context, q querier, id uuid.UUID) (Order, error) {
	orders, err := s.readOrders(ctx, q, "WHERE o.id = $1", id)
	if err == nil && len(orders) == 0 {
		err = errNotFound
	}
	if err != nil {
		return Order{}, err
	}
	return orders[0], nil
}

// List trả về một trang đơn, mới nhất trước.
func (s *Service) List(ctx context.Context, f Filter) (Page, error) {
	if f.From != nil && f.To != nil && f.From.After(*f.To) {
		return Page{}, invalid("from", "Ngày bắt đầu phải trước ngày kết thúc")
	}
	// Chỉ ghép những điều kiện cần dùng, để mỗi cách lọc có kế hoạch truy vấn riêng.
	var (
		where []string
		args  []any
	)
	add := func(condition string, values ...any) {
		for _, v := range values {
			args = append(args, v)
			condition = strings.Replace(condition, "?", "$"+strconv.Itoa(len(args)), 1)
		}
		where = append(where, condition)
	}
	if f.From != nil {
		add("o.business_day >= ?", *f.From)
	}
	if f.To != nil {
		add("o.business_day <= ?", *f.To)
	}
	if f.Number != nil {
		add("o.number = ?", *f.Number)
	}
	if f.Status != "" {
		add("o.status = ?", f.Status)
	}
	if f.PaymentStatus != "" {
		add("o.payment_status = ?", f.PaymentStatus)
	}
	if f.Cursor != "" {
		day, number, err := decodeCursor(f.Cursor)
		if err != nil {
			return Page{}, invalid("cursor", "Không đọc được vị trí trang, hãy tra cứu lại từ đầu")
		}
		add("(o.business_day, o.number) < (?, ?)", day, number)
	}
	clause := ""
	if len(where) > 0 {
		clause = "WHERE " + strings.Join(where, " AND ")
	}
	// Đọc dư một đơn để biết còn trang sau không.
	orders, err := s.readOrders(ctx, s.pool, fmt.Sprintf("%s ORDER BY o.business_day DESC, o.number DESC LIMIT %d", clause, pageSize+1), args...)
	if err != nil {
		return Page{}, err
	}
	page := Page{Orders: orders}
	if len(orders) > pageSize {
		page.Orders = orders[:pageSize]
		last := page.Orders[pageSize-1]
		page.NextCursor = encodeCursor(last.BusinessDay, last.Number)
	}
	return page, nil
}

// encodeCursor ghi vị trí của đơn cuối trang, theo thứ tự sắp xếp của List.
func encodeCursor(day time.Time, number int32) string {
	return base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%s/%d", day.Format(time.DateOnly), number))
}

func decodeCursor(cursor string) (time.Time, int32, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil {
		return time.Time{}, 0, err
	}
	dayText, numberText, _ := strings.Cut(string(raw), "/")
	day, err := time.Parse(time.DateOnly, dayText)
	if err != nil {
		return time.Time{}, 0, err
	}
	number, err := strconv.ParseInt(numberText, 10, 64)
	if err != nil {
		return time.Time{}, 0, err
	}
	if number < 1 || number > math.MaxInt32 {
		return time.Time{}, 0, errors.New("mã đơn ngoài khoảng")
	}
	return day, int32(number), nil
}

// readOrders đọc các đơn theo phần cuối của câu lệnh, với bằng số truy vấn cố định. Đơn và thanh toán nằm trong một câu nên
// luôn khớp nhau; các dòng của đơn không bao giờ đổi, nên đọc sau cũng được.
func (s *Service) readOrders(ctx context.Context, q querier, suffix string, args ...any) ([]Order, error) {
	rows, err := q.Query(ctx, `SELECT o.id, o.business_day, o.number, o.status, o.payment_status, o.subtotal, o.discount, o.total,
			coalesce(o.cancel_reason, ''), CASE WHEN o.payment_status = 'PAID' THEN o.receipt_token ELSE '' END,
			o.created_by, c.display_name, o.created_at,
			p.method, p.demo, p.amount, p.tendered, p.confirmed_by, u.display_name, p.paid_at
		FROM orders o JOIN users c ON c.id = o.created_by
			LEFT JOIN payments p ON p.order_id = o.id LEFT JOIN users u ON u.id = p.confirmed_by `+suffix, args...)
	if err != nil {
		return nil, err
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Order, error) {
		o := Order{Lines: []Line{}}
		var (
			method, confirmedName *string
			demo                  *bool
			amount, tendered      *int64
			confirmedBy           *uuid.UUID
			paidAt                *time.Time
		)
		err := row.Scan(&o.ID, &o.BusinessDay, &o.Number, &o.Status, &o.PaymentStatus, &o.Subtotal, &o.Discount, &o.Total,
			&o.CancelReason, &o.ReceiptToken, &o.CreatedBy.ID, &o.CreatedBy.DisplayName, &o.CreatedAt,
			&method, &demo, &amount, &tendered, &confirmedBy, &confirmedName, &paidAt)
		if err != nil {
			return o, err
		}
		if method != nil {
			o.Payment = &Payment{
				Method: *method, Demo: *demo, Amount: *amount, Tendered: tendered,
				ConfirmedBy: StaffRef{*confirmedBy, *confirmedName}, PaidAt: *paidAt,
			}
		}
		if o.Status == StatusPending && s.transfer == config.TransferDemo {
			// Chữ này cố ý không giống mã của ngân hàng nào.
			o.DemoQR = fmt.Sprintf("COFFEE POS DEMO %s %d", o.DisplayNumber(), o.Total)
		}
		return o, nil
	})
	if err != nil || len(orders) == 0 {
		return orders, err
	}
	return orders, readLines(ctx, q, orders)
}

// readLines đọc các dòng và tùy chọn của orders.
func readLines(ctx context.Context, q querier, orders []Order) error {
	ids, index := make([]uuid.UUID, len(orders)), map[uuid.UUID]*Order{}
	for i := range orders {
		ids[i] = orders[i].ID
		index[ids[i]] = &orders[i]
	}
	var (
		orderID uuid.UUID
		line    Line
	)
	rows, err := q.Query(ctx, `SELECT order_id, id, product_name, variant_name, unit_price, quantity, note, discount, total
		FROM order_items WHERE order_id = ANY($1) ORDER BY order_id, position`, ids)
	if err != nil {
		return err
	}
	_, err = pgx.ForEachRow(rows, []any{
		&orderID, &line.ID, &line.ProductName, &line.VariantName, &line.UnitPrice, &line.Quantity, &line.Note, &line.Discount, &line.Total,
	}, func() error {
		line.Modifiers = []Modifier{}
		index[orderID].Lines = append(index[orderID].Lines, line)
		return nil
	})
	if err != nil {
		return err
	}

	var items []uuid.UUID
	lines := map[uuid.UUID]*Line{}
	for i := range orders {
		for j := range orders[i].Lines {
			l := &orders[i].Lines[j]
			items = append(items, l.ID)
			lines[l.ID] = l
		}
	}
	var (
		itemID uuid.UUID
		m      Modifier
	)
	rows, err = q.Query(ctx, `SELECT order_item_id, group_name, name, price FROM order_item_modifiers
		WHERE order_item_id = ANY($1) ORDER BY order_item_id, position`, items)
	if err != nil {
		return err
	}
	_, err = pgx.ForEachRow(rows, []any{&itemID, &m.GroupName, &m.Name, &m.Price}, func() error {
		lines[itemID].Modifiers = append(lines[itemID].Modifiers, m)
		return nil
	})
	return err
}
