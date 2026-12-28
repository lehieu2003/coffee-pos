package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	settingsbiz "github.com/lehieu2003/coffee-pos/server/internal/modules/settings/business"
	settingsrepo "github.com/lehieu2003/coffee-pos/server/internal/modules/settings/repository"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
)

// NewWithHub là New với bộ băm riêng, để các test không phải chờ nhau.
func NewWithHub(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger, hasher *auth.Hasher, hub *events.Hub) http.Handler {
	return newHandler(pool, cfg, logger, hasher, hub, Services{Settings: settingsbiz.NewService(settingsrepo.New(pool))})
}

// NewWithHasher là NewWithHub cho test không cần sự kiện: Hub của nó đã dừng, nên GET /v1/events trả 503.
func NewWithHasher(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger, hasher *auth.Hasher) http.Handler {
	hub := events.NewHub(pool, logger)
	stopped, stop := context.WithCancel(context.Background())
	stop()
	hub.Run(stopped)
	return NewWithHub(pool, cfg, logger, hasher, hub)
}
