package backend

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
)

func pump(t *testing.T, tt *ui.Tester, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("chờ quá lâu")
		}
		if tt.FrameRequested() {
			tt.Frame()
		}
	}
}

func TestRunPostsResult(t *testing.T) {
	result := ui.NewSignal("")
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Text(result)
		ui.Button("Gọi").OnClick(func() {
			Run(c, func(context.Context) (string, error) { return "xong", nil }, func(v string, err error) { result.Set(v) })
		})
	}, 200, 100)
	t.Cleanup(tt.Close)
	if err := tt.Click("Gọi"); err != nil {
		t.Fatal(err)
	}
	pump(t, tt, func() bool { return tt.HasText("xong") })
}

// Yêu cầu bắt đầu từ một nút bấm vẫn bị hủy khi màn hình chứa nút đó đóng.
func TestRunCanceledWithScreen(t *testing.T) {
	open := ui.NewSignal(true)
	canceled := make(chan struct{})
	doneCalled := false
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Show(open, func() {
			BindScreen(c)
			ui.Button("Gọi").OnClick(func() {
				Run(c, func(ctx context.Context) (int, error) {
					<-ctx.Done()
					close(canceled)
					return 0, ctx.Err()
				}, func(int, error) { doneCalled = true })
			})
		})
		ui.Button("Đóng").OnClick(func() { open.Set(false) })
	}, 200, 100)
	t.Cleanup(tt.Close)
	for _, b := range []string{"Gọi", "Đóng"} {
		if err := tt.Click(b); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("đóng màn hình không hủy yêu cầu")
	}
	time.Sleep(5 * time.Millisecond)
	tt.Frame()
	if doneCalled {
		t.Error("done chạy sau khi màn hình đã đóng")
	}
}

// Màn mới mở không bị ảnh hưởng khi màn cũ đóng.
func TestNextScreenHasOwnLifetime(t *testing.T) {
	page := ui.NewSignal("một")
	got := errors.New("chưa chạy")
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.DynamicOn(page.Get, func(p string) {
			BindScreen(c)
			ui.Button("Gọi " + p).OnClick(func() {
				Run(c, func(ctx context.Context) (int, error) { return 0, ctx.Err() }, func(_ int, err error) { got = err })
			})
		})
		ui.Button("Đổi").OnClick(func() { page.Set("hai") })
	}, 200, 100)
	t.Cleanup(tt.Close)
	for _, b := range []string{"Đổi", "Gọi hai"} {
		if err := tt.Click(b); err != nil {
			t.Fatal(err)
		}
	}
	pump(t, tt, func() bool { return got == nil })
}

// screenOf dựng một màn gọi op bằng Run mỗi khi bấm "Gọi", và ghi mọi kết quả nó nhận được.
func screenOf(t *testing.T, session *Session, op func(context.Context) (string, error)) (tt *ui.Tester, got *[]error) {
	t.Helper()
	got = new([]error)
	tt = ui.NewTester(func() {
		c := ui.Current()
		session.Attach(c)
		BindScreen(c)
		ui.Button("Gọi").OnClick(func() {
			Run(c, op, func(_ string, err error) { *got = append(*got, err) })
		})
	}, 200, 100)
	t.Cleanup(tt.Close)
	return tt, got
}

func settle(tt *ui.Tester) {
	for range 20 {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
}

// Màn hình không bao giờ nhận ErrUnauthenticated: yêu cầu chờ đăng nhập lại rồi được gửi lại.
func TestRunRetriesAfterLogin(t *testing.T) {
	f := NewFake()
	f.SignIn(f.AddStaff("lan", "mat-khau-dai", "Lan", client.RoleManager))
	tt, got := screenOf(t, f.Session, func(ctx context.Context) (string, error) { _, err := f.ListStaff(ctx); return "", err })
	f.Expire()
	if err := tt.Click("Gọi"); err != nil {
		t.Fatal(err)
	}
	pump(t, tt, f.Session.NeedsLogin.Peek)
	settle(tt)
	if len(*got) != 0 {
		t.Fatalf("màn hình nhận %v trong lúc chờ đăng nhập lại", *got)
	}
	if _, err := f.Login(t.Context(), "lan", "mat-khau-dai"); err != nil {
		t.Fatal(err)
	}
	pump(t, tt, func() bool { return len(*got) == 1 })
	if (*got)[0] != nil || len(f.Calls("ListStaff")) != 2 {
		t.Errorf("kết quả = %v sau %d lần gọi", *got, len(f.Calls("ListStaff")))
	}
}

// Kết quả của yêu cầu khác, như xung đột phiên bản, có thể mở hộp thoại nên cũng phải chờ.
func TestRunHoldsResultsDuringLogin(t *testing.T) {
	f := NewFake()
	f.SignIn(f.AddStaff("lan", "mat-khau-dai", "Lan", client.RoleManager))
	release := make(chan struct{})
	tt, got := screenOf(t, f.Session, func(context.Context) (string, error) { <-release; return "", conflict() })
	if err := tt.Click("Gọi"); err != nil {
		t.Fatal(err)
	}
	f.Expire()
	_, _ = f.ListStaff(t.Context())
	pump(t, tt, f.Session.NeedsLogin.Peek)
	close(release)
	settle(tt)
	if len(*got) != 0 {
		t.Fatalf("màn hình nhận %v trong lúc chờ đăng nhập lại", *got)
	}
	_, _ = f.Login(t.Context(), "lan", "mat-khau-dai")
	pump(t, tt, func() bool { return len(*got) == 1 })
	if errorCode((*got)[0]) != "version_conflict" {
		t.Errorf("kết quả = %v", *got)
	}
}

// Người khác đăng nhập thì việc dở dang của người trước không được gửi lại bằng tên người mới.
func TestRunDropsWorkOfPreviousStaff(t *testing.T) {
	f := NewFake()
	f.AddStaff("minh", "mat-khau-dai", "Minh", client.RoleManager)
	f.SignIn(f.AddStaff("lan", "mat-khau-dai", "Lan", client.RoleManager))
	tt, got := screenOf(t, f.Session, func(ctx context.Context) (string, error) { _, err := f.ListStaff(ctx); return "", err })
	f.Expire()
	if err := tt.Click("Gọi"); err != nil {
		t.Fatal(err)
	}
	pump(t, tt, f.Session.NeedsLogin.Peek)
	_, _ = f.Login(t.Context(), "minh", "mat-khau-dai")
	pump(t, tt, func() bool { return !f.Session.NeedsLogin.Peek() })
	settle(tt)
	if len(*got) != 0 || len(f.Calls("ListStaff")) != 1 {
		t.Errorf("kết quả = %v sau %d lần gọi", *got, len(f.Calls("ListStaff")))
	}
}
