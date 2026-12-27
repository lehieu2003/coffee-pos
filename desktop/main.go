// Lệnh desktop là app bán hàng Coffee POS: giao diện React trong cửa sổ MyGo, phần Go nằm ở package bridge.
package main

import (
	"context"
	"log"

	"github.com/egoist/mygo"

	"github.com/lehieu2003/coffee-pos/desktop/internal/bridge"
	"github.com/lehieu2003/coffee-pos/desktop/internal/window"
)

// defaultServerURL là máy chủ dùng khi máy này chưa chọn máy chủ nào.
// Bản phát hành gán bằng MYGO_LDFLAGS="-X main.defaultServerURL=https://...".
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
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	a, err := window.New(bridge.Options{DefaultURL: defaultServerURL, Dir: dir, Secrets: systemSecrets{}, Version: mygo.App.Version()})
	if err != nil {
		log.Fatal(err)
	}
	if !a.OnlyInstance() {
		return
	}
	mygo.App.WhenReady(func() {
		a.Open()
		a.Bridge.Start(context.Background())
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
