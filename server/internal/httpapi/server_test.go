package httpapi

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// Quên x-permission trong hợp đồng thì server không được chạy, thay vì cho mọi nhân viên gọi.
func TestAccessRuleRejectsUnprotectedOperation(t *testing.T) {
	t.Parallel()
	open := &openapi3.SecurityRequirements{}
	with := func(value any) map[string]any { return map[string]any{"x-permission": value} }
	tests := map[string]struct {
		pattern string
		op      openapi3.Operation
		ok      bool
	}{
		"có quyền": {"GET /v1/staff", openapi3.Operation{Extensions: with("staff.manage")}, true},
		"chỉ cần đăng nhập, có trong bảng":  {"GET /v1/me", openapi3.Operation{}, true},
		"công khai, có trong bảng":          {"GET /v1/meta", openapi3.Operation{Security: open}, true},
		"thiếu x-permission":                {"GET /v1/staff", openapi3.Operation{}, false},
		"quyền lạ":                          {"GET /v1/staff", openapi3.Operation{Extensions: with("staff.manege")}, false},
		"quyền không phải chuỗi":            {"GET /v1/staff", openapi3.Operation{Extensions: with([]any{"staff.manage"})}, false},
		"công khai nhưng không trong bảng":  {"GET /v1/staff", openapi3.Operation{Security: open}, false},
		"cần đăng nhập mà thành công khai":  {"GET /v1/me", openapi3.Operation{Security: open}, false},
		"công khai nhưng có x-permission":   {"GET /v1/staff", openapi3.Operation{Security: open, Extensions: with("staff.manage")}, false},
		"công khai mà hợp đồng đòi phiên":   {"GET /v1/meta", openapi3.Operation{}, false},
		"cho phép hai cách, một cách không": {"GET /v1/staff", openapi3.Operation{Security: &openapi3.SecurityRequirements{{}}}, false},
	}
	for name, tt := range tests {
		if _, err := accessRule(tt.pattern, &tt.op); (err == nil) != tt.ok {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
