package httpapi_test

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

func settingsBody(changes object) object {
	body := object{
		"shop_name": "Quán Mây", "address": "1 Đường A", "phone": "028 1234 5678", "receipt_footer": "Cảm ơn\nHẹn gặp lại",
		"public_url": "https://hoadon.example.com", "version": 1,
	}
	maps.Copy(body, changes)
	return body
}

func TestSettingsOverHTTP(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	cashier := s.session(t, s.addUser(t, "thungan", "cashier"))
	get := request{method: "GET", path: "/v1/settings", token: cashier}

	want := httpapi.Settings{ShopName: "Coffee POS", Version: 1, TransferMode: "off"}
	if got := decode[httpapi.Settings](t, s.do(t, get), http.StatusOK); got != want {
		t.Errorf("lúc mới cài = %+v", got)
	}

	// transfer_mode chỉ đọc, gửi lên cũng không đổi.
	body := settingsBody(object{"shop_name": " \ufeff" + norm.NFD.String("Quán Mây") + "\u200b ", "transfer_mode": "demo"})
	want = httpapi.Settings{
		ShopName: norm.NFC.String("Quán Mây"), Address: "1 Đường A", Phone: "028 1234 5678", ReceiptFooter: "Cảm ơn\nHẹn gặp lại",
		PublicUrl: "https://hoadon.example.com", Version: 2, TransferMode: "off",
	}
	if got := decode[httpapi.Settings](t, s.call(t, manager, "PUT", "/v1/settings", body), http.StatusOK); got != want {
		t.Errorf("sau khi sửa = %+v", got)
	}
	if got := decode[httpapi.Settings](t, s.do(t, get), http.StatusOK); got != want {
		t.Errorf("thu ngân đọc được = %+v", got)
	}

	s.call(t, manager, "PUT", "/v1/settings", body).wantError(t, http.StatusConflict, "version_conflict", "")
	s.call(t, cashier, "PUT", "/v1/settings", settingsBody(object{"version": 2})).wantError(t, http.StatusForbidden, "forbidden", "")
	if n := s.queryInt(t, "SELECT count(*) FROM audit_logs WHERE action = 'settings.update'"); n != 1 {
		t.Errorf("có %d dòng nhật ký, cần 1", n)
	}
}

func TestSettingsValidation(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	for name, tt := range map[string]struct {
		field, value string
	}{
		"tên trắng":         {"shop_name", " \u200b\t"},
		"tên xuống dòng":    {"shop_name", "Quán\nMây"},
		"tên quá dài":       {"shop_name", strings.Repeat("ớ", 101)},
		"điện thoại chữ":    {"phone", "gọi Lan"},
		"chân quá dài":      {"receipt_footer", strings.Repeat("ớ", 301)},
		"URL có / ở cuối":   {"public_url", "https://hoadon.example.com/"},
		"URL có đường dẫn":  {"public_url", "https://hoadon.example.com/r"},
		"URL http":          {"public_url", "http://hoadon.example.com"},
		"URL toàn chấm":     {"public_url", "https://."},
		"URL toàn gạch":     {"public_url", "https://-"},
		"URL cổng 0":        {"public_url", "https://hoadon.example.com:0"},
		"địa chỉ 2 dòng":    {"address", "1 Đường A\nQuận 1"},
		"địa chỉ có tab":    {"address", "1\tĐường A"},
		"địa chỉ đổi hướng": {"address", "1 Đường \u202eA"},
		"địa chỉ quá dài":   {"address", strings.Repeat("ớ", 201)},
		"chân đổi hướng":    {"receipt_footer", "Cảm ơn \u2067quý khách"},
		"chân có dấu RLM":   {"receipt_footer", "Cảm ơn\u200f"},
		"chân có ESC":       {"receipt_footer", "Cảm ơn\x1b@"},
		"chân có CR":        {"receipt_footer", "Cảm\rơn"},
	} {
		t.Run(name, func(t *testing.T) {
			res := s.call(t, manager, "PUT", "/v1/settings", settingsBody(object{tt.field: tt.value}))
			res.wantError(t, http.StatusBadRequest, "invalid_request", tt.field)
			// Dấu / ở cuối trông vẫn đúng, nên lỗi phải nói rõ dạng cần nhập.
			if message := res.error(t).Message; tt.field == "public_url" && !strings.Contains(message, "không có dấu / ở cuối") {
				t.Errorf("thông báo = %q", message)
			}
		})
	}
	s.call(t, manager, "PUT", "/v1/settings",
		settingsBody(object{"address": "", "phone": "", "receipt_footer": "", "public_url": ""})).want(t, http.StatusOK)
}

func TestSettingsTextNormalized(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	got := decode[httpapi.Settings](t, s.call(t, manager, "PUT", "/v1/settings", settingsBody(object{
		// Khoảng trắng hai đầu không tính vào độ dài.
		"address":        " \n" + strings.Repeat("ớ", 200) + "\t ",
		"receipt_footer": "\r\n " + norm.NFD.String("Cảm ơn") + "\u200b\r\n\r\nHẹn gặp lại ❤\ufe0f \n",
	})), http.StatusOK)
	if got.Address != strings.Repeat("ớ", 200) || got.ReceiptFooter != norm.NFC.String("Cảm ơn")+"\n\nHẹn gặp lại ❤\ufe0f" {
		t.Errorf("đã lưu địa chỉ %q, chân hóa đơn %q", got.Address, got.ReceiptFooter)
	}
	got = decode[httpapi.Settings](t, s.call(t, manager, "PUT", "/v1/settings",
		settingsBody(object{"address": "  ", "receipt_footer": "\n", "version": 2})), http.StatusOK)
	if got.Address != "" || got.ReceiptFooter != "" {
		t.Errorf("chỉ có khoảng trắng mà lưu thành %q, %q", got.Address, got.ReceiptFooter)
	}
}
