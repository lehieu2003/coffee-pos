package api_test

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// Quyền của operation không cần một quyền cụ thể.
const (
	public   = "công khai"
	signedIn = "đăng nhập"
)

type operation struct {
	route      string
	permission string
	errors     []string
}

// Bảng operation trong kế hoạch bước 1, Task 2. Mọi operation đều có thêm lỗi 500.
var operations = map[string]operation{
	"getMeta":                 {"GET /v1/meta", public, nil},
	"login":                   {"POST /v1/auth/login", public, []string{"400", "401", "429"}},
	"logout":                  {"POST /v1/auth/logout", signedIn, []string{"401", "403"}},
	"getMe":                   {"GET /v1/me", signedIn, []string{"401", "403"}},
	"changeMyPassword":        {"POST /v1/me/password", signedIn, []string{"400", "401", "403", "429"}},
	"listStaff":               {"GET /v1/staff", "staff.manage", []string{"401", "403"}},
	"createStaff":             {"POST /v1/staff", "staff.manage", []string{"400", "401", "403", "409"}},
	"updateStaff":             {"PATCH /v1/staff/{id}", "staff.manage", []string{"400", "401", "403", "404", "409"}},
	"resetStaffPassword":      {"POST /v1/staff/{id}/password", "staff.manage", []string{"400", "401", "403", "404"}},
	"getMenu":                 {"GET /v1/menu", "menu.read", []string{"400", "401", "403"}},
	"createCategory":          {"POST /v1/categories", "menu.manage", []string{"400", "401", "403", "409"}},
	"updateCategory":          {"PUT /v1/categories/{id}", "menu.manage", []string{"400", "401", "403", "404", "409"}},
	"createProduct":           {"POST /v1/products", "menu.manage", []string{"400", "401", "403", "409"}},
	"updateProduct":           {"PUT /v1/products/{id}", "menu.manage", []string{"400", "401", "403", "404", "409"}},
	"createModifierGroup":     {"POST /v1/modifier-groups", "menu.manage", []string{"400", "401", "403", "409"}},
	"updateModifierGroup":     {"PUT /v1/modifier-groups/{id}", "menu.manage", []string{"400", "401", "403", "404", "409"}},
	"setProductAvailability":  {"PATCH /v1/products/{id}/availability", "menu.availability", []string{"400", "401", "403", "404"}},
	"setModifierAvailability": {"PATCH /v1/modifiers/{id}/availability", "menu.availability", []string{"400", "401", "403", "404"}},
}

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("openapi.yaml")
	if err != nil {
		t.Fatalf("đọc openapi.yaml: %v", err)
	}
	return doc
}

// eachOperation gọi fn cho từng operation, kèm "METHOD /đường/dẫn".
func eachOperation(doc *openapi3.T, fn func(route string, op *openapi3.Operation)) {
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			fn(method+" "+path, op)
		}
	}
}

// eachSchema gọi fn cho schema và mọi schema con, kèm đường dẫn đến nó.
func eachSchema(path string, ref *openapi3.SchemaRef, fn func(path string, s *openapi3.Schema)) {
	if ref == nil {
		return
	}
	fn(path, ref.Value)
	eachSchema(path+"[]", ref.Value.Items, fn)
	for name, prop := range ref.Value.Properties {
		eachSchema(path+"."+name, prop, fn)
	}
}

func bodySchema(content openapi3.Content) *openapi3.SchemaRef {
	if media := content.Get("application/json"); media != nil {
		return media.Schema
	}
	return nil
}

func TestSpecIsValid(t *testing.T) {
	if err := loadSpec(t).Validate(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestOperations(t *testing.T) {
	doc := loadSpec(t)
	seen := map[string]bool{}

	eachOperation(doc, func(route string, op *openapi3.Operation) {
		want, ok := operations[op.OperationID]
		if !ok {
			t.Errorf("%s: operationId %q không có trong bảng", route, op.OperationID)
			return
		}
		seen[op.OperationID] = true
		if route != want.route {
			t.Errorf("%s: đường dẫn là %q, cần %q", op.OperationID, route, want.route)
		}

		security := doc.Security
		if op.Security != nil {
			security = *op.Security
		}
		needsToken := len(security) > 0
		for _, requirement := range security {
			if _, ok := requirement["bearerAuth"]; !ok {
				needsToken = false
			}
		}
		if needsToken != (want.permission != public) {
			t.Errorf("%s: bắt buộc bearerAuth = %v, cần %v", op.OperationID, needsToken, !needsToken)
		}

		wantPermission := want.permission
		if wantPermission == public || wantPermission == signedIn {
			wantPermission = ""
		}
		if got, _ := op.Extensions["x-permission"].(string); got != wantPermission {
			t.Errorf("%s: x-permission = %q, cần %q", op.OperationID, got, wantPermission)
		}
	})

	for id := range operations {
		if !seen[id] {
			t.Errorf("thiếu operation %s", id)
		}
	}
}

func TestErrorResponses(t *testing.T) {
	doc := loadSpec(t)
	eachOperation(doc, func(_ string, op *openapi3.Operation) {
		var got []string
		for status, response := range op.Responses.Map() {
			if status < "400" {
				continue
			}
			got = append(got, status)
			schema := bodySchema(response.Value.Content)
			if schema == nil || schema.Ref != "#/components/schemas/Error" {
				t.Errorf("%s: phản hồi %s không dùng schema Error", op.OperationID, status)
			}
		}
		slices.Sort(got)
		want := append(slices.Clone(operations[op.OperationID].errors), "500")
		if !slices.Equal(got, want) {
			t.Errorf("%s: khai báo lỗi %v, cần %v", op.OperationID, got, want)
		}
	})
}

func TestErrorCodes(t *testing.T) {
	schema := loadSpec(t).Components.Schemas["ErrorCode"]
	if schema == nil {
		t.Fatal("thiếu schema ErrorCode")
	}
	want := []any{
		"invalid_request", "unauthenticated", "invalid_credentials", "too_many_attempts", "forbidden",
		"not_found", "duplicate_name", "version_conflict", "last_manager", "internal",
		"payload_too_large", "not_implemented", "unavailable",
	}
	if !slices.Equal(schema.Value.Enum, want) {
		t.Errorf("mã lỗi là %v, cần %v", schema.Value.Enum, want)
	}
}

func TestPasswordsNeverReturned(t *testing.T) {
	doc := loadSpec(t)
	isPassword := func(path string) bool {
		return strings.Contains(path[strings.LastIndex(path, ".")+1:], "password")
	}
	requests := 0

	eachOperation(doc, func(_ string, op *openapi3.Operation) {
		if op.RequestBody != nil {
			eachSchema(op.OperationID, bodySchema(op.RequestBody.Value.Content), func(path string, s *openapi3.Schema) {
				if !isPassword(path) {
					return
				}
				requests++
				if !s.WriteOnly || s.Format != "password" {
					t.Errorf("%s: cần writeOnly và format password", path)
				}
			})
		}
		for status, response := range op.Responses.Map() {
			eachSchema(op.OperationID+" "+status, bodySchema(response.Value.Content), func(path string, s *openapi3.Schema) {
				if isPassword(path) || s.WriteOnly {
					t.Errorf("%s: phản hồi chứa mật khẩu hoặc trường writeOnly", path)
				}
			})
		}
	})

	// login, createStaff, resetStaffPassword và hai trường của changeMyPassword.
	if requests != 5 {
		t.Errorf("thấy %d trường mật khẩu trong yêu cầu, cần 5", requests)
	}
}

// Mọi dữ liệu gửi lên đều có giới hạn, để server và app kiểm tra giống nhau.
func TestRequestsAreBounded(t *testing.T) {
	eachOperation(loadSpec(t), func(route string, op *openapi3.Operation) {
		if op.RequestBody == nil {
			if !strings.HasPrefix(route, http.MethodGet) && op.OperationID != "logout" {
				t.Errorf("%s: thiếu nội dung yêu cầu", op.OperationID)
			}
			return
		}
		if !op.RequestBody.Value.Required {
			t.Errorf("%s: nội dung yêu cầu phải bắt buộc", op.OperationID)
		}
		eachSchema(op.OperationID, bodySchema(op.RequestBody.Value.Content), func(path string, s *openapi3.Schema) {
			switch {
			case s.ReadOnly:
				t.Errorf("%s: yêu cầu chứa trường readOnly", path)
			case s.Type.Is("string") && s.MaxLength == nil && len(s.Enum) == 0 && s.Format != "uuid":
				t.Errorf("%s: chuỗi thiếu maxLength", path)
			case s.Type.Is("array") && s.MaxItems == nil:
				t.Errorf("%s: mảng thiếu maxItems", path)
			case s.Type.Is("integer") && (s.Min == nil || s.Max == nil):
				t.Errorf("%s: số thiếu minimum hoặc maximum", path)
			}
			if strings.HasSuffix(path, ".price") && (s.Format != "int64" || *s.Min != 0 || *s.Max != 100_000_000) {
				t.Errorf("%s: giá phải là int64 từ 0 đến 100.000.000", path)
			}
			if strings.HasSuffix(path, "name") && !strings.HasSuffix(path, "username") &&
				(s.MinLength != 1 || *s.MaxLength != 100) {
				t.Errorf("%s: tên phải dài 1–100 ký tự", path)
			}
			// Đủ ngắn cho tên như "an", "vy".
			if path == "createStaff.username" && s.MinLength != 2 {
				t.Errorf("%s: tối thiểu %d ký tự, cần 2", path, s.MinLength)
			}
		})
	})
}

// PUT thay cả đối tượng: gửi lại version đã đọc và ID của dòng con đang có.
func TestUpdatesCarryVersionAndChildIDs(t *testing.T) {
	doc := loadSpec(t)
	children := map[string]string{"updateProduct": "variants", "updateModifierGroup": "modifiers"}
	bodies := map[string]*openapi3.Schema{}
	eachOperation(doc, func(_ string, op *openapi3.Operation) {
		if op.RequestBody != nil {
			bodies[op.OperationID] = bodySchema(op.RequestBody.Value.Content).Value
		}
	})

	for _, id := range []string{"updateCategory", "updateProduct", "updateModifierGroup"} {
		body := bodies[id]
		if body == nil {
			t.Errorf("%s: thiếu nội dung yêu cầu", id)
			continue
		}
		fields := slices.Sorted(maps.Keys(body.Properties))
		required := slices.Sorted(slices.Values(body.Required))
		if !slices.Contains(fields, "version") || !slices.Equal(fields, required) {
			t.Errorf("%s: PUT cần version và mọi trường bắt buộc; có %v, bắt buộc %v", id, fields, required)
		}
		if child, ok := children[id]; ok {
			item := body.Properties[child].Value.Items.Value
			if item.Properties["id"] == nil || slices.Contains(item.Required, "id") {
				t.Errorf("%s: %s[].id phải có và không bắt buộc", id, child)
			}
			if item.Properties["sold_out"] != nil {
				t.Errorf("%s: sold_out chỉ đổi qua operation availability", id)
			}
		}
		if body.Properties["sold_out"] != nil {
			t.Errorf("%s: sold_out chỉ đổi qua operation availability", id)
		}
	}
}
