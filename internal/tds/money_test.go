package tds

import "testing"

// Trap 25: a comma is accepted only as a well-formed thousands separator.
func TestParseRupees(t *testing.T) {
	good := map[string]int64{
		"50,00,000":    50_00_000_00,
		"5,000,000":    50_00_000_00,
		"₹ 1,00,000.5": 1_00_000_50,
		"Rs. 12.34":    1234,
		"1000":         1000_00,
		"":             0,
		"12,34,56,789": 12_34_56_789_00,
	}
	for in, want := range good {
		got, err := ParseRupees(in)
		if err != nil || got != want {
			t.Errorf("ParseRupees(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"1,5", "1,00,00", "80,50", "1,2345", "12.345", "-5", "abc", "1.", "99999999999999999"} {
		if got, err := ParseRupees(bad); err == nil {
			t.Errorf("ParseRupees(%q) = %d, want an error", bad, got)
		}
	}
}

func TestFormat(t *testing.T) {
	if s := FormatRupees(50_00_000_00); s != "Rs 50,00,000.00" {
		t.Errorf("got %s", s)
	}
	if s := FormatRupees(-1234); s != "-Rs 12.34" {
		t.Errorf("got %s", s)
	}
	if FormatRate(10) != "0.1%" || FormatRate(500) != "5%" || FormatRate(100) != "1%" {
		t.Errorf("rates: %s %s %s", FormatRate(10), FormatRate(500), FormatRate(100))
	}
}
