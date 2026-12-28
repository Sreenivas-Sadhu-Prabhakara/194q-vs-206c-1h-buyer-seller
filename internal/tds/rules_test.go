package tds

import (
	"errors"
	"strings"
	"testing"
)

func decide(t *testing.T, c Case) Verdict {
	t.Helper()
	v, err := Decide(c)
	if err != nil {
		t.Fatalf("Decide(%+v): %v", c, err)
	}
	return v
}

// Failure mode 1: seller TCS under 206C(1H) applied after it ended.
func TestSellerTCSEndsOn1April2025(t *testing.T) {
	f := Facts{BuyerOver: No, SellerOver: Yes, SellerResident: Yes}
	last := decide(t, Case{Date: "2025-03-31", Facts: f})
	if last.Who != WhoSeller || last.Section != "Section 206C(1H)" || last.Basis != BasisReceipt {
		t.Fatalf("31 March 2025: want seller TCS under 206C(1H) on receipts, got %+v", last)
	}
	first := decide(t, Case{Date: "2025-04-01", Facts: f})
	if first.Who != WhoNone {
		t.Fatalf("1 April 2025: 206C(1H) has ended, want nobody to act, got %s", first.Who)
	}
	if !strings.Contains(strings.Join(first.Reasons, " "), "2025-04-01") {
		t.Errorf("the reason must say when the TCS ended: %v", first.Reasons)
	}
	// From 1 April 2025 the seller's turnover cannot change the answer, even unknown.
	unk := decide(t, Case{Date: "2026-06-01", Facts: Facts{BuyerOver: No, SellerResident: Yes}})
	if unk.Who != WhoNone {
		t.Errorf("seller turnover is irrelevant after the TCS ended, got %s", unk.Who)
	}
}

// The overlap: before 1 April 2025 the buyer's TDS takes precedence.
func TestBuyerTDSTakesPrecedenceInTheOverlap(t *testing.T) {
	v := decide(t, Case{Date: "2024-10-15", Facts: Facts{BuyerOver: Yes, SellerOver: Yes, SellerResident: Yes}})
	if v.Who != WhoBuyer || v.Section != "Section 194Q" {
		t.Fatalf("both over Rs 10 crore: want buyer TDS under 194Q, got %s %s", v.Who, v.Section)
	}
	if !strings.Contains(strings.Join(v.Reasons, " "), "precedence") {
		t.Errorf("the verdict must say why the seller does not also collect: %v", v.Reasons)
	}
	// Review: the non-filer rate the tool does not apply must be marked on every
	// verdict it could have changed, not only in the Rules tab.
	if !strings.Contains(v.Unchecked, "206AB") {
		t.Errorf("a 2024-25 buyer TDS verdict must flag the unchecked 206AB rate: %q", v.Unchecked)
	}
	tcs := decide(t, Case{Date: "2025-03-31", Facts: Facts{BuyerOver: No, SellerOver: Yes, SellerResident: Yes}})
	if !strings.Contains(tcs.Unchecked, "206CCA") {
		t.Errorf("a 206C(1H) verdict must flag the unchecked 206CCA rate: %q", tcs.Unchecked)
	}
	if now := decide(t, Case{Date: "2025-04-01", Facts: Facts{BuyerOver: Yes, SellerResident: Yes}}); now.Unchecked != "" {
		t.Errorf("206AB was omitted from 1 April 2025: no flag wanted, got %q", now.Unchecked)
	}
}

// Failure mode 3: wrong Act, section or form either side of 1 April 2026.
func TestActSwitchOn1April2026(t *testing.T) {
	f := Facts{BuyerOver: Yes, SellerResident: Yes}
	old := decide(t, Case{Date: "2026-03-31", Facts: f})
	if old.Act != "Income-tax Act, 1961" || old.Section != "Section 194Q" || old.ReturnForm != "Form 26Q" || old.Certificate != "Form 16A" || old.PaymentCode != "" || old.NoPANSection != "Section 206AA" {
		t.Errorf("31 March 2026 must use the 1961 Act: %+v", old)
	}
	nw := decide(t, Case{Date: "2026-04-01", Facts: f})
	if nw.Act != "Income-tax Act, 2025" || nw.Section != "Section 393(1), Table Sl. No. 8(ii)" || nw.ReturnForm != "Form 140" || nw.Certificate != "Form 131" || nw.PaymentCode != "1031" || nw.NoPANSection != "Section 397(2)" {
		t.Errorf("1 April 2026 must use the 2025 Act: %+v", nw)
	}
}

// Failure mode 4: the wrong no-PAN rate.
func TestNoPANRates(t *testing.T) {
	buyer := decide(t, Case{Date: "2026-05-01", Facts: Facts{BuyerOver: Yes, SellerResident: Yes}})
	if buyer.RateBP(false) != 10 || buyer.RateBP(true) != 500 {
		t.Errorf("buyer TDS: want 0.1%% and 5%% without PAN, got %d and %d bp", buyer.RateBP(false), buyer.RateBP(true))
	}
	seller := decide(t, Case{Date: "2023-05-01", Facts: Facts{BuyerOver: No, SellerOver: Yes}})
	if seller.RateBP(false) != 10 || seller.RateBP(true) != 100 || seller.NoPANSection != "Section 206CC" {
		t.Errorf("seller TCS: want 0.1%% and 1%% under 206CC, got %d and %d bp", seller.RateBP(false), seller.RateBP(true))
	}
}

// Failure mode 5: an unknown answer read as no, or a date outside the table.
func TestUnknownIsNeverNo(t *testing.T) {
	cases := []Case{
		{Date: "2026-05-01", Facts: Facts{SellerResident: Yes}},
		{Date: "2026-05-01", Facts: Facts{BuyerOver: Yes}},
		{Date: "2024-05-01", Facts: Facts{BuyerOver: No}},
	}
	for _, c := range cases {
		v := decide(t, c)
		if v.Who != WhoUndecided || len(v.Missing) == 0 || v.Acts() {
			t.Errorf("%+v: want undecided with the missing question named, got %s %v", c, v.Who, v.Missing)
		}
	}
}

func TestDatesOutsideTheTable(t *testing.T) {
	if _, err := Decide(Case{Date: "2022-03-31", Facts: Facts{BuyerOver: Yes, SellerResident: Yes}}); !errors.Is(err, ErrOutsideTable) {
		t.Errorf("a date before the table must be refused, got %v", err)
	}
	if _, err := Decide(Case{Date: "2026-02-30"}); err == nil {
		t.Error("an impossible date must be refused")
	}
	in := decide(t, Case{Date: "2027-03-31", Facts: Facts{BuyerOver: Yes, SellerResident: Yes}})
	out := decide(t, Case{Date: "2027-04-01", Facts: Facts{BuyerOver: Yes, SellerResident: Yes}})
	if in.Unchecked != "" || out.Unchecked == "" {
		t.Errorf("want an unchecked warning only after %s: %q / %q", CheckedThrough, in.Unchecked, out.Unchecked)
	}
}

func TestOutsideCases(t *testing.T) {
	nr := decide(t, Case{Date: "2026-05-01", Facts: Facts{BuyerOver: Yes, SellerResident: No}})
	other := decide(t, Case{Date: "2026-05-01", Facts: Facts{BuyerOver: Yes, SellerResident: Yes}, OtherProvision: true})
	for _, v := range []Verdict{nr, other} {
		if v.Who != WhoOutside || v.Acts() || v.Headline == "" {
			t.Errorf("want outside with a headline, got %+v", v)
		}
	}
}

// Failure mode 2: tax on the whole value rather than the excess over Rs 50 lakh.
func TestSplitAtTheThreshold(t *testing.T) {
	lakh := int64(1_00_000_00)
	cases := []struct{ before, now, want int64 }{
		{0, 50 * lakh, 0},                // exactly Rs 50 lakh: nothing exceeds it
		{0, 50*lakh + 1, 1},              // one paisa over
		{30 * lakh, 25 * lakh, 5 * lakh}, // crosses: only the excess
		{60 * lakh, 10 * lakh, 10 * lakh},
		{10 * lakh, 5 * lakh, 0},
	}
	for _, c := range cases {
		if got := Split(c.before, c.now); got != c.want {
			t.Errorf("Split(%d, %d) = %d, want %d", c.before, c.now, got, c.want)
		}
	}
	if got := Tax(5*lakh, 10); got != 500_00 {
		t.Errorf("0.1%% of Rs 5 lakh = %d paise, want Rs 500", got)
	}
	if got := Tax(5*lakh, 500); got != 25_000_00 {
		t.Errorf("5%% of Rs 5 lakh = %d paise, want Rs 25,000", got)
	}
	if got := Tax(500, 10); got != 1 { // Rs 5 at 0.1% = half a paisa, half up
		t.Errorf("half a paisa must round up, got %d", got)
	}
	if got := Tax(400, 10); got != 0 {
		t.Errorf("0.4 paisa rounds to nil, got %d", got)
	}
}

func TestFY(t *testing.T) {
	for date, want := range map[string]string{"2026-03-31": "2025-26", "2026-04-01": "2026-27", "2027-01-15": "2026-27", "2099-12-31": "2099-00"} {
		if got := FY(date); got != want {
			t.Errorf("FY(%s) = %s, want %s", date, got, want)
		}
	}
	if s, err := FYStart("2026-27"); err != nil || s != "2026-04-01" {
		t.Errorf("FYStart: %s %v", s, err)
	}
	for _, bad := range []string{"2026-28", "2026", "26-27", "2026/27"} {
		if _, err := FYStart(bad); err == nil {
			t.Errorf("FYStart(%q) must fail", bad)
		}
	}
}
