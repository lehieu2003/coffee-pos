package search

import (
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestMatches(t *testing.T) {
	for _, tc := range []struct {
		text, query string
		want        bool
	}{
		{"Đặng Dũng", "dang dung", true},
		{"Đặng Dũng", "ĐẶNG", true},
		{"Đặng Dũng", norm.NFD.String("dũng đặng"), true},
		{"Đặng Dũng", "  dung   dang ", true},
		{"Đặng Dũng", "dang lan", false},
		{"Cà phê sữa đá", "da sua", true},
		{"Cà phê sữa đá", "", true},
		{"Cà phê sữa đá", "   ", true},
	} {
		if got := Matches(tc.text, tc.query); got != tc.want {
			t.Errorf("Matches(%q, %q) = %v", tc.text, tc.query, got)
		}
	}
}
