package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/settings"
)

type settingsHandlers struct {
	service      *settings.Service
	transferMode config.TransferMode
}

func newSettingsHandlers(pool *pgxpool.Pool, transferMode config.TransferMode) settingsHandlers {
	return settingsHandlers{settings.NewService(pool), transferMode}
}

func (h settingsHandlers) GetSettings(ctx context.Context, _ GetSettingsRequestObject) (GetSettingsResponseObject, error) {
	s, err := h.service.Get(ctx)
	if err != nil {
		return nil, err
	}
	return GetSettings200JSONResponse(h.json(s)), nil
}

func (h settingsHandlers) UpdateSettings(ctx context.Context, r UpdateSettingsRequestObject) (UpdateSettingsResponseObject, error) {
	s, err := h.service.Update(ctx, r.Body.Version, settings.Input{
		ShopName: r.Body.ShopName, Address: r.Body.Address, Phone: r.Body.Phone,
		ReceiptFooter: r.Body.ReceiptFooter, PublicURL: r.Body.PublicUrl,
	})
	if err != nil {
		return nil, err
	}
	return UpdateSettings200JSONResponse(h.json(s)), nil
}

func (h settingsHandlers) json(s settings.Settings) Settings {
	return Settings{
		ShopName: s.ShopName, Address: s.Address, Phone: s.Phone, ReceiptFooter: s.ReceiptFooter,
		PublicUrl: s.PublicURL, Version: s.Version, TransferMode: TransferMode(h.transferMode),
	}
}
