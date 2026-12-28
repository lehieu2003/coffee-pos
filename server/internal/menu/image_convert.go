package menu

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/jpeg"

	xdraw "golang.org/x/image/draw"
)

const (
	// imageEdge là cạnh dài của ảnh đã lưu: đủ nét cho ô món trên màn hình mật độ cao và cho gần hết bề ngang điện thoại.
	imageEdge    = 800
	imageQuality = 82
)

// convertImage đổi file người dùng chọn thành ảnh JPEG để lưu: đúng chiều, nền trắng, cạnh dài tối đa imageEdge. Ảnh được
// vẽ lại từ điểm ảnh, nên không gì khác của file gốc còn lại.
func convertImage(ctx context.Context, data []byte) ([]byte, error) {
	p, err := inspect(data)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	source, err := p.decode()
	if err != nil {
		return nil, errImageBroken
	}
	small, err := shrink(ctx, source)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, orient(small, p.orientation), &jpeg.Options{Quality: imageQuality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// shrink vẽ source lên nền trắng, thu nhỏ khi cạnh dài quá imageEdge. Nó gộp từng khối điểm ảnh trước, để phép lọc mịn sau
// đó chỉ làm trên ảnh nhỏ: vừa nhanh, vừa không phải giữ thêm một bản đầy đủ trong bộ nhớ.
func shrink(ctx context.Context, source image.Image) (*image.RGBA, error) {
	size := source.Bounds().Size()
	longest := max(size.X, size.Y)
	small, err := flatten(ctx, source, max(1, longest/(2*imageEdge)))
	if err != nil || longest <= imageEdge {
		return small, err
	}
	scaled := func(side int) int { return max(1, (side*imageEdge+longest/2)/longest) }
	out := image.NewRGBA(image.Rect(0, 0, scaled(size.X), scaled(size.Y)))
	xdraw.CatmullRom.Scale(out, out.Bounds(), small, small.Bounds(), xdraw.Src, nil)
	return out, nil
}

// flatten vẽ source lên nền trắng, mỗi khối block × block điểm ảnh thành một điểm là trung bình của khối.
func flatten(ctx context.Context, source image.Image, block int) (*image.RGBA, error) {
	from := source.Bounds()
	w, h := from.Dx(), from.Dy()
	out := image.NewRGBA(image.Rect(0, 0, (w+block-1)/block, (h+block-1)/block))
	strip := image.NewRGBA(image.Rect(0, 0, w, block))
	for y := range out.Rect.Dy() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		area := image.Rect(0, 0, w, min(block, h-y*block))
		draw.Draw(strip, area, image.White, image.Point{}, draw.Src)
		draw.Draw(strip, area, source, from.Min.Add(image.Pt(0, y*block)), draw.Over)
		averageBlocks(out.Pix[y*out.Stride:(y+1)*out.Stride], strip, area, block)
	}
	return out, nil
}

// averageBlocks ghi trung bình của từng khối trong strip vào row. Mọi điểm đều đục, vì strip có nền trắng.
func averageBlocks(row []byte, strip *image.RGBA, area image.Rectangle, block int) {
	for x := 0; x*block < area.Dx(); x++ {
		left, right := x*block, min((x+1)*block, area.Dx())
		var r, g, b, n uint32
		for y := range area.Dy() {
			pixels := strip.Pix[y*strip.Stride+left*4 : y*strip.Stride+right*4]
			for i := 0; i+3 < len(pixels); i += 4 {
				r += uint32(pixels[i])
				g += uint32(pixels[i+1])
				b += uint32(pixels[i+2])
				n++
			}
		}
		to := row[x*4 : x*4+4]
		to[0], to[1], to[2], to[3] = byte((r+n/2)/n), byte((g+n/2)/n), byte((b+n/2)/n), 0xff //nolint:gosec // trung bình của các byte
	}
}

// orient xoay và lật m theo hướng EXIF để người xem thấy đúng chiều.
func orient(m *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return m
	}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if orientation >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewRGBA(size)
	for y := range size.Dy() {
		for x := range size.Dx() {
			fromX, fromY := x, y
			switch orientation {
			case 2:
				fromX = w - 1 - x
			case 3:
				fromX, fromY = w-1-x, h-1-y
			case 4:
				fromY = h - 1 - y
			case 5:
				fromX, fromY = y, x
			case 6:
				fromX, fromY = y, h-1-x
			case 7:
				fromX, fromY = w-1-y, h-1-x
			case 8:
				fromX, fromY = w-1-y, x
			}
			copy(out.Pix[out.PixOffset(x, y):], m.Pix[m.PixOffset(fromX, fromY):][:4])
		}
	}
	return out
}
