package httpapi

import (
	"context"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/version"
)

type metaHandlers struct {
	minDesktopVersion string
}

func (h metaHandlers) GetMeta(context.Context, GetMetaRequestObject) (GetMetaResponseObject, error) {
	return GetMeta200JSONResponse{Version: version.Version, MinDesktopVersion: h.minDesktopVersion}, nil
}
