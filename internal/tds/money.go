package tds

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Money is held as integer paise. Rates are held in basis points (0.1% = 10).
// Nothing in this package touches a binary float.

// MaxPaise refuses a typo of a few extra digits instead of computing on it.
const MaxPaise = 1_000_000_000_000_0 // Rs 10,000 crore

var (
	plainDigits = regexp.MustCompile(`^[0-9]+$`)
	// 1,00,000 or 12,34,56,789: the Indian grouping, threes at the right and twos above it.
	indianGroups = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`)
	// 100,000 or 1,234,567: the international grouping.
	intlGroups = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)
)

// wholePart accepts a comma only as a well-formed thousands separator:
// "1,5" and "1,00,00" are refused, never read as 15 or 10000.
func wholePart(raw, typed string) (int64, error) {
	if raw == "" {
		return 0, fmt.Errorf("%q has no digits before the decimal point", typed)
	}
	if strings.Contains(raw, ",") {
		if !indianGroups.MatchString(raw) && !intlGroups.MatchString(raw) {
			return 0, fmt.Errorf("%q: a comma is accepted only between groups of digits, as in 1,00,000 or 100,000 (use a full stop for paise)", typed)
		}
		raw = strings.ReplaceAll(raw, ",", "")
	}
	if !plainDigits.MatchString(raw) {
		return 0, fmt.Errorf("%q is not a number", typed)
	}
	if len(raw) > 15 {
		return 0, fmt.Errorf("%q is too large", typed)
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", typed)
	}
	return n, nil
}

// ParseRupees reads an amount typed in rupees, with up to two decimal places,
// into paise. An empty string is zero. "Rs", "Rs." and "₹" in front are allowed.
func ParseRupees(typed string) (int64, error) {
	s := strings.TrimSpace(typed)
	for _, prefix := range []string{"₹", "Rs.", "Rs", "INR"} {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimSpace(strings.TrimPrefix(s, prefix))
			break
		}
	}
	if s == "" {
		return 0, nil
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q: an amount cannot be negative here", typed)
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	rupees, err := wholePart(whole, typed)
	if err != nil {
		return 0, err
	}
	var paise int64
	if hasPoint {
		if frac == "" || len(frac) > 2 || !plainDigits.MatchString(frac) {
			return 0, fmt.Errorf("%q: give at most two digits of paise after the full stop", typed)
		}
		if len(frac) == 1 {
			frac += "0"
		}
		paise, _ = strconv.ParseInt(frac, 10, 64)
	}
	total := rupees*100 + paise
	if total > MaxPaise {
		return 0, fmt.Errorf("%q is larger than this tool accepts", typed)
	}
	return total, nil
}

// MulDivHalfUp returns a*b/d rounded half up (half a paisa goes up), for
// non-negative a, b and positive d. A result beyond int64 saturates.
func MulDivHalfUp(a, b, d int64) int64 {
	p := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	p.Mul(p, big.NewInt(2))
	p.Add(p, big.NewInt(d))
	p.Quo(p, new(big.Int).Mul(big.NewInt(d), big.NewInt(2)))
	if !p.IsInt64() {
		return math.MaxInt64
	}
	return p.Int64()
}

// FormatRupees prints paise as "Rs 1,23,456.78" with the Indian grouping.
func FormatRupees(paise int64) string {
	sign := ""
	if paise < 0 {
		sign, paise = "-", -paise
	}
	return fmt.Sprintf("%sRs %s.%02d", sign, groupIndian(paise/100), paise%100)
}

func groupIndian(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	parts = append([]string{head}, parts...)
	return strings.Join(parts, ",") + "," + tail
}

// FormatRate prints basis points as "0.1%" or "5%".
func FormatRate(bp int64) string {
	if bp%100 == 0 {
		return fmt.Sprintf("%d%%", bp/100)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%02d", bp/100, bp%100), "0") + "%"
}
