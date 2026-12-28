package menu

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// Ảnh mẫu tự sinh, gồm cả những file mà thư viện chuẩn không tạo được.

func encodeJPEG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func encodePNG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// exif là khối TIFF chỉ có hướng ảnh. Hướng chẵn viết kiểu big-endian để cả hai kiểu được thử.
func exif(orientation int) string {
	var order binary.AppendByteOrder = binary.LittleEndian
	head := "II*\x00\x08\x00\x00\x00"
	if orientation%2 == 0 {
		order, head = binary.BigEndian, "MM\x00*\x00\x00\x00\x08"
	}
	b := order.AppendUint16([]byte(head), 1)
	b = order.AppendUint16(b, 0x0112)
	b = order.AppendUint16(b, 3)
	b = order.AppendUint32(b, 1)
	b = order.AppendUint16(b, uint16(orientation)) //nolint:gosec // giá trị nhỏ
	return string(append(b, 0, 0, 0, 0, 0, 0))
}

// withSegment chèn một đoạn ngay sau đầu file JPEG.
func withSegment(data []byte, marker byte, content string) []byte {
	out := append([]byte{0xff, 0xd8, 0xff, marker}, binary.BigEndian.AppendUint16(nil, uint16(len(content)+2))...) //nolint:gosec // giá trị nhỏ
	return append(append(out, content...), data[2:]...)
}

func withEXIF(data []byte, tiff string) []byte { return withSegment(data, 0xe1, "Exif\x00\x00"+tiff) }

// jpegHeader là phần đầu JPEG 4:2:0 cỡ w × h, không có nội dung.
func jpegHeader(sof byte, w, h uint16) []byte {
	size := binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16([]byte{8}, h), w)
	return withSegment([]byte{0xff, 0xd8, 0xff, 0xda, 0, 2}, sof, string(size)+"\x03\x01\x22\x00\x02\x11\x00\x03\x11\x00")
}

func pngChunk(kind, content string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(content))) //nolint:gosec // giá trị nhỏ
	b = append(append(b, kind...), content...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

const pngHeaderSize = 8 + 25 // chữ ký và IHDR

func pngWithEXIF(data []byte, tiff string) []byte {
	return bytes.Join([][]byte{data[:pngHeaderSize], pngChunk("eXIf", tiff), data[pngHeaderSize:]}, nil)
}

// hugePNG là file PNG nhỏ tự khai cỡ w × h.
func hugePNG(t *testing.T, w, h uint32, depth byte) []byte {
	t.Helper()
	data := encodePNG(t, image.NewGray(image.Rect(0, 0, 1, 1)))
	size := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, w), h)
	return bytes.Join([][]byte{data[:8], pngChunk("IHDR", string(size)+string([]byte{depth, 0, 0, 0, 0})), data[pngHeaderSize:]}, nil)
}

func riffFile(chunks []byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(chunks)+4)) //nolint:gosec // giá trị nhỏ
	return append(append(b, "WEBP"...), chunks...)
}

func riffChunk(kind string, content []byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(kind), uint32(len(content))) //nolint:gosec // giá trị nhỏ
	b = append(b, content...)
	if len(content)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

// solidWebP là ảnh WebP không mất dữ liệu có đúng một màu. Mỗi bảng Huffman chỉ có một ký hiệu, nên điểm ảnh không tốn bit
// nào và file luôn khoảng 40 byte, dù w × h lớn đến đâu.
func solidWebP(w, h int, c color.NRGBA) []byte {
	var (
		out  []byte
		bits uint64
		n    uint
	)
	put := func(value uint64, size uint) {
		bits |= value << n
		for n += size; n >= 8; n -= 8 {
			out = append(out, byte(bits)) //nolint:gosec // lấy 8 bit thấp
			bits >>= 8
		}
	}
	put(0x2f, 8)
	put(uint64(w-1), 14) //nolint:gosec // giá trị nhỏ
	put(uint64(h-1), 14) //nolint:gosec // giá trị nhỏ
	put(1, 1)            // có kênh trong suốt
	put(0, 3)            // phiên bản
	put(0, 1)            // không biến đổi
	put(0, 1)            // không bộ đệm màu
	put(0, 1)            // một nhóm bảng
	for _, symbol := range []uint8{c.G, c.R, c.B, c.A, 0} {
		put(0b101, 3) // bảng đơn giản, một ký hiệu, ký hiệu dài 8 bit
		put(uint64(symbol), 8)
	}
	put(0, 7)
	return riffFile(riffChunk("VP8L", out))
}

func webpWithEXIF(data []byte, w, h int, tiff string) []byte {
	size := func(n int) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(n-1))[:3] } //nolint:gosec // giá trị nhỏ
	header := append(append([]byte{1<<4 | 1<<3, 0, 0, 0}, size(w)...), size(h)...)
	header[0] &^= 1 << 4 // VP8L tự mang kênh trong suốt, không có đoạn ALPH
	return riffFile(bytes.Join([][]byte{riffChunk("VP8X", header), data[12:], riffChunk("EXIF", []byte(tiff))}, nil))
}
