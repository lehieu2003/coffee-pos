package menu

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/shell"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

const staleText = "Chưa tải lại được danh sách. Thông tin có thể đã cũ."

func opened(tt *ui.Tester) bool { _, ok := tt.AccessByRole(ui.RoleButton, "Lưu"); return ok }

func dialog(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleDialog {
			return a.Name
		}
	}
	return ""
}

// Proxy lỗi hoặc server lỗi giữa chừng thì server có thể đã ghi, giống mất trả lời.
func TestGatewayErrorIsUnclear(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	f.Fail("UpdateProduct", &backend.Error{Code: string(client.ErrorCodeInternal), Message: "Máy chủ đang gặp sự cố"})
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "chưa chắc đã lưu")
	waitCalls(t, tt, f, "GetMenu", 2)

	// Lần lưu trước đã đến server, nên xung đột ở lần sau có thể là của chính mình.
	f.Fail("UpdateProduct", &backend.Error{Code: string(client.ErrorCodeVersionConflict), Message: "Đã thay đổi"})
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "có thể do lần lưu trước của bạn")
}

// Lỗi chung nằm ngay trên nút Lưu và luôn thấy, dù form dài đang cuộn ở đâu.
func TestFormErrorsBesideSave(t *testing.T) {
	for code, want := range map[string]string{"version_conflict": "vừa được người khác sửa", "unavailable": "Máy chủ đang bận"} {
		f, tt := open(t, client.RoleManager)
		tt.Resize(1024, 720)
		edit(t, tt, "Bạc xỉu")
		enter(t, tt, "Mô tả", "Ít sữa")
		f.Fail("UpdateProduct", &backend.Error{Code: code, Message: "Máy chủ đang bận"})
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, want)
		tt.Advance(time.Second)
		save, _ := tt.AccessByRole(ui.RoleButton, "Lưu")
		found := false
		for _, a := range tt.AccessAll() {
			b := a.UnclippedBounds
			if a.Role == ui.RoleStatus && strings.Contains(a.Name+a.Value, want) && !a.Offscreen && b.Y < save.Bounds.Y && save.Bounds.Y-(b.Y+b.H) < 90 {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: lời báo không nằm sát trên nút Lưu %v", code, save.Bounds)
		}
		uitest.Check(t, tt)
	}
}

func TestSearchHintAndEscape(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	a, ok := tt.AccessByRole(ui.RoleTextField, "Tìm món")
	if !ok || a.Placeholder != "Tên món" {
		t.Errorf("chữ gợi ý là %q", a.Placeholder)
	}
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tìm món", "xiu bac")
	tt.Key(0, ui.KeyEscape)
	if v := uitest.Value(t, tt, "Tìm món"); v != "" || !opened(tt) {
		t.Errorf("Esc trong ô tìm phải chỉ xóa chữ, còn %q", v)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if opened(tt) {
		t.Error("Esc không đóng khung")
	}
}

func TestEscapeAsksBeforeDiscarding(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if dialog(tt) != "Bỏ thay đổi của Bạc xỉu?" {
		t.Fatalf("Esc bỏ nội dung mà không hỏi: %q", tt.Texts())
	}
}

// Danh sách chọn đang mở thì Esc chỉ đóng danh sách đó.
func TestEscapeClosesOpenListFirst(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	uitest.Open(t, tt, "Danh mục")
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !opened(tt) {
		t.Fatal("Esc đóng cả khung chi tiết")
	}
}

// Tự tải lại không được khóa nút "Thử lại" đang có focus.
func TestAutoReloadKeepsRetryFocus(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	f.Fail("SetProductAvailability", backend.ErrOffline)
	f.Fail("GetMenu", backend.ErrOffline)
	click(t, tt, "Hết hàng: Đen đá")
	uitest.WaitText(t, tt, staleText)
	waitCalls(t, tt, f, "GetMenu", 2)
	settle(tt)
	if err := tt.Focus("Thử lại"); err != nil {
		t.Fatal(err)
	}
	release := f.Hold("GetMenu")
	tt.Advance(reloadEvery)
	waitCalls(t, tt, f, "GetMenu", 3)
	if a, _ := tt.AccessByRole(ui.RoleButton, "Thử lại"); a.Disabled || !a.Focused {
		t.Errorf("tự tải lại làm nút bị khóa hoặc mất focus: %+v", a)
	}
	release()
	settle(tt)
	if got := focused(tt); got != "Thử lại" {
		t.Errorf("tải lại lỗi thì focus ở %q", got)
	}
	// Người dùng tự bấm thì nút báo đang tải, và focus trở lại khi vẫn lỗi.
	release = f.Hold("GetMenu")
	tt.Key(0, ui.KeyEnter)
	uitest.WaitText(t, tt, "Đang tải…")
	release()
	uitest.WaitFor(t, tt, "focus về nút", func() bool { return focused(tt) == "Thử lại" })
}

// Bị từ chối vì mất quyền thì tải lại cũng bị từ chối, nên không hẹn lần sau.
func TestForbiddenDoesNotRetry(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	forbidden := &backend.Error{Code: string(client.ErrorCodeForbidden), Message: "Bạn không có quyền"}
	f.Fail("GetMenu", forbidden)
	f.Fail("GetMe", backend.ErrOffline)
	f.Fail("SetProductAvailability", backend.ErrOffline)
	click(t, tt, "Hết hàng: Đen đá")
	waitCalls(t, tt, f, "GetMenu", 2)
	settle(tt)
	for range 3 {
		tt.Advance(reloadEvery)
		settle(tt)
	}
	waitCalls(t, tt, f, "GetMenu", 2)
}

// Mất vai trò quản lý khi đang sửa món: khung sửa đóng, còn lại phần được xem.
func TestLosingManageClosesForm(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	f.SetRoles(f.Session.Staff.Peek().Id, client.RoleBarista)
	click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "khung đóng", func() bool { return !opened(tt) && !f.Session.Can(string(client.PermissionMenuManage)) })
	uitest.WaitText(t, tt, "Bạc xỉu")
	if _, ok := tt.AccessByRole(ui.RoleButton, "Thêm món"); ok {
		t.Error("vẫn còn nút của quản lý")
	}
}

// Mất hẳn quyền xem menu: shell đóng màn và nói vì sao.
func TestLosingReadClosesScreen(t *testing.T) {
	f := fake(sample(), client.RoleManager)
	tt := uitest.New(t, shell.View(f.Session, []shell.Screen{
		{ID: "menu", Title: "Menu", Permission: string(client.PermissionStaffManage), View: View(f, f.Session)},
	}))
	uitest.WaitText(t, tt, "Bạc xỉu")
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	f.SetRoles(f.Session.Staff.Peek().Id, client.RoleServer)
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Bạn không còn quyền làm việc vừa gửi")
	missing(t, tt, "Bạc xỉu")
}

// Giữ Enter ở ô nhập không được gửi lại sau khi lần lưu đầu bị lỗi.
func TestHeldEnterDoesNotSave(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	tt.KeyRepeat(0, ui.KeyEnter)
	settle(tt)
	if n := len(f.Calls("UpdateProduct")); n != 0 {
		t.Errorf("Enter đang giữ gửi %d lần", n)
	}
}
