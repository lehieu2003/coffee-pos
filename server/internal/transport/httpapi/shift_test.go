package httpapi_test

import (
	"bytes"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

// Quy tắc của ca nằm ở test của package shift. Ở đây chỉ kiểm tra phần HTTP: mã trạng thái, JSON, tham số và việc giấu số đáng có.

// currentShift trả ID của ca mà newShop đã mở.
func (s shop) currentShift(t *testing.T) string {
	t.Helper()
	current := decode[httpapi.CurrentShift](t, s.get(t, "/v1/shifts/current"), http.StatusOK)
	if current.Shift == nil {
		t.Fatal("không có ca")
	}
	return current.Shift.Id.String()
}

func (s shop) asManager(t *testing.T) shop {
	t.Helper()
	s.token = s.session(t, s.addUser(t, "quanly2", "manager"))
	return s
}

func TestShiftOverHTTP(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	manager := s.asManager(t)
	staff := toJSON(t, httpapi.StaffRef{Id: s.cashier, DisplayName: "thungan"})
	shift := "/v1/shifts/" + s.currentShift(t)

	s.post(t, "/v1/orders", uuid.New(), s.order()).want(t, http.StatusCreated)
	moveKey, countKey, closeKey := uuid.New(), uuid.New(), uuid.New()
	moveBody := object{"kind": "out", "amount": 30000, "reason": " Mua đá "}
	moved := s.post(t, shift+"/movements", moveKey, moveBody).want(t, http.StatusOK)
	m := decode[httpapi.Shift](t, moved, http.StatusOK)
	countBody := object{"counted_cash": 50000}
	counted := s.post(t, shift+"/counts", countKey, countBody).want(t, http.StatusOK)
	c := decode[httpapi.Shift](t, counted, http.StatusOK)
	closeBody := object{"count_id": c.Counts[0].Id, "note": " Thối nhầm "}
	closed := s.post(t, shift+"/close", closeKey, closeBody).want(t, http.StatusOK)
	o := decode[httpapi.Shift](t, closed, http.StatusOK)
	if len(m.Movements) != 1 || o.ClosedAt == nil {
		t.Fatalf("ca = %s", closed.body)
	}

	stamp := func(v any) string { return toJSON(t, v) }
	want := `{"closed_at":` + stamp(o.ClosedAt) + `,"closed_by":` + staff +
		`,"counts":[{"counted_at":` + stamp(c.Counts[0].CountedAt) + `,"counted_by":` + staff + `,"counted_cash":50000,"id":` + stamp(c.Counts[0].Id) + `}]` +
		`,"id":` + stamp(o.Id) + `,"movements":[{"amount":30000,"created_at":` + stamp(m.Movements[0].CreatedAt) + `,"created_by":` + staff +
		`,"id":` + stamp(m.Movements[0].Id) + `,"kind":"out","reason":"Mua đá"}],"note":"Thối nhầm","opened_at":` + stamp(o.OpenedAt) +
		`,"opened_by":` + staff + `,"opening_cash":0,"result":{"cash_sales":100000,"difference":-20000,"expected_cash":70000,"transfer_demo":0},"status":"CLOSED"}`
	if got := strings.TrimSpace(string(closed.body)); got != want {
		t.Errorf("ca đã chốt = %s\ncần %s", got, want)
	}

	// Gửi lại sau khi đã chốt vẫn nhận đúng phản hồi cũ.
	for path, c := range map[string]struct {
		key  uuid.UUID
		body object
		want []byte
	}{
		"/movements": {moveKey, moveBody, moved.body}, "/counts": {countKey, countBody, counted.body}, "/close": {closeKey, closeBody, closed.body},
	} {
		if again := s.post(t, shift+path, c.key, c.body).want(t, http.StatusOK); !bytes.Equal(again.body, c.want) {
			t.Errorf("gửi lại %s = %s\ncần %s", path, again.body, c.want)
		}
	}

	if got := strings.TrimSpace(string(s.get(t, "/v1/shifts/current").want(t, http.StatusOK).body)); got != "{}" {
		t.Errorf("không có ca = %s", got)
	}
	opened := s.post(t, "/v1/shifts", uuid.New(), object{"opening_cash": 5}).want(t, http.StatusCreated)
	if !bytes.Contains(opened.body, []byte(`"counts":[]`)) || !bytes.Contains(opened.body, []byte(`"movements":[]`)) {
		t.Errorf("ca mới = %s", opened.body)
	}
	for _, field := range []string{"closed_at", "closed_by", "note", "result"} {
		if bytes.Contains(opened.body, []byte(field)) {
			t.Errorf("ca mới có %s: %s", field, opened.body)
		}
	}
	s.post(t, "/v1/shifts", uuid.New(), object{"opening_cash": 5}).wantError(t, http.StatusConflict, "shift_already_open", "")

	list := decode[httpapi.ShiftList](t, manager.get(t, "/v1/shifts"), http.StatusOK)
	if len(list.Shifts) != 2 || list.NextCursor != nil || toJSON(t, list.Shifts[1]) != toJSON(t, o) {
		t.Errorf("lịch sử = %s", toJSON(t, list))
	}
}

// Trước lần đếm đầu tiên, không phản hồi, lỗi, nhật ký, kết quả lưu hay log nào có số đáng có, với cả thu ngân và quản lý.
func TestExpectedHiddenBeforeCount(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	manager := s.asManager(t)
	for range 3 {
		s.post(t, "/v1/orders", uuid.New(), s.order()).want(t, http.StatusCreated)
	}
	shift := "/v1/shifts/" + s.currentShift(t)
	const expected = 300000 + 7013 - 4002
	var seen []response
	see := func(r response, status int) { t.Helper(); seen = append(seen, r.want(t, status)) }
	see(s.post(t, shift+"/movements", uuid.New(), object{"kind": "in", "amount": 7013, "reason": "Thêm"}), http.StatusOK)
	see(s.post(t, shift+"/movements", uuid.New(), object{"kind": "out", "amount": 4002, "reason": "Mua đá"}), http.StatusOK)
	see(s.post(t, "/v1/shifts", uuid.New(), object{"opening_cash": 0}), http.StatusConflict)
	see(s.post(t, shift+"/close", uuid.New(), object{"count_id": uuid.New()}), http.StatusConflict)
	pending := s.order()
	delete(pending, "payment")
	waiting := decode[httpapi.Order](t, s.post(t, "/v1/orders", uuid.New(), pending), http.StatusCreated)
	see(s.post(t, shift+"/counts", uuid.New(), object{"counted_cash": 1}), http.StatusConflict)
	see(s.post(t, shift+"/counts", uuid.New(), object{"counted_cash": -1}), http.StatusBadRequest)
	see(s.get(t, "/v1/shifts/current"), http.StatusOK)
	see(manager.get(t, "/v1/shifts/current"), http.StatusOK)
	see(manager.get(t, "/v1/shifts"), http.StatusOK)

	hidden := []string{"result", "expected", "cash_sales", "difference", "transfer_demo", strconv.Itoa(expected), "303.011", "300000"}
	check := func(what, text string) {
		t.Helper()
		for _, h := range hidden {
			if strings.Contains(text, h) {
				t.Errorf("%s lộ %q: %s", what, h, text)
			}
		}
	}
	for _, r := range seen {
		check("phản hồi", string(r.body))
	}
	var stored string
	if err := s.pool.QueryRow(t.Context(), `SELECT
		coalesce((SELECT string_agg(concat_ws(' ', before, after, reason), ' ') FROM audit_logs WHERE entity_type = 'shift'), '') ||
		coalesce((SELECT string_agg(response::text, ' ') FROM idempotency_keys WHERE operation NOT LIKE '%Order'), '')`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	check("database", stored)
	check("log", s.logs.String())

	// Có kết quả ngay ở phản hồi của lần đếm đầu tiên.
	s.post(t, "/v1/orders/"+waiting.Id.String()+"/cancel", uuid.New(), object{"reason": "Khách đổi ý"}).want(t, http.StatusOK)
	counted := decode[httpapi.Shift](t, s.post(t, shift+"/counts", uuid.New(), object{"counted_cash": 1}), http.StatusOK)
	if r := counted.Result; r == nil || *r != (httpapi.ShiftResult{CashSales: 300000, ExpectedCash: expected, Difference: 1 - expected}) {
		t.Errorf("kết quả = %+v", r)
	}
}

func TestShiftBodyValidation(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	shift := "/v1/shifts/" + s.currentShift(t)
	for _, c := range []struct {
		path, body, field string
	}{
		{"/v1/shifts", `{}`, "opening_cash"},
		{"/v1/shifts", `{"opening_cash":-1}`, "opening_cash"},
		{"/v1/shifts", `{"opening_cash":100000000001}`, "opening_cash"},
		{shift + "/movements", `{"kind":"refund","amount":1,"reason":"x"}`, "kind"},
		{shift + "/movements", `{"kind":"in","amount":0,"reason":"x"}`, "amount"},
		{shift + "/movements", `{"kind":"in","amount":1,"reason":" \u200b "}`, "reason"},
		{shift + "/movements", `{"kind":"in","amount":1}`, "reason"},
		{shift + "/counts", `{"counted_cash":1.5}`, "counted_cash"},
		{shift + "/close", `{"count_id":"sai"}`, "count_id"},
		{"/v1/shifts/sai/counts", `{"counted_cash":0}`, "id"},
	} {
		t.Run(c.path+c.body, func(t *testing.T) {
			s.do(t, request{method: "POST", path: c.path, token: s.token, body: c.body, idempotencyKey: uuid.NewString()}).
				wantError(t, http.StatusBadRequest, "invalid_request", c.field)
		})
	}

	// Ghi chú chỉ có ký tự ẩn là chưa ghi chú.
	counted := decode[httpapi.Shift](t, s.post(t, shift+"/counts", uuid.New(), object{"counted_cash": 1}), http.StatusOK)
	for _, body := range []object{{"count_id": counted.Counts[0].Id}, {"count_id": counted.Counts[0].Id, "note": " \u200b\n"}} {
		s.post(t, shift+"/close", uuid.New(), body).wantError(t, http.StatusBadRequest, "note_required", "note")
	}
	s.post(t, "/v1/shifts/"+uuid.NewString()+"/counts", uuid.New(), object{"counted_cash": 1}).
		wantError(t, http.StatusNotFound, "not_found", "")
}

func TestListShiftsParams(t *testing.T) {
	t.Parallel()
	s := newShop(t).asManager(t)
	s.exec(t, `INSERT INTO shifts (status, opening_cash, opened_by, opened_at, closed_by, closed_at)
		SELECT 'CLOSED', n, $1, '2020-01-01 17:00Z', $1, now() FROM generate_series(1, 60) n`, s.cashier)
	first := decode[httpapi.ShiftList](t, s.get(t, "/v1/shifts?from=2020-01-02&to=2020-01-02"), http.StatusOK)
	if len(first.Shifts) != 50 || first.NextCursor == nil {
		t.Fatalf("trang đầu có %d ca", len(first.Shifts))
	}
	next := decode[httpapi.ShiftList](t, s.get(t, "/v1/shifts?from=2020-01-02&to=2020-01-02&cursor="+url.QueryEscape(*first.NextCursor)), http.StatusOK)
	if len(next.Shifts) != 10 || next.NextCursor != nil {
		t.Errorf("trang sau có %d ca", len(next.Shifts))
	}
	for query, want := range map[string]int{"to=2020-01-01": 0, "from=2020-01-03": 1, "from=9999-12-31&to=9999-12-31": 0, "to=0001-01-02": 0} {
		res := s.get(t, "/v1/shifts?"+query)
		if list := decode[httpapi.ShiftList](t, res, http.StatusOK); len(list.Shifts) != want || !bytes.Contains(res.body, []byte(`"shifts":[`)) {
			t.Errorf("%s: %d ca, cần %d", query, len(list.Shifts), want)
		}
	}
	for query, field := range map[string]string{
		"from=2026-13-01": "from", "from=": "from", "to=": "to", "to=27/12/2026": "to", "from=2026-12-28&to=2026-12-27": "from",
		"cursor=": "cursor", "cursor=sai": "cursor", "cursor=" + strings.Repeat("a", 201): "cursor",
	} {
		t.Run(query, func(t *testing.T) {
			s.get(t, "/v1/shifts?"+query).wantError(t, http.StatusBadRequest, "invalid_request", field)
		})
	}
}
