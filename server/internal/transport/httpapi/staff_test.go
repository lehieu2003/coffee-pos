package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

func (s server) createStaff(t *testing.T, token, username, name string, roles ...string) response {
	t.Helper()
	return s.do(t, request{method: "POST", path: "/v1/staff", token: token, body: toJSON(t, map[string]any{
		"username": username, "display_name": name, "password": password, "roles": append([]string{}, roles...),
	})})
}

func (s server) updateStaff(t *testing.T, token string, id uuid.UUID, body string) response {
	t.Helper()
	return s.do(t, request{method: "PATCH", path: "/v1/staff/" + id.String(), token: token, body: body})
}

func (s server) resetPassword(t *testing.T, token string, id uuid.UUID) response {
	t.Helper()
	return s.do(t, request{
		method: "POST", path: "/v1/staff/" + id.String() + "/password", token: token,
		body: toJSON(t, map[string]string{"password": newPassword}),
	})
}

func (s server) listStaff(t *testing.T, token string) response {
	t.Helper()
	return s.do(t, request{method: "GET", path: "/v1/staff", token: token})
}

func (r response) staff(t *testing.T) httpapi.Staff {
	t.Helper()
	var staff httpapi.Staff
	if err := json.Unmarshal(r.body, &staff); err != nil {
		t.Fatal(err)
	}
	return staff
}

func TestCreateStaffCanLogin(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))

	created := s.createStaff(t, manager, " Lan ", " Chị Lan ", "server", "barista").want(t, http.StatusCreated).staff(t)
	if created.Id == uuid.Nil || created.Username != "Lan" || created.DisplayName != "Chị Lan" || !created.Active ||
		!slices.Equal(created.Roles, []httpapi.Role{httpapi.RoleBarista, httpapi.RoleServer}) ||
		!slices.Equal(created.Permissions, []httpapi.Permission{httpapi.PermissionMenuAvailability, httpapi.PermissionMenuRead}) {
		t.Errorf("nhân viên = %+v", created)
	}
	if me := s.me(t, s.token(t, "lan")).want(t, http.StatusOK).staff(t); toJSON(t, me) != toJSON(t, created) {
		t.Errorf("getMe = %+v, cần %+v", me, created)
	}
}

func TestUsernameCaseInsensitive(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	lan := s.createStaff(t, manager, "lan", "Lan", "cashier").want(t, http.StatusCreated).staff(t)

	s.createStaff(t, manager, "LAN", "Lan khác", "cashier").wantError(t, http.StatusConflict, "duplicate_name", "username")
	// Tên của tài khoản đã khóa vẫn đang được dùng.
	s.updateStaff(t, manager, lan.Id, `{"active":false}`).want(t, http.StatusOK)
	s.createStaff(t, manager, "Lan", "Lan khác", "cashier").wantError(t, http.StatusConflict, "duplicate_name", "username")
	// Chỉ tên đăng nhập phải khác nhau.
	s.createStaff(t, manager, "lan2", "Lan", "cashier").want(t, http.StatusCreated)
}

func TestStaffNeedsRole(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	id := s.addUser(t, "quanly", "manager")
	manager := s.session(t, id)
	s.createStaff(t, manager, "lan", "Lan").wantError(t, http.StatusBadRequest, "invalid_request", "roles")
	s.updateStaff(t, manager, id, `{"roles":[]}`).wantError(t, http.StatusBadRequest, "invalid_request", "roles")
}

func TestUpdateStaffChangesOnlySentFields(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	lan := s.addUser(t, "lan", "cashier")

	cashier := []httpapi.Permission{
		httpapi.PermissionMenuRead, httpapi.PermissionOrdersSell, httpapi.PermissionOrdersRead, httpapi.PermissionShiftsOperate,
	}
	want := httpapi.Staff{
		Id: lan, Username: "lan", DisplayName: "lan", Active: true,
		Roles: []httpapi.Role{httpapi.RoleCashier}, Permissions: cashier,
	}
	check := func(body string) {
		t.Helper()
		got := s.updateStaff(t, manager, lan, body).want(t, http.StatusOK).staff(t)
		if toJSON(t, got) != toJSON(t, want) {
			t.Errorf("%s: %+v, cần %+v", body, got, want)
		}
	}
	// username và version không có trong StaffUpdate nên bị bỏ qua.
	want.DisplayName = "Chị Lan"
	check(`{"display_name":" Chị Lan ","username":"khac","version":99}`)
	want.Active = false
	check(`{"active":false}`)
	want.Roles = []httpapi.Role{httpapi.RoleBarista, httpapi.RoleCashier}
	want.Permissions = append([]httpapi.Permission{httpapi.PermissionMenuAvailability}, cashier...)
	check(`{"roles":["cashier","barista"]}`)
	want.Active = true
	check(`{"active":true}`)
	s.updateStaff(t, manager, lan, `{"username":"khac"}`).wantError(t, http.StatusBadRequest, "invalid_request", "")
}

func TestMissingStaff(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	s.updateStaff(t, manager, uuid.New(), `{"active":false}`).wantError(t, http.StatusNotFound, "not_found", "")
	s.resetPassword(t, manager, uuid.New()).wantError(t, http.StatusNotFound, "not_found", "")
}

func TestCannotRemoveLastManager(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	id, other := s.addUser(t, "quanly", "manager"), s.addUser(t, "cu", "manager")
	manager := s.session(t, id)
	s.updateStaff(t, manager, other, `{"active":false}`).want(t, http.StatusOK)

	// Quản lý đã khóa không được tính.
	for _, body := range []string{`{"active":false}`, `{"roles":["cashier"]}`, `{"roles":["manager"],"active":false}`} {
		s.updateStaff(t, manager, id, body).wantError(t, http.StatusConflict, "last_manager", "")
	}
	s.updateStaff(t, manager, id, `{"display_name":"Lan","roles":["cashier","manager"],"active":true}`).want(t, http.StatusOK)
	s.updateStaff(t, manager, other, `{"roles":["cashier"]}`).want(t, http.StatusOK)
	if n := s.queryInt(t, "SELECT count(*) FROM user_roles WHERE user_id = $1", id); n != 2 {
		t.Errorf("quản lý có %d vai trò, cần 2", n)
	}
}

// Hợp đồng chỉ cấm khi là quản lý cuối cùng, nên quản lý tự khóa hoặc tự bỏ vai trò của mình được.
func TestManagerRemovesSelf(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	a, b := s.addUser(t, "an", "manager"), s.addUser(t, "binh", "manager")
	s.addUser(t, "chi", "manager")

	token := s.session(t, a)
	s.updateStaff(t, token, a, `{"active":false}`).want(t, http.StatusOK)
	s.me(t, token).wantError(t, http.StatusUnauthorized, "unauthenticated", "")

	token = s.session(t, b)
	s.updateStaff(t, token, b, `{"roles":["cashier"]}`).want(t, http.StatusOK)
	s.me(t, token).want(t, http.StatusOK)
	s.listStaff(t, token).wantError(t, http.StatusForbidden, "forbidden", "")
}

func TestRoleChangeAppliesToOpenSession(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	s.addUser(t, "lan", "manager")
	lan := s.token(t, "lan")
	me := s.me(t, lan).want(t, http.StatusOK).staff(t)
	s.listStaff(t, lan).want(t, http.StatusOK)

	s.updateStaff(t, manager, me.Id, `{"roles":["cashier"]}`).want(t, http.StatusOK)
	s.listStaff(t, lan).wantError(t, http.StatusForbidden, "forbidden", "")
	s.createStaff(t, lan, "moi", "Mới", "manager").wantError(t, http.StatusForbidden, "forbidden", "")
	s.updateStaff(t, lan, me.Id, `{"roles":["manager"]}`).wantError(t, http.StatusForbidden, "forbidden", "")
	// Phiên vẫn còn, chỉ đổi quyền.
	if got := s.me(t, lan).want(t, http.StatusOK).staff(t); !slices.Equal(got.Roles, []httpapi.Role{httpapi.RoleCashier}) {
		t.Errorf("vai trò = %v", got.Roles)
	}

	s.updateStaff(t, manager, me.Id, `{"roles":["manager"]}`).want(t, http.StatusOK)
	s.listStaff(t, lan).want(t, http.StatusOK)
}

func TestLockRevokesSessions(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	id := s.addUser(t, "lan", "cashier")
	token := s.token(t, "lan")

	s.updateStaff(t, manager, id, `{"active":false}`).want(t, http.StatusOK)
	s.me(t, token).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	s.login(t, "lan", password).wantError(t, http.StatusUnauthorized, "invalid_credentials", "")

	// Mở khóa không làm phiên cũ sống lại.
	s.updateStaff(t, manager, id, `{"active":true}`).want(t, http.StatusOK)
	s.me(t, token).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	s.login(t, "lan", password).want(t, http.StatusOK)
}

func TestResetPasswordRevokesSessions(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	managerID := s.addUser(t, "quanly", "manager")
	manager := s.session(t, managerID)
	id := s.addUser(t, "lan", "cashier")
	tokens := []string{s.token(t, "lan"), s.token(t, "lan")}

	s.resetPassword(t, manager, id).want(t, http.StatusNoContent)
	for _, token := range tokens {
		s.me(t, token).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	}
	s.me(t, manager).want(t, http.StatusOK)
	s.login(t, "lan", password).want(t, http.StatusUnauthorized)
	s.login(t, "lan", newPassword).want(t, http.StatusOK)

	// Đặt lại mật khẩu không mở khóa tài khoản.
	s.updateStaff(t, manager, id, `{"active":false}`).want(t, http.StatusOK)
	s.resetPassword(t, manager, id).want(t, http.StatusNoContent)
	s.login(t, "lan", newPassword).want(t, http.StatusUnauthorized)

	// Đặt lại cho chính mình thì phiên đang dùng cũng mất.
	s.resetPassword(t, manager, managerID).want(t, http.StatusNoContent)
	s.me(t, manager).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	s.login(t, "quanly", newPassword).want(t, http.StatusOK)
}

// Người bị khóa vì nhập sai quá nhiều lần được quản lý đặt lại mật khẩu thì phải dùng được ngay.
func TestResetPasswordClearsFailedAttempts(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	id := s.addUser(t, "Lan", "cashier")
	s.addUser(t, "minh", "cashier")
	token := s.token(t, "lan")
	for range 5 {
		s.login(t, "lan", wrong).want(t, http.StatusUnauthorized)
		s.login(t, "minh", wrong).want(t, http.StatusUnauthorized)
		s.changePassword(t, token, wrong).want(t, http.StatusBadRequest)
	}
	s.login(t, "lan", password).wantError(t, http.StatusTooManyRequests, "too_many_attempts", "")
	s.changePassword(t, token, password).wantError(t, http.StatusTooManyRequests, "too_many_attempts", "")

	s.resetPassword(t, manager, id).want(t, http.StatusNoContent)
	s.login(t, "lan", newPassword).want(t, http.StatusOK)
	res := s.do(t, request{method: "POST", path: "/v1/me/password", token: s.session(t, id), body: toJSON(t,
		map[string]string{"current_password": newPassword, "new_password": password})})
	res.want(t, http.StatusNoContent)

	// Người khác vẫn bị giới hạn, và tổng số lần sai của IP không đổi.
	s.login(t, "minh", password).want(t, http.StatusTooManyRequests)
	if n := s.queryInt(t, "SELECT count(*) FROM login_attempts WHERE kind = 'login'"); n != 10 {
		t.Errorf("IP còn %d lần sai, cần 10", n)
	}
}

// Khóa bị giữ lâu thì yêu cầu phải thôi chờ và trả kết nối về pool.
func TestStaffLockTimeout(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	id := s.addUser(t, "lan", "cashier")
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := tx.Exec(t.Context(), "SELECT pg_advisory_xact_lock(hashtextextended('staff', 0))"); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	s.updateStaff(t, manager, id, `{"active":false}`).wantError(t, http.StatusServiceUnavailable, "unavailable", "")
	if d := time.Since(start); d < 2*time.Second || d > 8*time.Second {
		t.Errorf("chờ khóa %v, cần khoảng 3 giây", d)
	}
	if n := s.pool.Stat().AcquiredConns(); n != 1 {
		t.Errorf("%d kết nối đang bị giữ, cần 1 của test", n)
	}
}

// Deadlock không hết sau khi thử lại là tạm thời, không phải lỗi server.
func TestDeadlockIsUnavailable(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	id := s.addUser(t, "lan", "cashier")
	s.exec(t, `CREATE FUNCTION fail() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'deadlock' USING ERRCODE = '40P01'; END $$`)
	for _, table := range []string{"categories", "users"} {
		s.exec(t, "CREATE TRIGGER fail BEFORE INSERT OR UPDATE ON "+table+" FOR EACH ROW EXECUTE FUNCTION fail()")
	}
	s.updateStaff(t, manager, id, `{"active":false}`).wantError(t, http.StatusServiceUnavailable, "unavailable", "")
	s.call(t, manager, "POST", "/v1/categories", map[string]any{"name": "Trà", "position": 0, "active": true}).
		wantError(t, http.StatusServiceUnavailable, "unavailable", "")
}

func TestStaffChangesAudited(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	managerID := s.addUser(t, "quanly", "manager")
	manager := s.session(t, managerID)
	created := s.createStaff(t, manager, "lan", "Lan", "cashier").want(t, http.StatusCreated)
	id := created.staff(t).Id
	updated := s.updateStaff(t, manager, id, `{"display_name":"Chị Lan","roles":["server","barista"],"active":false}`).want(t, http.StatusOK)
	reset := s.resetPassword(t, manager, id).want(t, http.StatusNoContent)
	// Yêu cầu không đổi gì hoặc bị từ chối không để lại nhật ký.
	s.updateStaff(t, manager, id, `{"display_name":" Chị Lan ","roles":["barista","server"],"active":false}`).want(t, http.StatusOK)
	s.createStaff(t, manager, "LAN", "Lan", "cashier").want(t, http.StatusConflict)
	s.updateStaff(t, manager, managerID, `{"active":false}`).want(t, http.StatusConflict)

	first := `{"username":"lan","display_name":"Lan","roles":["cashier"],"active":true}`
	second := `{"username":"lan","display_name":"Chị Lan","roles":["barista","server"],"active":false}`
	for _, tt := range []struct {
		action        string
		res           response
		before, after *string
	}{
		{"staff.create", created, nil, &first},
		{"staff.update", updated, &first, &second},
		{"staff.reset_password", reset, nil, nil},
	} {
		if n := s.queryInt(t, `SELECT count(*) FROM audit_logs WHERE action = $1 AND entity_type = 'staff' AND entity_id = $2
			AND actor_id = $3 AND request_id = $4
			AND before IS NOT DISTINCT FROM $5::jsonb AND after IS NOT DISTINCT FROM $6::jsonb`,
			tt.action, id, managerID, tt.res.Header.Get("X-Request-ID"), tt.before, tt.after); n != 1 {
			t.Errorf("%s: có %d dòng nhật ký đúng, cần 1", tt.action, n)
		}
	}
	if n := s.queryInt(t, "SELECT count(*) FROM audit_logs"); n != 3 {
		t.Errorf("có %d dòng nhật ký, cần 3", n)
	}
	if n := s.queryInt(t, "SELECT count(*) FROM audit_logs a WHERE a::text ~ 'argon2|password_hash|mật-khẩu'"); n != 0 {
		t.Error("nhật ký có mật khẩu hoặc mã băm")
	}
	for _, secret := range []string{password, newPassword, "argon2id"} {
		if strings.Contains(s.logs.String(), secret) {
			t.Errorf("log có bí mật %q", secret)
		}
	}
}

func TestListStaffSorted(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	for _, in := range [][2]string{{"nv5", "Em"}, {"nv4", "Đan"}, {"nv2", "Dung"}, {"nv3", "Đan"}, {"nv1", "an"}} {
		s.createStaff(t, manager, in[0], in[1], "cashier").want(t, http.StatusCreated)
	}
	s.exec(t, "UPDATE users SET active = false WHERE username = 'nv2'")

	var list httpapi.StaffList
	if err := json.Unmarshal(s.listStaff(t, manager).want(t, http.StatusOK).body, &list); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, staff := range list.Staff {
		got = append(got, staff.Username)
		if staff.Active != (staff.Username != "nv2") {
			t.Errorf("%s: active = %v", staff.Username, staff.Active)
		}
	}
	if want := []string{"nv1", "nv2", "nv3", "nv4", "nv5", "quanly"}; !slices.Equal(got, want) {
		t.Errorf("thứ tự = %v, cần %v", got, want)
	}
}

func TestStaffEmptyListsAreArrays(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	id := s.addUser(t, "lan") // tài khoản cũ không có vai trò nào
	for name, res := range map[string]response{
		"listStaff":   s.listStaff(t, manager),
		"updateStaff": s.updateStaff(t, manager, id, `{"display_name":"Lan"}`),
	} {
		res.want(t, http.StatusOK)
		if !bytes.Contains(res.body, []byte(`"roles":[]`)) || !bytes.Contains(res.body, []byte(`"permissions":[]`)) {
			t.Errorf("%s: danh sách rỗng phải là []: %s", name, res.body)
		}
	}
}
