//go:build e2e

// Package e2e nghiệm thu app thật với server thật: view của main qua ui.NewTester, backend.New, và image build từ
// server/Dockerfile chạy sau Caddy cùng PostgreSQL. Cần Docker. Chạy bằng make e2e.
package e2e

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

// Mật khẩu của các tài khoản thử. Không cái nào được xuất hiện trong log hay nhật ký.
const (
	ownerPassword   = "mat-khau-chu-quan"  //nolint:gosec // Mật khẩu giả.
	baristaPassword = "mat-khau-pha-che"   //nolint:gosec // Mật khẩu giả.
	deputyPassword  = "mat-khau-quan-ly-2" //nolint:gosec // Mật khẩu giả.
	wrongPassword   = "mat-khau-go-sai"    //nolint:gosec // Mật khẩu giả.
)

const product = "Bạc xỉu"

// entry là một dòng nhật ký, rút gọn còn những gì test đối chiếu.
type entry struct {
	Actor, Action, Before, After string
}

// TestFoundation đi hết bước 1 như ở quán. Các phần nối tiếp nhau, nên một phần lỗi thì dừng.
func TestFoundation(t *testing.T) {
	s := newStack(t)
	s.createManager(t, "chuquan", "Chủ Quán", ownerPassword)
	step := func(name string, run func(*testing.T)) {
		t.Helper()
		if !t.Run(name, run) {
			t.FailNow()
		}
	}

	owner := open(t, "chủ quán", s.url, &secrets{})
	barista := open(t, "pha chế", s.url, &secrets{})
	deputy := open(t, "quản lý 2", s.url, &secrets{})

	step("quản lý đăng nhập", func(t *testing.T) {
		owner.login(t, "chuquan", wrongPassword)
		owner.waitText(t, "Tên đăng nhập hoặc mật khẩu không đúng")
		owner.fill(t, "Mật khẩu", ownerPassword)
		owner.button(t, "Đăng nhập")
		owner.waitText(t, "Chủ Quán", "Quản lý", "Đã kết nối", "Chưa có danh mục")
	})

	step("quản lý tạo món", func(t *testing.T) {
		owner.button(t, "Thêm danh mục")
		owner.fill(t, "Tên danh mục", "Cà phê")
		owner.button(t, "Lưu")
		owner.waitText(t, "Chưa có món")
		owner.button(t, "Thêm món")
		owner.fill(t, "Tên món", product)
		uitest.Choose(t, owner.tt, "Danh mục", "Cà phê")
		owner.fill(t, "Tên size 1", "M")
		owner.fill(t, "Giá size 1", "35.000")
		owner.button(t, "Thêm size")
		owner.fill(t, "Tên size 2", "L")
		owner.fill(t, "Giá size 2", "45000")
		owner.button(t, "Lưu")
		owner.waitFor(t, "món trong bảng", func() bool { return owner.has(ui.RoleRow, product) && !owner.has(ui.RoleButton, "Lưu") })
		owner.waitText(t, "Từ 35.000đ")
		if got := prices(t, s); !slices.Equal(got, []int64{35000, 45000}) {
			t.Errorf("giá trong database là %v", got)
		}
		owner.shot(t, "menu-quan-ly")
	})

	step("quản lý tạo nhân viên", func(t *testing.T) {
		owner.button(t, "Nhân viên")
		owner.addStaff(t, "Lan", "lan", baristaPassword, "Pha chế")
		owner.addStaff(t, "Hoa", "hoa", deputyPassword, "Quản lý")
		owner.shot(t, "nhan-vien")
	})

	step("barista chỉ đổi được hết hàng", func(t *testing.T) {
		barista.login(t, "lan", baristaPassword)
		barista.waitFor(t, "menu", func() bool { return barista.has(ui.RoleRow, product) })
		for _, name := range []string{"Nhân viên", "Thêm món", "Thêm danh mục", "Lưu"} {
			if barista.has(ui.RoleButton, name) {
				t.Errorf("barista thấy nút %q", name)
			}
		}
		barista.click(t, ui.RoleRow, product)
		if barista.has(ui.RoleTextField, "Tên món") || barista.has(ui.RoleTextField, "Giá size 1") {
			t.Error("barista mở được form sửa món")
		}
		barista.click(t, ui.RoleSwitch, "Hết hàng: "+product)
		barista.waitFor(t, "server ghi hết hàng", func() bool { return soldOut(t, s) })
		barista.waitFor(t, "nhãn hết hàng", func() bool { return barista.soldOut(product) && barista.tt.HasExactText("Hết hàng") })
		barista.shot(t, "menu-pha-che")

		owner.button(t, "Menu")
		owner.waitFor(t, "quản lý thấy món hết hàng", func() bool { return owner.soldOut(product) })
	})

	step("API từ chối barista", func(t *testing.T) { refuseBarista(t, s, barista) })

	step("quản lý đổi giá", func(t *testing.T) {
		owner.click(t, ui.RoleRow, product)
		owner.fill(t, "Giá size 1", "39.000")
		owner.button(t, "Lưu")
		owner.waitText(t, "Từ 39.000đ")
		if got := prices(t, s); !slices.Equal(got, []int64{39000, 45000}) {
			t.Errorf("giá trong database là %v", got)
		}
	})

	step("tắt rồi bật lại server", func(t *testing.T) {
		before := snapshot(t, s)
		s.down(t)
		barista.click(t, ui.RoleSwitch, "Hết hàng: "+product)
		barista.waitText(t, "Chưa đổi được "+product, "Mất kết nối")
		if !barista.soldOut(product) {
			t.Error("công tắc giữ trạng thái mà server chưa nhận")
		}
		owner.waitText(t, "Mất kết nối")
		barista.shot(t, "mat-ket-noi")

		s.up(t)
		// Không ai bấm gì và không ai phải đăng nhập lại.
		for _, w := range []*window{owner, barista} {
			w.waitFor(t, "tự kết nối lại", func() bool {
				return w.tt.HasText("Đã kết nối") && !w.tt.HasText("Mất kết nối") && !w.tt.HasText("có thể đã cũ")
			})
		}
		if after := snapshot(t, s); after != before {
			t.Errorf("dữ liệu đổi sau khi khởi động lại\ntrước: %s\nsau:   %s", before, after)
		}
		// Mở lại app trên máy của quản lý thì vào thẳng, không hỏi mật khẩu.
		again := open(t, "chủ quán mở lại app", s.url, owner.secrets)
		again.waitFor(t, "menu cũ", func() bool { return again.has(ui.RoleRow, product) && again.soldOut(product) })
		barista.click(t, ui.RoleSwitch, "Hết hàng: "+product)
		barista.waitFor(t, "server ghi còn hàng", func() bool { return !soldOut(t, s) })
	})

	step("thu hồi vai trò khi màn đang mở", func(t *testing.T) {
		deputy.login(t, "hoa", deputyPassword)
		deputy.button(t, "Nhân viên")
		deputy.click(t, ui.RoleRow, "Lan")
		deputy.fill(t, "Tên hiển thị", "Lan Đổi Trộm")

		owner.button(t, "Nhân viên")
		owner.click(t, ui.RoleRow, "Hoa")
		owner.click(t, ui.RoleCheckBox, "Thu ngân")
		owner.click(t, ui.RoleCheckBox, "Quản lý")
		owner.button(t, "Lưu")
		owner.waitText(t, "Đã lưu Hoa")

		deputy.button(t, "Lưu")
		deputy.waitText(t, "Bạn không còn quyền làm việc vừa gửi")
		deputy.waitFor(t, "màn Nhân viên đóng", func() bool {
			return !deputy.has(ui.RoleButton, "Nhân viên") && !deputy.has(ui.RoleTextField, "Tên hiển thị") && deputy.has(ui.RoleRow, product)
		})
		if deputy.has(ui.RoleButton, "Thêm món") {
			t.Error("thu ngân còn thấy nút Thêm món")
		}
		deputy.shot(t, "mat-quyen")
		var name string
		s.query(t, "SELECT to_json(display_name) FROM users WHERE username = 'lan'", &name)
		if name != "Lan" {
			t.Errorf("người vừa mất quyền vẫn đổi được tên thành %q", name)
		}
	})

	step("khóa tài khoản đang dùng", func(t *testing.T) {
		owner.click(t, ui.RoleRow, "Lan")
		owner.button(t, "Khóa tài khoản")
		owner.waitText(t, "Khóa tài khoản Lan (lan)?")
		owner.shot(t, "hoi-khoa")
		owner.button(t, "Khóa tài khoản")
		owner.waitText(t, "Đã khóa tài khoản Lan")

		barista.click(t, ui.RoleSwitch, "Hết hàng: "+product)
		barista.waitText(t, "Phiên đăng nhập đã hết hạn")
		barista.shot(t, "het-phien")
		barista.fill(t, "Mật khẩu", baristaPassword)
		barista.button(t, "Đăng nhập")
		barista.waitText(t, "Tên đăng nhập hoặc mật khẩu không đúng")
		barista.button(t, "Đăng xuất")
		barista.waitFor(t, "màn đăng nhập", func() bool { return barista.tt.HasText("Coffee POS") && !barista.tt.HasText(product) })
		if soldOut(t, s) {
			t.Error("người đã bị khóa vẫn đổi được món")
		}
	})

	step("nhật ký", func(t *testing.T) { checkAudit(t, s) })

	step("log không có bí mật", func(t *testing.T) {
		logs := s.logs()
		if !strings.Contains(logs, `"path":"/v1/auth/login"`) {
			t.Fatalf("log không có yêu cầu đăng nhập nào:\n%s", logs)
		}
		private := []string{ownerPassword, baristaPassword, deputyPassword, wrongPassword}
		for _, w := range []*window{owner, deputy} {
			private = append(private, w.token(t))
		}
		for _, text := range private {
			if strings.Contains(logs, text) {
				t.Errorf("log của server có %q", text)
			}
		}
	})
}

// addStaff thêm một nhân viên có một vai trò ở màn Nhân viên.
func (w *window) addStaff(t *testing.T, name, username, password, role string) {
	t.Helper()
	w.button(t, "Thêm nhân viên")
	w.fill(t, "Tên hiển thị", name)
	w.fill(t, "Tên đăng nhập", username)
	w.fill(t, "Mật khẩu", password)
	w.click(t, ui.RoleCheckBox, role)
	w.button(t, "Lưu")
	w.waitFor(t, name+" trong bảng", func() bool { return w.has(ui.RoleRow, name) && !w.has(ui.RoleButton, "Lưu") })
}

// token là token phiên mà app đã cất trong kho khóa.
func (w *window) token(t *testing.T) string {
	t.Helper()
	var token string
	w.secrets.values.Range(func(_, v any) bool { token = v.(string); return true })
	if token == "" {
		t.Fatalf("%s: kho khóa không có token", w.name)
	}
	return token
}

// refuseBarista gọi thẳng API bằng token của barista, như một người bỏ qua giao diện.
func refuseBarista(t *testing.T, s *stack, barista *window) {
	api, err := client.NewClient(s.url)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		ID, Category, Staff client.ID
		Version             int64
	}
	s.query(t, `SELECT json_build_object('ID', p.id, 'Category', category_id, 'Version', version,
		'Staff', (SELECT id FROM users WHERE username = 'lan')) FROM products p`, &p)
	token := barista.token(t)
	auth := func(_ context.Context, r *http.Request) error {
		r.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
	before := snapshot(t, s)
	ctx := t.Context()
	for name, call := range map[string]func() (*http.Response, error){
		"đổi giá": func() (*http.Response, error) {
			return api.UpdateProduct(ctx, p.ID, client.ProductUpdate{
				Name: product, CategoryId: p.Category, Active: true, Version: p.Version, ModifierGroupIds: []client.ID{},
				Variants: []client.VariantUpdate{{Name: "M", Price: 1000, Active: true}},
			}, auth)
		},
		"thêm món": func() (*http.Response, error) {
			return api.CreateProduct(ctx, client.ProductCreate{
				Name: "Món lạ", CategoryId: p.Category, Active: true, ModifierGroupIds: []client.ID{},
				Variants: []client.VariantCreate{{Name: "M", Price: 1000, Active: true}},
			}, auth)
		},
		"xem nhân viên": func() (*http.Response, error) { return api.ListStaff(ctx, auth) },
		"tự lên quản lý": func() (*http.Response, error) {
			return api.UpdateStaff(ctx, p.Staff, client.StaffUpdate{Roles: &[]client.Role{client.RoleManager}}, auth)
		},
	} {
		resp, err := call()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		var e client.Error
		if err != nil || json.Unmarshal(body, &e) != nil || resp.StatusCode != http.StatusForbidden || e.Code != client.ErrorCodeForbidden {
			t.Errorf("%s: trả %d %s, muốn 403 forbidden", name, resp.StatusCode, body)
		}
	}
	if after := snapshot(t, s); after != before {
		t.Errorf("yêu cầu bị từ chối vẫn đổi dữ liệu\ntrước: %s\nsau:   %s", before, after)
	}
}

func prices(t *testing.T, s *stack) (out []int64) {
	t.Helper()
	s.query(t, "SELECT json_agg(price ORDER BY position) FROM product_variants WHERE active", &out)
	return out
}

func soldOut(t *testing.T, s *stack) (out bool) {
	t.Helper()
	s.query(t, "SELECT to_json(sold_out) FROM products", &out)
	return out
}

// snapshot là toàn bộ nhân viên, vai trò, menu và nhật ký trong database.
func snapshot(t *testing.T, s *stack) string {
	t.Helper()
	var out json.RawMessage
	s.query(t, `SELECT json_build_object(
		'users', (SELECT json_agg(x ORDER BY id) FROM users x),
		'roles', (SELECT json_agg(x ORDER BY user_id, role) FROM user_roles x),
		'categories', (SELECT json_agg(x ORDER BY id) FROM categories x),
		'products', (SELECT json_agg(x ORDER BY id) FROM products x),
		'variants', (SELECT json_agg(x ORDER BY id) FROM product_variants x),
		'audit', (SELECT json_agg(x ORDER BY id) FROM audit_logs x))`, &out)
	return string(out)
}

// checkAudit đối chiếu cả nhật ký, nên việc bị từ chối hoặc chưa gửi được mà có dòng nhật ký cũng là lỗi.
func checkAudit(t *testing.T, s *stack) {
	var got []entry
	s.query(t, `SELECT json_agg(json_build_object('Actor', coalesce(u.username, 'lệnh trên server'), 'Action', a.action,
		'Before', CASE a.action
			WHEN 'product.update' THEN a.before #>> '{variants,0,price}'
			WHEN 'product.availability' THEN a.before ->> 'sold_out'
			WHEN 'staff.update' THEN concat_ws(' ', a.before ->> 'username', a.before ->> 'roles', a.before ->> 'active') END,
		'After', CASE a.action
			WHEN 'product.update' THEN a.after #>> '{variants,0,price}'
			WHEN 'product.availability' THEN a.after ->> 'sold_out'
			WHEN 'staff.update' THEN concat_ws(' ', a.after ->> 'username', a.after ->> 'roles', a.after ->> 'active')
			WHEN 'staff.create' THEN concat_ws(' ', a.after ->> 'username', a.after ->> 'roles')
			ELSE a.after ->> 'name' END) ORDER BY a.created_at, a.id)
		FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_id`, &got)
	want := []entry{
		{"lệnh trên server", "staff.create", "", `chuquan ["manager"]`},
		{"chuquan", "category.create", "", "Cà phê"},
		{"chuquan", "product.create", "", product},
		{"chuquan", "staff.create", "", `lan ["barista"]`},
		{"chuquan", "staff.create", "", `hoa ["manager"]`},
		{"lan", "product.availability", "false", "true"},
		{"chuquan", "product.update", "35000", "39000"},
		{"lan", "product.availability", "true", "false"},
		{"chuquan", "staff.update", `hoa ["manager"] true`, `hoa ["cashier"] true`},
		{"chuquan", "staff.update", `lan ["barista"] true`, `lan ["barista"] false`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nhật ký có\n%q\nmuốn\n%q", got, want)
	}

	var text string
	s.query(t, "SELECT to_json(string_agg(a::text, ' ')) FROM audit_logs a", &text)
	for _, private := range []string{ownerPassword, baristaPassword, deputyPassword, "argon2", "password"} {
		if strings.Contains(text, private) {
			t.Errorf("nhật ký có %q", private)
		}
	}
	var missing int
	s.query(t, "SELECT count(*) FROM audit_logs WHERE actor_id IS NOT NULL AND request_id IS NULL", &missing)
	if missing > 0 {
		t.Errorf("%d dòng nhật ký không có mã yêu cầu", missing)
	}
	for _, sql := range []string{"DELETE FROM audit_logs", "UPDATE audit_logs SET action = 'x'"} {
		if out, err := s.docker(commandTimeout, "", "compose", "exec", "-T", "postgres", "psql", "-U", "coffee", "-c", sql); err == nil {
			t.Errorf("%s chạy được: %s", sql, out)
		}
	}
}
