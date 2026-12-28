package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/order"
	"github.com/lehieu2003/coffee-pos/server/internal/shift"
)

type shiftHandlers struct {
	service *shift.Service
}

func newShiftHandlers(pool *pgxpool.Pool) shiftHandlers {
	return shiftHandlers{shift.NewService(pool)}
}

func (h shiftHandlers) GetCurrentShift(ctx context.Context, _ GetCurrentShiftRequestObject) (GetCurrentShiftResponseObject, error) {
	current, err := h.service.Current(ctx)
	if err != nil {
		return nil, err
	}
	var result GetCurrentShift200JSONResponse
	if current != nil {
		s := shiftJSON(*current)
		result.Shift = &s
	}
	return result, nil
}

func (h shiftHandlers) OpenShift(ctx context.Context, r OpenShiftRequestObject) (OpenShiftResponseObject, error) {
	s, err := h.service.Open(ctx, r.Params.IdempotencyKey, r.Body.OpeningCash)
	if err != nil {
		return nil, err
	}
	return OpenShift201JSONResponse(shiftJSON(s)), nil
}

func (h shiftHandlers) AddCashMovement(ctx context.Context, r AddCashMovementRequestObject) (AddCashMovementResponseObject, error) {
	in := shift.MovementInput{Kind: string(r.Body.Kind), Amount: r.Body.Amount, Reason: r.Body.Reason}
	s, err := h.service.AddMovement(ctx, r.Params.IdempotencyKey, r.Id, in)
	if err != nil {
		return nil, err
	}
	return AddCashMovement200JSONResponse(shiftJSON(s)), nil
}

func (h shiftHandlers) CountShift(ctx context.Context, r CountShiftRequestObject) (CountShiftResponseObject, error) {
	s, err := h.service.Count(ctx, r.Params.IdempotencyKey, r.Id, r.Body.CountedCash)
	if err != nil {
		return nil, err
	}
	return CountShift200JSONResponse(shiftJSON(s)), nil
}

func (h shiftHandlers) CloseShift(ctx context.Context, r CloseShiftRequestObject) (CloseShiftResponseObject, error) {
	in := shift.CloseInput{CountID: r.Body.CountId}
	if r.Body.Note != nil {
		in.Note = *r.Body.Note
	}
	s, err := h.service.Close(ctx, r.Params.IdempotencyKey, r.Id, in)
	if err != nil {
		return nil, err
	}
	return CloseShift200JSONResponse(shiftJSON(s)), nil
}

// ListShifts tự kiểm tra giá trị của tham số, vì code sinh ra chỉ kiểm tra kiểu và đọc ngày rỗng thành ngày 0.
func (h shiftHandlers) ListShifts(ctx context.Context, r ListShiftsRequestObject) (ListShiftsResponseObject, error) {
	var filter shift.Filter
	if r.Params.From != nil {
		if r.Params.From.IsZero() {
			return nil, invalidRequest("Ngày không hợp lệ", "from")
		}
		filter.From = &r.Params.From.Time
	}
	if r.Params.To != nil {
		if r.Params.To.IsZero() {
			return nil, invalidRequest("Ngày không hợp lệ", "to")
		}
		filter.To = &r.Params.To.Time
	}
	if cursor := r.Params.Cursor; cursor != nil {
		// Service coi con trỏ rỗng là trang đầu, còn hợp đồng thì không cho gửi.
		if *cursor == "" || len(*cursor) > 200 {
			return nil, invalidRequest("Vị trí trang không hợp lệ", "cursor")
		}
		filter.Cursor = *cursor
	}
	page, err := h.service.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	return ListShifts200JSONResponse{Shifts: mapSlice(page.Shifts, shiftJSON), NextCursor: optional(page.NextCursor)}, nil
}

func shiftJSON(s shift.Shift) Shift {
	staff := func(ref shift.StaffRef) StaffRef { return staffRefJSON(order.StaffRef(ref)) }
	result := Shift{
		Id: s.ID, Status: ShiftStatus(s.Status), OpenedBy: staff(s.OpenedBy), OpenedAt: s.OpenedAt, OpeningCash: s.OpeningCash,
		Movements: mapSlice(s.Movements, func(m shift.Movement) CashMovement {
			return CashMovement{
				Id: m.ID, Kind: CashMovementKind(m.Kind), Amount: m.Amount, Reason: m.Reason,
				CreatedBy: staff(m.CreatedBy), CreatedAt: m.CreatedAt,
			}
		}),
		Counts: mapSlice(s.Counts, func(c shift.Count) CashCount {
			return CashCount{Id: c.ID, CountedCash: c.CountedCash, CountedBy: staff(c.CountedBy), CountedAt: c.CountedAt}
		}),
		ClosedAt: s.ClosedAt, Note: optional(s.Note),
	}
	if s.ClosedBy != nil {
		closedBy := staff(*s.ClosedBy)
		result.ClosedBy = &closedBy
	}
	if r := s.Result; r != nil {
		result.Result = &ShiftResult{
			CashSales: r.CashSales, TransferDemo: r.TransferDemo, ExpectedCash: r.ExpectedCash, Difference: r.Difference,
		}
	}
	return result
}
