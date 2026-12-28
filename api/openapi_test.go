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

// Bảng operation trong kế hoạch bước 1, Task 2 và bước 2, Task 1 và 15. Mọi operation đều có thêm lỗi 500.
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
	"setProductImage":         {"PUT /v1/products/{id}/image", "menu.manage", []string{"400", "401", "403", "404", "409", "413"}},
	"removeProductImage":      {"DELETE /v1/products/{id}/image", "menu.manage", []string{"400", "401", "403", "404", "409"}},
	"getProductImage":         {"GET /v1/product-images/{id}", "menu.read", []string{"400", "401", "403", "404"}},
	"quoteOrder":              {"POST /v1/orders/quote", "orders.sell", []string{"400", "401", "403", "409"}},
	"createOrder":             {"POST /v1/orders", "orders.sell", []string{"400", "401", "403", "409"}},
	"payOrder":                {"POST /v1/orders/{id}/payment", "orders.sell", []string{"400", "401", "403", "404", "409"}},
	"cancelOrder":             {"POST /v1/orders/{id}/cancel", "orders.sell", []string{"400", "401", "403", "404", "409"}},
	"listOrders":              {"GET /v1/orders", "orders.read", []string{"400", "401", "403"}},
	"getOrder":                {"GET /v1/orders/{id}", "orders.read", []string{"400", "401", "403", "404"}},
	"getSettings":             {"GET /v1/settings", "orders.read", []string{"401", "403"}},
	"updateSettings":          {"PUT /v1/settings", "settings.manage", []string{"400", "401", "403", "409"}},
	"getCurrentShift":         {"GET /v1/shifts/current", "shifts.operate", []string{"401", "403"}},
	"openShift":               {"POST /v1/shifts", "shifts.operate", []string{"400", "401", "403", "409"}},
	"addCashMovement":         {"POST /v1/shifts/{id}/movements", "shifts.operate", []string{"400", "401", "403", "404", "409"}},
	"countShift":              {"POST /v1/shifts/{id}/counts", "shifts.operate", []string{"400", "401", "403", "404", "409"}},
	"closeShift":              {"POST /v1/shifts/{id}/close", "shifts.operate", []string{"400", "401", "403", "404", "409"}},
	"listShifts":              {"GET /v1/shifts", "shifts.read", []string{"400", "401", "403"}},
	"streamEvents":            {"GET /v1/events", signedIn, []string{"401", "403"}},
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
		"shift_required", "shift_already_open", "shift_has_pending_orders", "note_required", "idempotency_conflict",
		"total_changed", "item_unavailable", "transfer_disabled", "invalid_state", "already_paid",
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
			if !strings.HasPrefix(route, http.MethodGet) && op.OperationID != "logout" && op.OperationID != "removeProductImage" {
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

// Ảnh gửi lên là nội dung nhị phân có giới hạn, và version nằm trong query. Danh sách menu chỉ có mã ảnh.
func TestProductImages(t *testing.T) {
	doc := loadSpec(t)
	eachOperation(doc, func(_ string, op *openapi3.Operation) {
		switch op.OperationID {
		case "setProductImage", "removeProductImage":
			version := op.Parameters.GetByInAndName(openapi3.ParameterInQuery, "version")
			if version == nil || !version.Required || version.Schema.Value.Format != "int64" || *version.Schema.Value.Min != 1 {
				t.Errorf("%s: version phải bắt buộc, là int64 từ 1", op.OperationID)
			}
			if got := bodySchema(op.Responses.Status(http.StatusOK).Value.Content); got.Ref != "#/components/schemas/Product" {
				t.Errorf("%s: trả %q, cần món có version mới", op.OperationID, got.Ref)
			}
		case "getProductImage":
			if op.Responses.Status(http.StatusOK).Value.Content.Get("image/jpeg") == nil {
				t.Error("getProductImage: phải trả image/jpeg")
			}
		}
		if op.OperationID == "setProductImage" {
			body := op.RequestBody.Value.Content["image/*"]
			if body == nil || body.Schema.Value.Format != "binary" || body.Schema.Value.MaxLength == nil || *body.Schema.Value.MaxLength != 10<<20 {
				t.Error("setProductImage: ảnh phải là nhị phân, tối đa 10 MB")
			}
		}
	})
	product := doc.Components.Schemas["Product"].Value
	image := product.Properties["image_id"]
	if image == nil || image.Value.Format != "uuid" || !image.Value.ReadOnly || slices.Contains(product.Required, "image_id") {
		t.Error("Product.image_id phải là UUID chỉ đọc, vắng mặt khi món chưa có ảnh")
	}
}

// PUT thay cả đối tượng: gửi lại version đã đọc và ID của dòng con đang có.
func TestUpdatesCarryVersionAndChildIDs(t *testing.T) {
	doc := loadSpec(t)
	children := map[string]string{"updateProduct": "variants", "updateModifierGroup": "modifiers"}
	bodies := map[string]*openapi3.Schema{}
	eachOperation(doc, func(_ string, op *openapi3.Operation) {
		if op.RequestBody != nil {
			if schema := bodySchema(op.RequestBody.Value.Content); schema != nil {
				bodies[op.OperationID] = schema.Value
			}
		}
	})

	for _, id := range []string{"updateCategory", "updateProduct", "updateModifierGroup", "updateSettings"} {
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

// Gửi lại các việc này có thể tạo đơn, thanh toán hoặc lần đếm thứ hai, nên khóa chống trùng là bắt buộc.
func TestWriteOperationsRequireIdempotencyKey(t *testing.T) {
	want := []string{
		"addCashMovement", "cancelOrder", "closeShift", "countShift", "createOrder", "openShift", "payOrder",
	}
	var got []string
	eachOperation(loadSpec(t), func(_ string, op *openapi3.Operation) {
		p := op.Parameters.GetByInAndName(openapi3.ParameterInHeader, "Idempotency-Key")
		if p == nil {
			return
		}
		got = append(got, op.OperationID)
		if !p.Required || !p.Schema.Value.Type.Is("string") || p.Schema.Value.Format != "uuid" {
			t.Errorf("%s: Idempotency-Key phải bắt buộc và là UUID", op.OperationID)
		}
	})
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("operation có Idempotency-Key: %v, cần %v", got, want)
	}
}

// Đơn lớn nhất gửi được, ở giá cao nhất của menu, vẫn nằm trong giới hạn của mọi trường tiền và trong
// Number.MAX_SAFE_INTEGER của JavaScript.
func TestLargestOrderFits(t *testing.T) {
	schemas := loadSpec(t).Components.Schemas
	if schemas["OrderLineInput"] == nil || schemas["Amount"] == nil || schemas["UnitPrice"] == nil {
		t.Fatal("thiếu schema OrderLineInput, Amount hoặc UnitPrice")
	}
	line := schemas["OrderLineInput"].Value.Properties
	price := int64(*schemas["Price"].Value.Max)
	unit := price * int64(1+*line["modifier_ids"].Value.MaxItems) //nolint:gosec // giới hạn nhỏ
	quantity := int64(*line["quantity"].Value.Max)
	lines := int64(*schemas["OrderInput"].Value.Properties["lines"].Value.MaxItems) //nolint:gosec // giới hạn nhỏ
	if quantity != 99 || lines != 50 {
		t.Errorf("đơn có tối đa %d dòng × %d ly, cần 50 × 99", lines, quantity)
	}
	amount := schemas["Amount"].Value
	if got := int64(*schemas["UnitPrice"].Value.Max); got != unit {
		t.Errorf("đơn giá tối đa %d, cần %d", got, unit)
	}
	if total := unit * quantity * lines; total > int64(*amount.Max) {
		t.Errorf("đơn lớn nhất là %d, vượt giới hạn %d", total, int64(*amount.Max))
	}
	if *amount.Max > 1<<53-1 {
		t.Errorf("giới hạn %.0f không biểu diễn đúng được trong JavaScript", *amount.Max)
	}

	for schema, fields := range map[string][]string{
		"OrderInput":   {"expected_total"},
		"PaymentInput": {"tendered"},
		"Payment":      {"amount", "tendered", "change"},
		"Quote":        {"subtotal", "discount", "total"},
		"QuoteLine":    {"discount", "total"},
		"Order":        {"subtotal", "discount", "total"},
		"OrderLine":    {"discount", "total"},
	} {
		for _, field := range fields {
			ref := schemas[schema]
			if ref == nil || ref.Value.Properties[field] == nil {
				t.Errorf("thiếu %s.%s", schema, field)
				continue
			}
			s := ref.Value.Properties[field].Value
			if s.Format != "int64" || s.Min == nil || *s.Min < 0 || s.Max == nil || *s.Max != *amount.Max {
				t.Errorf("%s.%s: tiền phải là int64 không âm, tối đa %.0f", schema, field, *amount.Max)
			}
		}
	}
}

// Tiền nhập tay vào két tối đa 100 tỷ, để cộng cả ca vẫn là số nguyên đúng trong JavaScript.
func TestTillAmountsAreBounded(t *testing.T) {
	schemas := loadSpec(t).Components.Schemas
	for _, c := range []struct {
		schema, field string
		lo            float64
	}{
		{"ShiftOpen", "opening_cash", 0},
		{"Shift", "opening_cash", 0},
		{"CashCountInput", "counted_cash", 0},
		{"CashCount", "counted_cash", 0},
		{"CashMovementInput", "amount", 1},
		{"CashMovement", "amount", 1},
	} {
		s := schemas[c.schema].Value.Properties[c.field].Value
		if s.Format != "int64" || s.Min == nil || *s.Min != c.lo || s.Max == nil || *s.Max != 100_000_000_000 {
			t.Errorf("%s.%s: phải là int64 từ %.0f đến 100.000.000.000", c.schema, c.field, c.lo)
		}
	}
}

// Tiền đáng có và những số suy ra được nó chỉ nằm trong result, trường không bắt buộc và vắng mặt khi ca đang mở.
func TestExpectedCashOnlyInShiftResult(t *testing.T) {
	doc := loadSpec(t)
	secret := []string{"cash_sales", "transfer_demo", "expected_cash", "difference"}
	found := 0
	eachOperation(doc, func(_ string, op *openapi3.Operation) {
		for status, response := range op.Responses.Map() {
			eachSchema(op.OperationID+" "+status, bodySchema(response.Value.Content), func(path string, s *openapi3.Schema) {
				parent, name := path[:max(strings.LastIndex(path, "."), 0)], path[strings.LastIndex(path, ".")+1:]
				if slices.Contains(secret, name) {
					found++
					if !strings.HasSuffix(parent, ".result") {
						t.Errorf("%s: nằm ngoài result", path)
					}
				}
				if slices.Contains(s.Required, "result") {
					t.Errorf("%s: result phải vắng mặt được khi ca đang OPEN", path)
				}
			})
		}
	})
	// getCurrentShift, openShift, addCashMovement, countShift, closeShift và listShifts.
	if found != 6*len(secret) {
		t.Errorf("thấy %d trường tiền đáng có, cần %d", found, 6*len(secret))
	}
}

// Tham số của danh sách cũng có giới hạn, và cursor là chuỗi app không tự tạo.
func TestListParameters(t *testing.T) {
	want := map[string][]string{
		"listOrders": {"cursor", "from", "number", "payment_status", "status", "to"},
		"listShifts": {"cursor", "from", "to"},
	}
	eachOperation(loadSpec(t), func(_ string, op *openapi3.Operation) {
		names, ok := want[op.OperationID]
		if !ok {
			return
		}
		delete(want, op.OperationID)
		var got []string
		for _, p := range op.Parameters {
			got = append(got, p.Value.Name)
			s := p.Value.Schema.Value
			if p.Value.Required {
				t.Errorf("%s: %s không được bắt buộc", op.OperationID, p.Value.Name)
			}
			if s.Type.Is("string") && s.MaxLength == nil && len(s.Enum) == 0 && s.Format != "date" ||
				s.Type.Is("integer") && (s.Min == nil || s.Max == nil) {
				t.Errorf("%s: %s thiếu giới hạn", op.OperationID, p.Value.Name)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, names) {
			t.Errorf("%s: tham số %v, cần %v", op.OperationID, got, names)
		}
		if next := bodySchema(op.Responses.Status(http.StatusOK).Value.Content).Value; next.Properties["next_cursor"] == nil ||
			slices.Contains(next.Required, "next_cursor") {
			t.Errorf("%s: next_cursor phải có và không bắt buộc", op.OperationID)
		}
	})
	if len(want) != 0 {
		t.Errorf("chưa thấy %v", slices.Sorted(maps.Keys(want)))
	}
}
