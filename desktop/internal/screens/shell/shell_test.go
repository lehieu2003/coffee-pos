package shell

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

func screens() []Screen {
	return []Screen{
		{ID: "menu", Title: "Menu", Permission: "menu.read", View: func() { ui.Text("Danh sách món") }},
		{ID: "staff", Title: "Nhân viên", Permission: "staff.manage", View: func() { ui.Text("Danh sách nhân viên") }},
	}
}

func signedIn(roles ...client.Role) *backend.Fake {
	f := backend.NewFake()
	f.SignIn(f.AddStaff("lan", "mat-khau-dai", "Lan", roles...))
	return f
}

func TestShellShowsAllowedScreens(t *testing.T) {
	tt := uitest.New(t, View(signedIn(client.RoleBarista).Session, screens()))
	if !tt.HasText("Menu") || !tt.HasText("Danh sách món") {
		t.Errorf("barista phải thấy menu, đang có %q", tt.Texts())
	}
	if tt.HasText("Nhân viên") {
		t.Error("barista thấy mục Nhân viên")
	}
}

func TestSwitchScreen(t *testing.T) {
	tt := uitest.New(t, View(signedIn(client.RoleManager).Session, screens()))
	uitest.Click(t, tt, "Nhân viên")
	if !tt.HasText("Danh sách nhân viên") || tt.HasText("Danh sách món") {
		t.Errorf("đang có %q", tt.Texts())
	}
}

func TestLeavingScreenCancelsRequests(t *testing.T) {
	canceled := make(chan struct{})
	list := screens()
	list[0].View = func() {
		c := ui.Current()
		ui.Button("Tải lại").Style(look.Control).OnClick(func() {
			backend.Run(c, func(ctx context.Context) (bool, error) {
				<-ctx.Done()
				close(canceled)
				return false, ctx.Err()
			}, func(bool, error) { t.Error("nhận kết quả sau khi rời màn hình") })
		})
	}
	tt := uitest.New(t, View(signedIn(client.RoleManager).Session, list))
	uitest.Click(t, tt, "Tải lại")
	uitest.Click(t, tt, "Nhân viên")
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("yêu cầu vẫn chạy sau khi rời màn hình")
	}
}

func TestLosingPermissionLeavesScreen(t *testing.T) {
	f := signedIn(client.RoleManager)
	tt := uitest.New(t, View(f.Session, screens()))
	uitest.Click(t, tt, "Nhân viên")
	lan := *f.Session.Staff.Peek()
	lan.Permissions = []client.Permission{client.PermissionMenuRead}
	f.Session.Staff.Set(&lan)
	tt.Frame()
	if tt.HasText("Danh sách nhân viên") || !tt.HasText("Danh sách món") {
		t.Errorf("đang có %q", tt.Texts())
	}
}

func TestNoScreens(t *testing.T) {
	tt := uitest.New(t, View(signedIn(client.RoleCashier).Session, nil))
	if !tt.HasText("chưa có màn hình") || !tt.HasText("Đăng xuất") {
		t.Errorf("đang có %q", tt.Texts())
	}
}

func TestShowsStaff(t *testing.T) {
	tt := uitest.New(t, View(signedIn(client.RoleCashier, client.RoleServer).Session, screens()))
	if !tt.HasText("Lan") || !tt.HasText("Thu ngân, Giao đồ") {
		t.Errorf("đang có %q", tt.Texts())
	}
}

func TestOfflineBanner(t *testing.T) {
	f := signedIn(client.RoleManager)
	tt := uitest.New(t, View(f.Session, screens()))
	if tt.HasText("Mất kết nối") || !tt.HasText("Đã kết nối") {
		t.Errorf("đang có %q", tt.Texts())
	}
	f.Fail("ListStaff", backend.ErrOffline)
	_, _ = f.ListStaff(t.Context())
	uitest.WaitText(t, tt, "Mất kết nối")
	if tt.HasText("Đã kết nối") {
		t.Error("vẫn báo đã kết nối")
	}
	f.Fail("ListStaff", nil)
	_, _ = f.ListStaff(t.Context())
	uitest.WaitFor(t, tt, "hết Mất kết nối", func() bool { return !tt.HasText("Mất kết nối") })
}

func TestUpdateBanner(t *testing.T) {
	f := signedIn(client.RoleManager)
	f.Session.AppVersion = "0.1.0"
	f.SetMinDesktopVersion("0.2.0")
	tt := uitest.New(t, View(f.Session, screens()))
	_, _ = f.GetMeta(t.Context())
	uitest.WaitText(t, tt, "Cần cập nhật ứng dụng")
	if !tt.HasText("Danh sách món") {
		t.Error("cần cập nhật không được đóng màn hình đang dùng")
	}
}

func TestLogout(t *testing.T) {
	f := signedIn(client.RoleManager)
	tt := uitest.New(t, View(f.Session, screens()))
	uitest.Click(t, tt, "Đăng xuất")
	uitest.WaitFor(t, tt, "đăng xuất", func() bool { return f.Session.Staff.Peek() == nil && len(f.Calls("Logout")) == 1 })
}
