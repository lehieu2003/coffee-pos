package bridge

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const maxFileSize = 4 << 20

var (
	// fileName chỉ nhận chữ thường, vì macOS và Windows không phân biệt hoa thường.
	fileName = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,98}[a-z0-9])?$`)
	// reserved là tên thiết bị của Windows, kể cả khi có phần mở rộng.
	reserved = regexp.MustCompile(`^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\..*)?$`)

	errFileName = errors.New("tên file không hợp lệ")
	errFileBody = errors.New("nội dung không phải JSON hoặc quá lớn")
	// Lỗi của hệ điều hành có đường dẫn trên máy, nên không đưa cho trang.
	errFileRead = errors.New("Không đọc được dữ liệu trên máy này.")                                            //nolint:staticcheck // Câu hiện cho người dùng.
	errFileSave = errors.New("Không lưu được dữ liệu trên máy này. Hãy kiểm tra dung lượng ổ đĩa rồi thử lại.") //nolint:staticcheck // Câu hiện cho người dùng.
)

// Files giữ các file JSON của app trên máy này, chỉ tài khoản đang dùng máy đọc được.
type Files struct {
	dir string
	mu  sync.Mutex
}

func (f *Files) path(name string) (string, error) {
	if !fileName.MatchString(name) || reserved.MatchString(name) {
		return "", errFileName
	}
	return filepath.Join(f.dir, name+".json"), nil
}

// Load trả về nội dung file, null khi chưa có. Nội dung có thể không phải JSON khi file bị hỏng.
func (f *Files) Load(name string) (*string, error) {
	path, err := f.path(name)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := os.ReadFile(path) //nolint:gosec // Tên đã được kiểm tra.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil //nolint:nilnil // Null là chưa có file.
	}
	if err != nil {
		return nil, errFileRead
	}
	text := string(data)
	return &text, nil
}

// Save thay nội dung file, và chỉ trả về khi nội dung đã nằm trên đĩa. Tắt máy giữa chừng thì còn nguyên bản cũ. Mỗi lần
// gọi chạy riêng, nên trang phải chờ lần trước xong thì các lần ghi mới đúng thứ tự.
func (f *Files) Save(name, content string) error {
	path, err := f.path(name)
	if err != nil {
		return err
	}
	if len(content) > maxFileSize || !json.Valid([]byte(content)) {
		return errFileBody
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if os.MkdirAll(f.dir, 0o700) != nil || replaceFile(path, []byte(content)) != nil {
		return errFileSave
	}
	return nil
}

// replaceFile ghi ra file tạm rồi đổi tên. File chỉ tài khoản này đọc được.
func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	// Ghi cả tên mới xuống đĩa. Windows không mở được thư mục để Sync, và không cần.
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

// config là cài đặt của máy này, không chứa bí mật.
type config struct {
	ServerURL string `json:"server_url"`
}

// readConfig đọc cài đặt; file chưa có hoặc hỏng thì coi như chưa cài đặt gì.
func readConfig(path string) config {
	var c config
	data, err := os.ReadFile(path) //nolint:gosec // Đường dẫn do app chọn.
	if err != nil || json.Unmarshal(data, &c) != nil {
		return config{}
	}
	return c
}

func writeConfig(path string, c config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(path, append(data, '\n'))
}

// normalizeURL kiểm tra và viết gọn địa chỉ máy chủ. Chỉ nhận https, trừ http đến chính máy này.
func normalizeURL(s string) (string, error) {
	invalid := func(message string) error { return &Problem{"invalid_address", message} }
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(s, "?#") {
		return "", invalid("Địa chỉ máy chủ không đúng. Hãy nhập dạng https://ten-may-chu.")
	}
	host := strings.ToLower(u.Hostname())
	local := host == "localhost" || host == "127.0.0.1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", invalid("Địa chỉ máy chủ phải bắt đầu bằng https://")
	}
	if u.Path != "" && u.Path != "/" {
		return "", invalid("Địa chỉ máy chủ chỉ gồm tên máy chủ, không có đường dẫn phía sau.")
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", invalid("Cổng của máy chủ phải từ 1 đến 65535.")
		}
		port = strconv.Itoa(n)
	}
	if u.Scheme == "https" && port == "443" || u.Scheme == "http" && port == "80" {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]" // IPv6
	}
	if port != "" {
		host += ":" + port
	}
	return u.Scheme + "://" + host, nil
}
