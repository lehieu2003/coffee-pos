package auth

import "slices"

// Permission là quyền trong x-permission của api/openapi.yaml.
type Permission string

// Mọi quyền trong hợp đồng.
const (
	StaffManage      Permission = "staff.manage"
	MenuManage       Permission = "menu.manage"
	MenuAvailability Permission = "menu.availability"
	MenuRead         Permission = "menu.read"
	SettingsManage   Permission = "settings.manage"
	OrdersSell       Permission = "orders.sell"
	OrdersRead       Permission = "orders.read"
	ShiftsOperate    Permission = "shifts.operate"
	ShiftsRead       Permission = "shifts.read"
)

var rolePermissions = map[string][]Permission{
	"cashier": {MenuRead, OrdersSell, OrdersRead, ShiftsOperate},
	"server":  {MenuRead},
	"barista": {MenuAvailability, MenuRead},
	"manager": {
		StaffManage, MenuManage, MenuAvailability, MenuRead,
		SettingsManage, OrdersSell, OrdersRead, ShiftsOperate, ShiftsRead,
	},
}

// PermissionsFor trả về quyền của người có các vai trò này, theo thứ tự cố định và không bao giờ là nil.
func PermissionsFor(roles []string) []Permission {
	result := []Permission{}
	// Quản lý có mọi quyền, nên danh sách của quản lý cũng là thứ tự.
	for _, p := range rolePermissions["manager"] {
		if slices.ContainsFunc(roles, func(role string) bool { return slices.Contains(rolePermissions[role], p) }) {
			result = append(result, p)
		}
	}
	return result
}
