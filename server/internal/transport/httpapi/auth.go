package httpapi

import (
	"context"

	"github.com/lehieu2003/coffee-pos/server/internal/auth"
)

type authHandlers struct {
	service *auth.Service
}

func (h authHandlers) Login(ctx context.Context, r LoginRequestObject) (LoginResponseObject, error) {
	result, err := h.service.Login(ctx, r.Body.Username, r.Body.Password, clientIP(ctx))
	if err != nil {
		return nil, err
	}
	return Login200JSONResponse{
		Token: result.Token, ExpiresAt: result.ExpiresAt, Staff: principalJSON(result.Principal),
	}, nil
}

func (h authHandlers) Logout(ctx context.Context, _ LogoutRequestObject) (LogoutResponseObject, error) {
	if err := h.service.Logout(ctx); err != nil {
		return nil, err
	}
	return Logout204Response{}, nil
}

func (h authHandlers) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	principal, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	return GetMe200JSONResponse(principalJSON(principal)), nil
}

func (h authHandlers) ChangeMyPassword(
	ctx context.Context, r ChangeMyPasswordRequestObject,
) (ChangeMyPasswordResponseObject, error) {
	if err := h.service.ChangePassword(ctx, r.Body.CurrentPassword, r.Body.NewPassword, clientIP(ctx)); err != nil {
		return nil, err
	}
	return ChangeMyPassword204Response{}, nil
}

// principalJSON đổi người đang đăng nhập, nên luôn là đang hoạt động.
func principalJSON(p auth.Principal) Staff {
	return Staff{
		Id: p.StaffID, Username: p.Username, DisplayName: p.DisplayName, Active: true,
		Roles: rolesJSON(p.Roles), Permissions: permissionsJSON(p.Roles),
	}
}

// rolesJSON và permissionsJSON không bao giờ trả nil, để JSON là [] chứ không phải null.
func rolesJSON(roles []string) []Role {
	result := make([]Role, 0, len(roles))
	for _, role := range roles {
		result = append(result, Role(role))
	}
	return result
}

func permissionsJSON(roles []string) []Permission {
	permissions := auth.PermissionsFor(roles)
	result := make([]Permission, 0, len(permissions))
	for _, p := range permissions {
		result = append(result, Permission(p))
	}
	return result
}
