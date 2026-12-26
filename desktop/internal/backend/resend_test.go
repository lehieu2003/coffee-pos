package backend

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// server là server HTTP giả có phiên: login mở phiên cho người có tên đó, expire kết thúc mọi phiên đang mở.
type server struct {
	mu       sync.Mutex
	valid    map[string]bool
	logins   int
	requests []string
	// answer trả lời yêu cầu có token còn hạn; nil hoặc trả false thì server trả 200 với danh sách rỗng.
	answer func(w http.ResponseWriter, r *http.Request) bool
}

const minhJSON = `{"id":"22222222-2222-2222-2222-222222222222","username":"minh","display_name":"Minh","roles":["manager"],` +
	`"permissions":["staff.manage"],"active":true}`

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.URL.Path {
	case "/v1/meta":
		respond(w, 200, `{"version":"1.0.0","min_desktop_version":"0.1.0"}`)
		return
	case "/v1/auth/login":
		staff, name := lanJSON, "lan"
		if strings.Contains(string(body), "minh") {
			staff, name = minhJSON, "minh"
		}
		s.logins++
		token := name + strings.Repeat("+", s.logins)
		s.valid[token] = true
		respond(w, 200, `{"token":"`+token+`","expires_at":"2030-01-01T00:00:00Z","staff":`+staff+`}`)
		return
	case "/v1/auth/logout":
		w.WriteHeader(204)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.requests = append(s.requests, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+token+" "+string(body)))
	valid, answer := s.valid[token], s.answer
	s.mu.Unlock() // answer có thể chờ lâu.
	defer s.mu.Lock()
	switch {
	case !valid:
		unauthenticated(w, r)
	case answer != nil && answer(w, r):
	case r.Method == http.MethodPost:
		respond(w, 201, lanJSON)
	default:
		respond(w, 200, `{"staff":[]}`)
	}
}

func (s *server) expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.valid)
}

func (s *server) got() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// signedInAs trả về server giả và Backend đã đăng nhập bằng tài khoản lan.
func signedInAs(t *testing.T) (*server, *Backend) {
	t.Helper()
	srv := &server{valid: map[string]bool{}}
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{"/": srv.ServeHTTP})
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	return srv, b
}

func press(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func login(t *testing.T, api API, name string) {
	t.Helper()
	if _, err := api.Login(t.Context(), name, "mat-khau-dai"); err != nil {
		t.Fatal(err)
	}
}

func wantRequests(t *testing.T, srv *server, want ...string) {
	t.Helper()
	if got := srv.got(); !slices.Equal(got, want) {
		t.Errorf("server nhận\n  %s\nmuốn\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

const phrase = "mat-khau-dai"

// createThenList là việc gồm hai yêu cầu; phiên hết hạn giữa hai yêu cầu.
func createThenList(api API, between func()) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		s, err := api.CreateStaff(ctx, client.StaffCreate{
			Username: "hoa", DisplayName: "Hoa", Password: phrase, Roles: []client.Role{client.RoleCashier},
		})
		if err != nil {
			return "", err
		}
		between()
		_, err = api.ListStaff(ctx)
		return s.Username, err
	}
}

func TestExpiryBetweenRequestsWritesOnce(t *testing.T) {
	t.Run("Fake", func(t *testing.T) {
		f := NewFake()
		f.SignIn(f.AddStaff("lan", "mat-khau-dai", "Lan", client.RoleManager))
		tt, got := screenOf(t, f.Session, createThenList(f, sync.OnceFunc(f.Expire)))
		press(t, tt, "Gọi")
		pump(t, tt, f.Session.NeedsLogin.Peek)
		login(t, f, "lan")
		pump(t, tt, func() bool { return len(*got) == 1 })
		if create, list := len(f.Calls("CreateStaff")), len(f.Calls("ListStaff")); create != 1 || list != 2 || (*got)[0] != nil {
			t.Errorf("tạo %d lần, đọc %d lần, kết quả %v", create, list, *got)
		}
	})
	t.Run("Backend", func(t *testing.T) {
		srv, b := signedInAs(t)
		tt, got := screenOf(t, b.Session, createThenList(b, sync.OnceFunc(srv.expire)))
		press(t, tt, "Gọi")
		pump(t, tt, b.Session.NeedsLogin.Peek)
		login(t, b, "lan")
		pump(t, tt, func() bool { return len(*got) == 1 })
		if (*got)[0] != nil {
			t.Errorf("kết quả = %v", *got)
		}
		wantRequests(t, srv,
			`POST /v1/staff lan+ {"display_name":"Hoa","password":"mat-khau-dai","roles":["cashier"],"username":"hoa"}`,
			"GET /v1/staff lan+", "GET /v1/staff lan++")
	})
}

// Mỗi lần đăng nhập lại gửi yêu cầu đúng một lần, với nội dung lúc bấm dù màn hình đã sửa dữ liệu của nó.
func TestResendOncePerLoginWithSameBody(t *testing.T) {
	srv, b := signedInAs(t)
	roles := []client.Role{client.RoleCashier}
	runs := 0
	tt, got := screenOf(t, b.Session, func(ctx context.Context) (string, error) {
		runs++
		_, err := b.UpdateStaff(ctx, client.ID{}, client.StaffUpdate{Roles: &roles})
		return "", err
	})
	srv.expire()
	press(t, tt, "Gọi")
	pump(t, tt, b.Session.NeedsLogin.Peek)
	roles[0] = client.RoleManager

	// Lần đăng nhập đầu cũng hết hạn ngay.
	srv.mu.Lock()
	expired := false
	srv.answer = func(w http.ResponseWriter, r *http.Request) bool {
		if expired {
			respond(w, 200, lanJSON)
			return true
		}
		expired = true
		unauthenticated(w, r)
		return true
	}
	srv.mu.Unlock()
	login(t, b, "lan")
	pump(t, tt, func() bool { return len(srv.got()) == 2 && b.Session.NeedsLogin.Peek() })
	login(t, b, "lan")
	pump(t, tt, func() bool { return len(*got) == 1 })
	if (*got)[0] != nil || runs != 1 {
		t.Errorf("kết quả = %v, call chạy %d lần", *got, runs)
	}
	const request = "PATCH /v1/staff/00000000-0000-0000-0000-000000000000 "
	wantRequests(t, srv, request+`lan+ {"roles":["cashier"]}`, request+`lan++ {"roles":["cashier"]}`, request+`lan+++ {"roles":["cashier"]}`)
}

// 401 của yêu cầu gửi bằng token cũ đến sau khi đã đăng nhập lại: gửi lại ngay, không đòi đăng nhập nữa.
func TestLateRejectionResendsAtOnce(t *testing.T) {
	srv, b := signedInAs(t)
	reached, release := make(chan struct{}), make(chan struct{})
	b.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.Header.Get("Authorization"), "lan+") {
			close(reached)
			<-release
		}
		return http.DefaultTransport.RoundTrip(r)
	})
	tt, got := screenOf(t, b.Session, func(ctx context.Context) (string, error) { _, err := b.ListStaff(ctx); return "", err })
	press(t, tt, "Gọi")
	<-reached
	srv.expire()
	login(t, b, "lan")
	close(release)
	pump(t, tt, func() bool { return len(*got) == 1 })
	if (*got)[0] != nil || b.Session.NeedsLogin.Peek() {
		t.Errorf("kết quả = %v, NeedsLogin = %v", *got, b.Session.NeedsLogin.Peek())
	}
	wantRequests(t, srv, "GET /v1/staff lan+", "GET /v1/staff lan++")
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOtherFailuresAreNotResent(t *testing.T) {
	for name, answer := range map[string]http.HandlerFunc{
		"401 không mã": func(w http.ResponseWriter, _ *http.Request) { respond(w, 401, "nginx") },
		"401 mã khác": func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 401, errorJSON("invalid_credentials", "Sai mật khẩu"))
		},
		"403 mã hết phiên": func(w http.ResponseWriter, _ *http.Request) { respond(w, 403, errorJSON("unauthenticated", "Lạ")) },
		"500":              func(w http.ResponseWriter, _ *http.Request) { respond(w, 500, errorJSON("internal", "Lỗi")) },
		"503":              func(w http.ResponseWriter, _ *http.Request) { respond(w, 503, "bảo trì") },
		"đứt mạng":         drop,
		"quá giờ":          func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() },
	} {
		t.Run(name, func(t *testing.T) {
			srv, b := signedInAs(t)
			b.http.Timeout = 500 * time.Millisecond
			srv.answer = func(w http.ResponseWriter, r *http.Request) bool { answer(w, r); return true }
			tt, got := screenOf(t, b.Session, func(ctx context.Context) (string, error) {
				return "", b.ResetStaffPassword(ctx, client.ID{}, "mat-khau-moi")
			})
			press(t, tt, "Gọi")
			pump(t, tt, func() bool { return len(*got) == 1 })
			login(t, b, "lan")
			settle(tt)
			if (*got)[0] == nil || len(*got) != 1 || len(srv.got()) != 1 {
				t.Errorf("kết quả = %v sau %d yêu cầu", *got, len(srv.got()))
			}
		})
	}
}

// Yêu cầu có 10 giây cho mỗi lần gửi, còn người dùng muốn đăng nhập lại lúc nào cũng được.
func TestLoginWaitIsNotRequestTime(t *testing.T) {
	srv, b := signedInAs(t)
	b.http.Timeout = 500 * time.Millisecond
	tt, got := screenOf(t, b.Session, func(ctx context.Context) (string, error) { _, err := b.ListStaff(ctx); return "", err })
	srv.expire()
	press(t, tt, "Gọi")
	pump(t, tt, b.Session.NeedsLogin.Peek)
	time.Sleep(600 * time.Millisecond)
	login(t, b, "lan")
	pump(t, tt, func() bool { return len(*got) == 1 })
	if (*got)[0] != nil {
		t.Errorf("kết quả = %v", *got)
	}
}

// Việc bị bỏ thì dừng hẳn: không gửi lại, không gửi tiếp yêu cầu sau, và done không chạy.
func TestDroppedWorkStops(t *testing.T) {
	for name, leave := range map[string]func(t *testing.T, tt *ui.Tester, b *Backend){
		"người khác đăng nhập": func(t *testing.T, _ *ui.Tester, b *Backend) { login(t, b, "minh") },
		"đăng xuất": func(t *testing.T, _ *ui.Tester, b *Backend) {
			if err := b.Logout(t.Context()); err != nil {
				t.Fatal(err)
			}
		},
		"đăng xuất rồi đăng nhập lại": func(t *testing.T, _ *ui.Tester, b *Backend) {
			if err := b.Logout(t.Context()); err != nil {
				t.Fatal(err)
			}
			login(t, b, "lan")
		},
		"đóng màn": func(t *testing.T, tt *ui.Tester, b *Backend) {
			press(t, tt, "Đóng")
			settle(tt)
			login(t, b, "lan")
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv, b := signedInAs(t)
			open, finished, done := ui.NewSignal(true), make(chan struct{}), false
			tt := ui.NewTester(func() {
				c := ui.Current()
				b.Session.Attach(c)
				ui.Show(open, func() {
					BindScreen(c)
					ui.Button("Gọi").OnClick(func() {
						Run(c, func(ctx context.Context) (int, error) {
							defer close(finished)
							_, _ = b.ListStaff(ctx)
							_, err := b.CreateStaff(ctx, client.StaffCreate{})
							return 0, err
						}, func(int, error) { done = true })
					})
				})
				ui.Button("Đóng").OnClick(func() { open.Set(false) })
			}, 200, 100)
			t.Cleanup(tt.Close)
			srv.expire()
			press(t, tt, "Gọi")
			pump(t, tt, b.Session.NeedsLogin.Peek)
			leave(t, tt, b)
			select {
			case <-finished:
			case <-time.After(5 * time.Second):
				t.Fatal("việc bị bỏ còn chạy")
			}
			settle(tt)
			if done {
				t.Error("done vẫn chạy")
			}
			wantRequests(t, srv, "GET /v1/staff lan+")
		})
	}
}

// Yêu cầu bắt đầu khi phiên đã hết hạn cũng chờ, thay vì gửi đi một yêu cầu chắc chắn bị từ chối.
func TestRequestDuringLoginWaits(t *testing.T) {
	srv, b := signedInAs(t)
	tt, got := screenOf(t, b.Session, func(ctx context.Context) (string, error) { _, err := b.ListStaff(ctx); return "", err })
	srv.expire()
	press(t, tt, "Gọi")
	pump(t, tt, b.Session.NeedsLogin.Peek)
	press(t, tt, "Gọi")
	settle(tt)
	login(t, b, "lan")
	pump(t, tt, func() bool { return len(*got) == 2 })
	wantRequests(t, srv, "GET /v1/staff lan+", "GET /v1/staff lan++", "GET /v1/staff lan++")
}

// Việc ghi được gửi lại, bị từ chối vì vừa mất quyền, mà màn hình đã đóng: Session phải biết để báo người dùng.
func TestRefusedWriteAfterScreenClosed(t *testing.T) {
	for name, tc := range map[string]struct {
		call func(*Backend, context.Context) error
		want bool
	}{
		"ghi": {func(b *Backend, ctx context.Context) error { return b.ResetStaffPassword(ctx, client.ID{}, phrase) }, true},
		"đọc": {func(b *Backend, ctx context.Context) error { _, err := b.ListStaff(ctx); return err }, false},
	} {
		t.Run(name, func(t *testing.T) {
			srv, b := signedInAs(t)
			reached, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
			srv.answer = func(w http.ResponseWriter, _ *http.Request) bool {
				close(reached)
				<-release
				respond(w, 403, errorJSON("forbidden", "Không có quyền"))
				return true
			}
			open := ui.NewSignal(true)
			tt := ui.NewTester(func() {
				c := ui.Current()
				b.Session.Attach(c)
				ui.Show(open, func() {
					BindScreen(c)
					ui.Button("Gọi").OnClick(func() {
						Run(c, func(ctx context.Context) (int, error) {
							defer close(finished)
							return 0, tc.call(b, ctx)
						}, func(int, error) { t.Error("done chạy khi màn đã đóng") })
					})
				})
			}, 200, 100)
			t.Cleanup(tt.Close)
			srv.expire()
			press(t, tt, "Gọi")
			pump(t, tt, b.Session.NeedsLogin.Peek)
			login(t, b, "lan")
			<-reached
			open.Set(false)
			settle(tt)
			close(release)
			<-finished
			settle(tt)
			if got := b.Session.Refused.Peek(); got != tc.want {
				t.Errorf("Refused = %v, muốn %v", got, tc.want)
			}
		})
	}
}
