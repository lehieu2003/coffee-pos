package menu

import (
	"testing"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func TestNameKey(t *testing.T) {
	t.Parallel()
	want := norm.NFC.String("bạc xỉu")
	for _, same := range []string{norm.NFD.String("Bạc  xỉu "), "bạc xỉu", "BẠC XỈU", "\tBạc\u00a0xỉu\n", norm.NFD.String("BẠC XỈU")} {
		if got := NameKey(same); got != want {
			t.Errorf("NameKey(%q) = %q, cần %q", same, got, want)
		}
	}
	for _, other := range []string{"Bác xỉu", "Bac xiu", "Bạcxỉu"} {
		if NameKey(other) == want {
			t.Errorf("%q không được trùng với Bạc xỉu", other)
		}
	}
	// Với mọi chữ: hai dạng Unicode cho cùng một khóa, và khóa của khóa là chính nó.
	for r := range unicode.MaxRune + 1 {
		if !utf8.ValidRune(r) {
			continue
		}
		key := NameKey(string(r))
		if NameKey(norm.NFD.String(string(r))) != key || NameKey(key) != key {
			t.Fatalf("NameKey(%U) = %q chưa ổn định", r, key)
		}
	}
}
