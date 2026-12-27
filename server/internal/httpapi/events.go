package httpapi

import "context"

// eventHandlers chưa được viết: mọi operation trả not_implemented.
type eventHandlers struct{}

func (eventHandlers) StreamEvents(context.Context, StreamEventsRequestObject) (StreamEventsResponseObject, error) {
	return nil, errNotImplemented
}
