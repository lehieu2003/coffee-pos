package menu

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
)

// Bốn góc của ảnh mẫu, theo chiều người xem phải thấy.
var corners = [4]color.RGBA{{220, 30, 30, 255}, {30, 180, 30, 255}, {30, 30, 220, 255}, {230, 200, 20, 255}}

// upright vẽ ảnh mẫu đứng đúng chiều: trên trái, trên phải, dưới trái, dưới phải.
func upright(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.SetRGBA(x, y, corners[2*(2*y/h)+2*x/w])
		}
	}
	return m
}

// stored là cách máy ảnh lưu m khi ghi hướng o: áp hướng o lên nó thì được lại m.
func stored(m *image.RGBA, o int) *image.RGBA {
	inverse := map[int]int{6: 8, 8: 6}
	if back, ok := inverse[o]; ok {
		o = back
	}
	return orient(m, o)
}

func wantUpright(t *testing.T, what string, data []byte, w, h int) {
	t.Helper()
	m, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if m.Bounds() != image.Rect(0, 0, w, h) {
		t.Fatalf("%s: cỡ %v, cần %d×%d", what, m.Bounds(), w, h)
	}
	for i, want := range corners {
		x, y := w/4+(i%2)*w/2, h/4+(i/2)*h/2
		if got := m.At(x, y); !near(got, want) {
			t.Errorf("%s: góc %d là %v, cần %v", what, i, got, want)
		}
	}
}

func near(a, b color.Color) bool {
	r1, g1, b1, _ := a.RGBA()
	r2, g2, b2, _ := b.RGBA()
	far := func(x, y uint32) bool { return max(x, y)-min(x, y) > 12<<8 }
	return !far(r1, r2) && !far(g1, g2) && !far(b1, b2)
}

func convert(t *testing.T, data []byte) []byte {
	t.Helper()
	out, err := convertImage(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestImageTurnedUpright(t *testing.T) {
	t.Parallel()
	for o := range 10 {
		m := upright(120, 80)
		if o >= 1 && o <= 8 {
			m = stored(m, o)
		}
		wantUpright(t, "JPEG hướng "+string(rune('0'+o)), convert(t, withEXIF(encodeJPEG(t, m), exif(o))), 120, 80)
	}
	wantUpright(t, "PNG", convert(t, pngWithEXIF(encodePNG(t, stored(upright(120, 80), 6)), exif(6))), 120, 80)

	out, err := jpeg.DecodeConfig(bytes.NewReader(convert(t, webpWithEXIF(solidWebP(40, 20, color.NRGBA{9, 99, 199, 255}), 40, 20, exif(6)))))
	if err != nil || out.Width != 20 || out.Height != 40 {
		t.Errorf("WebP hướng 6: %d×%d, %v", out.Width, out.Height, err)
	}
	// Thông tin hỏng thì coi như không có, không được làm hỏng việc tải ảnh lên.
	for _, bad := range []string{"", "II", "II*\x00\xff\xff\xff\xff", "MM\x00*\x00\x00\x00\x08\xff\xff", "II*\x00\x08\x00\x00\x00\x01\x00\x12\x01"} {
		wantUpright(t, "EXIF hỏng", convert(t, withEXIF(encodeJPEG(t, upright(120, 80)), bad)), 120, 80)
	}
}

func TestImageShrunk(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ w, h, wantW, wantH int }{
		{3000, 2000, 800, 533},
		{2000, 3000, 533, 800},
		{1601, 1601, 800, 800},
		{801, 400, 800, 400},
		{800, 600, 800, 600},
		{320, 240, 320, 240},
		{8000, 4, 800, 1},
		{4032, 3024, 800, 600},
	} {
		m, err := jpeg.DecodeConfig(bytes.NewReader(convert(t, encodeJPEG(t, upright(c.w, c.h)))))
		if err != nil || m.Width != c.wantW || m.Height != c.wantH {
			t.Errorf("%d×%d thành %d×%d, cần %d×%d (%v)", c.w, c.h, m.Width, m.Height, c.wantW, c.wantH, err)
		}
	}
	wantUpright(t, "ảnh lớn", convert(t, encodeJPEG(t, upright(4032, 3024))), 800, 600)
}

func TestTransparentBecomesWhite(t *testing.T) {
	t.Parallel()
	clear := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	half := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := 0; i < len(half.Pix); i += 4 {
		half.Pix[i+3] = 128 // đen, trong một nửa
	}
	for name, c := range map[string]struct {
		data []byte
		want color.Color
	}{
		"PNG trong suốt":       {encodePNG(t, clear), color.White},
		"PNG trong một nửa":    {encodePNG(t, half), color.Gray{127}},
		"WebP trong suốt":      {solidWebP(64, 64, color.NRGBA{200, 0, 0, 0}), color.White},
		"WebP không trong":     {solidWebP(64, 64, color.NRGBA{200, 10, 20, 255}), color.RGBA{200, 10, 20, 255}},
		"PNG bảng màu trong":   {encodePNG(t, image.NewPaletted(image.Rect(0, 0, 64, 64), color.Palette{color.Transparent})), color.White},
		"PNG 16 bit trong một": {encodePNG(t, image.NewNRGBA64(image.Rect(0, 0, 64, 64))), color.White},
	} {
		m, err := jpeg.Decode(bytes.NewReader(convert(t, c.data)))
		if err != nil || !near(m.At(32, 32), c.want) {
			t.Errorf("%s: %v, cần %v (%v)", name, m.At(32, 32), c.want, err)
		}
	}
}

// File gốc có vị trí GPS, chú thích và phần dán thêm ở cuối. Không thứ nào được còn lại.
func TestImageCarriesNothingElse(t *testing.T) {
	t.Parallel()
	const leaked = "vi-do 10 kinh-do 106"
	data := withEXIF(encodeJPEG(t, upright(60, 60)), exif(1)+leaked)
	data = append(withSegment(data, 0xfe, leaked), leaked...)
	out := convert(t, data)
	for _, s := range []string{leaked, "Exif", "II*"} {
		if bytes.Contains(out, []byte(s)) {
			t.Errorf("ảnh đã lưu còn %q", s)
		}
	}
}

func TestImageRefused(t *testing.T) {
	t.Parallel()
	photo := encodeJPEG(t, upright(200, 200))
	for name, c := range map[string]struct {
		data []byte
		say  string // phần phải có trong thông báo
	}{
		"rỗng":                 {nil, "JPEG, PNG hoặc WebP"},
		"GIF":                  {[]byte("GIF89a\x01\x00\x01\x00"), "JPEG, PNG hoặc WebP"},
		"SVG":                  {[]byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), "JPEG, PNG hoặc WebP"},
		"AVIF":                 {[]byte("\x00\x00\x00\x20ftypavif\x00\x00\x00\x00mif1miaf"), "JPEG, PNG hoặc WebP"},
		"HEIC":                 {[]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), "HEIC"},
		"HEIC tên chung":       {[]byte("\x00\x00\x00\x18ftypmif1\x00\x00\x00\x00mif1heic"), "Tương thích nhất"},
		"JPEG cụt":             {photo[:len(photo)/2], "hỏng"},
		"chỉ có đầu JPEG":      {photo[:20], "hỏng"},
		"PNG cụt":              {encodePNG(t, upright(50, 50))[:60], "hỏng"},
		"WebP cụt":             {solidWebP(9, 9, color.NRGBA{})[:18], "hỏng"},
		"PNG 30.000 × 30.000":  {hugePNG(t, 30000, 30000, 1), "quá lớn"},
		"PNG dài một dòng":     {hugePNG(t, 40000, 1, 8), "quá lớn"},
		"PNG 16 bit 24 triệu":  {hugePNG(t, 6000, 4000, 16), "quá lớn"},
		"WebP 16.000 × 16.000": {solidWebP(16000, 16000, color.NRGBA{A: 255}), "quá lớn"},
		"JPEG 9.000 × 9.000":   {jpegHeader(0xc0, 9000, 9000), "quá lớn"},
		"JPEG tuần tự nén dần": {jpegHeader(0xc2, 6500, 6500), "quá lớn"},
	} {
		_, err := convertImage(t.Context(), c.data)
		var e apierr.Error
		if !errors.As(err, &e) || e.Code != apierr.CodeInvalidRequest || e.Field != "image" || !strings.Contains(e.Message, c.say) {
			t.Errorf("%s: %v, cần lỗi có %q", name, err, c.say)
		}
	}
	// Ảnh 48 triệu điểm của điện thoại vẫn được nhận.
	if _, err := inspect(jpegHeader(0xc0, 8064, 6048)); err != nil {
		t.Errorf("ảnh 48 triệu điểm: %v", err)
	}
}

func TestImageStopsWhenOutOfTime(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := convertImage(ctx, encodeJPEG(t, upright(50, 50))); !errors.Is(err, context.Canceled) {
		t.Errorf("lỗi = %v", err)
	}
}

func FuzzConvertImage(f *testing.F) {
	small := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var p, j bytes.Buffer
	_, _ = png.Encode(&p, small), jpeg.Encode(&j, small, nil)
	f.Add(pngWithEXIF(p.Bytes(), exif(6)))
	f.Add(withEXIF(j.Bytes(), exif(6)))
	f.Add(webpWithEXIF(solidWebP(8, 8, color.NRGBA{A: 9}), 8, 8, exif(6)))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := convertImage(t.Context(), data)
		if err != nil {
			return
		}
		if m, err := jpeg.DecodeConfig(bytes.NewReader(out)); err != nil || max(m.Width, m.Height) > imageEdge {
			t.Errorf("ảnh đã đổi không đúng: %+v %v", m, err)
		}
	})
}
