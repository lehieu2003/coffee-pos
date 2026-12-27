package staff

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/shell"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

const phrase = "mat-khau-dai"

// shop là quán có quản lý Chủ Quán đang đăng nhập và thu ngân Lan Anh.
func shop() (f *backend.Fake, chu, lan client.Staff) {
	f = backend.NewFake()
	chu = f.AddStaff("chu", phrase, "Chủ Quán", client.RoleManager)
	lan = f.AddStaff("lan", phrase, "Lan Anh", client.RoleCashier)
	f.SignIn(chu)
	return f, chu, lan
}

// show mở màn trong khung app thật, để có thanh bên và vòng đời của Run.
func show(t *testing.T, f *backend.Fake) *ui.Tester {
	t.Helper()
	return uitest.New(t, func() {
		look.Theme(ui.Current())
		shell.View(f.Session, []shell.Screen{
			{ID: "staff", Title: "Nhân viên", Permission: "staff.manage", Icon: icon.Users, View: View(f, f.Session)},
			{ID: "other", Title: "Màn khác", View: func() { ui.Text("Nội dung khác") }},
		})()
	})
}

// loaded là show khi đã có danh sách.
func loaded(t *testing.T, f *backend.Fake) *ui.Tester {
	t.Helper()
	tt := show(t, f)
	uitest.WaitFor(t, tt, "danh sách", func() bool { _, ok := tt.AccessByRole(ui.RoleTable, "Nhân viên"); return ok })
	return tt
}

func toggle(t *testing.T, tt *ui.Tester, role string) {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleCheckBox, role)
	if !ok {
		t.Fatalf("không có ô đánh dấu %q; đang có %q", role, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: a.Bounds.X + 10, Y: a.Bounds.Y + a.Bounds.H/2})
}

// fill là uitest.Fill nhưng bấm đúng ô nhập: tên của ô trùng với tiêu đề cột của bảng.
func fill(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleTextField, label)
	if !ok {
		t.Fatalf("không có ô %q; đang có %q", label, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
	tt.Command("selectAll")
	tt.Key(0, ui.KeyBackspace)
	tt.Type(text)
}

func button(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RoleButton, name)
}

func dialog(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleDialog {
			return a.Name
		}
	}
	return ""
}

func focused(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return ""
}

// rows là tên các hàng của bảng, kể cả tiêu đề nhóm, từ trên xuống.
func rows(tt *ui.Tester) []string {
	var found []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleRow && !strings.HasPrefix(a.Name, "Tên ") {
			found = append(found, a)
		}
	}
	slices.SortFunc(found, func(a, b ui.AccessInfo) int { return cmp.Compare(a.UnclippedBounds.Y, b.UnclippedBounds.Y) })
	var out []string
	for _, a := range found {
		out = append(out, a.Name)
	}
	return out
}

func hasRow(tt *ui.Tester, name string) bool { return slices.Contains(rows(tt), name) }

func update(t *testing.T, f *backend.Fake, n int) client.StaffUpdate {
	t.Helper()
	calls := f.Calls("UpdateStaff")
	if len(calls) != n {
		t.Fatalf("UpdateStaff được gọi %d lần, muốn %d", len(calls), n)
	}
	return calls[n-1].Body.(client.StaffUpdate)
}

func fillNew(t *testing.T, tt *ui.Tester) {
	t.Helper()
	uitest.Click(t, tt, "Thêm nhân viên")
	fill(t, tt, "Tên hiển thị", "Bình")
	fill(t, tt, "Tên đăng nhập", "binh")
	fill(t, tt, "Mật khẩu", "mat-khau-moi")
	toggle(t, tt, "Thu ngân")
}

func TestCreateStaff(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, "Thêm nhân viên")
	if got := focused(tt); got != "Tên hiển thị" {
		t.Errorf("mở form thì focus ở %q", got)
	}
	uitest.Click(t, tt, "Đóng")
	fillNew(t, tt)
	toggle(t, tt, "Giao đồ")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "Bình trong bảng", func() bool { return hasRow(tt, "Bình") })
	uitest.WaitText(t, tt, "Đã thêm Bình")
	calls := f.Calls("CreateStaff")
	if len(calls) != 1 {
		t.Fatalf("CreateStaff được gọi %d lần", len(calls))
	}
	want := []client.Role{client.RoleCashier, client.RoleServer}
	if got := calls[0].Body.(client.StaffCreate); got.Username != "binh" || got.Password != "mat-khau-moi" || !slices.Equal(got.Roles, want) {
		t.Errorf("gửi %+v", got)
	}
	if _, open := button(tt, "Lưu"); open || focused(tt) != "Thêm nhân viên" {
		t.Errorf("lưu xong form phải đóng và focus về nút thêm, đang ở %q", focused(tt))
	}
}

func TestDoubleSaveSendsOnce(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	fillNew(t, tt)
	release := f.Hold("CreateStaff")
	uitest.Click(t, tt, "Lưu")
	for range 2 {
		_ = tt.Click("Đang lưu…")
		_ = tt.Focus("Tên hiển thị")
		tt.Key(0, ui.KeyEnter)
	}
	a, ok := button(tt, "Đang lưu…")
	if !ok || !a.Disabled {
		t.Errorf("nút không bị khóa trong lúc chờ: %+v", a)
	}
	// Đang gửi thì không đi nơi khác được, để lỗi còn chỗ hiện.
	_ = tt.Click("Đóng")
	uitest.Click(t, tt, "Lan Anh")
	if dialog(tt) != "" || !tt.HasText("Đang lưu…") {
		t.Errorf("rời form trong lúc đang gửi: %q", tt.Texts())
	}
	release()
	uitest.WaitFor(t, tt, "Bình", func() bool { return hasRow(tt, "Bình") })
	if n := len(f.Calls("CreateStaff")); n != 1 {
		t.Errorf("gửi %d lần", n)
	}
}

// Lưu xong mà tải lại lỗi thì vẫn là đã lưu: bảng có kết quả, form đóng, và lỗi chỉ nói về danh sách.
func TestReloadFailureAfterSave(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	fillNew(t, tt)
	f.Fail("ListStaff", backend.ErrOffline)
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã thêm Bình")
	uitest.WaitText(t, tt, "Chưa tải lại được danh sách")
	if _, open := button(tt, "Lưu"); open || !hasRow(tt, "Bình") || !hasRow(tt, "Lan Anh") {
		t.Errorf("đang có %q", tt.Texts())
	}
	if len(f.Calls("CreateStaff")) != 1 || len(f.Calls("ListStaff")) != 2 {
		t.Errorf("tạo %d lần, tải %d lần", len(f.Calls("CreateStaff")), len(f.Calls("ListStaff")))
	}
	f.Fail("ListStaff", nil)
	uitest.Click(t, tt, "Thử lại")
	uitest.WaitFor(t, tt, "hết báo lỗi", func() bool { return !tt.HasText("Chưa tải lại được danh sách") })
}

// Danh sách bắt đầu tải trước khi lưu có thể về sau, và không được làm mất kết quả vừa lưu.
func TestStaleReloadIgnored(t *testing.T) {
	f, _, _ := shop()
	x := newScreen(f, f.Session)
	x.staff.Set([]client.Staff{{DisplayName: "Cũ"}})
	old := x.reloads
	x.saved(client.Staff{Id: client.ID{1}, DisplayName: "Mới", Active: true})
	x.received(old, []client.Staff{{DisplayName: "Cũ"}}, nil)
	if len(x.staff.Peek()) != 2 {
		t.Errorf("danh sách = %v", x.staff.Peek())
	}
}

func TestServerFieldErrorShown(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	fillNew(t, tt)
	fill(t, tt, "Tên đăng nhập", "LAN")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Tên đăng nhập đã có")
	a, _ := tt.AccessByRole(ui.RoleTextField, "Tên đăng nhập")
	if !a.Invalid || !a.Focused {
		t.Errorf("lỗi không nằm ở ô hoặc ô không có focus: %+v", a)
	}
	if uitest.Value(t, tt, "Tên hiển thị") != "Bình" || uitest.Value(t, tt, "Tên đăng nhập") != "LAN" {
		t.Error("nội dung đang nhập bị mất")
	}
}

func TestInvalidFormNotSent(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, "Thêm nhân viên")
	if !tt.HasText("Từ 10 đến 128 ký tự") {
		t.Error("quy tắc mật khẩu phải hiện sẵn")
	}
	uitest.Click(t, tt, "Lưu")
	for _, text := range []string{"Nhập tên hiển thị", "Nhập tên đăng nhập", "Nhập mật khẩu", "Chọn ít nhất một vai trò"} {
		if !tt.HasText(text) {
			t.Errorf("không thấy %q", text)
		}
	}
	if got := focused(tt); got != "Tên hiển thị" {
		t.Errorf("focus ở %q", got)
	}
	fill(t, tt, "Tên hiển thị", "Bình")
	fill(t, tt, "Tên đăng nhập", "bình")
	fill(t, tt, "Mật khẩu", "123456789")
	uitest.Click(t, tt, "Lưu")
	if !tt.HasText("Chỉ dùng chữ không dấu") || !tt.HasText("Mật khẩu cần ít nhất 10 ký tự") || focused(tt) != "Tên đăng nhập" {
		t.Errorf("focus ở %q, đang có %q", focused(tt), tt.Texts())
	}
	fill(t, tt, "Tên đăng nhập", "binh")
	fill(t, tt, "Mật khẩu", "1234567890")
	uitest.Click(t, tt, "Lưu")
	if got := focused(tt); got != "Thu ngân" {
		t.Errorf("thiếu vai trò thì focus ở %q", got)
	}
	// Nằm trên các ô, để cửa sổ thấp không che mất.
	said, _ := tt.AccessNamed("Chọn ít nhất một vai trò")
	if first, _ := tt.AccessByRole(ui.RoleCheckBox, "Thu ngân"); said.Offscreen || said.Bounds.Y >= first.Bounds.Y {
		t.Errorf("lời báo ở %v, ô đầu ở %v", said.Bounds, first.Bounds)
	}
	if n := len(f.Calls("CreateStaff")); n != 0 {
		t.Errorf("gửi %d lần", n)
	}
}

func TestPatchSendsOnlyEditedFields(t *testing.T) {
	f, _, lan := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, "Lan Anh")
	uitest.Click(t, tt, "Lưu")
	if _, open := button(tt, "Lưu"); open || len(f.Calls("UpdateStaff")) != 0 {
		t.Error("chưa sửa gì mà Lưu thì phải đóng khung và không gửi")
	}
	uitest.Click(t, tt, "Lan Anh")
	fill(t, tt, "Tên hiển thị", "Lan Chi")
	f.Lock(lan.Id) // Quản lý khác vừa khóa Lan.
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "tên mới", func() bool { return hasRow(tt, "Lan Chi, đã khóa") })
	if got := update(t, f, 1); got.DisplayName == nil || *got.DisplayName != "Lan Chi" || got.Roles != nil || got.Active != nil {
		t.Errorf("gửi %+v", got)
	}
	if _, open := button(tt, "Lưu"); open {
		t.Error("lưu xong thì khung phải đóng")
	}
	uitest.Click(t, tt, "Lan Chi")
	toggle(t, tt, "Pha chế")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "lần lưu thứ hai", func() bool { return len(f.Calls("UpdateStaff")) == 2 })
	if got := update(t, f, 2); got.DisplayName != nil || got.Active != nil || got.Roles == nil ||
		!slices.Equal(*got.Roles, []client.Role{client.RoleCashier, client.RoleBarista}) {
		t.Errorf("gửi %+v", got)
	}
}

// Khóa làm mới dữ liệu gốc của form. Trường người dùng chưa sửa phải theo giá trị mới, không thành "đã sửa".
func TestOtherManagersChangeNotOverwritten(t *testing.T) {
	f, _, lan := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, "Lan Anh")
	fill(t, tt, "Tên hiển thị", "Lan Chi")
	f.SetRoles(lan.Id, client.RoleBarista) // Quản lý khác vừa đổi vai trò.
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.WaitFor(t, tt, "đã khóa", func() bool { return hasRow(tt, "Lan Anh, đã khóa") })
	if got := update(t, f, 1); got.Active == nil || *got.Active || got.DisplayName != nil || got.Roles != nil {
		t.Errorf("khóa gửi %+v", got)
	}
	if got := uitest.Value(t, tt, "Tên hiển thị"); got != "Lan Chi" {
		t.Errorf("tên đang sửa thành %q", got)
	}
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "đã lưu", func() bool { return hasRow(tt, "Lan Chi, đã khóa") })
	if got := update(t, f, 2); got.Roles != nil || got.Active != nil {
		t.Errorf("lưu gửi %+v", got)
	}
}

func TestLastManagerMessage(t *testing.T) {
	f, chu, _ := shop()
	tt := loaded(t, f)
	const said = "quản lý đang hoạt động cuối cùng"
	uitest.Click(t, tt, chu.DisplayName)
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.WaitText(t, tt, said)
	if dialog(tt) == "" {
		t.Error("lỗi phải hiện trong hộp đang mở")
	}
	uitest.Click(t, tt, "Hủy")
	toggle(t, tt, "Quản lý")
	toggle(t, tt, "Thu ngân")
	uitest.Click(t, tt, "Lưu")
	uitest.Click(t, tt, "Bỏ vai trò quản lý")
	uitest.WaitText(t, tt, said)
}

func TestLockAsksConfirmation(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, "Lan Anh")
	uitest.Click(t, tt, "Khóa tài khoản")
	if dialog(tt) != "Khóa tài khoản Lan Anh (lan)?" || !tt.HasText("đăng xuất ngay trên mọi máy") {
		t.Fatalf("đang có %q", tt.Texts())
	}
	uitest.Click(t, tt, "Hủy")
	if len(f.Calls("UpdateStaff")) != 0 {
		t.Fatal("bấm Hủy mà vẫn khóa")
	}
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.WaitText(t, tt, "Đã khóa tài khoản Lan Anh")
	settle(tt)
	if dialog(tt) != "" || focused(tt) != "Lan Anh, đã khóa" {
		t.Errorf("hộp %q, focus ở %q", dialog(tt), focused(tt))
	}
	uitest.Click(t, tt, "Mở khóa tài khoản")
	if dialog(tt) != "Mở khóa tài khoản Lan Anh (lan)?" {
		t.Errorf("mở khóa mà không hỏi: hộp %q", dialog(tt))
	}
	uitest.Click(t, tt, "Mở khóa tài khoản")
	uitest.WaitText(t, tt, "Đã mở khóa tài khoản Lan Anh")
	if got := update(t, f, 2); got.Active == nil || !*got.Active {
		t.Errorf("gửi %+v", got)
	}
}

func TestLockSelf(t *testing.T) {
	f, chu, lan := shop()
	f.SetRoles(lan.Id, client.RoleManager)
	tt := loaded(t, f)
	uitest.Click(t, tt, chu.DisplayName)
	uitest.Click(t, tt, "Khóa tài khoản")
	if dialog(tt) != "Khóa tài khoản của chính bạn?" || !tt.HasText("Bạn bị đăng xuất ngay") || !tt.HasText("quản lý khác mở khóa") {
		t.Fatalf("đang có %q", tt.Texts())
	}
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.WaitFor(t, tt, "đăng xuất", func() bool { return f.Session.Staff.Peek() == nil })
}

func TestDropOwnManagerRole(t *testing.T) {
	f, chu, lan := shop()
	f.SetRoles(lan.Id, client.RoleManager)
	tt := loaded(t, f)
	uitest.Click(t, tt, chu.DisplayName)
	toggle(t, tt, "Thu ngân")
	toggle(t, tt, "Quản lý")
	uitest.Click(t, tt, "Lưu")
	if dialog(tt) != "Bỏ vai trò quản lý của chính bạn?" || !tt.HasText("quản lý khác") || len(f.Calls("UpdateStaff")) != 0 {
		t.Fatalf("đang có %q", tt.Texts())
	}
	uitest.Click(t, tt, "Bỏ vai trò quản lý")
	// Màn Nhân viên đóng ngay, vì quyền trong phiên được cập nhật.
	uitest.WaitText(t, tt, "Nội dung khác")
	if f.Session.Can("staff.manage") {
		t.Error("phiên vẫn còn quyền quản lý nhân viên")
	}
}

func TestRenameSelfUpdatesSession(t *testing.T) {
	f, chu, _ := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, chu.DisplayName)
	fill(t, tt, "Tên hiển thị", "Chủ Mới")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "tên trong phiên", func() bool { return f.Session.Staff.Peek().DisplayName == "Chủ Mới" })
}

func TestResetPassword(t *testing.T) {
	f, _, lan := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, "Lan Anh")
	uitest.Click(t, tt, "Đặt lại mật khẩu")
	if !tt.HasText("đăng xuất trên mọi máy") || !tt.HasText("mật khẩu mới từ bạn") || !tt.HasText("Từ 10 đến 128 ký tự") {
		t.Errorf("đang có %q", tt.Texts())
	}
	if got := focused(tt); got != "Mật khẩu mới" {
		t.Errorf("focus ở %q", got)
	}
	fill(t, tt, "Mật khẩu mới", "ngan")
	uitest.Click(t, tt, "Đặt lại mật khẩu")
	if !tt.HasText("Mật khẩu cần ít nhất 10 ký tự") || len(f.Calls("ResetStaffPassword")) != 0 {
		t.Errorf("đang có %q", tt.Texts())
	}
	fill(t, tt, "Mật khẩu mới", "mat-khau-moi")
	uitest.Click(t, tt, "Đặt lại mật khẩu")
	uitest.WaitText(t, tt, "Đã đặt lại mật khẩu của Lan Anh")
	calls := f.Calls("ResetStaffPassword")
	if len(calls) != 1 || calls[0].ID != lan.Id || calls[0].Body.(client.ResetPasswordRequest).Password != "mat-khau-moi" {
		t.Errorf("gửi %+v", calls)
	}
	uitest.WaitText(t, tt, "Sửa nhân viên")
}

func TestOwnPasswordIsChangedNotReset(t *testing.T) {
	f, chu, _ := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, chu.DisplayName)
	if _, ok := button(tt, "Đặt lại mật khẩu"); ok {
		t.Error("tài khoản của mình không được có nút đặt lại")
	}
	uitest.Click(t, tt, "Đổi mật khẩu")
	fill(t, tt, "Mật khẩu hiện tại", "sai-mat-khau")
	fill(t, tt, "Mật khẩu mới", "mat-khau-moi")
	uitest.Click(t, tt, "Đổi mật khẩu")
	uitest.WaitText(t, tt, "Mật khẩu hiện tại không đúng")
	if got := focused(tt); got != "Mật khẩu hiện tại" {
		t.Errorf("focus ở %q", got)
	}
	fill(t, tt, "Mật khẩu hiện tại", phrase)
	uitest.Click(t, tt, "Đổi mật khẩu")
	uitest.WaitText(t, tt, "Đã đổi mật khẩu")
	if len(f.Calls("ResetStaffPassword")) != 0 || f.Session.NeedsLogin.Peek() {
		t.Error("đổi mật khẩu của mình làm mất phiên")
	}
}

func TestUnsavedChangesAsk(t *testing.T) {
	const question = "Bỏ thay đổi của Minh?"
	f, _, _ := shop()
	f.AddStaff("minh", phrase, "Minh", client.RoleBarista)
	tt := loaded(t, f)
	uitest.Click(t, tt, "Lan Anh")
	uitest.Click(t, tt, "Minh")
	if dialog(tt) != "" || uitest.Value(t, tt, "Tên hiển thị") != "Minh" {
		t.Fatal("chưa sửa gì thì phải chuyển ngay")
	}
	fill(t, tt, "Tên hiển thị", "Minh Anh")
	for name, leave := range map[string]func(){
		"đóng":             func() { uitest.Click(t, tt, "Đóng") },
		"chọn người khác":  func() { uitest.Click(t, tt, "Lan Anh") },
		"phím mũi tên":     func() { uitest.Click(t, tt, "Minh"); tt.Key(0, ui.KeyUp) },
		"thêm nhân viên":   func() { uitest.Click(t, tt, "Thêm nhân viên") },
		"đặt lại mật khẩu": func() { uitest.Click(t, tt, "Đặt lại mật khẩu") },
	} {
		leave()
		if dialog(tt) != question {
			t.Fatalf("%s: không hỏi, đang có %q", name, tt.Texts())
		}
		uitest.Click(t, tt, "Hủy")
		if got := uitest.Value(t, tt, "Tên hiển thị"); got != "Minh Anh" {
			t.Errorf("%s: hủy mà nội dung thành %q", name, got)
		}
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleRow && a.Selected && a.Name != "Minh" {
				t.Errorf("%s: hủy mà bảng chọn %q", name, a.Name)
			}
		}
	}
	uitest.Click(t, tt, "Lan Anh")
	uitest.Click(t, tt, "Bỏ thay đổi")
	if got := uitest.Value(t, tt, "Tên hiển thị"); got != "Lan Anh" {
		t.Errorf("bỏ thay đổi mà form có %q", got)
	}
	// Sửa rồi trả lại như cũ thì không còn gì để mất. Dấu tổ hợp và dựng sẵn là một.
	uitest.Click(t, tt, "Chủ Quán")
	fill(t, tt, "Tên hiển thị", norm.NFD.String("Chủ Quán")+" ")
	uitest.Click(t, tt, "Đóng")
	if dialog(tt) != "" {
		t.Error("không có thay đổi mà vẫn hỏi")
	}
}

func TestSaveFailureKeepsForm(t *testing.T) {
	for _, tc := range []struct {
		err  error
		said string
	}{
		{&backend.Error{Code: "unavailable", Message: "Máy chủ chưa phục vụ được, vui lòng thử lại sau ít giây"}, "Máy chủ chưa phục vụ được"},
		// Mất mạng giữa chừng thì server có thể đã ghi.
		{backend.ErrOffline, "Chưa rõ đã lưu hay chưa"},
	} {
		f, _, _ := shop()
		tt := loaded(t, f)
		uitest.Click(t, tt, "Lan Anh")
		fill(t, tt, "Tên hiển thị", "Lan Chi")
		f.Fail("UpdateStaff", tc.err)
		uitest.Click(t, tt, "Lưu")
		uitest.WaitText(t, tt, tc.said)
		if got := uitest.Value(t, tt, "Tên hiển thị"); got != "Lan Chi" {
			t.Errorf("form thành %q", got)
		}
		f.Fail("UpdateStaff", nil)
		uitest.Click(t, tt, "Lưu")
		uitest.WaitFor(t, tt, "lưu lại", func() bool { return hasRow(tt, "Lan Chi") })
		if tt.HasText(tc.said) {
			t.Error("lưu được rồi mà lỗi cũ còn đó")
		}
	}
}

func TestLoadErrorHasRetry(t *testing.T) {
	f, _, _ := shop()
	f.Fail("ListStaff", backend.ErrOffline)
	tt := show(t, f)
	uitest.WaitText(t, tt, "Không kết nối được máy chủ")
	f.Fail("ListStaff", nil)
	uitest.Click(t, tt, "Thử lại")
	uitest.WaitFor(t, tt, "danh sách", func() bool { return hasRow(tt, "Lan Anh") })
}

func TestReloadsWhenBackOnline(t *testing.T) {
	f, _, _ := shop()
	f.Fail("ListStaff", backend.ErrOffline)
	f.Fail("GetMeta", backend.ErrOffline)
	tt := show(t, f)
	uitest.WaitText(t, tt, "Mất kết nối")
	f.Fail("ListStaff", nil)
	f.Fail("GetMeta", nil)
	_, _ = f.GetMeta(t.Context())
	uitest.WaitFor(t, tt, "danh sách", func() bool { return hasRow(tt, "Lan Anh") })
}

func TestLoadingAndEmpty(t *testing.T) {
	f, _, _ := shop()
	release := f.Hold("ListStaff")
	tt := show(t, f)
	tt.Advance(400 * time.Millisecond)
	if _, ok := tt.AccessNamed("Đang tải"); !ok {
		t.Error("không báo đang tải")
	}
	release()
	uitest.WaitFor(t, tt, "danh sách", func() bool { return hasRow(tt, "Lan Anh") })

	f.Hold("ListStaff")
	x := newScreen(f, f.Session)
	x.received(x.reloads, []client.Staff{}, nil)
	empty := uitest.New(t, x.view)
	if !empty.HasText("Chưa có nhân viên") {
		t.Errorf("đang có %q", empty.Texts())
	}
}

func TestLockedStaffApart(t *testing.T) {
	f, _, _ := shop()
	an := f.AddStaff("an", phrase, "An", client.RoleBarista)
	f.Lock(an.Id)
	tt := loaded(t, f)
	got := rows(tt)
	want := []string{"Đang làm việc (2)", "Chủ Quán", "Lan Anh", "Đã khóa (1)", "An, đã khóa"}
	if !slices.Equal(got, want) {
		t.Errorf("các hàng = %q, muốn %q", got, want)
	}
}

func TestSearchIgnoresDiacritics(t *testing.T) {
	f, _, _ := shop()
	f.AddStaff("dung", phrase, "Đặng Dũng", client.RoleBarista)
	tt := loaded(t, f)
	for query, want := range map[string]string{"dang dung": "Đặng Dũng", "ĐẶNG": "Đặng Dũng", norm.NFD.String("đặng dũng"): "Đặng Dũng", "quan": "Chủ Quán"} {
		fill(t, tt, "Tìm nhân viên", query)
		if !hasRow(tt, want) || hasRow(tt, "Lan Anh") {
			t.Errorf("tìm %q ra %q", query, rows(tt))
		}
	}
	fill(t, tt, "Tìm nhân viên", "khong co ai")
	if !tt.HasText("Không tìm thấy nhân viên nào") {
		t.Errorf("đang có %q", tt.Texts())
	}
	// Người vừa thêm luôn thấy được, dù đang tìm người khác.
	fillNew(t, tt)
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "Bình", func() bool { return hasRow(tt, "Bình") })
}

func TestSessionExpiryKeepsForm(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	fillNew(t, tt)
	f.Expire()
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "hết phiên", f.Session.NeedsLogin.Peek)
	if _, err := f.Login(t.Context(), "chu", phrase); err != nil {
		t.Fatal(err)
	}
	uitest.WaitFor(t, tt, "Bình", func() bool { return hasRow(tt, "Bình") })
}

func TestOnePrimaryButton(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, "Lan Anh")
	add, _ := button(tt, "Thêm nhân viên")
	save, _ := button(tt, "Lưu")
	img := tt.Image()
	at := func(a ui.AccessInfo) string {
		return fmt.Sprint(img.At(int(a.Bounds.X+6), int(a.Bounds.Y+a.Bounds.H/2)))
	}
	if at(add) == at(save) {
		t.Error("khung chi tiết đang mở mà nút thêm vẫn là nút chính")
	}
}

// Tên 100 ký tự, 100 nhân viên, ở hai cỡ cửa sổ: không gì tràn ngang, nút Lưu luôn thấy.
func TestFitsLongNamesAndManyStaff(t *testing.T) {
	long := string([]rune("A " + strings.Repeat("Nguyễn Thị Phương ", 6))[:100])
	unbroken := strings.Repeat("Ươ", 50)
	f, chu, _ := shop()
	all := []client.Role{client.RoleCashier, client.RoleBarista, client.RoleServer, client.RoleManager}
	f.AddStaff(strings.Repeat("a", 50), phrase, long, all...)
	f.AddStaff("lien", phrase, unbroken, all...)
	for i := range 97 {
		f.AddStaff(fmt.Sprintf("nv%02d", i), phrase, fmt.Sprintf("Nhân viên %02d", i), client.RoleServer)
	}
	for _, size := range [][2]float32{{1280, 800}, {1024, 720}} {
		tt := loaded(t, f)
		tt.Resize(size[0], size[1])
		tt.Frame()
		check := func(when string) {
			t.Helper()
			for _, a := range tt.AccessAll() {
				if b := a.UnclippedBounds; a.Role != ui.RoleText && b.W > 0 && b.X+b.W > size[0]+0.5 {
					t.Errorf("%v %s: %v %q tràn ngang: %v", size, when, a.Role, a.Name, b)
				}
			}
			uitest.Check(t, tt)
		}
		check("danh sách")
		uitest.Click(t, tt, chu.DisplayName)
		check("đang sửa")
		save, ok := button(tt, "Lưu")
		if !ok || save.Bounds.Y+save.Bounds.H > size[1] {
			t.Errorf("%v: nút Lưu ở %v", size, save.Bounds)
		}
		uitest.Click(t, tt, "Đóng")
		fill(t, tt, "Tìm nhân viên", "uouo")
		uitest.Click(t, tt, unbroken)
		check("tên dài")
		uitest.Click(t, tt, "Khóa tài khoản")
		check("hộp xác nhận")
		uitest.Click(t, tt, "Hủy")
	}
}

// Mở khung ở cửa sổ hẹp làm bảng bớt cột. Bàn phím phải đi tiếp được trong bảng.
func TestKeyboardSelection(t *testing.T) {
	f, _, _ := shop()
	f.AddStaff("minh", phrase, "Minh", client.RoleBarista)
	tt := loaded(t, f)
	tt.Resize(1024, 720)
	uitest.Click(t, tt, "Chủ Quán")
	tt.Key(0, ui.KeyDown)
	if got := uitest.Value(t, tt, "Tên hiển thị"); got != "Lan Anh" {
		t.Fatalf("mũi tên xuống mở %q, focus ở %q", got, focused(tt))
	}
	tt.Key(0, ui.KeyDown)
	if got := uitest.Value(t, tt, "Tên hiển thị"); got != "Minh" {
		t.Errorf("mũi tên xuống lần hai mở %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if got := focused(tt); got != "Tên hiển thị" {
		t.Errorf("Enter đưa focus đến %q", got)
	}
}

// Danh sách chưa tải được thì vẫn thêm được người, và lỗi tải còn nguyên để thử lại.
func TestCreateWithoutList(t *testing.T) {
	f, _, _ := shop()
	f.Fail("ListStaff", backend.ErrOffline)
	tt := show(t, f)
	uitest.WaitText(t, tt, "Thử lại")
	fillNew(t, tt)
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã thêm Bình")
	uitest.WaitText(t, tt, "Thử lại")
	tt.Frame()
	uitest.Click(t, tt, "Thêm nhân viên")
	uitest.Click(t, tt, "Đóng")
	tt.Frame()
}

// Khóa rồi thì hàng chuyển xuống nhóm cuối, và bảng phải cuộn theo.
func TestLockedRowStaysInView(t *testing.T) {
	f, _, _ := shop()
	for i := range 40 {
		f.AddStaff(fmt.Sprintf("nv%02d", i), phrase, fmt.Sprintf("Nhân viên %02d", i), client.RoleServer)
	}
	tt := loaded(t, f)
	uitest.Click(t, tt, "Lan Anh")
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.Click(t, tt, "Khóa tài khoản")
	uitest.WaitText(t, tt, "Đã khóa tài khoản Lan Anh")
	waitCalls(t, tt, f, "ListStaff", 3) // Mở màn, mở khung, và sau khi khóa.
	if a, ok := tt.AccessByRole(ui.RoleRow, "Lan Anh, đã khóa"); !ok || a.Offscreen {
		t.Errorf("hàng vừa khóa ở %v, bảng có %q", a.UnclippedBounds, rows(tt))
	}
}

// Lần lưu trước đến được server nhưng mất câu trả lời: lần sau báo trùng tên, và người đó đã có trong danh sách.
func TestDuplicateAfterLostAnswer(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	fillNew(t, tt)
	f.Fail("CreateStaff", backend.ErrOffline)
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Chưa rõ đã lưu hay chưa")
	uitest.WaitFor(t, tt, "tải lại", func() bool { return len(f.Calls("ListStaff")) == 2 })
	f.Fail("CreateStaff", nil)
	f.AddStaff("binh", phrase, "Bình", client.RoleCashier)
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "mật khẩu có hiệu lực là của lần lưu trước")
	if !tt.HasText("rồi đặt lại mật khẩu") {
		t.Errorf("không nói cách làm khi không chắc: %q", tt.Texts())
	}
	uitest.WaitFor(t, tt, "người đã tạo", func() bool { return hasRow(tt, "Bình") })
}

// Lỗi khi lưu nghĩa là dữ liệu trên màn có thể đã cũ. Đóng rồi mở lại phải thấy dữ liệu mới.
func TestReopenAfterErrorShowsFreshData(t *testing.T) {
	f, _, lan := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	fill(t, tt, "Tên hiển thị", "Lan Chi")
	f.SetRoles(lan.Id, client.RoleBarista)
	f.Fail("UpdateStaff", &backend.Error{Code: string(client.ErrorCodeNotFound), Message: "Không tìm thấy nhân viên"})
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Không tìm thấy nhân viên")
	uitest.WaitFor(t, tt, "tải lại", func() bool { return tt.HasText("Pha chế") && len(f.Calls("ListStaff")) == 3 })
	uitest.Click(t, tt, "Đóng")
	uitest.Click(t, tt, "Bỏ thay đổi")
	uitest.Click(t, tt, "Lan Anh")
	if got := uitest.Value(t, tt, "Tên hiển thị"); got != "Lan Anh" {
		t.Errorf("mở lại còn %q", got)
	}
	if box, _ := tt.AccessByRole(ui.RoleCheckBox, "Pha chế"); !box.Checked {
		t.Error("mở lại vẫn là vai trò cũ")
	}
}

// Một yêu cầu rơi mà vẫn có mạng thì trạng thái kết nối không đổi, nên danh sách phải tự thử lại.
func TestRetriesDroppedLoadWhileOnline(t *testing.T) {
	f, _, _ := shop()
	f.Fail("ListStaff", backend.ErrOffline)
	tt := show(t, f)
	uitest.WaitText(t, tt, "Thử lại")
	f.Fail("ListStaff", nil)
	tt.Advance(retryDelay)
	uitest.WaitFor(t, tt, "danh sách", func() bool { return hasRow(tt, "Lan Anh") })
}
