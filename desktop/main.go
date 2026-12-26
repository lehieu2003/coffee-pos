// Lệnh desktop là app bán hàng Coffee POS.
package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	windowWidth  = 1280
	windowHeight = 800
)

var (
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(16), s.Padding(24))
	title = s.Of(s.FontSize(26), s.FontWeight(s.Bold))
	muted = s.TextColor(s.Palette.TextMuted)
)

// view là màn hình tạm cho đến khi có màn đăng nhập.
func view() {
	ui.Column().Style(page).Children(func() {
		ui.Text("Coffee POS").Style(title)
		ui.Text("Ứng dụng đang được xây dựng").Style(muted)
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:    "Coffee POS",
			Width:    windowWidth,
			Height:   windowHeight,
			StateKey: "main",
			Content:  ui.View(view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
