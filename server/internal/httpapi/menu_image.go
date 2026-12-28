package httpapi

import (
	"bytes"
	"context"
)

func (h menuHandlers) SetProductImage(ctx context.Context, r SetProductImageRequestObject) (SetProductImageResponseObject, error) {
	data, err := readBody(r.Body, "Ảnh lớn hơn 10 MB. Hãy thu nhỏ hoặc chọn ảnh khác", "image")
	if err != nil {
		return nil, err
	}
	p, err := h.service.SetProductImage(ctx, r.Id, r.Params.Version, data)
	if err != nil {
		return nil, err
	}
	return SetProductImage200JSONResponse(productJSON(p)), nil
}

func (h menuHandlers) RemoveProductImage(
	ctx context.Context, r RemoveProductImageRequestObject,
) (RemoveProductImageResponseObject, error) {
	p, err := h.service.RemoveProductImage(ctx, r.Id, r.Params.Version)
	if err != nil {
		return nil, err
	}
	return RemoveProductImage200JSONResponse(productJSON(p)), nil
}

func (h menuHandlers) GetProductImage(ctx context.Context, r GetProductImageRequestObject) (GetProductImageResponseObject, error) {
	content, err := h.service.ProductImage(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	return GetProductImage200ImagejpegResponse{Body: bytes.NewReader(content), ContentLength: int64(len(content))}, nil
}
