// Lệnh desktop là app bán hàng Coffee POS.
package main

import (
	"log"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/desktop/internal/app"
)

const (
	windowWidth  = 1280
	windowHeight = 800
)

// defaultServerURL là máy chủ dùng khi máy này chưa chọn máy chủ nào.
// Bản phát hành gán bằng -ldflags "-X main.defaultServerURL=https://...".
var defaultServerURL = "http://localhost:8080"

// systemSecrets là kho bí mật của hệ điều hành.
type systemSecrets struct{}

func (systemSecrets) Get(key string) (string, error) {
	v, err := mygo.Secrets.Get(key)
	return string(v), err
}

func (systemSecrets) Set(key, value string) error { return mygo.Secrets.Set(key, []byte(value)) }

func (systemSecrets) Delete(key string) error { return mygo.Secrets.Delete(key) }

func main() {
	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Fatal(err)
		}
		a, err := app.New(defaultServerURL, filepath.Join(dir, "config.json"), systemSecrets{}, mygo.App.Version())
		if err != nil {
			log.Fatal(err)
		}
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Coffee POS",
			Width:     windowWidth,
			Height:    windowHeight,
			MinWidth:  1024,
			MinHeight: 720,
			StateKey:  "main",
			Content:   ui.View(a.View),
		})
		w.OnClose(func(e *mygo.CloseEvent) {
			a.Closing(func() {
				e.PreventDefault()
				if w.IsMinimized() {
					w.Restore()
				}
				w.Show()
			}, func() {
				if e.Quitting {
					mygo.App.Quit()
					return
				}
				w.Close()
			})
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
