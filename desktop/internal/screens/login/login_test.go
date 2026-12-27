package login

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
	"github.com/lehieu2003/coffee-pos/desktop/internal/unsaved"
)

const password = "mat-khau-dai" //nolint:gosec // Mật khẩu giả của test.

func newFake() *backend.Fake {
	f := backend.NewFake()
	f.Session.AppVersion = "0.1.0"
	f.AddStaff("lan", password, "Lan", client.RoleManager)
	f.AddStaff("minh", password, "Minh", client.RoleBarista)
	return f
}

// app là nội dung sau đăng nhập, có một ô để kiểm tra nội dung đang nhập được giữ.
func app(f *backend.Fake) func() {
	return func() {
		ui.Text(func() string {
			if s := f.Session.Staff.Get(); s != nil {
				return "Xin chào " + s.DisplayName
			}
			return ""
		})
		draft := ui.NewSignal("")
		ui.TextInput(draft).Label("Tên món").Style(look.Control)
	}
}

func open(t *testing.T, f *backend.Fake) *ui.Tester {
	t.Helper()
	return uitest.New(t, View(Options{API: f, Session: f.Session, SetServer: func(string) error { return nil }}, app(f)))
}

func signIn(t *testing.T, tt *ui.Tester, username, password string) {
	t.Helper()
	uitest.Fill(t, tt, "Tên đăng nhập", username)
	uitest.Fill(t, tt, "Mật khẩu", password)
	uitest.Click(t, tt, "Đăng nhập")
}

func TestLoginFlow(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Xin chào Lan")
	if tt.HasText("Mật khẩu") {
		t.Error("đăng nhập rồi vẫn còn màn đăng nhập")
	}
}

func TestLoginWithEnter(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	if !tt.Focused("Tên đăng nhập") {
		t.Error("mở màn đăng nhập phải gõ được ngay tên đăng nhập")
	}
	tt.Type("lan")
	tt.Key(0, ui.KeyEnter)
	if !tt.Focused("Mật khẩu") || len(f.Calls("Login")) != 0 {
		t.Error("Enter ở ô tên phải sang ô mật khẩu")
	}
	tt.Type(password)
	tt.Key(0, ui.KeyEnter)
	uitest.WaitText(t, tt, "Xin chào Lan")
}

func TestLoginErrors(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	signIn(t, tt, "lan", "sai-mat-khau")
	uitest.WaitText(t, tt, "Tên đăng nhập hoặc mật khẩu không đúng")
	if v := uitest.Value(t, tt, "Tên đăng nhập"); v != "lan" {
		t.Errorf("tên đăng nhập = %q, muốn được giữ lại", v)
	}
	if !tt.Focused("Mật khẩu") {
		t.Error("sai mật khẩu phải đưa con trỏ về ô mật khẩu")
	}

	f.Fail("Login", backend.ErrOffline)
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Không kết nối được máy chủ")
	if tt.HasText("không đúng") {
		t.Error("lỗi cũ còn hiện")
	}
	if v := uitest.Value(t, tt, "Tên đăng nhập"); v != "lan" {
		t.Errorf("tên đăng nhập = %q, muốn được giữ lại", v)
	}

	// Có mạng lại thì bấm tiếp được, không phải nhập lại mật khẩu.
	f.Fail("Login", nil)
	uitest.Click(t, tt, "Đăng nhập")
	uitest.WaitText(t, tt, "Xin chào Lan")
}

func TestServerMessageShown(t *testing.T) {
	f := newFake()
	f.Fail("Login", &backend.Error{Code: "too_many_attempts", Message: "Sai quá nhiều lần. Thử lại sau 5 phút."})
	tt := open(t, f)
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Thử lại sau 5 phút")
}

func TestEmptyFields(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	uitest.Click(t, tt, "Đăng nhập")
	if !tt.HasText("Nhập tên đăng nhập") || !tt.HasText("Nhập mật khẩu") {
		t.Errorf("đang có %q", tt.Texts())
	}
	if n := len(f.Calls("Login")); n != 0 {
		t.Errorf("gửi %d yêu cầu", n)
	}
}

func TestDoubleSubmitSendsOnce(t *testing.T) {
	f := newFake()
	release := f.Hold("Login")
	tt := open(t, f)
	signIn(t, tt, "lan", password)
	tt.Key(0, ui.KeyEnter)
	if a, ok := tt.AccessByRole(ui.RoleButton, "Đang đăng nhập…"); !ok || !a.Disabled {
		t.Errorf("nút chưa khóa khi đang chờ: %+v", a)
	}
	release()
	uitest.WaitText(t, tt, "Xin chào Lan")
	if n := len(f.Calls("Login")); n != 1 {
		t.Errorf("gửi %d yêu cầu", n)
	}
}

func TestUpdateRequired(t *testing.T) {
	f := newFake()
	f.SetMinDesktopVersion("0.2.0")
	tt := open(t, f)
	uitest.WaitText(t, tt, "Cần cập nhật ứng dụng")
	if !tt.HasText("0.2.0") {
		t.Errorf("không cho biết cần bản nào: %q", tt.Texts())
	}
	for _, label := range []string{"Tên đăng nhập", "Mật khẩu", "Đăng nhập"} {
		if tt.HasExactText(label) {
			t.Errorf("app cũ vẫn hiện %q", label)
		}
	}
}

func TestSavedSessionOpensApp(t *testing.T) {
	f := newFake()
	lan := f.AddStaff("hoa", password, "Hoa", client.RoleManager)
	tt := uitest.New(t, View(Options{API: f, Session: f.Session, Restore: func(context.Context) error {
		return restoreAs(f, lan)
	}}, app(f)))
	if tt.HasText("Mật khẩu") {
		t.Error("màn đăng nhập lóe lên trong lúc mở lại phiên")
	}
	uitest.WaitText(t, tt, "Xin chào Hoa")
}

func restoreAs(f *backend.Fake, staff client.Staff) error {
	_, err := f.Login(context.Background(), staff.Username, password)
	return err
}

// Mở app lúc mất mạng: vẫn vào được màn đăng nhập, có mạng lại thì phiên cũ tự mở.
func TestSavedSessionAfterOffline(t *testing.T) {
	f := newFake()
	f.Fail("GetMeta", backend.ErrOffline)
	restores := 0
	tt := uitest.New(t, View(Options{API: f, Session: f.Session, Restore: func(context.Context) error {
		restores++
		_, err := f.Login(context.Background(), "lan", password)
		return err
	}}, app(f)))
	uitest.WaitText(t, tt, "Mật khẩu")
	if restores != 0 {
		t.Error("mở phiên cũ khi chưa liên lạc được server")
	}
	f.Fail("GetMeta", nil)
	tt.Advance(checkEvery)
	uitest.WaitText(t, tt, "Xin chào Lan")
}

func TestOldAppDoesNotRestore(t *testing.T) {
	f := newFake()
	f.SetMinDesktopVersion("0.2.0")
	tt := uitest.New(t, View(Options{API: f, Session: f.Session, Restore: func(context.Context) error {
		t.Error("app cũ vẫn mở phiên đã lưu")
		return nil
	}}, app(f)))
	uitest.WaitText(t, tt, "Cần cập nhật ứng dụng")
}

func TestConnectionCheckedEvery10Seconds(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	uitest.WaitFor(t, tt, "lần kiểm tra đầu", func() bool { return tt.Timers() > 0 && len(f.Calls("GetMeta")) == 1 })
	f.Fail("GetMeta", backend.ErrOffline)
	tt.Advance(9 * time.Second)
	if n := len(f.Calls("GetMeta")); n != 1 {
		t.Errorf("sau 9 giây đã gọi %d lần", n)
	}
	tt.Advance(time.Second)
	uitest.WaitFor(t, tt, "Online = false", func() bool { return !f.Session.Online.Peek() })
}

// expire làm phiên hết hạn như khi một màn hình gọi API.
func expire(t *testing.T, tt *ui.Tester, f *backend.Fake) {
	t.Helper()
	f.Expire()
	if _, err := f.GetMenu(t.Context(), false); !errors.Is(err, backend.ErrUnauthenticated) {
		t.Fatal(err)
	}
	uitest.WaitText(t, tt, "Phiên đăng nhập đã hết hạn")
}

func TestExpiryKeepsScreen(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Xin chào Lan")
	uitest.Fill(t, tt, "Tên món", "Bạc xỉu")

	expire(t, tt, f)
	if v := uitest.Value(t, tt, "Tên đăng nhập"); v != "lan" {
		t.Errorf("tên đăng nhập = %q, muốn điền sẵn người đang dùng", v)
	}
	if !tt.Focused("Mật khẩu") {
		t.Error("con trỏ phải ở ô mật khẩu")
	}
	// Đổi máy chủ sẽ đóng màn đang mở, nên chỉ làm được ở màn đăng nhập.
	if tt.HasText("Máy chủ") {
		t.Error("hộp thoại đăng nhập lại cho đổi máy chủ")
	}
	// Không đóng được hộp thoại khi chưa đăng nhập.
	tt.Key(0, ui.KeyEscape)
	tt.ClickAt(ui.Point{X: 5, Y: 5})
	if !tt.HasText("Phiên đăng nhập đã hết hạn") {
		t.Fatal("hộp thoại đóng khi chưa đăng nhập")
	}
	uitest.Fill(t, tt, "Mật khẩu", password)
	uitest.Click(t, tt, "Đăng nhập")
	uitest.WaitFor(t, tt, "hộp thoại đóng", func() bool { return !tt.HasText("Mật khẩu") })
	if v := uitest.Value(t, tt, "Tên món"); v != "Bạc xỉu" {
		t.Errorf("nội dung đang nhập = %q", v)
	}
}

func TestExpiryWithOtherStaffClosesScreen(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Xin chào Lan")
	uitest.Fill(t, tt, "Tên món", "Bạc xỉu")
	expire(t, tt, f)
	signIn(t, tt, "minh", password)
	uitest.WaitText(t, tt, "Xin chào Minh")
	if v := uitest.Value(t, tt, "Tên món"); v != "" {
		t.Errorf("Minh thấy nội dung của Lan: %q", v)
	}
}

// Hộp thoại đăng nhập phải nằm trên hộp thoại đang mở của màn hình, và Escape không đóng hộp thoại dưới.
func TestExpiryOverOpenDialog(t *testing.T) {
	f := newFake()
	editing, name := ui.NewSignal(true), ui.NewSignal("Bạc xỉu")
	tt := uitest.New(t, View(Options{API: f, Session: f.Session}, func() {
		ui.Dialog(editing, func(panel ui.Element) {
			panel.Label("Sửa món")
			ui.TextInput(name).Label("Tên món").Style(look.Control)
		})
	}))
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Sửa món")
	expire(t, tt, f)
	tt.Key(0, ui.KeyEscape)
	if !editing.Peek() {
		t.Fatal("Escape đóng form đang sửa ở dưới")
	}
	uitest.Fill(t, tt, "Mật khẩu", password)
	uitest.Click(t, tt, "Đăng nhập")
	uitest.WaitFor(t, tt, "hộp thoại đăng nhập đóng", func() bool { return !tt.HasText("Mật khẩu") })
	if v := uitest.Value(t, tt, "Tên món"); v != "Bạc xỉu" {
		t.Errorf("form = %q", v)
	}
}

func TestChangeServer(t *testing.T) {
	f := newFake()
	var saved []string
	tt := uitest.New(t, View(Options{API: f, Session: f.Session, ServerURL: "https://pos.example.com", SetServer: func(url string) error {
		if url == "http://sai" {
			return errors.New("Địa chỉ máy chủ phải bắt đầu bằng https://") //nolint:staticcheck // Câu hiện cho người dùng.
		}
		saved = append(saved, url)
		return nil
	}}, app(f)))
	uitest.Click(t, tt, "Máy chủ")
	if v := uitest.Value(t, tt, "Địa chỉ máy chủ"); v != "https://pos.example.com" {
		t.Errorf("địa chỉ đang dùng = %q", v)
	}
	uitest.Fill(t, tt, "Địa chỉ máy chủ", "http://sai")
	uitest.Click(t, tt, "Lưu")
	if !tt.HasText("phải bắt đầu bằng https://") || len(saved) != 0 {
		t.Errorf("đang có %q", tt.Texts())
	}
	uitest.Fill(t, tt, "Địa chỉ máy chủ", "https://moi.example.com")
	uitest.Click(t, tt, "Lưu")
	if len(saved) != 1 || saved[0] != "https://moi.example.com" {
		t.Errorf("đã lưu %q", saved)
	}
}

func TestOfflineShownOnLoginPage(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	before, _ := tt.Find("Đăng nhập")
	f.Fail("GetMeta", backend.ErrOffline)
	_, _ = f.GetMeta(t.Context())
	uitest.WaitText(t, tt, "Mất kết nối")
	if after, _ := tt.Find("Đăng nhập"); after != before {
		t.Errorf("báo mất kết nối làm xô form: %v thành %v", before, after)
	}
	f.Fail("GetMeta", nil)
	_, _ = f.GetMeta(t.Context())
	uitest.WaitFor(t, tt, "hết Mất kết nối", func() bool { return !tt.HasText("Mất kết nối") })
}

// Có mạng lại thì câu báo lỗi mạng của lần đăng nhập trước phải mất, không thì nó nói sai.
func TestOfflineErrorClearsWhenBackOnline(t *testing.T) {
	f := newFake()
	f.Fail("Login", backend.ErrOffline)
	f.Fail("GetMeta", backend.ErrOffline)
	tt := open(t, f)
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Không kết nối được máy chủ")
	uitest.WaitFor(t, tt, "mất mạng", func() bool { return !f.Session.Online.Peek() })
	f.Fail("GetMeta", nil)
	tt.Advance(checkEvery)
	uitest.WaitFor(t, tt, "hết lỗi mạng", func() bool { return !tt.HasText("Không kết nối được máy chủ") })
}

// App cũ mà phiên hết hạn thì không đăng nhập lại được, nên phải có đường ra.
func TestLogoutWhenUpdateRequired(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Xin chào Lan")
	expire(t, tt, f)
	f.SetMinDesktopVersion("0.2.0")
	tt.Advance(checkEvery)
	uitest.WaitText(t, tt, "Cần cập nhật ứng dụng")
	uitest.Click(t, tt, "Đăng xuất")
	uitest.WaitFor(t, tt, "đăng xuất", func() bool { return f.Session.Staff.Peek() == nil })
	uitest.WaitFor(t, tt, "màn đăng nhập", func() bool {
		return tt.HasText("Coffee POS") && !tt.HasText("Đăng xuất") && !tt.HasText("Xin chào")
	})
}

// Người khác đang gõ tên mình thì phiên cũ không được tự mở đè lên.
func TestTypingStopsRestore(t *testing.T) {
	f := newFake()
	f.Fail("GetMeta", backend.ErrOffline)
	var restores int32
	started, release := make(chan struct{}), make(chan struct{})
	tt := uitest.New(t, View(Options{API: f, Session: f.Session, Restore: func(ctx context.Context) error {
		atomic.AddInt32(&restores, 1)
		close(started)
		<-release
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_, err := f.Login(ctx, "lan", password)
		return err
	}}, app(f)))
	uitest.WaitText(t, tt, "Mật khẩu")
	f.Fail("GetMeta", nil)

	uitest.Fill(t, tt, "Tên đăng nhập", "minh")
	tt.Advance(checkEvery)
	uitest.WaitFor(t, tt, "lần kiểm tra thứ ba", func() bool {
		if len(f.Calls("GetMeta")) == 2 && atomic.LoadInt32(&restores) == 0 {
			tt.Advance(checkEvery) // Chỉ có tác dụng khi lần thứ hai đã xong.
		}
		return len(f.Calls("GetMeta")) == 3 || atomic.LoadInt32(&restores) > 0
	})
	if atomic.LoadInt32(&restores) != 0 {
		t.Fatal("mở phiên cũ khi form đã có nội dung")
	}

	// Xóa hết thì phiên cũ được mở lại, nhưng gõ tiếp trong lúc chờ thì hủy.
	uitest.Fill(t, tt, "Tên đăng nhập", "")
	tt.Advance(checkEvery)
	uitest.WaitFor(t, tt, "mở phiên cũ", func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	})
	uitest.Fill(t, tt, "Tên đăng nhập", "minh")
	close(release)
	uitest.WaitFor(t, tt, "vẫn kiểm tra kết nối", func() bool {
		tt.Advance(checkEvery)
		return len(f.Calls("GetMeta")) >= 5
	})
	if v := uitest.Value(t, tt, "Tên đăng nhập"); v != "minh" {
		t.Errorf("tên đăng nhập = %q", v)
	}
}

// Hộp thoại mở từ kết quả của yêu cầu không được nằm trên hộp đăng nhập lại; lưu dở thì tự lưu tiếp.
func TestExpiryDuringSave(t *testing.T) {
	f := newFake()
	conflict := ui.NewSignal(false)
	tt := uitest.New(t, View(Options{API: f, Session: f.Session}, func() {
		c := ui.Current()
		backend.BindScreen(c)
		ui.Button("Lưu").Style(look.Control).OnClick(func() {
			backend.Run(c, func(ctx context.Context) (client.Menu, error) { return f.GetMenu(ctx, true) },
				func(client.Menu, error) { conflict.Set(true) })
		})
		ui.Dialog(conflict, func(panel ui.Element) { ui.Text("Món này vừa được người khác sửa") })
	}))
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Lưu")
	release := f.Hold("GetMenu")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "yêu cầu", func() bool { return len(f.Calls("GetMenu")) == 1 })
	f.Expire()
	_, _ = f.ListStaff(t.Context())
	uitest.WaitText(t, tt, "Phiên đăng nhập đã hết hạn")
	release()
	time.Sleep(20 * time.Millisecond)
	tt.Frame()
	if conflict.Peek() {
		t.Fatal("hộp thoại của màn hình mở đè lên hộp đăng nhập lại")
	}
	uitest.Fill(t, tt, "Mật khẩu", password)
	uitest.Click(t, tt, "Đăng nhập")
	uitest.WaitText(t, tt, "Món này vừa được người khác sửa")
}

func TestPasswordCanBeShown(t *testing.T) {
	tt := open(t, newFake())
	uitest.Fill(t, tt, "Mật khẩu", password)
	if tt.HasText(password) {
		t.Error("mật khẩu hiện ngay khi gõ")
	}
	uitest.Click(t, tt, "Hiện mật khẩu")
	if !tt.HasText(password) {
		t.Errorf("đang có %q", tt.Texts())
	}
}

func TestLoginButtonKeepsPlaceWhileBusy(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	before, _ := tt.AccessByRole(ui.RoleButton, "Đăng nhập")
	release := f.Hold("Login")
	defer release()
	signIn(t, tt, "lan", password)
	after, ok := tt.AccessByRole(ui.RoleButton, "Đang đăng nhập…")
	if !ok || !after.Disabled || after.Bounds != before.Bounds {
		t.Errorf("nút khi đang gửi: %+v, trước đó ở %v", after, before.Bounds)
	}
}

// Đăng xuất ở hộp đăng nhập lại bỏ nội dung đang nhập mà không hỏi thêm, nên hộp phải nói trước.
func TestLogoutOverUnsavedSaysSo(t *testing.T) {
	const said = "Đăng xuất sẽ bỏ nội dung chưa lưu."
	for _, dirty := range []bool{true, false} {
		f := newFake()
		tt := uitest.New(t, View(Options{API: f, Session: f.Session}, func() {
			unsaved.Host(f.Session)
			ui.Text("Danh sách món")
			question := ui.NewSignal(unsaved.Question{})
			if dirty {
				question = ui.NewSignal(unsaved.Question{Title: "Bỏ thay đổi của Trà?"})
			}
			unsaved.Declare(question.Get)
		}))
		signIn(t, tt, "lan", password)
		uitest.WaitText(t, tt, "Danh sách món")
		f.SetMinDesktopVersion("0.2.0")
		tt.Advance(checkEvery)
		expire(t, tt, f)
		uitest.WaitText(t, tt, "Cần cập nhật ứng dụng")
		if got := tt.HasText(said); got != dirty {
			t.Errorf("chưa lưu = %v mà có lời báo = %v", dirty, got)
		}
		uitest.Click(t, tt, "Đăng xuất")
		uitest.WaitFor(t, tt, "đăng xuất", func() bool { return f.Session.Staff.Peek() == nil })
	}
}

// Người bị khóa, hoặc người khác đến dùng máy, không đăng nhập lại bằng tài khoản cũ được, nên luôn có đường ra.
func TestLogoutFromExpiryDialog(t *testing.T) {
	f := newFake()
	tt := open(t, f)
	signIn(t, tt, "lan", password)
	uitest.WaitText(t, tt, "Xin chào Lan")
	f.Lock(f.Session.Staff.Peek().Id)
	_, _ = f.GetMe(t.Context())
	uitest.WaitText(t, tt, "Phiên đăng nhập đã hết hạn")
	uitest.Fill(t, tt, "Mật khẩu", password)
	uitest.Click(t, tt, "Đăng nhập")
	uitest.WaitText(t, tt, "Tên đăng nhập hoặc mật khẩu không đúng")
	uitest.Click(t, tt, "Đăng xuất")
	uitest.WaitFor(t, tt, "đăng xuất", func() bool { return f.Session.Staff.Peek() == nil })
	uitest.WaitText(t, tt, "Coffee POS")
	if tt.HasText("Đăng xuất") || uitest.Value(t, tt, "Tên đăng nhập") != "" {
		t.Errorf("đang có %q", tt.Texts())
	}
}
