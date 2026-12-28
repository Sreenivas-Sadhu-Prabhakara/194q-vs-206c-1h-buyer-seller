package tds

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// The ledger is append-only. Nothing is edited or deleted: a correction is a
// new entry that supersedes an earlier one, and a cancellation is a "void"
// entry. Every total is derived by replaying the entries, in the order of the
// dates they carry, never the order they were typed in.
//
// Facts (turnover brackets, residency) are entries too, so changing one is on
// the record and the preview names every entry whose tax it changes.

// Kind of entry.
type Kind string

const (
	KindParty   Kind = "party"
	KindFact    Kind = "fact"
	KindInvoice Kind = "invoice" // purchase or sale invoice booked: a credit
	KindPayment Kind = "payment" // money paid or received
	KindVoid    Kind = "void"
)

// Role of a counterparty, seen from the user's business.
type Role string

const (
	Supplier Role = "supplier" // you buy goods from them
	Customer Role = "customer" // you sell goods to them
)

// Entry is one line of the log. Recorded is when it was typed (set by the
// tool); Date is when the user says the credit, payment or receipt happened.
type Entry struct {
	Seq      int    `json:"seq"`
	Recorded string `json:"recorded"`
	Kind     Kind   `json:"kind"`

	Name string `json:"name,omitempty"` // party
	Role Role   `json:"role,omitempty"` // party

	Party    int    `json:"party,omitempty"` // fact (0 = your own business) and money entries
	FY       string `json:"fy,omitempty"`    // fact: the year of the purchases or sales it is about
	Over     Tri    `json:"over,omitempty"`  // fact: turnover in the PRECEDING year over Rs 10 crore
	Resident Tri    `json:"resident,omitempty"`

	Date           string `json:"date,omitempty"`
	Ref            string `json:"ref,omitempty"`
	Paise          int64  `json:"paise,omitempty"`
	FromAdvance    int64  `json:"fromAdvance,omitempty"` // invoice: part already counted when it was paid in advance
	Advance        bool   `json:"advance,omitempty"`     // payment: made or received before the invoice
	NoPAN          bool   `json:"noPAN,omitempty"`
	OtherProvision bool   `json:"otherProvision,omitempty"`
	Deducted       int64  `json:"deducted,omitempty"` // tax actually deducted or collected on this entry

	Supersedes int    `json:"supersedes,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Note       string `json:"note,omitempty"`
}

func (e Entry) money() bool { return e.Kind == KindInvoice || e.Kind == KindPayment }

// Log is the whole data file.
type Log struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// NameKey is how two party names are compared: case, spaces and punctuation
// removed, so "Asha Traders" and "ASHA TRADERS." are one party.
func NameKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// lookAlike: one key contains the other, or they differ by at most two edits.
func lookAlike(a, b string) bool {
	if a == b {
		return false
	}
	if len(a) >= 4 && len(b) >= 4 && (strings.Contains(a, b) || strings.Contains(b, a)) {
		return true
	}
	return editDistance(a, b) <= 2
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// Append validates e against the log, stamps it, and returns the new log. The
// log passed in is not changed.
func Append(l Log, e Entry, recorded, today string) (Log, error) {
	e.Seq = len(l.Entries) + 1
	e.Recorded = recorded
	e.Name = strings.TrimSpace(e.Name)
	e.Ref = strings.TrimSpace(e.Ref)
	e.Note = strings.TrimSpace(e.Note)
	e.Reason = strings.TrimSpace(e.Reason)
	if err := validate(l, &e, today); err != nil {
		return l, err
	}
	next := Log{Version: 1, Entries: append(append([]Entry{}, l.Entries...), e)}
	if err := checkAdvances(next); err != nil {
		return l, err
	}
	return next, nil
}

func validate(l Log, e *Entry, today string) error {
	parties := map[int]Entry{}
	keys := map[string]Entry{}
	for _, x := range l.Entries {
		if x.Kind == KindParty {
			parties[x.Seq] = x
			keys[NameKey(x.Name)] = x
		}
	}
	superseded := supersededSet(l)
	switch e.Kind {
	case KindParty:
		if NameKey(e.Name) == "" {
			return errors.New("give the party a name")
		}
		if e.Role != Supplier && e.Role != Customer {
			return errors.New("say whether you buy from this party (supplier) or sell to them (customer)")
		}
		if same, ok := keys[NameKey(e.Name)]; ok {
			return fmt.Errorf("%q is already on the ledger as %q (names are compared without case, spaces or punctuation); record against that party instead of splitting its Rs 50 lakh", e.Name, same.Name)
		}
		return nil
	case KindFact:
		if e.Party != 0 {
			if _, ok := parties[e.Party]; !ok {
				return fmt.Errorf("there is no party #%d", e.Party)
			}
		} else if e.Resident != Unknown {
			return errors.New("residency is asked of a supplier, not of your own business")
		}
		if _, err := FYStart(e.FY); err != nil {
			return err
		}
		if !e.Over.valid() || !e.Resident.valid() {
			return errors.New("answer yes, no or not known")
		}
		return nil
	case KindVoid:
		return checkSupersede(l, e, superseded, parties)
	case KindInvoice, KindPayment:
	default:
		return fmt.Errorf("%q is not a kind of entry", e.Kind)
	}
	if _, ok := parties[e.Party]; !ok {
		return errors.New("choose the party this entry is with")
	}
	if e.Date == "" {
		e.Date = today
	}
	if _, err := ParseDate(e.Date); err != nil {
		return err
	}
	if e.Date > today {
		return fmt.Errorf("%s is in the future: record a credit or payment once it has happened (use Next invoice to look ahead)", e.Date)
	}
	if e.Date < EarliestDate {
		return fmt.Errorf("%s is %v, which starts on %s", e.Date, ErrOutsideTable, EarliestDate)
	}
	if e.Paise <= 0 {
		return errors.New("the amount must be more than nil")
	}
	if e.Kind == KindInvoice && e.Advance {
		return errors.New("only a payment can be an advance")
	}
	if e.Kind == KindPayment && e.FromAdvance != 0 {
		return errors.New("only an invoice can be set against an advance")
	}
	if e.FromAdvance < 0 || e.FromAdvance > e.Paise {
		return errors.New("the part covered by an advance cannot be more than the invoice")
	}
	if e.Deducted < 0 || e.Deducted > e.Paise {
		return errors.New("the tax deducted or collected cannot be negative or more than the amount")
	}
	if e.Supersedes != 0 {
		return checkSupersede(l, e, superseded, parties)
	}
	return nil
}

func checkSupersede(l Log, e *Entry, superseded map[int]int, parties map[int]Entry) error {
	if e.Reason == "" {
		return errors.New("say why the earlier entry is being corrected or cancelled")
	}
	if e.Supersedes < 1 || e.Supersedes > len(l.Entries) {
		return fmt.Errorf("there is no entry #%d", e.Supersedes)
	}
	old := l.Entries[e.Supersedes-1]
	if !old.money() {
		return fmt.Errorf("entry #%d is not an invoice or payment; a fact is changed by recording a new fact", old.Seq)
	}
	if by, done := superseded[old.Seq]; done {
		return fmt.Errorf("entry #%d was already replaced by #%d: correct #%d instead", old.Seq, by, by)
	}
	if e.Kind == KindVoid {
		e.Party = old.Party
		return nil
	}
	if e.Party != old.Party {
		return fmt.Errorf("a correction stays with the same party; cancel #%d and record it again against the other party", old.Seq)
	}
	return nil
}

func supersededSet(l Log) map[int]int {
	out := map[int]int{}
	for _, x := range l.Entries {
		if x.Supersedes != 0 {
			out[x.Supersedes] = x.Seq
		}
	}
	return out
}

// checkAdvances refuses a log in which invoices are set against more advance
// than was ever paid to that party: that would hide value from the threshold.
func checkAdvances(l Log) error {
	sup := supersededSet(l)
	paid, used := map[int]int64{}, map[int]int64{}
	for _, x := range l.Entries {
		if !x.money() || sup[x.Seq] != 0 {
			continue
		}
		if x.Kind == KindPayment && x.Advance {
			paid[x.Party] += x.Paise
		}
		used[x.Party] += x.FromAdvance
	}
	for p, u := range used {
		if u > paid[p] {
			return fmt.Errorf("invoices for this party are set against %s of advances, but only %s of advance payments are recorded", FormatRupees(u), FormatRupees(paid[p]))
		}
	}
	return nil
}

// ---------- replay ----------

// Party as the ledger shows it.
type Party struct {
	Seq        int      `json:"seq"`
	Name       string   `json:"name"`
	Role       Role     `json:"role"`
	LookAlikes []string `json:"lookAlikes"`
}

// Row is one active money entry with what the replay made of it.
type Row struct {
	Entry
	Counted    int64  `json:"counted"`
	CountedWhy string `json:"countedWhy"`
	Before     int64  `json:"before"` // counted earlier in the year
	Taxable    int64  `json:"taxable"`
	RateBP     int64  `json:"rateBP"`
	Due        int64  `json:"due"`
	Rounded    bool   `json:"rounded"` // taxable but the tax rounds to nil at the paisa
}

// Year is one party in one financial year.
type Year struct {
	Party      int      `json:"party"`
	Name       string   `json:"name"`
	Role       Role     `json:"role"`
	FY         string   `json:"fy"`
	Facts      Facts    `json:"facts"`
	Verdict    Verdict  `json:"verdict"`
	Deductor   string   `json:"deductor"`
	Rows       []Row    `json:"rows"`
	Counted    int64    `json:"counted"`
	Headroom   int64    `json:"headroom"`
	CrossedAt  int      `json:"crossedAt"` // seq of the entry on which the threshold was crossed; 0 if not yet
	CrossedBy  int64    `json:"crossedBy"` // the taxable part of that entry
	Due        int64    `json:"due"`
	Deducted   int64    `json:"deducted"`
	Shortfall  int64    `json:"shortfall"` // due minus deducted; negative is an excess
	LookAlikes []string `json:"lookAlikes"`
}

// Ledger is everything derived from a log.
type Ledger struct {
	Parties    []Party     `json:"parties"`
	Years      []Year      `json:"years"`
	Entries    []Entry     `json:"entries"`
	Superseded map[int]int `json:"superseded"`
}

// factKey: party 0 is your own business.
type factKey struct {
	party int
	fy    string
}

// Replay derives the ledger from the log.
func Replay(l Log) Ledger {
	sup := supersededSet(l)
	out := Ledger{Parties: []Party{}, Years: []Year{}, Entries: append([]Entry{}, l.Entries...), Superseded: sup}
	if out.Entries == nil {
		out.Entries = []Entry{}
	}
	parties := map[int]*Party{}
	facts := map[factKey]Entry{}
	groups := map[factKey][]Entry{}
	for _, x := range l.Entries {
		switch {
		case x.Kind == KindParty:
			out.Parties = append(out.Parties, Party{Seq: x.Seq, Name: x.Name, Role: x.Role, LookAlikes: []string{}})
		case x.Kind == KindFact:
			facts[factKey{x.Party, x.FY}] = x // later entries win
		case x.money() && sup[x.Seq] == 0:
			k := factKey{x.Party, FY(x.Date)}
			groups[k] = append(groups[k], x)
		}
	}
	for i := range out.Parties {
		parties[out.Parties[i].Seq] = &out.Parties[i]
	}
	for i := range out.Parties {
		for j := range out.Parties {
			if i != j && lookAlike(NameKey(out.Parties[i].Name), NameKey(out.Parties[j].Name)) {
				out.Parties[i].LookAlikes = append(out.Parties[i].LookAlikes, out.Parties[j].Name)
			}
		}
	}
	keys := make([]factKey, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].party != keys[j].party {
			return keys[i].party < keys[j].party
		}
		return keys[i].fy < keys[j].fy
	})
	for _, k := range keys {
		p := parties[k.party]
		out.Years = append(out.Years, replayYear(*p, k.fy, resolve(p.Role, facts[factKey{0, k.fy}], facts[k]), groups[k]))
	}
	return out
}

func resolve(role Role, us, them Entry) Facts {
	if role == Supplier {
		return Facts{BuyerOver: us.Over, SellerOver: them.Over, SellerResident: them.Resident}
	}
	// You sell: you are the seller, and this tool is for businesses in India.
	return Facts{BuyerOver: them.Over, SellerOver: us.Over, SellerResident: Yes}
}

func deductor(role Role, who Who) string {
	switch {
	case role == Supplier && who == WhoBuyer, role == Customer && who == WhoSeller:
		return "you"
	case role == Supplier && who == WhoSeller:
		return "your supplier"
	case role == Customer && who == WhoBuyer:
		return "your customer"
	}
	return ""
}

func replayYear(p Party, fy string, f Facts, entries []Entry) Year {
	start, _ := FYStart(fy)
	v, _ := Decide(Case{Date: start, Facts: f})
	y := Year{Party: p.Seq, Name: p.Name, Role: p.Role, FY: fy, Facts: f, Verdict: v,
		Deductor: deductor(p.Role, v.Who), Rows: []Row{}, LookAlikes: p.LookAlikes}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Date != entries[j].Date {
			return entries[i].Date < entries[j].Date
		}
		return entries[i].Seq < entries[j].Seq
	})
	basis := v.Basis
	if basis == "" {
		basis = BasisCreditOrPayment // shown for information when nobody acts
	}
	var cum int64
	for _, e := range entries {
		r := Row{Entry: e}
		switch {
		case e.OtherProvision:
			r.CountedWhy = "not counted: another TDS/TCS provision applies to it (check whether it should count towards the Rs 50 lakh)"
		case basis == BasisReceipt && e.Kind == KindInvoice:
			r.CountedWhy = "not counted: seller TCS counts money received, not invoices"
		case basis == BasisReceipt:
			r.Counted = e.Paise
			r.CountedWhy = "full amount received, GST included"
		case e.Kind == KindInvoice:
			r.Counted = e.Paise - e.FromAdvance
			r.CountedWhy = "invoice value excluding GST shown separately"
			if e.FromAdvance > 0 {
				r.CountedWhy += ", less " + FormatRupees(e.FromAdvance) + " already counted as an advance"
			}
		case e.Advance:
			r.Counted = e.Paise
			r.CountedWhy = "advance paid before the invoice: whole amount, GST included"
		default:
			r.CountedWhy = "not counted: payment against an invoice already counted when it was booked"
		}
		r.Before = cum
		r.Taxable = Split(cum, r.Counted)
		cum += r.Counted
		if r.Taxable > 0 && y.CrossedAt == 0 {
			y.CrossedAt, y.CrossedBy = e.Seq, r.Taxable
		}
		if v.Acts() {
			r.RateBP = v.RateBP(e.NoPAN)
			r.Due = Tax(r.Taxable, r.RateBP)
			r.Rounded = r.Taxable > 0 && r.Due == 0
		}
		y.Due += r.Due
		y.Deducted += e.Deducted
		y.Rows = append(y.Rows, r)
	}
	y.Counted = cum
	if cum < ThresholdPaise {
		y.Headroom = ThresholdPaise - cum
	}
	y.Shortfall = y.Due - y.Deducted
	return y
}

// FindYear returns the year for a party, or a zero Year if there is none yet.
func (lg Ledger) FindYear(party int, fy string) (Year, bool) {
	for _, y := range lg.Years {
		if y.Party == party && y.FY == fy {
			return y, true
		}
	}
	return Year{}, false
}

// ---------- looking ahead ----------

// Next is the answer for an invoice not yet booked.
type Next struct {
	Year      Year  `json:"year"`      // the year with the proposed invoice in it
	Row       Row   `json:"row"`       // the proposed invoice
	Shortfall int64 `json:"shortfall"` // short on entries already recorded, before this one
}

// NextInvoice works out the tax on a proposed invoice without recording it.
func NextInvoice(l Log, e Entry) (Next, error) {
	e.Kind = KindInvoice
	e.Supersedes = 0
	e.Deducted = 0
	if _, err := ParseDate(e.Date); err != nil {
		return Next{}, err
	}
	// A far-future "today" lets the look-ahead use a date not yet reached.
	next, err := Append(l, e, "", "9999-12-31")
	if err != nil {
		return Next{}, err
	}
	seq := len(next.Entries)
	y, _ := Replay(next).FindYear(e.Party, FY(e.Date))
	out := Next{Year: y}
	for _, r := range y.Rows {
		if r.Seq == seq {
			out.Row = r
		} else {
			out.Shortfall += r.Due - r.Deducted
		}
	}
	return out, nil
}

// Change is an existing entry whose tax due a new entry would change.
type Change struct {
	Seq      int    `json:"seq"`
	Name     string `json:"name"`
	Date     string `json:"date"`
	Ref      string `json:"ref"`
	OldDue   int64  `json:"oldDue"`
	NewDue   int64  `json:"newDue"`
	Deducted int64  `json:"deducted"`
	Gone     bool   `json:"gone"` // the new entry cancels or replaces it
}

// Preview lists the existing entries whose tax due changes if e is appended.
func Preview(l Log, e Entry, recorded, today string) ([]Change, error) {
	next, err := Append(l, e, recorded, today)
	if err != nil {
		return nil, err
	}
	before, after := dues(Replay(l)), dues(Replay(next))
	out := []Change{}
	for _, x := range l.Entries {
		b, was := before[x.Seq]
		if !was {
			continue
		}
		a, still := after[x.Seq]
		if still && a.Due == b.Due {
			continue
		}
		c := Change{Seq: x.Seq, Name: b.name, Date: x.Date, Ref: x.Ref, OldDue: b.Due, NewDue: a.Due, Deducted: x.Deducted, Gone: !still}
		out = append(out, c)
	}
	return out, nil
}

type due struct {
	Due  int64
	name string
}

func dues(lg Ledger) map[int]due {
	m := map[int]due{}
	for _, y := range lg.Years {
		for _, r := range y.Rows {
			m[r.Seq] = due{r.Due, y.Name}
		}
	}
	return m
}
