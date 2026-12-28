package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

// Quy tắc nghiệp vụ nằm ở test của package menu. Ở đây chỉ kiểm tra phần HTTP: mã trạng thái, JSON và quyền.

func decode[T any](t *testing.T, r response, status int) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.want(t, status).body, &v); err != nil {
		t.Fatalf("%v: %s", err, r.body)
	}
	return v
}

func (s server) call(t *testing.T, token, method, path string, body any) response {
	t.Helper()
	return s.do(t, request{method: method, path: path, token: token, body: toJSON(t, body)})
}

type object = map[string]any

func TestEmptyMenuReturnsArrays(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "quanly", "manager"))
	res := s.do(t, request{method: "GET", path: "/v1/menu", token: token}).want(t, http.StatusOK)
	if got := strings.TrimSpace(string(res.body)); got != `{"categories":[],"modifier_groups":[],"products":[]}` {
		t.Errorf("menu rỗng = %s", got)
	}
	category := decode[httpapi.Category](t, s.call(t, token, "POST", "/v1/categories",
		object{"name": "Trà", "position": 0, "active": true}), http.StatusCreated)
	res = s.call(t, token, "POST", "/v1/modifier-groups",
		object{"name": "Đá", "min_select": 0, "max_select": 1, "active": true, "modifiers": []any{}}).want(t, http.StatusCreated)
	if !bytes.Contains(res.body, []byte(`"modifiers":[]`)) {
		t.Errorf("nhóm = %s", res.body)
	}
	res = s.call(t, token, "POST", "/v1/products", object{
		"category_id": category.Id, "name": "Trà đào", "description": "", "position": 0, "active": true,
		"variants":           []any{object{"name": "M", "price": 1, "position": 0, "active": true}},
		"modifier_group_ids": []any{},
	}).want(t, http.StatusCreated)
	if !bytes.Contains(res.body, []byte(`"modifier_group_ids":[]`)) {
		t.Errorf("món = %s", res.body)
	}
}

func TestMenuOverHTTP(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "quanly", "manager"))

	category := decode[httpapi.Category](t, s.call(t, token, "POST", "/v1/categories",
		object{"name": " Cà phê ", "position": 2, "active": true}), http.StatusCreated)
	if want := (httpapi.Category{Id: category.Id, Name: "Cà phê", Position: 2, Active: true, Version: 1}); category != want {
		t.Errorf("danh mục = %+v", category)
	}
	category = decode[httpapi.Category](t, s.call(t, token, "PUT", "/v1/categories/"+category.Id.String(),
		object{"name": "Cafe", "position": 3, "active": true, "version": 1}), http.StatusOK)
	if want := (httpapi.Category{Id: category.Id, Name: "Cafe", Position: 3, Active: true, Version: 2}); category != want {
		t.Errorf("danh mục sau khi sửa = %+v", category)
	}

	groupBody := object{
		"name": "Topping", "min_select": 1, "max_select": 2, "active": true, "version": 1,
		"modifiers": []any{object{"name": "Trân châu", "price": 5000, "position": 4, "active": true}},
	}
	group := decode[httpapi.ModifierGroup](t, s.call(t, token, "POST", "/v1/modifier-groups", groupBody), http.StatusCreated)
	groupBody["modifiers"] = []any{object{"id": group.Modifiers[0].Id, "name": "Trân châu đen", "price": 7000, "position": 4, "active": true}}
	group = decode[httpapi.ModifierGroup](t, s.call(t, token, "PUT", "/v1/modifier-groups/"+group.Id.String(), groupBody), http.StatusOK)
	modifier := httpapi.Modifier{Id: group.Modifiers[0].Id, Name: "Trân châu đen", Price: 7000, Position: 4, Active: true}
	if group.Name != "Topping" || group.MinSelect != 1 || group.MaxSelect != 2 || !group.Active || group.Version != 2 ||
		!slices.Equal(group.Modifiers, []httpapi.Modifier{modifier}) {
		t.Errorf("nhóm = %+v", group)
	}

	variant := object{"name": "M", "price": 35000, "position": 1, "active": true}
	body := object{
		"category_id": category.Id, "name": "Bạc xỉu", "description": "Nhiều sữa", "position": 5, "active": true, "version": 1,
		"variants": []any{variant}, "modifier_group_ids": []any{group.Id},
	}
	product := decode[httpapi.Product](t, s.call(t, token, "POST", "/v1/products", body), http.StatusCreated)
	variant["id"], variant["price"] = product.Variants[0].Id, 39000
	path := "/v1/products/" + product.Id.String()
	product = decode[httpapi.Product](t, s.call(t, token, "PUT", path, body), http.StatusOK)
	want := toJSON(t, httpapi.Product{
		Id: product.Id, CategoryId: category.Id, Name: "Bạc xỉu", Description: "Nhiều sữa", Position: 5, Active: true, Version: 2,
		Variants:         []httpapi.Variant{{Id: product.Variants[0].Id, Name: "M", Price: 39000, Position: 1, Active: true}},
		ModifierGroupIds: []uuid.UUID{group.Id},
	})
	if got := toJSON(t, product); got != want {
		t.Errorf("món = %s\ncần %s", got, want)
	}
	menu := decode[httpapi.Menu](t, s.do(t, request{method: "GET", path: "/v1/menu?include_inactive=true", token: token}), http.StatusOK)
	if got, want := toJSON(t, menu), toJSON(t, httpapi.Menu{
		Categories: []httpapi.Category{category}, Products: []httpapi.Product{product}, ModifierGroups: []httpapi.ModifierGroup{group},
	}); got != want {
		t.Errorf("menu = %s\ncần %s", got, want)
	}

	// Lỗi của service đến app còn đủ mã và trường.
	s.call(t, token, "PUT", path, body).wantError(t, http.StatusConflict, "version_conflict", "")
	body["version"] = 2
	// uniqueItems của hợp đồng so theo chuỗi, nên không bắt được ID chỉ khác hoa thường.
	id := group.Id.String()
	body["modifier_group_ids"] = []any{strings.ToLower(id), strings.ToUpper(id)}
	s.call(t, token, "PUT", path, body).wantError(t, http.StatusBadRequest, "invalid_request", "modifier_group_ids")
	body["modifier_group_ids"] = []any{}
	variant["id"] = uuid.New()
	s.call(t, token, "PUT", path, body).wantError(t, http.StatusBadRequest, "invalid_request", "variants[0].id")
	s.call(t, token, "PUT", "/v1/products/"+uuid.NewString(), body).wantError(t, http.StatusNotFound, "not_found", "")
	s.call(t, token, "POST", "/v1/categories", object{"name": "CAFE", "position": 0, "active": true}).
		wantError(t, http.StatusConflict, "duplicate_name", "name")
}

func TestBaristaTogglesSoldOut(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	barista := s.session(t, s.addUser(t, "phache", "barista"))
	category := decode[httpapi.Category](t, s.call(t, manager, "POST", "/v1/categories",
		object{"name": "Trà", "position": 0, "active": true}), http.StatusCreated)
	group := decode[httpapi.ModifierGroup](t, s.call(t, manager, "POST", "/v1/modifier-groups", object{
		"name": "Đá", "min_select": 0, "max_select": 1, "active": true,
		"modifiers": []any{object{"name": "Ít", "price": 0, "position": 0, "active": true}},
	}), http.StatusCreated)
	body := object{
		"category_id": category.Id, "name": "Trà đào", "description": "", "position": 0, "active": true, "version": 1,
		"variants": []any{
			object{"name": "M", "price": 1, "position": 0, "active": true},
			object{"name": "L", "price": 2, "position": 0, "active": false},
		},
		"modifier_group_ids": []any{},
	}
	product := decode[httpapi.Product](t, s.call(t, manager, "POST", "/v1/products", body), http.StatusCreated)
	path := "/v1/products/" + product.Id.String()

	off := decode[httpapi.Product](t, s.call(t, barista, "PATCH", path+"/availability", object{"sold_out": true}), http.StatusOK)
	if !off.SoldOut || off.Version != 1 || len(off.Variants) != 1 {
		t.Errorf("món = %+v", off)
	}
	modifier := decode[httpapi.Modifier](t, s.call(t, barista, "PATCH",
		"/v1/modifiers/"+group.Modifiers[0].Id.String()+"/availability", object{"sold_out": true}), http.StatusOK)
	if !modifier.SoldOut || modifier.Id != group.Modifiers[0].Id {
		t.Errorf("tùy chọn = %+v", modifier)
	}
	s.call(t, barista, "PUT", path, body).wantError(t, http.StatusForbidden, "forbidden", "")

	// include_inactive bị bỏ qua, không báo lỗi, khi người gọi không quản lý menu.
	for token, variants := range map[string]int{barista: 1, manager: 2} {
		menu := decode[httpapi.Menu](t, s.do(t, request{method: "GET", path: "/v1/menu?include_inactive=true", token: token}), http.StatusOK)
		if n := len(menu.Products[0].Variants); n != variants || !menu.Products[0].SoldOut {
			t.Errorf("món = %+v, cần %d size", menu.Products[0], variants)
		}
	}
}
