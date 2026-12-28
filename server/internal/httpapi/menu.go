package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/menu"
)

type menuHandlers struct {
	service *menu.Service
}

func newMenuHandlers(pool *pgxpool.Pool) menuHandlers { return menuHandlers{menu.NewService(pool)} }

func (h menuHandlers) GetMenu(ctx context.Context, r GetMenuRequestObject) (GetMenuResponseObject, error) {
	m, err := h.service.Menu(ctx, r.Params.IncludeInactive != nil && *r.Params.IncludeInactive)
	if err != nil {
		return nil, err
	}
	return GetMenu200JSONResponse{
		Categories: mapSlice(m.Categories, categoryJSON), Products: mapSlice(m.Products, productJSON),
		ModifierGroups: mapSlice(m.ModifierGroups, modifierGroupJSON),
	}, nil
}

func (h menuHandlers) CreateCategory(ctx context.Context, r CreateCategoryRequestObject) (CreateCategoryResponseObject, error) {
	c, err := h.service.CreateCategory(ctx, menu.CategoryInput{Name: r.Body.Name, Position: r.Body.Position, Active: r.Body.Active})
	if err != nil {
		return nil, err
	}
	return CreateCategory201JSONResponse(categoryJSON(c)), nil
}

func (h menuHandlers) UpdateCategory(ctx context.Context, r UpdateCategoryRequestObject) (UpdateCategoryResponseObject, error) {
	c, err := h.service.UpdateCategory(ctx, r.Id, r.Body.Version,
		menu.CategoryInput{Name: r.Body.Name, Position: r.Body.Position, Active: r.Body.Active})
	if err != nil {
		return nil, err
	}
	return UpdateCategory200JSONResponse(categoryJSON(c)), nil
}

func (h menuHandlers) CreateProduct(ctx context.Context, r CreateProductRequestObject) (CreateProductResponseObject, error) {
	p, err := h.service.CreateProduct(ctx, menu.ProductInput{
		CategoryID: r.Body.CategoryId, Name: r.Body.Name, Description: r.Body.Description, Position: r.Body.Position,
		Active: r.Body.Active, ModifierGroupIDs: r.Body.ModifierGroupIds,
		Variants: mapSlice(r.Body.Variants, func(v VariantCreate) menu.ItemInput {
			return menu.ItemInput{Name: v.Name, Price: v.Price, Position: v.Position, Active: v.Active}
		}),
	})
	if err != nil {
		return nil, err
	}
	return CreateProduct201JSONResponse(productJSON(p)), nil
}

func (h menuHandlers) UpdateProduct(ctx context.Context, r UpdateProductRequestObject) (UpdateProductResponseObject, error) {
	p, err := h.service.UpdateProduct(ctx, r.Id, r.Body.Version, menu.ProductInput{
		CategoryID: r.Body.CategoryId, Name: r.Body.Name, Description: r.Body.Description, Position: r.Body.Position,
		Active: r.Body.Active, ModifierGroupIDs: r.Body.ModifierGroupIds,
		Variants: mapSlice(r.Body.Variants, func(v VariantUpdate) menu.ItemInput {
			return menu.ItemInput{ID: v.Id, Name: v.Name, Price: v.Price, Position: v.Position, Active: v.Active}
		}),
	})
	if err != nil {
		return nil, err
	}
	return UpdateProduct200JSONResponse(productJSON(p)), nil
}

func (h menuHandlers) SetProductAvailability(
	ctx context.Context, r SetProductAvailabilityRequestObject,
) (SetProductAvailabilityResponseObject, error) {
	p, err := h.service.SetProductAvailability(ctx, r.Id, r.Body.SoldOut)
	if err != nil {
		return nil, err
	}
	return SetProductAvailability200JSONResponse(productJSON(p)), nil
}

func (h menuHandlers) CreateModifierGroup(
	ctx context.Context, r CreateModifierGroupRequestObject,
) (CreateModifierGroupResponseObject, error) {
	g, err := h.service.CreateModifierGroup(ctx, menu.ModifierGroupInput{
		Name: r.Body.Name, MinSelect: r.Body.MinSelect, MaxSelect: r.Body.MaxSelect, Active: r.Body.Active,
		Modifiers: mapSlice(r.Body.Modifiers, func(m ModifierCreate) menu.ItemInput {
			return menu.ItemInput{Name: m.Name, Price: m.Price, Position: m.Position, Active: m.Active}
		}),
	})
	if err != nil {
		return nil, err
	}
	return CreateModifierGroup201JSONResponse(modifierGroupJSON(g)), nil
}

func (h menuHandlers) UpdateModifierGroup(
	ctx context.Context, r UpdateModifierGroupRequestObject,
) (UpdateModifierGroupResponseObject, error) {
	g, err := h.service.UpdateModifierGroup(ctx, r.Id, r.Body.Version, menu.ModifierGroupInput{
		Name: r.Body.Name, MinSelect: r.Body.MinSelect, MaxSelect: r.Body.MaxSelect, Active: r.Body.Active,
		Modifiers: mapSlice(r.Body.Modifiers, func(m ModifierUpdate) menu.ItemInput {
			return menu.ItemInput{ID: m.Id, Name: m.Name, Price: m.Price, Position: m.Position, Active: m.Active}
		}),
	})
	if err != nil {
		return nil, err
	}
	return UpdateModifierGroup200JSONResponse(modifierGroupJSON(g)), nil
}

func (h menuHandlers) SetModifierAvailability(
	ctx context.Context, r SetModifierAvailabilityRequestObject,
) (SetModifierAvailabilityResponseObject, error) {
	m, err := h.service.SetModifierAvailability(ctx, r.Id, r.Body.SoldOut)
	if err != nil {
		return nil, err
	}
	return SetModifierAvailability200JSONResponse(modifierJSON(m)), nil
}

func categoryJSON(c menu.Category) Category {
	return Category{Id: c.ID, Name: c.Name, Position: c.Position, Active: c.Active, Version: c.Version}
}

func productJSON(p menu.Product) Product {
	return Product{
		Id: p.ID, CategoryId: p.CategoryID, Name: p.Name, Description: p.Description, Position: p.Position,
		Active: p.Active, SoldOut: p.SoldOut, Version: p.Version, ModifierGroupIds: p.ModifierGroupIDs, ImageId: p.ImageID,
		Variants: mapSlice(p.Variants, func(v menu.Item) Variant {
			return Variant{Id: v.ID, Name: v.Name, Price: v.Price, Position: v.Position, Active: v.Active}
		}),
	}
}

func modifierGroupJSON(g menu.ModifierGroup) ModifierGroup {
	return ModifierGroup{
		Id: g.ID, Name: g.Name, MinSelect: g.MinSelect, MaxSelect: g.MaxSelect, Active: g.Active, Version: g.Version,
		Modifiers: mapSlice(g.Modifiers, modifierJSON),
	}
}

func modifierJSON(m menu.Modifier) Modifier {
	return Modifier{Id: m.ID, Name: m.Name, Price: m.Price, Position: m.Position, Active: m.Active, SoldOut: m.SoldOut}
}

// mapSlice không bao giờ trả nil, để JSON là [] chứ không phải null.
func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}
