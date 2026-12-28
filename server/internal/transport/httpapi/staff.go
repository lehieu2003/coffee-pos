package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/staff"
)

type staffHandlers struct {
	service *staff.Service
}

func newStaffHandlers(pool *pgxpool.Pool, hasher *auth.Hasher) staffHandlers {
	return staffHandlers{staff.NewService(pool, hasher)}
}

func (h staffHandlers) ListStaff(ctx context.Context, _ ListStaffRequestObject) (ListStaffResponseObject, error) {
	list, err := h.service.List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Staff, 0, len(list))
	for _, s := range list {
		result = append(result, staffJSON(s))
	}
	return ListStaff200JSONResponse{Staff: result}, nil
}

func (h staffHandlers) CreateStaff(ctx context.Context, r CreateStaffRequestObject) (CreateStaffResponseObject, error) {
	created, err := h.service.Create(ctx, staff.NewStaff{
		Username: r.Body.Username, DisplayName: r.Body.DisplayName, Password: r.Body.Password, Roles: roleNames(r.Body.Roles),
	})
	if err != nil {
		return nil, err
	}
	return CreateStaff201JSONResponse(staffJSON(created)), nil
}

func (h staffHandlers) UpdateStaff(ctx context.Context, r UpdateStaffRequestObject) (UpdateStaffResponseObject, error) {
	changes := staff.Changes{DisplayName: r.Body.DisplayName, Active: r.Body.Active}
	if r.Body.Roles != nil {
		changes.Roles = roleNames(*r.Body.Roles)
	}
	updated, err := h.service.Update(ctx, r.Id, changes)
	if err != nil {
		return nil, err
	}
	return UpdateStaff200JSONResponse(staffJSON(updated)), nil
}

func (h staffHandlers) ResetStaffPassword(
	ctx context.Context, r ResetStaffPasswordRequestObject,
) (ResetStaffPasswordResponseObject, error) {
	if err := h.service.ResetPassword(ctx, r.Id, r.Body.Password); err != nil {
		return nil, err
	}
	return ResetStaffPassword204Response{}, nil
}

func staffJSON(s staff.Staff) Staff {
	return Staff{
		Id: s.ID, Username: s.Username, DisplayName: s.DisplayName, Active: s.Active,
		Roles: rolesJSON(s.Roles), Permissions: permissionsJSON(s.Roles),
	}
}

func roleNames(roles []Role) []string {
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, string(role))
	}
	return names
}
