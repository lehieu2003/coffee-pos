package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// staffHandlers chưa có nghiệp vụ; Task 5 thay file này.
type staffHandlers struct{}

func newStaffHandlers(*pgxpool.Pool) staffHandlers { return staffHandlers{} }

func (staffHandlers) ListStaff(context.Context, ListStaffRequestObject) (ListStaffResponseObject, error) {
	return nil, errNotImplemented
}

func (staffHandlers) CreateStaff(context.Context, CreateStaffRequestObject) (CreateStaffResponseObject, error) {
	return nil, errNotImplemented
}

func (staffHandlers) UpdateStaff(context.Context, UpdateStaffRequestObject) (UpdateStaffResponseObject, error) {
	return nil, errNotImplemented
}

func (staffHandlers) ResetStaffPassword(
	context.Context, ResetStaffPasswordRequestObject,
) (ResetStaffPasswordResponseObject, error) {
	return nil, errNotImplemented
}
