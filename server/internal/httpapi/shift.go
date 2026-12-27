package httpapi

import "context"

// shiftHandlers chưa được viết: mọi operation trả not_implemented.
type shiftHandlers struct{}

func (shiftHandlers) GetCurrentShift(context.Context, GetCurrentShiftRequestObject) (GetCurrentShiftResponseObject, error) {
	return nil, errNotImplemented
}

func (shiftHandlers) OpenShift(context.Context, OpenShiftRequestObject) (OpenShiftResponseObject, error) {
	return nil, errNotImplemented
}

func (shiftHandlers) AddCashMovement(context.Context, AddCashMovementRequestObject) (AddCashMovementResponseObject, error) {
	return nil, errNotImplemented
}

func (shiftHandlers) CountShift(context.Context, CountShiftRequestObject) (CountShiftResponseObject, error) {
	return nil, errNotImplemented
}

func (shiftHandlers) CloseShift(context.Context, CloseShiftRequestObject) (CloseShiftResponseObject, error) {
	return nil, errNotImplemented
}

func (shiftHandlers) ListShifts(context.Context, ListShiftsRequestObject) (ListShiftsResponseObject, error) {
	return nil, errNotImplemented
}
