package staff

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/login"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/shell"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

// signIn mở cả app, từ hộp đăng nhập đến màn nhân viên.
func signIn(t *testing.T, f *backend.Fake) *ui.Tester {
	t.Helper()
	return uitest.New(t, func() {
		look.Theme(ui.Current())
		login.View(login.Options{API: f, Session: f.Session}, shell.View(f.Session, []shell.Screen{
			{ID: "staff", Title: "Nhân viên", Permission: string(client.PermissionStaffManage), View: View(f, f.Session)},
			{ID: "other", Title: "Màn khác", View: func() { ui.Text("Nội dung khác") }},
		}))()
	})
}

// waitCalls chờ op được gọi đúng n lần và mọi câu trả lời đã đến màn hình.
func waitCalls(t *testing.T, tt *ui.Tester, f *backend.Fake, op string, n int) {
	t.Helper()
	uitest.WaitFor(t, tt, fmt.Sprintf("%d lần %s", n, op), func() bool { return len(f.Calls(op)) >= n })
	settle(tt)
	if got := len(f.Calls(op)); got != n {
		t.Fatalf("%s được gọi %d lần, muốn %d", op, got, n)
	}
}

// settle cho các goroutine đang chạy kịp trả lời, không đẩy đồng hồ của tt.
func settle(tt *ui.Tester) {
	for range 20 {
		time.Sleep(time.Millisecond)
		if tt.FrameRequested() {
			tt.Frame()
		}
	}
}

// openRow mở khung sửa của name và chờ lần tải lại đi kèm.
func openRow(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	uitest.Click(t, tt, name)
	settle(tt)
}

func checked(tt *ui.Tester, role string) bool {
	a, _ := tt.AccessByRole(ui.RoleCheckBox, role)
	return a.Checked
}

func lastUpdate(t *testing.T, f *backend.Fake) client.StaffUpdate {
	t.Helper()
	calls := f.Calls("UpdateStaff")
	if len(calls) == 0 {
		t.Fatal("chưa gửi UpdateStaff")
	}
	return calls[len(calls)-1].Body.(client.StaffUpdate)
}

// C1: rời màn thì lần tự tải lại đã hẹn phải bị hủy, nếu không mỗi lần mở lại thêm một nhịp gọi.
func TestRetryStopsWithScreen(t *testing.T) {
	broken := &backend.Error{Code: "unavailable", Message: "Máy chủ bận"}
	quiet := func(t *testing.T, f *backend.Fake, tt *ui.Tester) {
		t.Helper()
		settle(tt)
		before := len(f.Calls("ListStaff"))
		for range 3 {
			tt.Advance(retryDelay)
			settle(tt)
		}
		if n := len(f.Calls("ListStaff")) - before; n != 0 {
			t.Errorf("màn đã đóng mà vẫn tải %d lần", n)
		}
	}
	t.Run("rời màn", func(t *testing.T) {
		f, _, _ := shop()
		f.Fail("ListStaff", broken)
		tt := show(t, f)
		uitest.WaitText(t, tt, "Máy chủ bận")
		uitest.Click(t, tt, "Màn khác")
		quiet(t, f, tt)
	})
	t.Run("đăng xuất", func(t *testing.T) {
		f, _, _ := shop()
		f.Fail("ListStaff", broken)
		tt := signIn(t, f)
		uitest.WaitText(t, tt, "Máy chủ bận")
		uitest.Click(t, tt, "Đăng xuất")
		uitest.WaitText(t, tt, "Đăng nhập")
		quiet(t, f, tt)
	})
	t.Run("người khác đăng nhập", func(t *testing.T) {
		f, _, _ := shop()
		f.Fail("ListStaff", broken)
		tt := signIn(t, f)
		uitest.WaitText(t, tt, "Máy chủ bận")
		if _, err := f.Login(t.Context(), "lan", phrase); err != nil {
			t.Fatal(err)
		}
		uitest.WaitText(t, tt, "Nội dung khác")
		quiet(t, f, tt)
	})
	t.Run("mở lại năm lần", func(t *testing.T) {
		f, _, _ := shop()
		f.Fail("ListStaff", broken)
		tt := show(t, f)
		for range 5 {
			uitest.WaitText(t, tt, "Máy chủ bận")
			uitest.Click(t, tt, "Màn khác")
			uitest.Click(t, tt, "Nhân viên")
		}
		uitest.WaitText(t, tt, "Máy chủ bận")
		settle(tt)
		before := len(f.Calls("ListStaff"))
		tt.Advance(retryDelay)
		settle(tt)
		if n := len(f.Calls("ListStaff")) - before; n != 1 {
			t.Errorf("một nhịp tải %d lần, muốn 1", n)
		}
	})
}

// C2: quản lý khác vừa thu hồi quyền quản lý của Lan. Thêm vai trò pha chế không được cấp lại quyền đó.
func TestRoleEditKeepsRevocation(t *testing.T) {
	f, _, lan := shop()
	f.SetRoles(lan.Id, client.RoleCashier, client.RoleManager)
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	f.SetRoles(lan.Id, client.RoleCashier)
	toggle(t, tt, "Pha chế")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã lưu Lan Anh")
	if got := lastUpdate(t, f); got.Roles == nil || !slices.Equal(*got.Roles, []client.Role{client.RoleCashier, client.RoleBarista}) || got.DisplayName != nil {
		t.Errorf("gửi %+v", got)
	}
	if !tt.HasText("Vai trò vừa được người khác đổi, nay là Thu ngân, Pha chế") {
		t.Errorf("không nói vai trò đã khác lúc mở form: %q", tt.Texts())
	}
}

// Không ai khác đụng đến vai trò thì không nói gì thêm.
func TestRoleEditAloneSaysNothingMore(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	toggle(t, tt, "Pha chế")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã lưu Lan Anh")
	if tt.HasText("người khác đổi") {
		t.Errorf("đang có %q", tt.Texts())
	}
}

func TestRoleEditNeedsFreshRead(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	toggle(t, tt, "Pha chế")
	f.Fail("ListStaff", backend.ErrOffline)
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Chưa lưu. Không kết nối được máy chủ")
	if n := len(f.Calls("UpdateStaff")); n != 0 {
		t.Errorf("đọc lỗi mà vẫn gửi %d lần", n)
	}
	if tt.HasText("Chưa rõ đã lưu") || !checked(tt, "Pha chế") {
		t.Errorf("đang có %q", tt.Texts())
	}
}

// Người khác đã làm đúng việc đó rồi thì không còn gì để gửi.
func TestRoleEditAlreadyDone(t *testing.T) {
	f, _, lan := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	toggle(t, tt, "Pha chế")
	f.SetRoles(lan.Id, client.RoleCashier, client.RoleBarista)
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã lưu Lan Anh")
	if n := len(f.Calls("UpdateStaff")); n != 0 {
		t.Errorf("gửi %d lần", n)
	}
}

// Bỏ vai trò cuối cùng còn lại vì người khác vừa bỏ các vai trò kia: báo ở ô vai trò, không gửi.
func TestRoleEditLeavesNone(t *testing.T) {
	f, _, lan := shop()
	f.SetRoles(lan.Id, client.RoleCashier, client.RoleBarista)
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	toggle(t, tt, "Thu ngân")
	f.SetRoles(lan.Id, client.RoleCashier)
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Người khác vừa bỏ các vai trò còn lại")
	settle(tt)
	if got := focused(tt); got != "Thu ngân" {
		t.Errorf("focus ở %q", got)
	}
	if n := len(f.Calls("UpdateStaff")); n != 0 {
		t.Errorf("gửi %d lần", n)
	}
}

func TestOpeningReloads(t *testing.T) {
	f, _, lan := shop()
	tt := loaded(t, f)
	f.SetRoles(lan.Id, client.RoleBarista)
	uitest.Click(t, tt, "Lan Anh")
	uitest.WaitFor(t, tt, "vai trò mới", func() bool { return checked(tt, "Pha chế") && !checked(tt, "Thu ngân") })
}

// C3: Enter bấm hai lần, hoặc giữ, ở hộp khóa thì chỉ khóa.
func TestEnterTwiceOnlyLocks(t *testing.T) {
	press := map[string]func(*ui.Tester){
		"hai lần": func(tt *ui.Tester) { tt.Key(0, ui.KeyEnter) },
		"giữ":     func(tt *ui.Tester) { tt.KeyRepeat(0, ui.KeyEnter) },
	}
	for name, again := range press {
		t.Run(name, func(t *testing.T) {
			f, _, _ := shop()
			tt := loaded(t, f)
			openRow(t, tt, "Lan Anh")
			uitest.Click(t, tt, "Khóa tài khoản")
			tt.Key(0, ui.KeyTab)
			if got := focused(tt); got != "Khóa tài khoản" {
				t.Fatalf("focus ở %q", got)
			}
			tt.Key(0, ui.KeyEnter)
			uitest.WaitText(t, tt, "Đã khóa tài khoản Lan Anh")
			for range 5 {
				again(tt)
				settle(tt)
			}
			if n := len(f.Calls("UpdateStaff")); n != 1 || !hasRow(tt, "Lan Anh, đã khóa") {
				t.Errorf("gửi %d lần, bảng có %q", n, rows(tt))
			}
			if dialog(tt) != "" {
				t.Errorf("đang mở hộp %q", dialog(tt))
			}
			// Phím đang giữ thì không làm gì cả, kể cả đưa focus vào khung sửa.
			if got := focused(tt); name == "giữ" && got != "Lan Anh, đã khóa" {
				t.Errorf("giữ Enter đưa focus đến %q", got)
			}
		})
	}
}

func TestLockReturnsToRow(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.WaitText(t, tt, "Đã khóa tài khoản Lan Anh")
	settle(tt)
	for _, a := range tt.AccessAll() {
		if a.Focused && a.Role != ui.RoleTable && a.Role != ui.RoleRow {
			t.Errorf("focus ở %v %q, muốn ở bảng", a.Role, a.Name)
		}
		if a.Role == ui.RoleRow && a.Selected != (a.Name == "Lan Anh, đã khóa") {
			t.Errorf("hàng %q: Selected = %v", a.Name, a.Selected)
		}
	}
}

func TestUnlockAsks(t *testing.T) {
	f, _, lan := shop()
	f.Lock(lan.Id)
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh, đã khóa")
	// Giữ Enter từ nút mở hộp: hộp mở ra rồi đứng yên, không tự xác nhận.
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == "Mở khóa tài khoản" {
			_ = tt.Focus("Mở khóa tài khoản")
		}
	}
	tt.Key(0, ui.KeyEnter)
	for range 5 {
		tt.KeyRepeat(0, ui.KeyEnter)
		settle(tt)
	}
	if len(f.Calls("UpdateStaff")) != 0 || dialog(tt) != "Mở khóa tài khoản Lan Anh (lan)?" {
		t.Fatalf("gửi %d lần, hộp %q", len(f.Calls("UpdateStaff")), dialog(tt))
	}
	uitest.Click(t, tt, "Mở khóa tài khoản")
	uitest.WaitText(t, tt, "Đã mở khóa tài khoản Lan Anh")
	if got := lastUpdate(t, f); got.Active == nil || !*got.Active {
		t.Errorf("gửi %+v", got)
	}
}
