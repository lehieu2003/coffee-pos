package httpapi_test

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lehieu2003/coffee-pos/server/internal/events"
	"github.com/lehieu2003/coffee-pos/server/internal/httpapi"
)

func jpegPhoto(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 60, 40)), nil); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func (s server) addProduct(t *testing.T, token string) httpapi.Product {
	t.Helper()
	category := decode[httpapi.Category](t, s.call(t, token, "POST", "/v1/categories",
		object{"name": "Trà", "position": 0, "active": true}), http.StatusCreated)
	return decode[httpapi.Product](t, s.call(t, token, "POST", "/v1/products", object{
		"category_id": category.Id, "name": "Trà đào", "description": "", "position": 0, "active": true,
		"variants":           []any{object{"name": "M", "price": 1, "position": 0, "active": true}},
		"modifier_group_ids": []any{},
	}), http.StatusCreated)
}

func TestProductImageOverHTTP(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	cashier := s.session(t, s.addUser(t, "thungan", "cashier"))
	product := s.addProduct(t, manager)
	path := func(version int) string { return fmt.Sprintf("/v1/products/%s/image?version=%d", product.Id, version) }
	upload := func(token, path, body string) response {
		return s.do(t, request{method: "PUT", path: path, token: token, body: body, contentType: "image/jpeg"})
	}

	changed := decode[httpapi.Product](t, upload(manager, path(1), jpegPhoto(t)), http.StatusOK)
	if changed.Version != 2 || changed.ImageId == nil {
		t.Fatalf("món sau khi thêm ảnh: %+v", changed)
	}
	menu := s.do(t, request{method: "GET", path: "/v1/menu", token: cashier}).want(t, http.StatusOK)
	if !bytes.Contains(menu.body, []byte(`"image_id":"`+changed.ImageId.String()+`"`)) {
		t.Errorf("menu = %s", menu.body)
	}

	picture := "/v1/product-images/" + changed.ImageId.String()
	got := s.do(t, request{method: "GET", path: picture, token: cashier}).want(t, http.StatusOK)
	if m, err := jpeg.DecodeConfig(bytes.NewReader(got.body)); err != nil || m.Width != 60 || got.Header.Get("Content-Type") != "image/jpeg" ||
		got.Header.Get("Content-Length") != fmt.Sprint(len(got.body)) {
		t.Errorf("ảnh: %+v %v %v", m, err, got.Header)
	}

	upload(manager, path(1), jpegPhoto(t)).wantError(t, http.StatusConflict, "version_conflict", "")
	upload(manager, path(2), "GIF89a").wantError(t, http.StatusBadRequest, "invalid_request", "image")
	upload(manager, path(2), "").wantError(t, http.StatusBadRequest, "invalid_request", "image")
	upload(manager, strings.TrimSuffix(path(2), "?version=2"), jpegPhoto(t)).wantError(t, http.StatusBadRequest, "invalid_request", "version")
	upload(cashier, path(2), jpegPhoto(t)).wantError(t, http.StatusForbidden, "forbidden", "")
	upload("", path(2), jpegPhoto(t)).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	s.do(t, request{method: "DELETE", path: path(2), token: cashier}).wantError(t, http.StatusForbidden, "forbidden", "")
	s.do(t, request{method: "GET", path: picture}).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	s.do(t, request{method: "GET", path: "/v1/product-images/" + uuid.NewString(), token: cashier}).
		wantError(t, http.StatusNotFound, "not_found", "")

	bare := decode[httpapi.Product](t, s.do(t, request{method: "DELETE", path: path(2), token: manager}), http.StatusOK)
	if bare.Version != 3 || bare.ImageId != nil {
		t.Errorf("món sau khi bỏ ảnh: %+v", bare)
	}
	s.do(t, request{method: "GET", path: picture, token: cashier}).wantError(t, http.StatusNotFound, "not_found", "")
}

// Chỉ API tải ảnh lên nhận tới 10 MB; mọi API khác giữ giới hạn 1 MB.
func TestOnlyImagesMayBeLarge(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "quanly", "manager"))
	product := s.addProduct(t, token)
	path := fmt.Sprintf("/v1/products/%s/image?version=1", product.Id)
	// Phần thừa sau ảnh không được đọc, nhưng vẫn tính vào độ lớn của file.
	photo := jpegPhoto(t)
	full := photo + strings.Repeat("x", 10<<20-len(photo))
	res := s.do(t, request{method: "PUT", path: path, token: token, body: full + "x", contentType: "image/jpeg"})
	res.wantError(t, http.StatusRequestEntityTooLarge, "payload_too_large", "image")
	if !strings.Contains(string(res.body), "10 MB") {
		t.Errorf("thông báo = %s", res.body)
	}
	s.do(t, request{method: "PUT", path: path, token: token, body: full, contentType: "image/jpeg"}).want(t, http.StatusOK)

	s.do(t, request{method: "POST", path: "/v1/categories", token: token, body: strings.Repeat(" ", 1<<20) + "{}"}).
		wantError(t, http.StatusRequestEntityTooLarge, "payload_too_large", "")
}

func TestImageWritesAnnounceMenu(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "quanly", "manager"))
	product := s.addProduct(t, token)
	stream := s.listen(t)
	for _, c := range []struct {
		method  string
		version int
		body    string
		status  int
		topics  []string
	}{
		{"PUT", 1, jpegPhoto(t), http.StatusOK, []string{events.Menu}},
		{"PUT", 1, jpegPhoto(t), http.StatusConflict, nil},
		{"PUT", 2, "hỏng", http.StatusBadRequest, nil},
		{"DELETE", 2, "", http.StatusOK, []string{events.Menu}},
		{"DELETE", 3, "", http.StatusOK, nil}, // Không còn gì để bỏ.
	} {
		path := fmt.Sprintf("/v1/products/%s/image?version=%d", product.Id, c.version)
		s.do(t, request{method: c.method, path: path, token: token, body: c.body, contentType: "image/jpeg"}).want(t, c.status)
		if got := s.announced(t, stream, events.Shifts); !slices.Equal(got, c.topics) {
			t.Errorf("%s version %d: báo %v, cần %v", c.method, c.version, got, c.topics)
		}
	}
}
