package bridge

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	pictureID   = "0198c0de-0000-7000-8000-0000000000aa"
	picturePath = "/v1/product-images/" + pictureID
	picture     = "\xff\xd8\xff\xe0 ảnh \xff\xd9"
	putPath     = "/v1/products/0198c0de-0000-7000-8000-0000000000bb/image"
)

// pictures trả về server có ảnh và bridge đã đăng nhập.
func pictures(t *testing.T) (*server, *Bridge) {
	t.Helper()
	s := newServer(t)
	s.handle = answer("image/jpeg", 200, picture)
	b := newBridge(t, s.URL, &secrets{})
	login(t, b, "lan")
	return s, b
}

func answer(contentType string, status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func TestImageKeptOnThisMachine(t *testing.T) {
	s, b := pictures(t)
	for range 3 {
		w := send(t, b, "GET", picturePath, "")
		b.wait.Wait() // Ảnh được ghi xuống đĩa sau khi trang đã nhận.
		if w.Code != 200 || w.Body.String() != picture || w.Header().Get("Content-Type") != "image/jpeg" ||
			w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("ảnh = %d %q %v", w.Code, w.Body, w.Header())
		}
	}
	if got, _ := s.requests(picturePath); len(got) != 1 {
		t.Errorf("server nhận %d yêu cầu, cần 1", len(got))
	}
	s.Close()
	if w := send(t, b, "GET", picturePath, ""); w.Code != 200 || w.Body.String() != picture {
		t.Errorf("mất mạng: %d %q", w.Code, w.Body)
	}
	// Ảnh có sẵn không nói gì về mạng.
	b.setOnline(false)
	if send(t, b, "GET", picturePath, ""); b.current().Online {
		t.Error("đọc ảnh trên máy làm app tưởng là có mạng")
	}
	if w := send(t, b, "GET", strings.Replace(picturePath, "aa", "ab", 1), ""); w.Code != http.StatusGatewayTimeout || code(t, w) != CodeOffline {
		t.Errorf("ảnh chưa có, mất mạng: %d", w.Code)
	}
}

// Ảnh trên máy vẫn cần phiên và quyền như mọi API.
func TestImageNeedsSession(t *testing.T) {
	s, b := pictures(t)
	send(t, b, "GET", picturePath, "")
	b.wait.Wait()
	if w := sendAs(t, b, 99, "GET", picturePath, ""); w.Code != http.StatusConflict {
		t.Errorf("lượt cũ: %d", w.Code)
	}
	s.set(func() { s.perms = ""; s.handle = answer("application/json", 403, denied) })
	login(t, b, "hoa")
	if w := send(t, b, "GET", picturePath, ""); w.Code != http.StatusForbidden {
		t.Errorf("không có quyền: %d", w.Code)
	}
	b.Session.Logout()
	if w := send(t, b, "GET", picturePath, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("đã đăng xuất: %d", w.Code)
	}
	b.wait.Wait()
}

func TestOnlyJPEGFromImagePath(t *testing.T) {
	s, b := pictures(t)
	token := b.token
	for name, c := range map[string]struct {
		handle http.HandlerFunc
		status int
	}{
		"trang HTML":        {answer("text/html", 200, "<html>"), 502},
		"HTML giả ảnh":      {answer("image/jpeg", 200, "<html>"), 502},
		"SVG":               {answer("image/svg+xml", 200, "<svg/>"), 502},
		"JSON":              {answer("application/json", 200, "{}"), 502},
		"ảnh nhưng ghi sai": {answer("text/html", 200, picture), 502},
		"ảnh cụt":           {answer("image/jpeg", 200, picture[:8]), 502},
		"quá lớn":           {answer("image/jpeg", 200, picture[:4]+strings.Repeat("x", maxImageSize)+picture[4:]), 502},
		"có token":          {answer("image/jpeg", 200, picture[:4]+token+picture[4:]), 502},
		"không còn ảnh":     {answer("application/json", 404, `{"code":"not_found","message":"Không tìm thấy ảnh"}`), 404},
	} {
		s.set(func() { s.handle = c.handle })
		w := send(t, b, "GET", picturePath, "")
		b.wait.Wait()
		if w.Code != c.status || code(t, w) == "" || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Errorf("%s: %d %q", name, w.Code, w.Body)
		}
	}
	// Chỉ đúng đường dẫn đọc ảnh được trả về thứ không phải JSON.
	s.set(func() { s.handle = answer("image/jpeg", 200, picture) })
	for _, path := range []string{"/v1/menu", "/v1/product-images", picturePath + "/x", "/v1/product-images/x"} {
		if w := send(t, b, "GET", path, ""); w.Code != http.StatusBadGateway {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if w := send(t, b, "POST", picturePath, ""); w.Code != http.StatusBadGateway {
		t.Errorf("POST: %d", w.Code)
	}
}

func TestUploadLimit(t *testing.T) {
	s, b := pictures(t)
	s.set(func() { s.handle = nil })
	photo := "\xff\xd8\x00\xfe" + strings.Repeat("\x80", maxUploadSize-4)
	if w := send(t, b, "PUT", putPath+"?version=3", photo, "Content-Type", "image/jpeg"); w.Code != 200 {
		t.Fatalf("ảnh 10 MB: %d %s", w.Code, w.Body)
	}
	got, bodies := s.requests(putPath)
	if len(got) != 1 || bodies[0] != photo || got[0].Header.Get("Content-Type") != "image/jpeg" || got[0].URL.RawQuery != "version=3" {
		t.Errorf("server nhận %d yêu cầu, nội dung đúng: %t", len(got), len(bodies) == 1 && bodies[0] == photo)
	}
	w := send(t, b, "PUT", putPath, photo+"x")
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "10 MB") {
		t.Errorf("quá 10 MB: %d %s", w.Code, w.Body)
	}
	for _, c := range [][2]string{{"POST", putPath}, {"PUT", "/v1/products/x"}, {"PUT", putPath + "/x"}} {
		if w := send(t, b, c[0], c[1], photo); w.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s %s: %d", c[0], c[1], w.Code)
		}
	}
}

func TestDamagedImageFetchedAgain(t *testing.T) {
	s, b := pictures(t)
	file := filepath.Join(b.images.dir, pictureID+".jpg")
	for i, content := range []string{"", picture[:6], strings.Repeat("\x00", 20)} {
		if err := errors.Join(os.MkdirAll(b.images.dir, 0o700), os.WriteFile(file, []byte(content), 0o600)); err != nil {
			t.Fatal(err)
		}
		if w := send(t, b, "GET", picturePath, ""); w.Body.String() != picture {
			t.Errorf("file hỏng %d: %q", i, w.Body)
		}
		b.wait.Wait()
		if got, _ := s.requests(picturePath); len(got) != i+1 {
			t.Errorf("file hỏng %d: server nhận %d yêu cầu", i, len(got))
		}
	}
}

func TestImageCacheCleansItself(t *testing.T) {
	c := imageCache{dir: filepath.Join(t.TempDir(), "images"), limit: 100}
	content := []byte(picture + strings.Repeat(" ", 28-len(picture)) + "\xff\xd9") // 30 byte
	name := func(i int) string { return strings.Replace(pictureID, "aa", "a"+strconv.Itoa(i), 1) }
	old := time.Now().Add(-time.Hour)
	for i := range 3 {
		c.store(name(i), content)
		if err := os.Chtimes(c.path(name(i)), old, old.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(c.dir, ".tmp-1"), content, 0o600); err != nil {
		t.Fatal(err)
	}
	if c.load(name(0)) == nil { // Vừa được xem nên phải được giữ.
		t.Fatal("mất ảnh")
	}
	c.store(name(3), content)
	var left []string
	files, err := os.ReadDir(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		left = append(left, f.Name())
	}
	if want := []string{name(0) + ".jpg", name(3) + ".jpg"}; strings.Join(left, " ") != strings.Join(want, " ") {
		t.Errorf("còn %v, cần %v", left, want)
	}
}
