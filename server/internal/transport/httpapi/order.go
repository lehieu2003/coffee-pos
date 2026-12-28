package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/lehieu2003/coffee-pos/server/internal/order"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
)

type orderHandlers struct {
	service *order.Service
}

func newOrderHandlers(pool *pgxpool.Pool, transfer config.TransferMode) orderHandlers {
	return orderHandlers{order.NewService(pool, transfer)}
}

func (h orderHandlers) QuoteOrder(ctx context.Context, r QuoteOrderRequestObject) (QuoteOrderResponseObject, error) {
	q, err := h.service.Quote(ctx, mapSlice(r.Body.Lines, orderLineInput))
	if err != nil {
		return nil, err
	}
	return QuoteOrder200JSONResponse{
		Lines: mapSlice(q.Lines, func(l order.Line) QuoteLine {
			return QuoteLine{
				ProductName: l.ProductName, VariantName: l.VariantName, UnitPrice: l.UnitPrice, Quantity: l.Quantity,
				Modifiers: mapSlice(l.Modifiers, orderModifierJSON), Note: l.Note, Discount: l.Discount, Total: l.Total,
			}
		}),
		Subtotal: q.Subtotal, Discount: q.Discount, Total: q.Total,
	}, nil
}

func (h orderHandlers) CreateOrder(ctx context.Context, r CreateOrderRequestObject) (CreateOrderResponseObject, error) {
	in := order.CreateInput{Lines: mapSlice(r.Body.Lines, orderLineInput), ExpectedTotal: r.Body.ExpectedTotal}
	if r.Body.Payment != nil {
		payment := paymentInput(*r.Body.Payment)
		in.Payment = &payment
	}
	o, err := h.service.Create(ctx, r.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	return CreateOrder201JSONResponse(orderJSON(o)), nil
}

func (h orderHandlers) PayOrder(ctx context.Context, r PayOrderRequestObject) (PayOrderResponseObject, error) {
	o, err := h.service.Pay(ctx, r.Params.IdempotencyKey, r.Id, paymentInput(*r.Body))
	if err != nil {
		return nil, err
	}
	return PayOrder200JSONResponse(orderJSON(o)), nil
}

func (h orderHandlers) CancelOrder(ctx context.Context, r CancelOrderRequestObject) (CancelOrderResponseObject, error) {
	o, err := h.service.Cancel(ctx, r.Params.IdempotencyKey, r.Id, r.Body.Reason)
	if err != nil {
		return nil, err
	}
	return CancelOrder200JSONResponse(orderJSON(o)), nil
}

func (h orderHandlers) GetOrder(ctx context.Context, r GetOrderRequestObject) (GetOrderResponseObject, error) {
	o, err := h.service.Get(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	return GetOrder200JSONResponse(orderJSON(o)), nil
}

// ListOrders tự kiểm tra giá trị của tham số, vì code sinh ra chỉ kiểm tra kiểu.
func (h orderHandlers) ListOrders(ctx context.Context, r ListOrdersRequestObject) (ListOrdersResponseObject, error) {
	p := r.Params
	filter := order.Filter{Number: p.Number}
	// Code sinh ra đọc ngày để trống thành ngày 0001-01-01.
	if p.From != nil {
		if p.From.IsZero() {
			return nil, invalidRequest("Ngày không hợp lệ", "from")
		}
		filter.From = &p.From.Time
	}
	if p.To != nil {
		if p.To.IsZero() {
			return nil, invalidRequest("Ngày không hợp lệ", "to")
		}
		filter.To = &p.To.Time
	}
	if p.Number != nil && *p.Number < 1 {
		return nil, invalidRequest("Mã đơn phải từ 1 trở lên", "number")
	}
	if p.Status != nil {
		if !p.Status.Valid() {
			return nil, invalidRequest("Trạng thái đơn không hợp lệ", "status")
		}
		filter.Status = string(*p.Status)
	}
	if p.PaymentStatus != nil {
		if !p.PaymentStatus.Valid() {
			return nil, invalidRequest("Trạng thái thanh toán không hợp lệ", "payment_status")
		}
		filter.PaymentStatus = string(*p.PaymentStatus)
	}
	if p.Cursor != nil {
		// Service coi con trỏ rỗng là trang đầu, còn hợp đồng thì không cho gửi.
		if *p.Cursor == "" || len(*p.Cursor) > 200 {
			return nil, invalidRequest("Vị trí trang không hợp lệ", "cursor")
		}
		filter.Cursor = *p.Cursor
	}
	page, err := h.service.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	return ListOrders200JSONResponse{Orders: mapSlice(page.Orders, orderJSON), NextCursor: optional(page.NextCursor)}, nil
}

func orderLineInput(l OrderLineInput) order.LineInput {
	return order.LineInput{VariantID: l.VariantId, ModifierIDs: l.ModifierIds, Quantity: l.Quantity, Note: l.Note}
}

func paymentInput(p PaymentInput) order.PaymentInput {
	return order.PaymentInput{Method: string(p.Method), Tendered: p.Tendered}
}

func orderJSON(o order.Order) Order {
	result := Order{
		Id: o.ID, Number: o.DisplayNumber(), BusinessDay: openapi_types.Date{Time: o.BusinessDay},
		Status: OrderStatus(o.Status), PaymentStatus: PaymentStatus(o.PaymentStatus),
		Lines: mapSlice(o.Lines, func(l order.Line) OrderLine {
			return OrderLine{
				Id: l.ID, ProductName: l.ProductName, VariantName: l.VariantName, UnitPrice: l.UnitPrice, Quantity: l.Quantity,
				Modifiers: mapSlice(l.Modifiers, orderModifierJSON), Note: l.Note, Discount: l.Discount, Total: l.Total,
			}
		}),
		Subtotal: o.Subtotal, Discount: o.Discount, Total: o.Total,
		CreatedBy: staffRefJSON(o.CreatedBy), CreatedAt: o.CreatedAt,
		CancelReason: optional(o.CancelReason), DemoQr: optional(o.DemoQR),
	}
	if o.ReceiptToken != "" {
		path := "/r/" + o.ReceiptToken
		result.ReceiptPath = &path
	}
	if p := o.Payment; p != nil {
		result.Payment = &Payment{
			Method: PaymentMethod(p.Method), Demo: p.Demo, Amount: p.Amount, Tendered: p.Tendered,
			ConfirmedBy: staffRefJSON(p.ConfirmedBy), PaidAt: p.PaidAt,
		}
		if p.Tendered != nil {
			change := *p.Tendered - p.Amount
			result.Payment.Change = &change
		}
	}
	return result
}

func orderModifierJSON(m order.Modifier) OrderLineModifier {
	return OrderLineModifier{GroupName: m.GroupName, Name: m.Name, Price: m.Price}
}

func staffRefJSON(s order.StaffRef) StaffRef { return StaffRef{Id: s.ID, DisplayName: s.DisplayName} }

// optional trả nil khi s rỗng, để JSON không có trường đó.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
