package httpapi

import "context"

// settingsHandlers chưa được viết: mọi operation trả not_implemented.
type settingsHandlers struct{}

func (settingsHandlers) GetSettings(context.Context, GetSettingsRequestObject) (GetSettingsResponseObject, error) {
	return nil, errNotImplemented
}

func (settingsHandlers) UpdateSettings(context.Context, UpdateSettingsRequestObject) (UpdateSettingsResponseObject, error) {
	return nil, errNotImplemented
}
