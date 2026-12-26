package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestView(t *testing.T) {
	tt := ui.NewTester(view, windowWidth, windowHeight)
	for _, want := range []string{"Coffee POS", "Ứng dụng đang được xây dựng"} {
		if !tt.HasText(want) {
			t.Errorf("thiếu %q, đang có %q", want, tt.Texts())
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signal đọc một lần, ngoài binding, tại %v", u)
	}
}
