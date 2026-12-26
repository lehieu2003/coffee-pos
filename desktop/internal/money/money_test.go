package money

import "testing"

func TestFormat(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0đ", 500: "500đ", 35000: "35.000đ", 1234567: "1.234.567đ", 100_000_000: "100.000.000đ", -35000: "-35.000đ",
	} {
		if got := Format(n); got != want {
			t.Errorf("Format(%d) = %q, muốn %q", n, got, want)
		}
	}
}

func TestParse(t *testing.T) {
	for text, want := range map[string]int64{
		"35000": 35000, "35.000": 35000, "35,000": 35000, "35.000đ": 35000, " 35.000 đ ": 35000, "35000₫": 35000,
		"0": 0, "0đ": 0, "500": 500, "1.234.567": 1234567, "100.000.000": 100_000_000,
	} {
		if got, err := Parse(text); err != nil || got != want {
			t.Errorf("Parse(%q) = %d, %v; muốn %d", text, got, err, want)
		}
	}
	for _, text := range []string{
		"", " ", "đ", "35.5", "35.00", "35.0000", "3500.000", "35.000,000", "0.500", ".000", "35.", "-1", "+1", "abc", "35k", "35 000",
		"100.000.001", "99999999999999999999", "1e5", "３５",
	} {
		if got, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) = %d, muốn lỗi", text, got)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	for _, n := range []int64{0, 1, 999, 1000, 35000, 100_000_000} {
		if got, err := Parse(Format(n)); err != nil || got != n {
			t.Errorf("Parse(Format(%d)) = %d, %v", n, got, err)
		}
	}
}
