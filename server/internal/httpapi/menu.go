package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// menuHandlers chưa có nghiệp vụ; Task 6 thay file này.
type menuHandlers struct{}

func newMenuHandlers(*pgxpool.Pool) menuHandlers { return menuHandlers{} }

func (menuHandlers) GetMenu(context.Context, GetMenuRequestObject) (GetMenuResponseObject, error) {
	return nil, errNotImplemented
}

func (menuHandlers) CreateCategory(context.Context, CreateCategoryRequestObject) (CreateCategoryResponseObject, error) {
	return nil, errNotImplemented
}

func (menuHandlers) UpdateCategory(context.Context, UpdateCategoryRequestObject) (UpdateCategoryResponseObject, error) {
	return nil, errNotImplemented
}

func (menuHandlers) CreateProduct(context.Context, CreateProductRequestObject) (CreateProductResponseObject, error) {
	return nil, errNotImplemented
}

func (menuHandlers) UpdateProduct(context.Context, UpdateProductRequestObject) (UpdateProductResponseObject, error) {
	return nil, errNotImplemented
}

func (menuHandlers) SetProductAvailability(
	context.Context, SetProductAvailabilityRequestObject,
) (SetProductAvailabilityResponseObject, error) {
	return nil, errNotImplemented
}

func (menuHandlers) CreateModifierGroup(
	context.Context, CreateModifierGroupRequestObject,
) (CreateModifierGroupResponseObject, error) {
	return nil, errNotImplemented
}

func (menuHandlers) UpdateModifierGroup(
	context.Context, UpdateModifierGroupRequestObject,
) (UpdateModifierGroupResponseObject, error) {
	return nil, errNotImplemented
}

func (menuHandlers) SetModifierAvailability(
	context.Context, SetModifierAvailabilityRequestObject,
) (SetModifierAvailabilityResponseObject, error) {
	return nil, errNotImplemented
}
