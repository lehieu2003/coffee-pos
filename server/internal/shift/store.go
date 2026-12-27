package shift

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
)

const pageSize = 50

// vietnam cố định UTC+7, nên không cần dữ liệu múi giờ trên máy chạy server.
var vietnam = time.FixedZone("Asia/Ho_Chi_Minh", 7*60*60)

// lockShift khóa ca đến hết tx và trả trạng thái của nó. mode là FOR SHARE khi chỉ cần ca đứng yên, hoặc FOR NO KEY UPDATE khi
// sẽ đếm hay chốt; đã giữ FOR SHARE thì không được sửa ca.
func lockShift(ctx context.Context, tx pgx.Tx, id uuid.UUID, mode string) (status string, err error) {
	err = tx.QueryRow(ctx, "SELECT status FROM shifts WHERE id = $1 "+mode, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotFound
	}
	return status, err
}

// insertShift thêm ca đang mở, hoặc trả errAlreadyOpen. Hai máy mở cùng lúc thì máy sau chờ máy trước.
func insertShift(ctx context.Context, tx pgx.Tx, openingCash int64, staff uuid.UUID, now time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO shifts (status, opening_cash, opened_by, opened_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT ((true)) WHERE status <> 'CLOSED' DO NOTHING RETURNING id`, StatusOpen, openingCash, staff, now).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, errAlreadyOpen
	}
	return id, err
}

// insertCount thêm một lần đếm. Ca phải đang được khóa FOR NO KEY UPDATE. Giờ đếm luôn sau lần trước, kể cả khi đồng hồ bị chỉnh
// lùi, vì ca chốt theo lần đếm cuối cùng.
func insertCount(ctx context.Context, tx pgx.Tx, id uuid.UUID, countedCash int64, staff uuid.UUID, now time.Time) (uuid.UUID, error) {
	var count uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO shift_counts (shift_id, counted_cash, counted_by, counted_at)
		SELECT $1, $2, $3, greatest($4, max(counted_at) + interval '1 microsecond') FROM shift_counts WHERE shift_id = $1
		RETURNING id`, id, countedCash, staff, now).Scan(&count)
	return count, err
}

// read chạy fn trong một transaction chỉ đọc, để các truy vấn thấy cùng một thời điểm.
func (s *Service) read(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, fn)
}

// Current trả ca chưa chốt, hoặc nil khi chưa mở ca.
func (s *Service) Current(ctx context.Context) (*Shift, error) {
	var current *Shift
	err := s.read(ctx, func(tx pgx.Tx) error {
		shifts, err := readShifts(ctx, tx, "WHERE s.status <> 'CLOSED'")
		if len(shifts) > 0 {
			current = &shifts[0]
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return current, nil
}

// List trả về một trang ca, mở gần nhất trước.
func (s *Service) List(ctx context.Context, f Filter) (Page, error) {
	if f.From != nil && f.To != nil && f.From.After(*f.To) {
		return Page{}, invalid(apierr.CodeInvalidRequest, "from", "Ngày bắt đầu phải trước ngày kết thúc")
	}
	var (
		where []string
		args  []any
	)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if f.From != nil {
		where = append(where, "s.opened_at >= "+arg(startOfDay(*f.From)))
	}
	if f.To != nil {
		where = append(where, "s.opened_at < "+arg(startOfDay(f.To.AddDate(0, 0, 1))))
	}
	if f.Cursor != "" {
		openedAt, id, err := decodeCursor(f.Cursor)
		if err != nil {
			return Page{}, invalid(apierr.CodeInvalidRequest, "cursor", "Không đọc được vị trí trang, hãy tra cứu lại từ đầu")
		}
		where = append(where, fmt.Sprintf("(s.opened_at, s.id) < (%s, %s)", arg(openedAt), arg(id)))
	}
	clause := ""
	if len(where) > 0 {
		clause = "WHERE " + strings.Join(where, " AND ")
	}
	var page Page
	err := s.read(ctx, func(tx pgx.Tx) error {
		// Đọc dư một ca để biết còn trang sau không.
		shifts, err := readShifts(ctx, tx, fmt.Sprintf("%s ORDER BY s.opened_at DESC, s.id DESC LIMIT %d", clause, pageSize+1), args...)
		page.Shifts = shifts
		return err
	})
	if err != nil {
		return Page{}, err
	}
	if len(page.Shifts) > pageSize {
		page.Shifts = page.Shifts[:pageSize]
		last := page.Shifts[pageSize-1]
		page.NextCursor = encodeCursor(last.OpenedAt, last.ID)
	}
	return page, nil
}

// startOfDay là 0 giờ Việt Nam của ngày day.
func startOfDay(day time.Time) time.Time {
	year, month, d := day.Date()
	return time.Date(year, month, d, 0, 0, 0, 0, vietnam)
}

// encodeCursor ghi vị trí của ca cuối trang, theo thứ tự sắp xếp của List.
func encodeCursor(openedAt time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(openedAt.UTC().Format(time.RFC3339Nano) + "/" + id.String()))
}

func decodeCursor(cursor string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	timeText, idText, _ := strings.Cut(string(raw), "/")
	openedAt, err := time.Parse(time.RFC3339Nano, timeText)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	id, err := uuid.Parse(idText)
	return openedAt, id, err
}

func readShift(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Shift, error) {
	shifts, err := readShifts(ctx, tx, "WHERE s.id = $1", id)
	if err == nil && len(shifts) == 0 {
		err = errNotFound
	}
	if err != nil {
		return Shift{}, err
	}
	return shifts[0], nil
}

// readShifts đọc các ca theo phần cuối của câu lệnh, với số truy vấn cố định. Người gọi phải đang khóa ca, hoặc dùng read, để
// các truy vấn khớp nhau.
func readShifts(ctx context.Context, tx pgx.Tx, suffix string, args ...any) ([]Shift, error) {
	rows, err := tx.Query(ctx, `SELECT s.id, s.status, s.opened_by, o.display_name, s.opened_at, s.opening_cash,
			s.closed_by, c.display_name, s.closed_at, s.note
		FROM shifts s JOIN users o ON o.id = s.opened_by LEFT JOIN users c ON c.id = s.closed_by `+suffix, args...)
	if err != nil {
		return nil, err
	}
	shifts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Shift, error) {
		s := Shift{Movements: []Movement{}, Counts: []Count{}}
		var (
			closedBy   *uuid.UUID
			closedName *string
		)
		err := row.Scan(&s.ID, &s.Status, &s.OpenedBy.ID, &s.OpenedBy.DisplayName, &s.OpenedAt, &s.OpeningCash,
			&closedBy, &closedName, &s.ClosedAt, &s.Note)
		if closedBy != nil {
			s.ClosedBy = &StaffRef{*closedBy, *closedName}
		}
		return s, err
	})
	if err != nil || len(shifts) == 0 {
		return shifts, err
	}

	ids, index := make([]uuid.UUID, len(shifts)), map[uuid.UUID]*Shift{}
	for i := range shifts {
		ids[i] = shifts[i].ID
		index[ids[i]] = &shifts[i]
	}
	var (
		id uuid.UUID
		m  Movement
		c  Count
	)
	rows, err = tx.Query(ctx, `SELECT m.shift_id, m.id, m.kind, m.amount, m.reason, m.created_by, u.display_name, m.created_at
		FROM shift_movements m JOIN users u ON u.id = m.created_by WHERE m.shift_id = ANY($1) ORDER BY m.created_at, m.id`, ids)
	if err != nil {
		return nil, err
	}
	_, err = pgx.ForEachRow(rows, []any{&id, &m.ID, &m.Kind, &m.Amount, &m.Reason, &m.CreatedBy.ID, &m.CreatedBy.DisplayName, &m.CreatedAt}, func() error {
		index[id].Movements = append(index[id].Movements, m)
		return nil
	})
	if err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `SELECT c.shift_id, c.id, c.counted_cash, c.counted_by, u.display_name, c.counted_at
		FROM shift_counts c JOIN users u ON u.id = c.counted_by WHERE c.shift_id = ANY($1) ORDER BY c.counted_at, c.id`, ids)
	if err != nil {
		return nil, err
	}
	_, err = pgx.ForEachRow(rows, []any{&id, &c.ID, &c.CountedCash, &c.CountedBy.ID, &c.CountedBy.DisplayName, &c.CountedAt}, func() error {
		index[id].Counts = append(index[id].Counts, c)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return shifts, readResults(ctx, tx, shifts)
}

// readResults tính kết quả của những ca đã đếm. Ca đang mở không có trong truy vấn, nên số đáng có không ra khỏi database.
func readResults(ctx context.Context, tx pgx.Tx, shifts []Shift) error {
	var ids []uuid.UUID
	index := map[uuid.UUID]*Shift{}
	for i := range shifts {
		s := &shifts[i]
		if s.Status == StatusOpen || len(s.Counts) == 0 {
			continue
		}
		ids = append(ids, s.ID)
		index[s.ID] = s
		s.Result = &Result{ExpectedCash: s.OpeningCash}
		for _, m := range s.Movements {
			if m.Kind == KindIn {
				s.Result.ExpectedCash += m.Amount
			} else {
				s.Result.ExpectedCash -= m.Amount
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var (
		id                 uuid.UUID
		cashSales, demoSum int64
	)
	rows, err := tx.Query(ctx, `SELECT shift_id, coalesce(sum(amount) FILTER (WHERE method = 'cash'), 0)::bigint,
			coalesce(sum(amount) FILTER (WHERE demo), 0)::bigint
		FROM payments WHERE shift_id = ANY($1) GROUP BY shift_id`, ids)
	if err != nil {
		return err
	}
	_, err = pgx.ForEachRow(rows, []any{&id, &cashSales, &demoSum}, func() error {
		r := index[id].Result
		r.CashSales, r.TransferDemo = cashSales, demoSum
		r.ExpectedCash += cashSales
		return nil
	})
	if err != nil {
		return err
	}
	for _, s := range index {
		s.Result.Difference = s.Counts[len(s.Counts)-1].CountedCash - s.Result.ExpectedCash
	}
	return nil
}
