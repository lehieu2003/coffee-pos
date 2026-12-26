// Package icon giữ biểu tượng Phosphor Regular dùng trong app. Giấy phép MIT: phosphor/LICENSE.
// Thêm biểu tượng: chép file SVG của @phosphor-icons/core (assets/regular) vào phosphor/ rồi khai báo ở đây.
package icon

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// files gồm cả LICENSE: giấy phép phải đi kèm mọi bản sao, kể cả trong file chạy.
//
//go:embed phosphor
var files embed.FS

// Các biểu tượng của app. Hiện bằng look.Icon.
var (
	Eye             = load("eye")
	EyeSlash        = load("eye-slash")
	SignOut         = load("sign-out")
	WarningCircle   = load("warning-circle")
	WifiSlash       = load("wifi-slash")
	CheckCircle     = load("check-circle")
	X               = load("x")
	Users           = load("users")
	Coffee          = load("coffee")
	Plus            = load("plus")
	MagnifyingGlass = load("magnifying-glass")
	PencilSimple    = load("pencil-simple")
	Lock            = load("lock")
	LockOpen        = load("lock-open")
	Key             = load("key")
	CaretDown       = load("caret-down")
	ArrowUp         = load("arrow-up")
	ArrowDown       = load("arrow-down")
	Trash           = load("trash")
)

func load(name string) *ui.SVG {
	data, err := files.ReadFile("phosphor/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(data)
}
