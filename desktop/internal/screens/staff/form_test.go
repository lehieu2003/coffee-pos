package staff

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

const newPhrase = "mat-khau-moi"

func apiError(code client.ErrorCode) error {
	return &backend.Error{Code: string(code), Message: "Lỗi " + string(code)}
}

func opened(tt *ui.Tester) bool { _, ok := button(tt, "Đóng"); return ok }

func openReset(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	openRow(t, tt, name)
	uitest.Click(t, tt, "Đặt lại mật khẩu")
	fill(t, tt, "Mật khẩu mới", newPhrase)
}

func openChange(t *testing.T, tt *ui.Tester) {
	t.Helper()
	openRow(t, tt, "Chủ Quán")
	uitest.Click(t, tt, "Đổi mật khẩu")
	fill(t, tt, "Mật khẩu hiện tại", phrase)
	fill(t, tt, "Mật khẩu mới", newPhrase)
}

// N1, N5: mỗi việc có câu riêng khi chưa rõ kết quả, kể cả khi server lỗi giữa chừng.
func TestUnclearPassword(t *testing.T) {
	for _, err := range []error{backend.ErrOffline, apiError(client.ErrorCodeInternal)} {
		t.Run("đặt lại", func(t *testing.T) {
			f, _, _ := shop()
			tt := loaded(t, f)
			openReset(t, tt, "Lan Anh")
			f.Fail("ResetStaffPassword", err)
			uitest.Click(t, tt, "Đặt lại mật khẩu")
			uitest.WaitText(t, tt, "Chưa rõ đã đặt lại hay chưa. Bấm Đặt lại mật khẩu lần nữa với đúng mật khẩu này.")
			// Lỗi thì không được báo thành công, và mật khẩu vừa gõ còn nguyên để bấm lại.
			if tt.HasText("Đã đặt lại") {
				t.Errorf("đang có %q", tt.Texts())
			}
			settle(tt)
			if got := focused(tt); got != "Đặt lại mật khẩu" {
				t.Errorf("focus ở %q", got)
			}
			f.Fail("ResetStaffPassword", nil)
			tt.Key(0, ui.KeyEnter)
			uitest.WaitText(t, tt, "Đã đặt lại mật khẩu của Lan Anh")
			if calls := f.Calls("ResetStaffPassword"); len(calls) != 2 || calls[1].Body.(client.ResetPasswordRequest).Password != newPhrase {
				t.Errorf("gửi %+v", calls)
			}
		})
		t.Run("đổi", func(t *testing.T) {
			f, _, _ := shop()
			tt := loaded(t, f)
			openChange(t, tt)
			f.Fail("ChangeMyPassword", err)
			uitest.Click(t, tt, "Đổi mật khẩu")
			uitest.WaitText(t, tt, "Có thể mật khẩu đã đổi. Nếu bấm lại mà báo sai mật khẩu hiện tại thì mật khẩu mới đã dùng được.")
			if tt.HasText("Đã đổi mật khẩu") {
				t.Error("lỗi mà vẫn báo đã đổi")
			}
			f.Fail("ChangeMyPassword", &backend.Error{
				Code: string(client.ErrorCodeInvalidCredentials), Field: "current_password", Message: "Mật khẩu hiện tại không đúng",
			})
			uitest.Click(t, tt, "Đổi mật khẩu")
			uitest.WaitText(t, tt, "mật khẩu mới đã dùng được")
			if !tt.HasText("Mật khẩu hiện tại không đúng. Có thể lần trước đã đổi xong") {
				t.Errorf("đang có %q", tt.Texts())
			}
		})
	}
}

// Lỗi rõ ràng thì hiện đúng câu của server, và không báo thành công.
func TestResetRefused(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	openReset(t, tt, "Lan Anh")
	f.Fail("ResetStaffPassword", apiError(client.ErrorCodeNotFound))
	uitest.Click(t, tt, "Đặt lại mật khẩu")
	uitest.WaitText(t, tt, "Lỗi not_found")
	settle(tt)
	if tt.HasText("Đã đặt lại") || !tt.HasText("sẽ bị đăng xuất trên mọi máy") {
		t.Errorf("đang có %q", tt.Texts())
	}
}

func TestSaveUnclearOnServerError(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	fill(t, tt, "Tên hiển thị", "Lan Chi")
	f.Fail("UpdateStaff", apiError(client.ErrorCodeInternal))
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Chưa rõ đã lưu hay chưa")
	settle(tt)
	if got := focused(tt); got != "Lưu" {
		t.Errorf("lỗi chung thì focus ở %q, muốn nút Lưu", got)
	}
}

func TestResetForLocked(t *testing.T) {
	f, _, lan := shop()
	f.Lock(lan.Id)
	tt := loaded(t, f)
	openReset(t, tt, "Lan Anh, đã khóa")
	if !tt.HasText("Lan Anh (lan) đang bị khóa") {
		t.Errorf("đang có %q", tt.Texts())
	}
	uitest.Click(t, tt, "Đặt lại mật khẩu")
	uitest.WaitText(t, tt, "Đã đặt lại mật khẩu của Lan Anh")
	if !tt.HasText("Tài khoản vẫn khóa.") {
		t.Errorf("không nói tài khoản vẫn khóa: %q", tt.Texts())
	}
}

// N6: khóa xong nhưng mất trả lời. Lần tải lại cho thấy đã khóa thì hộp tự đóng và báo đã xong.
func TestLostLockAnswer(t *testing.T) {
	for _, tc := range []struct {
		name    string
		written bool
	}{{"đã ghi", true}, {"chưa ghi", false}} {
		t.Run(tc.name, func(t *testing.T) {
			f, _, lan := shop()
			tt := loaded(t, f)
			openRow(t, tt, "Lan Anh")
			uitest.Click(t, tt, "Khóa tài khoản")
			f.Fail("UpdateStaff", backend.ErrOffline)
			if tc.written {
				f.Lock(lan.Id)
			}
			release := f.Hold("ListStaff")
			uitest.Click(t, tt, "Khóa tài khoản")
			uitest.WaitText(t, tt, "Chưa rõ đã khóa hay chưa")
			release()
			if tc.written {
				uitest.WaitText(t, tt, "Đã khóa tài khoản Lan Anh")
				settle(tt)
				if dialog(tt) != "" || focused(tt) != "Lan Anh, đã khóa" {
					t.Errorf("hộp %q, focus ở %q", dialog(tt), focused(tt))
				}
				return
			}
			uitest.WaitText(t, tt, "Máy chủ chưa khóa tài khoản này. Hãy bấm lại.")
			if dialog(tt) == "" || tt.HasText("Đã khóa tài khoản") {
				t.Errorf("đang có %q", tt.Texts())
			}
		})
	}
}

// N2: mất quyền khi màn đang mở thì màn tự đóng và nói vì sao, thay vì kẹt với lỗi.
func TestRevokedWhileOpen(t *testing.T) {
	f, chu, _ := shop()
	tt := loaded(t, f)
	f.SetRoles(chu.Id, client.RoleCashier)
	uitest.Click(t, tt, "Lan Anh") // Mở khung sửa cũng đọc lại danh sách.
	uitest.WaitText(t, tt, "Bạn không còn quyền dùng màn Nhân viên")
	uitest.WaitText(t, tt, "Nội dung khác")
	n := len(f.Calls("ListStaff"))
	for range 3 {
		tt.Advance(retryDelay)
		settle(tt)
	}
	if got := len(f.Calls("ListStaff")); got != n {
		t.Errorf("bị từ chối mà vẫn tải thêm %d lần", got-n)
	}
}

// Màn chưa đóng được vì chưa đọc được quyền mới: vẫn không tải lại theo nhịp.
func TestForbiddenDoesNotRetry(t *testing.T) {
	f, _, _ := shop()
	f.Fail("ListStaff", apiError(client.ErrorCodeForbidden))
	f.Fail("GetMe", backend.ErrOffline)
	tt := show(t, f)
	uitest.WaitText(t, tt, "Thử lại")
	settle(tt)
	tt.Advance(3 * retryDelay)
	settle(tt)
	if n := len(f.Calls("ListStaff")); n != 1 {
		t.Errorf("tải %d lần", n)
	}
}

// Tự bỏ vai trò quản lý, server đã ghi nhưng mất trả lời: vẫn ra đúng trạng thái.
func TestLostOwnDemotion(t *testing.T) {
	f, chu, lan := shop()
	f.SetRoles(lan.Id, client.RoleManager)
	f.SetRoles(chu.Id, client.RoleManager, client.RoleCashier)
	tt := loaded(t, f)
	openRow(t, tt, "Chủ Quán")
	toggle(t, tt, "Quản lý")
	uitest.Click(t, tt, "Lưu")
	f.Fail("UpdateStaff", backend.ErrOffline)
	release := f.Hold("UpdateStaff")
	uitest.Click(t, tt, "Bỏ vai trò quản lý")
	uitest.WaitFor(t, tt, "đã gửi", func() bool { return len(f.Calls("UpdateStaff")) == 1 })
	f.SetRoles(chu.Id, client.RoleCashier) // Server đã ghi.
	release()
	uitest.WaitText(t, tt, "Bạn không còn quyền dùng màn Nhân viên")
	if f.Session.Can(string(client.PermissionStaffManage)) || dialog(tt) != "" {
		t.Errorf("hộp %q, đang có %q", dialog(tt), tt.Texts())
	}
}

// N4: danh sách tải lại làm mới trường chưa sửa, và giữ trường đang sửa.
func TestReloadKeepsEdits(t *testing.T) {
	f, _, lan := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	toggle(t, tt, "Pha chế")
	reload := func(edit func()) {
		t.Helper()
		// Một lần lưu bị từ chối làm màn đọc lại danh sách.
		f.Fail("UpdateStaff", apiError(client.ErrorCodeNotFound))
		edit()
		n := len(f.Calls("ListStaff"))
		uitest.Click(t, tt, "Lưu")
		uitest.WaitFor(t, tt, "tải lại", func() bool { return len(f.Calls("ListStaff")) >= n+2 })
		settle(tt)
		f.Fail("UpdateStaff", nil)
	}
	reload(func() {
		if _, err := f.UpdateStaff(t.Context(), lan.Id, client.StaffUpdate{}); err == nil {
			t.Fatal("Fail không có tác dụng")
		}
		f.SetRoles(lan.Id, client.RoleServer)
	})
	if !checked(tt, "Pha chế") || !checked(tt, "Giao đồ") || checked(tt, "Thu ngân") {
		t.Errorf("Pha chế %v, Giao đồ %v, Thu ngân %v", checked(tt, "Pha chế"), checked(tt, "Giao đồ"), checked(tt, "Thu ngân"))
	}
	// Tên chưa sửa cũng theo tên mới do người khác đặt.
	name := "Lan Mới"
	if _, err := f.UpdateStaff(t.Context(), lan.Id, client.StaffUpdate{DisplayName: &name}); err != nil {
		t.Fatal(err)
	}
	reload(func() {})
	if got := uitest.Value(t, tt, "Tên hiển thị"); got != name {
		t.Errorf("tên chưa sửa còn là %q", got)
	}
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã lưu Lan Mới")
	if got := lastUpdate(t, f); got.DisplayName != nil || !slices.Equal(*got.Roles, []client.Role{client.RoleBarista, client.RoleServer}) {
		t.Errorf("gửi %+v", got)
	}
}

// N4, N8: mọi khung có nội dung chưa lưu đều hỏi, với tên đối tượng, khi đóng và khi đổi màn.
func TestEveryFrameAsks(t *testing.T) {
	for _, tc := range []struct {
		name, question string
		open           func(*testing.T, *ui.Tester)
	}{
		{"thêm: tên", "Bỏ nhân viên đang nhập?", func(t *testing.T, tt *ui.Tester) {
			uitest.Click(t, tt, "Thêm nhân viên")
			fill(t, tt, "Tên hiển thị", "Bình")
		}},
		{"thêm: tên đăng nhập", "Bỏ nhân viên đang nhập?", func(t *testing.T, tt *ui.Tester) {
			uitest.Click(t, tt, "Thêm nhân viên")
			fill(t, tt, "Tên đăng nhập", "binh")
		}},
		{"thêm: mật khẩu", "Bỏ nhân viên đang nhập?", func(t *testing.T, tt *ui.Tester) {
			uitest.Click(t, tt, "Thêm nhân viên")
			fill(t, tt, "Mật khẩu", newPhrase)
		}},
		{"thêm: vai trò", "Bỏ nhân viên đang nhập?", func(t *testing.T, tt *ui.Tester) {
			uitest.Click(t, tt, "Thêm nhân viên")
			toggle(t, tt, "Thu ngân")
		}},
		{"sửa vai trò", "Bỏ thay đổi của Lan Anh?", func(t *testing.T, tt *ui.Tester) {
			openRow(t, tt, "Lan Anh")
			toggle(t, tt, "Pha chế")
		}},
		{"đặt lại", "Bỏ mật khẩu đang đặt cho Lan Anh (lan)?", func(t *testing.T, tt *ui.Tester) { openReset(t, tt, "Lan Anh") }},
		{"đổi: hiện tại", "Bỏ mật khẩu đang đổi?", func(t *testing.T, tt *ui.Tester) {
			openChange(t, tt)
			fill(t, tt, "Mật khẩu mới", "")
		}},
		{"đổi: mới", "Bỏ mật khẩu đang đổi?", func(t *testing.T, tt *ui.Tester) {
			openChange(t, tt)
			fill(t, tt, "Mật khẩu hiện tại", "")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _, _ := shop()
			tt := loaded(t, f)
			tc.open(t, tt)
			for _, leave := range []func(){
				func() { uitest.Click(t, tt, "Đóng") },
				func() { uitest.Click(t, tt, "Màn khác") },
				func() { tt.Key(0, ui.KeyEscape) },
			} {
				leave()
				if got := dialog(tt); got != tc.question {
					t.Fatalf("hỏi %q, muốn %q", got, tc.question)
				}
				uitest.Click(t, tt, "Hủy")
				settle(tt)
			}
			uitest.Click(t, tt, "Đóng")
			uitest.Click(t, tt, "Bỏ thay đổi")
			settle(tt)
			if opened(tt) {
				t.Error("đồng ý bỏ mà khung còn mở")
			}
		})
	}
}

// Đang gửi thì đổi màn phải hỏi bằng câu khác: nội dung có thể đã được ghi.
func TestLeavingWhileSending(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	fill(t, tt, "Tên hiển thị", "Lan Chi")
	release := f.Hold("UpdateStaff")
	defer release()
	uitest.Click(t, tt, "Lưu")
	uitest.Click(t, tt, "Màn khác")
	if got := dialog(tt); got != "Rời đi khi đang lưu?" {
		t.Errorf("hỏi %q", got)
	}
}

// Đang gửi thì mọi ô và nút khác bị khóa, và Enter không gửi lần nữa.
func TestFormLockedWhileSending(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	fill(t, tt, "Tên hiển thị", "Lan Chi")
	release := f.Hold("UpdateStaff")
	uitest.Click(t, tt, "Lưu")
	in, _ := tt.AccessByRole(ui.RoleTextField, "Tên hiển thị")
	tt.ClickAt(ui.Point{X: in.Bounds.X + 20, Y: in.Bounds.Y + 20})
	tt.Type("x")
	tt.Key(0, ui.KeyEnter)
	if got := uitest.Value(t, tt, "Tên hiển thị"); got != "Lan Chi" {
		t.Errorf("sửa được ô trong lúc gửi: %q", got)
	}
	toggle(t, tt, "Pha chế")
	if checked(tt, "Pha chế") {
		t.Error("đổi được vai trò trong lúc gửi")
	}
	for _, name := range []string{"Đang lưu…", "Hủy", "Khóa tài khoản", "Đặt lại mật khẩu"} {
		if a, ok := button(tt, name); !ok || !a.Disabled {
			t.Errorf("nút %q không bị khóa: %v", name, ok)
		}
	}
	release()
	uitest.WaitText(t, tt, "Đã lưu Lan Chi")
	if n := len(f.Calls("UpdateStaff")); n != 1 {
		t.Errorf("gửi %d lần", n)
	}
}

// send là chốt cuối: hai việc của một khung không bao giờ chạy cùng lúc.
func TestSendSkipsWhileBusy(t *testing.T) {
	f, _, _ := shop()
	var x *screen
	tt := uitest.New(t, func() {
		x = newScreen(f, f.Session)
		x.view()
	})
	uitest.WaitFor(t, tt, "danh sách", func() bool { return hasRow(tt, "Lan Anh") })
	v := x.staff.Peek()[1]
	l := x.newLock(x.edit(v), ui.NewSignalFunc(v, nil))
	release := f.Hold("UpdateStaff")
	l.set(false)
	l.set(true)
	release()
	uitest.WaitFor(t, tt, "một lần gửi xong", func() bool { return !l.f.busy.Peek() })
	settle(tt)
	if n := len(f.Calls("UpdateStaff")); n != 1 {
		t.Errorf("gửi %d lần", n)
	}
}

// Vai trò mà bản app này chưa biết thì còn nguyên khi sửa vai trò khác.
func TestUnknownRoleKept(t *testing.T) {
	const roaster = client.Role("roaster")
	edits := roleEdits{add: []client.Role{client.RoleBarista}, remove: []client.Role{client.RoleCashier}}
	got := edits.apply([]client.Role{client.RoleCashier, roaster})
	if !slices.Equal(got, []client.Role{client.RoleBarista, roaster}) {
		t.Errorf("apply = %v", got)
	}
}

func TestFieldRules(t *testing.T) {
	for _, tc := range []struct {
		rule func(string) string
		text string
		ok   bool
	}{
		{nameProblem, strings.Repeat("ề", 100), true},
		{nameProblem, strings.Repeat("ề", 101), false},
		{nameProblem, "  " + strings.Repeat("a", 100) + "  ", true},
		{nameProblem, "   ", false},
		{passwordProblem, strings.Repeat("a", 9), false},
		{passwordProblem, strings.Repeat("a", 10), true},
		{passwordProblem, strings.Repeat("ề", 128), true},
		{passwordProblem, strings.Repeat("a", 129), false},
		{usernameProblem, " lan ", true},
		{usernameProblem, "a", false},
		{usernameProblem, strings.Repeat("a", 50), true},
		{usernameProblem, strings.Repeat("a", 51), false},
	} {
		if got := tc.rule(tc.text); (got == "") != tc.ok {
			t.Errorf("%q: %q", tc.text, got)
		}
	}
}

func TestUsernameTrimmed(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	fillNew(t, tt)
	fill(t, tt, "Tên đăng nhập", " binh ")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã thêm Bình")
	if got := f.Calls("CreateStaff")[0].Body.(client.StaffCreate).Username; got != "binh" {
		t.Errorf("gửi %q", got)
	}
}

// Rời ô thì kiểm tra ngay, sửa ô thì xóa lỗi. Ô trống chờ đến lúc lưu.
func TestValidateOnBlur(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	uitest.Click(t, tt, "Thêm nhân viên")
	const short = "Mật khẩu cần ít nhất 10 ký tự"
	fill(t, tt, "Mật khẩu", "ngan")
	if tt.HasText(short) {
		t.Error("đang gõ mà đã báo lỗi")
	}
	fill(t, tt, "Tên đăng nhập", "b")
	if !tt.HasText(short) {
		t.Errorf("rời ô mà không báo: %q", tt.Texts())
	}
	fill(t, tt, "Mật khẩu", "nganx")
	if tt.HasText(short) {
		t.Error("sửa ô mà lỗi còn đó")
	}
	if tt.HasText("Nhập tên hiển thị") {
		t.Error("ô trống bị báo lỗi trước khi lưu")
	}
	uitest.Click(t, tt, "Lưu")
	if !tt.HasText(noRole) {
		t.Fatal("thiếu vai trò mà không báo")
	}
	toggle(t, tt, "Thu ngân")
	if tt.HasText(noRole) {
		t.Error("đã chọn vai trò mà lỗi còn đó")
	}
}

// Mất mạng thật thì chờ có mạng, không gọi theo nhịp.
func TestOfflineDoesNotRetry(t *testing.T) {
	f, _, _ := shop()
	f.Fail("ListStaff", backend.ErrOffline)
	f.Fail("GetMeta", backend.ErrOffline)
	tt := show(t, f)
	uitest.WaitText(t, tt, "Mất kết nối")
	settle(tt)
	n := len(f.Calls("ListStaff"))
	for range 3 {
		tt.Advance(retryDelay)
		settle(tt)
	}
	if got := len(f.Calls("ListStaff")); got != n {
		t.Errorf("mất mạng mà vẫn tải thêm %d lần", got-n)
	}
}

// N10: tự tải lại không khóa nút "Thử lại" và không làm nó mất focus.
func TestAutoReloadKeepsRetryFocus(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	f.Fail("ListStaff", backend.ErrOffline)
	openRow(t, tt, "Lan Anh")
	uitest.WaitText(t, tt, "Chưa tải lại được danh sách. Thông tin có thể đã cũ.")
	if err := tt.Focus("Thử lại"); err != nil {
		t.Fatal(err)
	}
	release := f.Hold("ListStaff")
	n := len(f.Calls("ListStaff"))
	tt.Advance(retryDelay)
	uitest.WaitFor(t, tt, "tự tải lại", func() bool { return len(f.Calls("ListStaff")) == n+1 })
	if a, _ := button(tt, "Thử lại"); a.Disabled || !a.Focused {
		t.Errorf("nút bị khóa hoặc mất focus: %+v", a)
	}
	release()
	settle(tt)
	if got := focused(tt); got != "Thử lại" {
		t.Errorf("tải lại lỗi thì focus ở %q", got)
	}
}

// Ô tìm có thể đã làm bảng biến mất. Đóng khung thì focus về nút thêm, không mất.
func TestCloseWithoutTable(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	openRow(t, tt, "Lan Anh")
	fill(t, tt, "Tìm nhân viên", "khong co ai")
	uitest.Click(t, tt, "Đóng")
	settle(tt)
	if got := focused(tt); got != "Thêm nhân viên" {
		t.Errorf("focus ở %q", got)
	}
}

// Ở 1024×720 với khung đang mở, lời báo không che nút thêm.
func TestToastLeavesAddFree(t *testing.T) {
	f, _, _ := shop()
	tt := loaded(t, f)
	tt.Resize(1024, 720)
	openReset(t, tt, "Lan Anh")
	uitest.Click(t, tt, "Đặt lại mật khẩu")
	uitest.WaitText(t, tt, "Đã đặt lại mật khẩu của Lan Anh")
	settle(tt)
	toast, _ := tt.Find("Đã đặt lại mật khẩu của Lan Anh")
	for _, name := range []string{"Thêm nhân viên", "Đóng", "Lưu"} {
		a, ok := button(tt, name)
		if !ok {
			t.Fatalf("không có nút %q", name)
		}
		if b := a.Bounds; b.X < toast.X+toast.W && toast.X < b.X+b.W && b.Y < toast.Y+toast.H && toast.Y < b.Y+b.H {
			t.Errorf("lời báo %v che nút %q %v", toast, name, b)
		}
	}
}
