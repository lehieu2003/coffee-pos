package httpapi

import "context"

// orderHandlers chưa được viết: mọi operation trả not_implemented.
type orderHandlers struct{}

func (orderHandlers) QuoteOrder(context.Context, QuoteOrderRequestObject) (QuoteOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (orderHandlers) CreateOrder(context.Context, CreateOrderRequestObject) (CreateOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (orderHandlers) PayOrder(context.Context, PayOrderRequestObject) (PayOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (orderHandlers) CancelOrder(context.Context, CancelOrderRequestObject) (CancelOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (orderHandlers) ListOrders(context.Context, ListOrdersRequestObject) (ListOrdersResponseObject, error) {
	return nil, errNotImplemented
}

func (orderHandlers) GetOrder(context.Context, GetOrderRequestObject) (GetOrderResponseObject, error) {
	return nil, errNotImplemented
}
