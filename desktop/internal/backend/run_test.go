package backend

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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
