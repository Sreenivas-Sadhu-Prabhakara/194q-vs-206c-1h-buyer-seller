package tds

import (
	"strings"
	"testing"
)

const (
	lakh  int64 = 1_00_000_00
	today       = "2026-12-29"
)

type book struct {
	t *testing.T
	l Log
}

func (b *book) add(e Entry) int {
	b.t.Helper()
	next, err := Append(b.l, e, "2026-12-29T10:00:00Z", today)
	if err != nil {
		b.t.Fatalf("Append(%+v): %v", e, err)
	}
	b.l = next
	return len(b.l.Entries)
}

func (b *book) refuse(e Entry, want string) {
	b.t.Helper()
	if _, err := Append(b.l, e, "x", today); err == nil || !strings.Contains(err.Error(), want) {
		b.t.Fatalf("Append(%+v): want an error containing %q, got %v", e, want, err)
	}
}

// A buyer over Rs 10 crore, buying from one resident supplier in 2026-27.
func buyerBook(t *testing.T) (*book, int) {
	b := &book{t: t}
	p := b.add(Entry{Kind: KindParty, Name: "Asha Traders", Role: Supplier})
	b.add(Entry{Kind: KindFact, Party: 0, FY: "2026-27", Over: Yes})
	b.add(Entry{Kind: KindFact, Party: p, FY: "2026-27", Resident: Yes})
	return b, p
}

func year(t *testing.T, l Log, p int, fy string) Year {
	t.Helper()
	y, ok := Replay(l).FindYear(p, fy)
	if !ok {
		t.Fatalf("no year %s for party %d", fy, p)
	}
	return y
}

// Hand calculation: 30 L + 25 L + 10 L. The threshold is crossed on the second
// invoice by Rs 5 L (tax Rs 500); the third is wholly over (Rs 1,000).
func TestThresholdCrossingAndTotals(t *testing.T) {
	b, p := buyerBook(t)
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-04-10", Ref: "A-1", Paise: 30 * lakh})
	second := b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-10", Ref: "A-2", Paise: 25 * lakh, Deducted: 500_00})
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-06-10", Ref: "A-3", Paise: 10 * lakh})
	y := year(t, b.l, p, "2026-27")
	if y.Verdict.Who != WhoBuyer || y.Deductor != "you" {
		t.Fatalf("want you to deduct, got %s / %q", y.Verdict.Who, y.Deductor)
	}
	if y.CrossedAt != second || y.CrossedBy != 5*lakh {
		t.Errorf("crossed at #%d by %d, want #%d by Rs 5 L", y.CrossedAt, y.CrossedBy, second)
	}
	want := []int64{0, 500_00, 1_000_00}
	for i, r := range y.Rows {
		if r.Due != want[i] {
			t.Errorf("row %d (%s) due %s, want %s", i, r.Ref, FormatRupees(r.Due), FormatRupees(want[i]))
		}
	}
	if y.Due != 1_500_00 || y.Deducted != 500_00 || y.Shortfall != 1_000_00 || y.Counted != 65*lakh || y.Headroom != 0 {
		t.Errorf("year totals wrong: %+v", y)
	}
}

// Failure mode 2: the running total resets each year.
func TestThresholdResetsEachFinancialYear(t *testing.T) {
	b, p := buyerBook(t)
	b.add(Entry{Kind: KindFact, Party: 0, FY: "2025-26", Over: Yes})
	b.add(Entry{Kind: KindFact, Party: p, FY: "2025-26", Resident: Yes})
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-03-31", Paise: 45 * lakh})
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-04-01", Paise: 45 * lakh})
	for _, fy := range []string{"2025-26", "2026-27"} {
		y := year(t, b.l, p, fy)
		if y.Due != 0 || y.Headroom != 5*lakh {
			t.Errorf("%s: Rs 45 L in each year owes nothing; got due %d headroom %d", fy, y.Due, y.Headroom)
		}
	}
	if y := year(t, b.l, p, "2025-26"); y.Verdict.Section != "Section 194Q" {
		t.Errorf("2025-26 is under the 1961 Act, got %s", y.Verdict.Section)
	}
}

// Trap 16: an entry recorded late gives the same totals as one recorded in order.
func TestLateRecordedEntryReplaysByDate(t *testing.T) {
	inOrder, p := buyerBook(t)
	late, q := buyerBook(t)
	a := Entry{Kind: KindInvoice, Date: "2026-04-10", Paise: 40 * lakh}
	c := Entry{Kind: KindInvoice, Date: "2026-05-10", Paise: 20 * lakh, NoPAN: true}
	d := Entry{Kind: KindInvoice, Date: "2026-06-10", Paise: 5 * lakh}
	for _, e := range []Entry{a, c, d} {
		e.Party = p
		inOrder.add(e)
	}
	for _, e := range []Entry{d, c, a} {
		e.Party = q
		late.add(e)
	}
	y1, y2 := year(t, inOrder.l, p, "2026-27"), year(t, late.l, q, "2026-27")
	// 40 L, then 20 L crosses by 10 L at 5% (no PAN) = Rs 50,000, then 5 L at 0.1% = Rs 500.
	if y1.Due != 50_500_00 || y2.Due != y1.Due {
		t.Errorf("in order %s, recorded late %s, want Rs 50,500 both", FormatRupees(y1.Due), FormatRupees(y2.Due))
	}
	if y2.Rows[0].Date != "2026-04-10" {
		t.Errorf("rows must be in date order, first is %s", y2.Rows[0].Date)
	}
}

// Failure mode 2: an advance and the invoice it covers are counted once.
func TestAdvanceIsNotCountedTwice(t *testing.T) {
	b, p := buyerBook(t)
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-04-10", Paise: 45 * lakh})
	b.add(Entry{Kind: KindPayment, Party: p, Date: "2026-05-01", Paise: 10 * lakh, Advance: true})
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-20", Paise: 10 * lakh, FromAdvance: 10 * lakh})
	b.add(Entry{Kind: KindPayment, Party: p, Date: "2026-05-25", Paise: 45 * lakh}) // settles the first invoice
	y := year(t, b.l, p, "2026-27")
	if y.Counted != 55*lakh || y.Due != 500_00 {
		t.Errorf("counted %s due %s, want Rs 55 L and Rs 500", FormatRupees(y.Counted), FormatRupees(y.Due))
	}
	b.refuse(Entry{Kind: KindInvoice, Party: p, Date: "2026-06-01", Paise: 5 * lakh, FromAdvance: 1 * lakh}, "advance")
}

// Failure mode 1 in the ledger: a customer's receipts before and after 1 April 2025.
func TestSellerSideHistoricalTCS(t *testing.T) {
	b := &book{t: t}
	c := b.add(Entry{Kind: KindParty, Name: "Ravi Stores", Role: Customer})
	for _, fy := range []string{"2024-25", "2025-26"} {
		b.add(Entry{Kind: KindFact, Party: 0, FY: fy, Over: Yes}) // you, the seller
		b.add(Entry{Kind: KindFact, Party: c, FY: fy, Over: No})  // the buyer
	}
	b.add(Entry{Kind: KindInvoice, Party: c, Date: "2024-06-01", Paise: 70 * lakh})
	b.add(Entry{Kind: KindPayment, Party: c, Date: "2024-07-01", Paise: 60 * lakh, NoPAN: true})
	b.add(Entry{Kind: KindPayment, Party: c, Date: "2025-07-01", Paise: 60 * lakh})
	old := year(t, b.l, c, "2024-25")
	// TCS counts the receipt, not the invoice: Rs 10 L over at 1% (no PAN) = Rs 10,000.
	if old.Verdict.Who != WhoSeller || old.Deductor != "you" || old.Due != 10_000_00 || old.Counted != 60*lakh {
		t.Errorf("2024-25: want you to collect Rs 10,000 on receipts, got %s %q due %s counted %s", old.Verdict.Who, old.Deductor, FormatRupees(old.Due), FormatRupees(old.Counted))
	}
	nw := year(t, b.l, c, "2025-26")
	if nw.Verdict.Who != WhoNone || nw.Due != 0 {
		t.Errorf("2025-26: the TCS has ended, got %s due %d", nw.Verdict.Who, nw.Due)
	}
}

func TestCustomerDeductsFromYou(t *testing.T) {
	b := &book{t: t}
	c := b.add(Entry{Kind: KindParty, Name: "Big Retail", Role: Customer})
	b.add(Entry{Kind: KindFact, Party: c, FY: "2026-27", Over: Yes})
	b.add(Entry{Kind: KindInvoice, Party: c, Date: "2026-08-01", Paise: 60 * lakh})
	y := year(t, b.l, c, "2026-27")
	if y.Verdict.Who != WhoBuyer || y.Deductor != "your customer" || y.Due != 1_000_00 || y.Shortfall != 1_000_00 {
		t.Errorf("want your customer to deduct Rs 1,000, got %s %q %s", y.Verdict.Who, y.Deductor, FormatRupees(y.Due))
	}
}

// Failure mode 5: no turnover fact recorded means "cannot decide", never nil due.
func TestMissingFactIsUndecided(t *testing.T) {
	b := &book{t: t}
	p := b.add(Entry{Kind: KindParty, Name: "Asha Traders", Role: Supplier})
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-01", Paise: 80 * lakh})
	y := year(t, b.l, p, "2026-27")
	if y.Verdict.Who != WhoUndecided || len(y.Verdict.Missing) == 0 {
		t.Errorf("want undecided naming the missing answer, got %s", y.Verdict.Who)
	}
}

// Failure mode 5: one party typed two ways.
func TestPartyTypedTwoWays(t *testing.T) {
	b := &book{t: t}
	b.add(Entry{Kind: KindParty, Name: "Asha Traders", Role: Supplier})
	b.refuse(Entry{Kind: KindParty, Name: " asha  TRADERS.", Role: Supplier}, "already on the ledger")
	b.add(Entry{Kind: KindParty, Name: "Asha Trader", Role: Supplier})
	lg := Replay(b.l)
	if len(lg.Parties[0].LookAlikes) != 1 || lg.Parties[0].LookAlikes[0] != "Asha Trader" {
		t.Errorf("a near-identical name must be shown as a look-alike: %+v", lg.Parties)
	}
	if lookAlike(NameKey("Ravi Stores"), NameKey("Asha Traders")) {
		t.Error("different names are not look-alikes")
	}
}

// Trap 4 and 24: corrections supersede; the preview names what changes.
func TestCorrectionSupersedesAndPreviewNamesChanges(t *testing.T) {
	b, p := buyerBook(t)
	first := b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-04-10", Ref: "A-1", Paise: 30 * lakh})
	second := b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-10", Ref: "A-2", Paise: 30 * lakh})
	fix := Entry{Kind: KindInvoice, Party: p, Date: "2026-04-10", Ref: "A-1", Paise: 40 * lakh, Supersedes: first, Reason: "typed 30 L, invoice says 40 L"}
	changes, err := Preview(b.l, fix, "x", today)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 || !changes[0].Gone || changes[1].Seq != second || changes[1].OldDue != 1_000_00 || changes[1].NewDue != 2_000_00 {
		t.Fatalf("preview must name the replaced entry and the one whose tax rises: %+v", changes)
	}
	fixed := b.add(fix)
	b.refuse(Entry{Kind: KindVoid, Supersedes: first, Reason: "again"}, "already replaced by #")
	b.refuse(Entry{Kind: KindVoid, Supersedes: second}, "say why")
	b.add(Entry{Kind: KindVoid, Supersedes: fixed, Reason: "invoice cancelled"})
	y := year(t, b.l, p, "2026-27")
	if len(y.Rows) != 1 || y.Due != 0 {
		t.Errorf("after cancelling the corrected entry only A-2 remains, under the threshold: %+v", y.Rows)
	}
	if len(b.l.Entries) != 7 {
		t.Errorf("nothing is ever removed from the log, got %d entries", len(b.l.Entries))
	}
}

func TestFactChangePreview(t *testing.T) {
	b, p := buyerBook(t)
	inv := b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-10", Paise: 60 * lakh})
	changes, err := Preview(b.l, Entry{Kind: KindFact, Party: 0, FY: "2026-27", Over: No}, "x", today)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Seq != inv || changes[0].NewDue != 0 {
		t.Errorf("changing your turnover answer must name the entry it changes: %+v", changes)
	}
}

func TestEntryValidation(t *testing.T) {
	b, p := buyerBook(t)
	b.refuse(Entry{Kind: KindInvoice, Party: p, Date: "2027-01-05", Paise: lakh}, "future")
	b.refuse(Entry{Kind: KindInvoice, Party: p, Date: "2022-03-31", Paise: lakh}, "rule table")
	b.refuse(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-01"}, "more than nil")
	b.refuse(Entry{Kind: KindInvoice, Party: 99, Date: "2026-05-01", Paise: lakh}, "choose the party")
	b.refuse(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-01", Paise: lakh, Advance: true}, "advance")
	b.refuse(Entry{Kind: KindFact, Party: 0, FY: "2026-28", Over: Yes}, "financial year")
	b.refuse(Entry{Kind: KindFact, Party: 0, FY: "2026-27", Resident: Yes}, "residency")
	b.refuse(Entry{Kind: "edit"}, "not a kind")
	b.refuse(Entry{Kind: KindVoid, Supersedes: 1, Reason: "x"}, "not an invoice")
	// An empty date means today, taken at the moment the entry is made.
	seq := b.add(Entry{Kind: KindInvoice, Party: p, Paise: lakh})
	if b.l.Entries[seq-1].Date != today {
		t.Errorf("blank date should be today, got %q", b.l.Entries[seq-1].Date)
	}
}

func TestOtherProvisionNotCounted(t *testing.T) {
	b, p := buyerBook(t)
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-10", Paise: 60 * lakh, OtherProvision: true})
	y := year(t, b.l, p, "2026-27")
	if y.Counted != 0 || y.Due != 0 || !strings.Contains(y.Rows[0].CountedWhy, "another") {
		t.Errorf("an entry under another provision is shown, not counted: %+v", y.Rows[0])
	}
}

func TestNextInvoice(t *testing.T) {
	b, p := buyerBook(t)
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-04-10", Paise: 48 * lakh})
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-05-10", Paise: 4 * lakh}) // 2 L over: Rs 200 due, nothing deducted
	n, err := NextInvoice(b.l, Entry{Party: p, Date: "2027-01-20", Paise: 3 * lakh})
	if err != nil {
		t.Fatal(err)
	}
	if n.Row.Due != 300_00 || n.Row.Before != 52*lakh || n.Shortfall != 200_00 {
		t.Errorf("next invoice: due %s before %s shortfall %s; want Rs 300, Rs 52 L, Rs 200", FormatRupees(n.Row.Due), FormatRupees(n.Row.Before), FormatRupees(n.Shortfall))
	}
	n, _ = NextInvoice(b.l, Entry{Party: p, Date: "2027-01-20", Paise: 3 * lakh, NoPAN: true})
	if n.Row.Due != 15_000_00 {
		t.Errorf("no PAN: 5%% of Rs 3 L is Rs 15,000, got %s", FormatRupees(n.Row.Due))
	}
	if len(b.l.Entries) != 5 {
		t.Error("looking ahead must not record anything")
	}
}

// Trap 22: a crossing too small to produce a paisa of tax says so.
func TestRoundedToNothingIsFlagged(t *testing.T) {
	b, p := buyerBook(t)
	b.add(Entry{Kind: KindInvoice, Party: p, Date: "2026-04-10", Paise: 50*lakh + 400})
	y := year(t, b.l, p, "2026-27")
	if y.CrossedAt == 0 || !y.Rows[0].Rounded || y.Rows[0].Due != 0 {
		t.Errorf("Rs 4 over the threshold: crossed, tax rounds to nil and is flagged: %+v", y.Rows[0])
	}
}
