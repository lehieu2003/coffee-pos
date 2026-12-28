package menu

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"slices"

	"golang.org/x/image/webp"
)

// Giới hạn của ảnh gửi lên, kiểm tra trước khi giải mã: một file vài chục byte có thể tự khai cỡ hàng trăm triệu điểm ảnh.
// Máy chủ có 512 MB, và mỗi lúc chỉ một ảnh được giải mã.
const (
	maxImageSide   = 16_384
	maxImagePixels = 50_000_000 // ảnh 48 triệu điểm của điện thoại
	maxImageMemory = 200 << 20
)

var (
	errImageHEIC = invalid("image", "Ảnh HEIC của iPhone chưa dùng được. Hãy đổi sang JPEG rồi chọn lại: trên máy Mac, mở ảnh bằng Xem trước, "+
		"chọn Tệp > Xuất. Để iPhone chụp sẵn JPEG, vào Cài đặt > Camera > Định dạng, chọn Tương thích nhất")
	errImageKind   = invalid("image", "File này không phải ảnh JPEG, PNG hoặc WebP. Hãy chọn ảnh khác")
	errImageBroken = invalid("image", "Không mở được ảnh này. Ảnh có thể bị hỏng hoặc là ảnh động, hãy chọn ảnh khác")
	errImageTooBig = invalid("image", "Ảnh có kích thước quá lớn để xử lý. Hãy thu nhỏ còn dưới 4.000 điểm ảnh mỗi cạnh rồi chọn lại")
)

// photo là một file ảnh đã được xem phần đầu nhưng chưa giải mã.
type photo struct {
	decode func() (image.Image, error)
	// orientation là hướng theo EXIF, từ 1 đến 8; 1 là đã đúng chiều.
	orientation int
}

// inspect nhận dạng file bằng nội dung và từ chối ảnh quá lớn. Nó không cấp bộ nhớ theo cỡ mà file tự khai.
func inspect(data []byte) (photo, error) {
	reader := func() *bytes.Reader { return bytes.NewReader(data) }
	var (
		p      photo
		config image.Config
		err    error
		// perPixel là số byte cần cho mỗi điểm ảnh lúc giải mã.
		perPixel float64
	)
	switch {
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		config, err = jpeg.DecodeConfig(reader())
		p.decode = func() (image.Image, error) { return jpeg.Decode(reader()) }
		perPixel, p.orientation = scanJPEG(data)
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		config, err = png.DecodeConfig(reader())
		p.decode = func() (image.Image, error) { return png.Decode(reader()) }
		perPixel, p.orientation = scanPNG(data)
	case bytes.HasPrefix(data, []byte("RIFF")) && len(data) >= 12 && string(data[8:12]) == "WEBP":
		config, err = webp.DecodeConfig(reader())
		p.decode = func() (image.Image, error) { return webp.Decode(reader()) }
		perPixel, p.orientation = 8, scanWebP(data)
	case isHEIC(data):
		return photo{}, errImageHEIC
	default:
		return photo{}, errImageKind
	}
	if err != nil || config.Width < 1 || config.Height < 1 || perPixel == 0 {
		return photo{}, errImageBroken
	}
	pixels := int64(config.Width) * int64(config.Height)
	if max(config.Width, config.Height) > maxImageSide || pixels > maxImagePixels || float64(pixels)*perPixel > maxImageMemory {
		return photo{}, errImageTooBig
	}
	return p, nil
}

// isHEIC đọc loại file trong khối ftyp. AVIF dùng chung khối này nên phải loại ra.
func isHEIC(data []byte) bool {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return false
	}
	size := min(int(binary.BigEndian.Uint32(data)), len(data), 256)
	brands := []string{string(data[8:12])}
	for i := 16; i+4 <= size; i += 4 {
		brands = append(brands, string(data[i:i+4]))
	}
	is := func(names ...string) bool {
		return slices.ContainsFunc(brands, func(b string) bool { return slices.Contains(names, b) })
	}
	return !is("avif", "avis") && is("heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1")
}

// scanJPEG đọc các đoạn đứng trước dữ liệu ảnh. perPixel là 0 khi không thấy đoạn mô tả khung hình.
func scanJPEG(data []byte) (perPixel float64, orientation int) {
	orientation = 1
	for i := 2; i+4 <= len(data); {
		marker := data[i+1]
		switch {
		case data[i] != 0xff, marker == 0xff:
			i++
			continue
		case marker == 0x00, marker == 0x01, marker >= 0xd0 && marker <= 0xd8:
			i += 2
			continue
		case marker == 0xd9, marker == 0xda:
			return perPixel, orientation
		}
		end := i + 2 + int(binary.BigEndian.Uint16(data[i+2:]))
		if end < i+4 || end > len(data) {
			return perPixel, orientation
		}
		content := data[i+4 : end]
		switch {
		case marker == 0xe1 && bytes.HasPrefix(content, []byte("Exif\x00\x00")):
			orientation = exifOrientation(content[6:])
		case marker >= 0xc0 && marker <= 0xc2:
			perPixel = frameMemory(content)
			if marker == 0xc2 {
				perPixel *= 5 // Ảnh nén dần giữ thêm hệ số 32 bit của mọi mẫu đến khi đọc xong.
			}
		}
		i = end
	}
	return perPixel, orientation
}

// frameMemory là số mẫu của mỗi điểm ảnh, từ đoạn mô tả khung hình của JPEG.
func frameMemory(content []byte) float64 {
	const head, each = 6, 3
	if len(content) < head {
		return 0
	}
	total, maxH, maxV := 0, 1, 1
	for c := content[head:]; len(c) >= each; c = c[each:] {
		h, v := int(c[1]>>4), int(c[1]&15)
		total += h * v
		maxH, maxV = max(maxH, h), max(maxV, v)
	}
	return float64(total) / float64(maxH*maxV)
}

func scanPNG(data []byte) (perPixel float64, orientation int) {
	const signature, depthAt = 8, 24
	perPixel, orientation = 6, 1 // Bốn kênh, và một nửa nữa cho lượt cuối của ảnh đan xen.
	if len(data) > depthAt && data[depthAt] == 16 {
		perPixel = 12
	}
	for rest := data[signature:]; len(rest) >= 12; {
		size := int64(binary.BigEndian.Uint32(rest))
		if size+12 > int64(len(rest)) {
			break
		}
		if string(rest[4:8]) == "eXIf" {
			orientation = exifOrientation(rest[8 : 8+size])
		}
		rest = rest[size+12:]
	}
	return perPixel, orientation
}

func scanWebP(data []byte) (orientation int) {
	for rest := data[12:]; len(rest) >= 8; {
		size := int64(binary.LittleEndian.Uint32(rest[4:]))
		if size+8 > int64(len(rest)) {
			break
		}
		if string(rest[:4]) == "EXIF" {
			return exifOrientation(bytes.TrimPrefix(rest[8:8+size], []byte("Exif\x00\x00")))
		}
		rest = rest[min(size+size%2+8, int64(len(rest))):]
	}
	return 1
}

// exifOrientation đọc hướng ảnh từ một khối TIFF; khối hỏng hoặc không nói gì thì là 1.
func exifOrientation(tiff []byte) int {
	const orientationTag, shortType, entrySize = 0x0112, 3, 12
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch string(tiff[:4]) {
	case "II*\x00":
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 1
	}
	start := int64(order.Uint32(tiff[4:]))
	if start+2 > int64(len(tiff)) {
		return 1
	}
	entries := tiff[start+2:]
	for range order.Uint16(tiff[start:]) {
		if len(entries) < entrySize {
			break
		}
		if order.Uint16(entries) == orientationTag && order.Uint16(entries[2:]) == shortType {
			if o := int(order.Uint16(entries[8:])); o >= 1 && o <= 8 {
				return o
			}
			break
		}
		entries = entries[entrySize:]
	}
	return 1
}
