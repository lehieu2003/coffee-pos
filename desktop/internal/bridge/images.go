package bridge

import (
	"bytes"
	"cmp"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// maxUploadSize là giới hạn của server cho file ảnh gửi lên.
	maxUploadSize = 10 << 20
	// uploadTimeout dài hơn thời gian của các API khác, vì file lớn và mạng của quán có thể chậm.
	uploadTimeout = 30 * time.Second
	// maxImageSize là cỡ lớn nhất của một ảnh server trả về.
	maxImageSize = 2 << 20
	// maxImageCache đủ cho hơn 500 ảnh.
	maxImageCache = 64 << 20

	menuRead = "menu.read"
)

var (
	imagePath  = regexp.MustCompile(`^/v1/product-images/([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$`)
	uploadPath = regexp.MustCompile(`^/v1/products/[^/]+/image$`)
)

// imageID trả về mã ảnh khi yêu cầu là đọc nội dung ảnh món, đường dẫn duy nhất không trả JSON.
func imageID(method, path string) string {
	if m := imagePath.FindStringSubmatch(path); m != nil && method == http.MethodGet {
		return m[1]
	}
	return ""
}

func isUpload(method, path string) bool {
	return method == http.MethodPut && uploadPath.MatchString(path)
}

// fetchImage tải một ảnh rồi giữ lại trên máy này.
func (b *Bridge) fetchImage(ctx context.Context, id string, r request) (reply, error) {
	got, err := b.exchange(ctx, r)
	if err != nil {
		return got, err
	}
	if got.contentType != "image/jpeg" || !wholeJPEG(got.body) {
		return reply{}, errUnreadable
	}
	// Trang không phải chờ đĩa.
	b.wait.Go(func() { b.images.store(id, got.body) })
	return got, nil
}

// wholeJPEG kiểm tra đầu và cuối file, đủ để nhận ra trang HTML và file bị ghi dở.
func wholeJPEG(content []byte) bool {
	return len(content) <= maxImageSize && bytes.HasPrefix(content, []byte("\xff\xd8\xff")) && bytes.HasSuffix(content, []byte("\xff\xd9"))
}

// imageCache giữ ảnh món trên máy này. Nội dung của một mã không bao giờ đổi, nên ảnh đã có thì không phải hỏi server, và
// dùng được cả khi mất mạng. Mọi lỗi đĩa đều được bỏ qua, vì ảnh luôn tải lại được.
type imageCache struct {
	dir string
	// limit là tổng số byte được giữ.
	limit int64
	mu    sync.Mutex
}

func (c *imageCache) path(id string) string { return filepath.Join(c.dir, id+".jpg") }

// load trả về ảnh, nil khi chưa có hoặc file hỏng. Giờ sửa file là lần xem gần nhất.
func (c *imageCache) load(id string) []byte {
	content, err := os.ReadFile(c.path(id))
	if err != nil || !wholeJPEG(content) {
		return nil
	}
	now := time.Now()
	_ = os.Chtimes(c.path(id), now, now)
	return content
}

func (c *imageCache) store(id string, content []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if os.MkdirAll(c.dir, 0o700) == nil && replaceFile(c.path(id), content) == nil {
		c.trim()
	}
}

// trim xóa file tạm còn sót, và khi quá limit thì xóa những ảnh lâu không xem nhất.
func (c *imageCache) trim() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	var (
		files []os.FileInfo
		total int64
	)
	for _, entry := range entries {
		info, err := entry.Info()
		switch {
		case err != nil:
		case strings.HasPrefix(entry.Name(), ".tmp-"):
			_ = os.Remove(filepath.Join(c.dir, entry.Name()))
		default:
			files = append(files, info)
			total += info.Size()
		}
	}
	if total <= c.limit {
		return
	}
	slices.SortFunc(files, func(a, b os.FileInfo) int {
		return cmp.Or(a.ModTime().Compare(b.ModTime()), strings.Compare(a.Name(), b.Name()))
	})
	for _, f := range files {
		// Xóa dư một phần tư, để không phải xóa lại sau mỗi ảnh mới.
		if total <= c.limit*3/4 {
			return
		}
		if os.Remove(filepath.Join(c.dir, f.Name())) == nil {
			total -= f.Size()
		}
	}
}
