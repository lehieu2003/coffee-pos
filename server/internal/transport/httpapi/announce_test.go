package httpapi_test

import (
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

// Các test ở đây kiểm tra việc ghi nào báo topic nào. Luồng SSE nằm ở events_test.go.

// listen chạy một Hub trên database của s, như một tiến trình server khác, và trả một luồng đã nghe được.
func (s server) listen(t *testing.T) *events.Stream {
	t.Helper()
	hub := events.NewHub(s.pool, slog.New(slog.DiscardHandler))
	return s.run(t.Context(), t, hub)
}

// announced trả các topic đã báo từ lần gọi trước. PostgreSQL giữ thứ tự commit, nên lời báo gửi sau cùng đến sau cùng.
// last là topic của lời báo đó, và phải là topic mà test không chờ.
func (s server) announced(t *testing.T, stream *events.Stream, last string) []string {
	t.Helper()
	err := db.InTx(t.Context(), s.pool, func(tx pgx.Tx) error { return events.Notify(t.Context(), tx, last) })
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for deadline := time.After(10 * time.Second); ; {
		select {
		case <-stream.Ready():
			got = append(got, stream.Take()...)
		case <-deadline:
			t.Fatalf("mới nhận %v", got)
		}
		if i := slices.Index(got, last); i >= 0 {
			got = slices.Delete(got, i, i+1)
			slices.Sort(got)
			return slices.Compact(got)
		}
	}
}

func TestWritesAnnounceTopic(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	stream := s.listen(t)
	manager := s.token
	s.exec(t, "INSERT INTO user_roles (user_id, role) VALUES ($1, 'manager')", s.cashier)
	expect := func(what string, topics ...string) {
		t.Helper()
		if got := s.announced(t, stream, events.Shifts); !slices.Equal(got, topics) {
			t.Errorf("%s: báo %v, cần %v", what, got, topics)
		}
	}
	write := func(what, method, path string, body object, topics ...string) response {
		t.Helper()
		res := s.call(t, manager, method, path, body)
		if res.StatusCode >= 300 {
			t.Fatalf("%s: %d %s", what, res.StatusCode, res.body)
		}
		expect(what, topics...)
		return res
	}

	category := decode[httpapi.Category](t, write("thêm danh mục", "POST", "/v1/categories",
		object{"name": "Trà", "position": 1, "active": true}, events.Menu), http.StatusCreated)
	write("sửa danh mục", "PUT", "/v1/categories/"+category.Id.String(),
		object{"name": "Trà nóng", "position": 1, "active": true, "version": 1}, events.Menu)
	product := decode[httpapi.Product](t, write("thêm món", "POST", "/v1/products", object{
		"category_id": category.Id, "name": "Trà đào", "description": "", "position": 0, "active": true,
		"variants": []any{object{"name": "M", "price": 1000, "position": 0, "active": true}}, "modifier_group_ids": []any{},
	}, events.Menu), http.StatusCreated)
	write("sửa món", "PUT", "/v1/products/"+product.Id.String(), object{
		"category_id": category.Id, "name": "Trà đào", "description": "", "position": 1, "active": true, "version": 1,
		"variants":           []any{object{"id": product.Variants[0].Id, "name": "M", "price": 1000, "position": 0, "active": true}},
		"modifier_group_ids": []any{},
	}, events.Menu)
	write("hết món", "PATCH", "/v1/products/"+product.Id.String()+"/availability", object{"sold_out": true}, events.Menu)
	write("hết món lần nữa", "PATCH", "/v1/products/"+product.Id.String()+"/availability", object{"sold_out": true})
	write("hết tùy chọn", "PATCH", "/v1/modifiers/"+s.item.String()+"/availability", object{"sold_out": true}, events.Menu)
	write("hết tùy chọn lần nữa", "PATCH", "/v1/modifiers/"+s.item.String()+"/availability", object{"sold_out": true})
	write("còn tùy chọn", "PATCH", "/v1/modifiers/"+s.item.String()+"/availability", object{"sold_out": false}, events.Menu)
	group := decode[httpapi.ModifierGroup](t, write("thêm nhóm", "POST", "/v1/modifier-groups", object{
		"name": "Đá", "min_select": 0, "max_select": 1, "active": true,
		"modifiers": []any{object{"name": "Ít đá", "price": 0, "position": 0, "active": true}},
	}, events.Menu), http.StatusCreated)
	write("sửa nhóm", "PUT", "/v1/modifier-groups/"+group.Id.String(), object{
		"name": "Mức đá", "min_select": 0, "max_select": 1, "active": true, "version": 1,
		"modifiers": []any{object{"id": group.Modifiers[0].Id, "name": "Ít đá", "price": 0, "position": 0, "active": true}},
	}, events.Menu)
	settings := decode[httpapi.Settings](t, s.get(t, "/v1/settings"), http.StatusOK)
	write("sửa thông tin quán", "PUT", "/v1/settings", object{
		"shop_name": "Quán", "address": "", "phone": "", "receipt_footer": "", "public_url": "", "version": settings.Version,
	}, events.Settings)

	key := uuid.New()
	s.post(t, "/v1/orders", key, s.order()).want(t, http.StatusCreated)
	expect("tạo đơn", events.Orders)
	s.post(t, "/v1/orders", key, s.order()).want(t, http.StatusCreated)
	expect("gửi lại đơn cũ")
	waiting := s.order()
	delete(waiting, "payment")
	first := decode[httpapi.Order](t, s.post(t, "/v1/orders", uuid.New(), waiting), http.StatusCreated)
	second := decode[httpapi.Order](t, s.post(t, "/v1/orders", uuid.New(), waiting), http.StatusCreated)
	expect("tạo đơn chờ", events.Orders)
	s.post(t, "/v1/orders/"+first.Id.String()+"/payment", uuid.New(), object{"method": "cash", "tendered": 100000}).want(t, http.StatusOK)
	expect("thu tiền", events.Orders)
	s.post(t, "/v1/orders/"+second.Id.String()+"/cancel", uuid.New(), object{"reason": "Khách đổi ý"}).want(t, http.StatusOK)
	expect("hủy đơn", events.Orders)

	s.get(t, "/v1/orders").want(t, http.StatusOK)
	s.post(t, "/v1/orders/quote", uuid.New(), object{"lines": []any{s.line()}}).want(t, http.StatusOK)
	bad := s.order()
	bad["expected_total"] = 1
	s.post(t, "/v1/orders", uuid.New(), bad).wantError(t, http.StatusConflict, "total_changed", "expected_total")
	expect("đọc, báo giá và việc ghi bị từ chối")
}

// Thu tiền không báo shifts: ca đang mở chỉ nói đủ những gì không lộ số tiền trong két, nên nó không đổi theo đơn.
func TestShiftWritesAnnounceTopic(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	stream := s.listen(t)
	token := s.session(t, s.addUser(t, "thungan", "cashier"))
	write := func(what, path string, key uuid.UUID, status int, body object, topics ...string) response {
		t.Helper()
		res := s.do(t, request{method: "POST", path: path, token: token, idempotencyKey: key.String(), body: toJSON(t, body)}).want(t, status)
		if got := s.announced(t, stream, events.Menu); !slices.Equal(got, topics) {
			t.Errorf("%s: báo %v, cần %v", what, got, topics)
		}
		return res
	}
	key := uuid.New()
	opened := decode[httpapi.Shift](t, write("mở ca", "/v1/shifts", key, http.StatusCreated, object{"opening_cash": 1000}, events.Shifts), http.StatusCreated)
	write("gửi lại việc mở ca", "/v1/shifts", key, http.StatusCreated, object{"opening_cash": 1000})
	write("mở ca thứ hai", "/v1/shifts", uuid.New(), http.StatusConflict, object{"opening_cash": 1000})
	path := "/v1/shifts/" + opened.Id.String()
	write("thu khác", path+"/movements", uuid.New(), http.StatusOK, object{"kind": "in", "amount": 500, "reason": "Tiền lẻ"}, events.Shifts)
	write("đếm két", path+"/counts", uuid.New(), http.StatusOK, object{"counted_cash": 1}, events.Shifts)
	counted := decode[httpapi.Shift](t, write("đếm lại", path+"/counts", uuid.New(), http.StatusOK, object{"counted_cash": 1500}, events.Shifts), http.StatusOK)
	write("chốt ca", path+"/close", uuid.New(), http.StatusOK, object{"count_id": counted.Counts[1].Id}, events.Shifts)
}
