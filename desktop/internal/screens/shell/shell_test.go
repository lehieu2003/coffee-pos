package shell

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
	"github.com/lehieu2003/coffee-pos/desktop/internal/unsaved"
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

// Vai trò bị đổi trong lúc hết phiên: đăng nhập lại thì màn đang mở đóng, và việc đang chờ bị server từ chối.
// Người dùng phải biết việc đó không thành, dù màn hình của nó không còn.
func TestRefusedAfterLoginIsReported(t *testing.T) {
	const said = "chưa được thực hiện"
	for _, tc := range []struct {
		op     string
		call   func(*backend.Fake, context.Context) error
		report bool
	}{
		{"ResetStaffPassword", func(f *backend.Fake, ctx context.Context) error {
			return f.ResetStaffPassword(ctx, client.ID{}, "mat-khau-moi")
		}, true},
		// Chỉ đọc thì không có việc gì dở dang.
		{"ListStaff", func(f *backend.Fake, ctx context.Context) error { _, err := f.ListStaff(ctx); return err }, false},
	} {
		t.Run(tc.op, func(t *testing.T) {
			f := signedIn(client.RoleManager)
			f.AddStaff("chu", "mat-khau-dai", "Chủ", client.RoleManager)
			list := screens()
			list[1].View = func() {
				c := ui.Current()
				look.Primary(look.Action{Label: "Gửi", OnClick: func() {
					backend.Run(c, func(ctx context.Context) (bool, error) { return true, tc.call(f, ctx) },
						func(bool, error) { t.Error("done chạy khi màn hình đã đóng") })
				}})
			}
			tt := uitest.New(t, View(f.Session, list))
			uitest.Click(t, tt, "Nhân viên")
			f.Expire()
			uitest.Click(t, tt, "Gửi")
			uitest.WaitFor(t, tt, "hết phiên", f.Session.NeedsLogin.Peek)
			lan := f.Session.Staff.Peek().Id
			f.SetRoles(lan, client.RoleCashier)
			if _, err := f.Login(t.Context(), "lan", "mat-khau-dai"); err != nil {
				t.Fatal(err)
			}
			uitest.WaitText(t, tt, "Danh sách món")
			uitest.WaitFor(t, tt, "lần gửi lại", func() bool { return len(f.Calls(tc.op)) == 2 })
			if !tc.report {
				time.Sleep(20 * time.Millisecond)
				tt.Frame()
				if tt.HasText(said) {
					t.Errorf("đang có %q", tt.Texts())
				}
				return
			}
			before := top(t, tt, "Danh sách món")
			uitest.WaitText(t, tt, said)
			if after := top(t, tt, "Danh sách món"); after != before {
				t.Errorf("lời báo làm xô nội dung từ %v đến %v", before, after)
			}
			uitest.Click(t, tt, "Đóng")
			if tt.HasText(said) {
				t.Error("bấm Đóng mà lời báo còn đó")
			}
		})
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

// top là vị trí của text, để biết nội dung có bị xô đi không.
func top(t *testing.T, tt *ui.Tester, text string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("không thấy %q trong %q", text, tt.Texts())
	}
	return r
}

func TestOfflineBanner(t *testing.T) {
	f := signedIn(client.RoleManager)
	tt := uitest.New(t, View(f.Session, screens()))
	if tt.HasText("Mất kết nối") || !tt.HasText("Đã kết nối") {
		t.Errorf("đang có %q", tt.Texts())
	}
	before, menu := top(t, tt, "Danh sách món"), top(t, tt, "Menu")

	// Một yêu cầu lỗi mà server vẫn trả lời getMeta thì chưa phải mất mạng.
	f.Fail("ListStaff", backend.ErrOffline)
	_, _ = f.ListStaff(t.Context())
	uitest.WaitFor(t, tt, "getMeta", func() bool { return len(f.Calls("GetMeta")) == 1 })
	tt.Frame()
	if tt.HasText("Mất kết nối") {
		t.Error("báo mất kết nối dù server vẫn trả lời")
	}

	f.Fail("GetMeta", backend.ErrOffline)
	_, _ = f.GetMeta(t.Context())
	uitest.WaitText(t, tt, "Mất kết nối")
	if tt.HasText("Đã kết nối") {
		t.Error("vẫn báo đã kết nối")
	}
	if top(t, tt, "Danh sách món") != before || top(t, tt, "Menu") != menu {
		t.Error("báo mất kết nối làm xô nội dung")
	}
	f.Fail("GetMeta", nil)
	_, _ = f.GetMeta(t.Context())
	uitest.WaitFor(t, tt, "hết Mất kết nối", func() bool { return !tt.HasText("Mất kết nối") })
}

func TestLongStaffName(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("Nguyễn Thị ", 9))
	f := backend.NewFake()
	f.SignIn(f.AddStaff("lan", "mat-khau-dai", long, client.RoleManager))
	tt := uitest.New(t, View(f.Session, screens()))
	name, ok := tt.AccessNamed(long)
	if !ok || name.Bounds.H > 50 || name.Bounds.H < 30 {
		t.Errorf("tên dài phải chiếm đúng 2 dòng và trình đọc màn hình vẫn đọc đủ: %v, %v", name.Bounds, ok)
	}
	if err := tt.Hover(long); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shown := 0
	for _, text := range tt.Texts() {
		if text == long {
			shown++
		}
	}
	if shown != 2 {
		t.Errorf("rê chuột vào phải thấy đủ tên, đang có %q", tt.Texts())
	}
	if out := top(t, tt, "Đăng xuất"); out.Y+out.H > uitest.Height {
		t.Errorf("tên dài đẩy Đăng xuất ra ngoài cửa sổ: %v", out)
	}
}

// Đổi vai trò có hiệu lực ngay trên màn đang mở, không dựng lại nó.
func TestRoleChangeKeepsScreen(t *testing.T) {
	f := signedIn(client.RoleManager)
	list := screens()
	built := 0
	list[0].View = func() {
		built++
		ui.Show(func() bool { return f.Session.Can("menu.manage") }, func() { ui.Button("Sửa").Style(look.Control) })
	}
	tt := uitest.New(t, View(f.Session, list))
	if !tt.HasText("Sửa") {
		t.Fatalf("đang có %q", tt.Texts())
	}
	lan := *f.Session.Staff.Peek()
	lan.Permissions = []client.Permission{client.PermissionMenuRead}
	f.Session.Staff.Set(&lan)
	tt.Frame()
	if tt.HasText("Sửa") || built != 1 {
		t.Errorf("đang có %q, dựng %d lần", tt.Texts(), built)
	}
}

func TestUpdateBanner(t *testing.T) {
	f := signedIn(client.RoleManager)
	f.Session.AppVersion = "0.1.0"
	f.SetMinDesktopVersion("0.2.0")
	tt := uitest.New(t, View(f.Session, screens()))
	before := top(t, tt, "Danh sách món")
	_, _ = f.GetMeta(t.Context())
	uitest.WaitText(t, tt, "Cần cập nhật ứng dụng")
	if top(t, tt, "Danh sách món") != before {
		t.Error("báo cần cập nhật làm xô nội dung")
	}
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

func TestNavigation(t *testing.T) {
	list := screens()
	for i := range list {
		list[i].Icon = icon.Users
	}
	tt := uitest.New(t, View(signedIn(client.RoleManager).Session, list))
	current := func() string {
		var names []string
		for _, a := range tt.AccessAll() {
			if a.Current != ui.CurrentNone {
				names = append(names, a.Name)
			}
		}
		return strings.Join(names, ",")
	}
	if got := current(); got != "Menu" {
		t.Errorf("mục đang chọn = %q", got)
	}
	uitest.Click(t, tt, "Nhân viên")
	if got := current(); got != "Nhân viên" {
		t.Errorf("mục đang chọn = %q", got)
	}
	nav, ok := tt.AccessByRole(ui.RoleNavigation, "Màn hình")
	if !ok {
		t.Fatal("thanh bên không phải vùng điều hướng")
	}
	for _, a := range tt.AccessAll() {
		if a.Name == "Đăng xuất" && a.ParentID == nav.ID {
			t.Error("Đăng xuất nằm trong điều hướng")
		}
	}
	if out := top(t, tt, "Đăng xuất"); out.Y < nav.Bounds.Y+nav.Bounds.H {
		t.Errorf("Đăng xuất ở %v, điều hướng ở %v", out, nav.Bounds)
	}
}

// Chuyển màn và đăng xuất đều bỏ nội dung đang nhập, nên phải hỏi trước. Bấm vào màn đang mở thì không rời đi đâu.
func TestLeavingAsksAboutUnsaved(t *testing.T) {
	for _, tc := range []struct {
		press string
		left  func(*backend.Fake, *ui.Tester) bool
	}{
		{"Nhân viên", func(_ *backend.Fake, tt *ui.Tester) bool { return tt.HasText("Danh sách nhân viên") }},
		{"Đăng xuất", func(f *backend.Fake, _ *ui.Tester) bool { return f.Session.Staff.Peek() == nil }},
	} {
		t.Run(tc.press, func(t *testing.T) {
			f, list := signedIn(client.RoleManager), screens()
			list[0].View = func() {
				ui.Text("Danh sách món")
				unsaved.Declare(ui.NewSignal(unsaved.Question{Title: "Bỏ thay đổi của Trà?"}).Get)
			}
			tt := uitest.New(t, View(f.Session, list))
			uitest.Click(t, tt, "Menu")
			if tt.HasText("Bỏ thay đổi của Trà?") {
				t.Error("hỏi khi bấm vào màn đang mở")
			}
			uitest.Click(t, tt, tc.press)
			uitest.WaitText(t, tt, "Bỏ thay đổi của Trà?")
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if tc.left(f, tt) || len(f.Calls("Logout")) != 0 || !tt.HasText("Danh sách món") {
				t.Errorf("bấm Hủy mà vẫn rời đi; đang có %q", tt.Texts())
			}
			uitest.Click(t, tt, tc.press)
			uitest.Click(t, tt, "Bỏ thay đổi")
			uitest.WaitFor(t, tt, "rời màn", func() bool { return tc.left(f, tt) })
		})
	}
}

// Quản lý khác vừa thu hồi quyền: yêu cầu đầu tiên bị từ chối thì màn đóng và người dùng biết vì sao.
func TestRevokedPermissionClosesScreen(t *testing.T) {
	const said = "Bạn không còn quyền dùng màn Nhân viên, nên màn đó đã đóng."
	f := signedIn(client.RoleManager)
	list := screens()
	list[1].View = func() {
		c := ui.Current()
		ui.Text("Danh sách nhân viên")
		look.Primary(look.Action{Label: "Tải", OnClick: func() {
			backend.Run(c, func(ctx context.Context) (bool, error) { _, err := f.ListStaff(ctx); return true, err }, func(bool, error) {})
		}})
	}
	tt := uitest.New(t, View(f.Session, list))
	if tt.HasText("không còn quyền") {
		t.Error("vừa mở app đã báo mất quyền")
	}
	uitest.Click(t, tt, "Nhân viên")
	f.SetRoles(f.Session.Staff.Peek().Id, client.RoleCashier)
	uitest.Click(t, tt, "Tải")
	uitest.WaitText(t, tt, "Danh sách món")
	uitest.WaitText(t, tt, said)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Nhân viên"); ok {
		t.Error("thanh bên còn mục Nhân viên")
	}
	uitest.Click(t, tt, "Đóng")
	if tt.HasText(said) {
		t.Error("bấm Đóng mà lời báo còn đó")
	}
}
