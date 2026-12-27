package backend

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
)

const lanCashierJSON = `{"id":"11111111-1111-1111-1111-111111111111","username":"lan","display_name":"Lan",
	"roles":["cashier"],"permissions":["menu.read"],"active":true}`

// Lỗi nào có thể đến sau khi server đã ghi thì phải được coi là chưa rõ.
func TestUnclear(t *testing.T) {
	for _, tc := range []struct {
		name   string
		handle http.HandlerFunc
		want   bool
	}{
		{"đứt mạng", drop, true},
		{"502 của proxy", func(w http.ResponseWriter, _ *http.Request) { respond(w, 502, "bad gateway") }, true},
		{"504 của proxy", func(w http.ResponseWriter, _ *http.Request) { respond(w, 504, "<h1>timeout</h1>") }, true},
		{"502 có mã", func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 502, errorJSON("bad_gateway", "Lỗi proxy"))
		}, true},
		{"504 có mã", func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 504, errorJSON("gateway_timeout", "Lỗi proxy"))
		}, true},
		{"internal", func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 500, errorJSON("internal", "Máy chủ gặp lỗi"))
		}, true},
		{"trả lời không đọc được", func(w http.ResponseWriter, _ *http.Request) { respond(w, 201, "<h1>Wi-Fi quán</h1>") }, true},
		{"unavailable", func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 503, errorJSON("unavailable", "Chưa phục vụ được"))
		}, false},
		{"forbidden", func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 403, errorJSON("forbidden", "Không có quyền"))
		}, false},
		{"trùng tên", func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 409, errorJSON("duplicate_name", "Đã có"))
		}, false},
		{"xong", func(w http.ResponseWriter, _ *http.Request) { respond(w, 201, lanJSON) }, false},
	} {
		b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{"POST /v1/staff": tc.handle})
		_, err := b.CreateStaff(t.Context(), client.StaffCreate{})
		if got := Unclear(err); got != tc.want {
			t.Errorf("%s: Unclear(%v) = %v", tc.name, err, got)
		}
		if got := Forbidden(err); got != (tc.name == "forbidden") {
			t.Errorf("%s: Forbidden(%v) = %v", tc.name, err, got)
		}
	}
}

// revoked là server mà mọi yêu cầu về nhân viên bị từ chối, còn GET /v1/me do me trả lời.
func revoked(t *testing.T, me http.HandlerFunc) (b *Backend, asked *atomic.Int32) {
	t.Helper()
	asked = &atomic.Int32{}
	b = serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"POST /v1/auth/login": loginAs("tok"),
		"POST /v1/auth/logout": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(204)
		},
		"GET /v1/meta": func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 200, `{"version":"1.0.0","min_desktop_version":"0.1.0"}`)
		},
		"/v1/staff": func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 403, errorJSON("forbidden", "Không có quyền"))
		},
		"GET /v1/me": func(w http.ResponseWriter, r *http.Request) {
			asked.Add(1)
			me(w, r)
		},
	})
	return b, asked
}

func TestForbiddenRefreshesPermissions(t *testing.T) {
	b, asked := revoked(t, func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, lanCashierJSON) })
	w := openWindow(b.Session)
	login(t, b, "lan")
	w.wait(t, "đăng nhập", func() bool { return b.Session.Can("staff.manage") })
	if _, err := b.ListStaff(t.Context()); !Forbidden(err) {
		t.Fatalf("err = %v", err)
	}
	w.wait(t, "quyền mới", func() bool { return !b.Session.Can("staff.manage") })
	if n := asked.Load(); n != 1 || !b.Session.Can("menu.read") || b.Session.Refused.Peek() {
		t.Errorf("hỏi %d lần, Refused = %v", n, b.Session.Refused.Peek())
	}
}

// Nhiều yêu cầu cùng bị từ chối thì chỉ hỏi một lần.
func TestForbiddenAsksOnce(t *testing.T) {
	release := make(chan struct{})
	b, asked := revoked(t, func(w http.ResponseWriter, _ *http.Request) {
		<-release
		respond(w, 200, lanCashierJSON)
	})
	w := openWindow(b.Session)
	login(t, b, "lan")
	w.flush()
	for range 5 {
		_, _ = b.ListStaff(t.Context())
	}
	w.wait(t, "lần hỏi", func() bool { return asked.Load() > 0 })
	close(release)
	w.wait(t, "quyền mới", func() bool { return !b.Session.Can("staff.manage") })
	if n := asked.Load(); n != 1 {
		t.Errorf("hỏi %d lần", n)
	}
}

// Hỏi mà lỗi, kể cả lỗi từ chối, thì thôi: hỏi lại ngay là vòng lặp không dừng.
func TestForbiddenDoesNotLoop(t *testing.T) {
	for name, me := range map[string]http.HandlerFunc{
		"từ chối": func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 403, errorJSON("forbidden", "Không có quyền"))
		},
		"đứt mạng": drop,
		"rỗng":     func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, `{}`) },
	} {
		b, asked := revoked(t, me)
		w := openWindow(b.Session)
		login(t, b, "lan")
		w.flush()
		_, _ = b.ListStaff(t.Context())
		time.Sleep(50 * time.Millisecond)
		w.flush()
		// http.Transport tự gửi lại một GET bị đứt trên kết nối dùng lại, nên có thể thấy hai lần.
		if n := asked.Load(); n < 1 || n > 2 {
			t.Errorf("%s: hỏi %d lần", name, n)
		}
		if !b.Session.Can("staff.manage") {
			t.Errorf("%s: hỏi lỗi mà quyền thay đổi", name)
		}
		// Lần bị từ chối sau vẫn được hỏi lại.
		before := asked.Load()
		_, _ = b.ListStaff(t.Context())
		w.wait(t, name+": lần hỏi sau", func() bool { return asked.Load() > before })
	}
}

// Câu trả lời về muộn của người trước không được đổi quyền của người đang dùng.
func TestForbiddenAnswerOfPreviousStaff(t *testing.T) {
	reached, release := make(chan struct{}, 1), make(chan struct{})
	b, _ := revoked(t, func(w http.ResponseWriter, _ *http.Request) {
		reached <- struct{}{}
		<-release
		respond(w, 200, lanCashierJSON)
	})
	w := openWindow(b.Session)
	login(t, b, "lan")
	_, _ = b.ListStaff(t.Context())
	<-reached
	if err := b.Logout(t.Context()); err != nil {
		t.Fatal(err)
	}
	login(t, b, "lan") // Lượt mới, quyền vừa đọc lúc đăng nhập.
	close(release)
	time.Sleep(50 * time.Millisecond)
	w.flush()
	if !b.Session.Can("staff.manage") {
		t.Error("câu trả lời của lượt trước đổi quyền của lượt này")
	}
}

// Màn còn mở nên done đã báo lỗi, nhưng quyền mới sắp đóng màn: Session phải nhớ để còn nói với người dùng.
func TestRefusedWriteThenScreenCloses(t *testing.T) {
	for op, want := range map[string]bool{"ghi": true, "đọc": false} {
		f := NewFake()
		f.AddStaff("chu", phrase, "Chủ", client.RoleManager)
		lan := f.AddStaff("lan", phrase, "Lan", client.RoleManager)
		f.SignIn(lan)
		var said []error
		tt := ui.NewTester(func() {
			c := ui.Current()
			f.Session.Attach(c)
			ui.Show(func() bool { return f.Session.Can("staff.manage") }, func() {
				BindScreen(c)
				ui.Button("Gọi").OnClick(func() {
					Run(c, func(ctx context.Context) (int, error) {
						if op == "đọc" {
							_, err := f.ListStaff(ctx)
							return 0, err
						}
						return 0, f.ResetStaffPassword(ctx, lan.Id, phrase)
					}, func(_ int, err error) { said = append(said, err) })
				})
			})
		}, 200, 100)
		t.Cleanup(tt.Close)
		release := f.Hold("GetMe")
		f.SetRoles(lan.Id, client.RoleCashier)
		press(t, tt, "Gọi")
		pump(t, tt, func() bool { return len(said) == 1 })
		if !slices.ContainsFunc(said, Forbidden) || f.Session.Refused.Peek() {
			t.Fatalf("%s: done nhận %v, Refused = %v", op, said, f.Session.Refused.Peek())
		}
		release()
		pump(t, tt, func() bool { return !f.Session.Can("staff.manage") })
		if got := f.Session.Refused.Peek(); got != want {
			t.Errorf("%s: Refused = %v", op, got)
		}
	}
}
