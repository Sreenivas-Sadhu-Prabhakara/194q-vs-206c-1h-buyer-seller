package tds

// rules.go is the ONE place where a statutory figure, date, section number or
// form number lives. Every value below was taken from the law check of
// 22 December 2026 (sources in Sources) or, for how GST and advances are
// counted, from the CBDT circulars named beside them. Nothing here is
// user-editable at run time on purpose: a rate edited in a settings screen
// would silently re-read every past entry. If the law changes, change it here,
// add the new period with its own From date, and keep the old one.

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

const (
	// ThresholdPaise: tax is on the part of a year's value from one counterparty
	// that EXCEEDS Rs 50,00,000. The 50-lakh-th rupee itself is not taxed.
	ThresholdPaise int64 = 50_00_000_00
	// TurnoverTestText is shown, never computed on: the user says yes or no.
	TurnoverTestText = "more than Rs 10,00,00,000 (Rs 10 crore) in the preceding year"

	NormalBP   int64 = 10  // 0.1%
	NoPANTDSBP int64 = 500 // 5%: 206AA for 194Q; 397(2) for purchase of goods
	NoPANTCSBP int64 = 100 // 1%: 206CC for 206C(1H) (ended)

	// EarliestDate: this tool's rule table starts with the year 2022-23, the
	// first full year in which 194Q and 206C(1H) both ran at 0.1% all year.
	EarliestDate = "2022-04-01"
	// TCSEndDate: 206C(1H) does not apply to receipts on or after this date.
	TCSEndDate = "2025-04-01"
	// NewActDate: the Income-tax Act 2025 governs where the earlier of credit
	// or payment falls on or after this date.
	NewActDate = "2026-04-01"
	// CheckedThrough: the last date the rule table was checked to cover.
	// Entries after it are computed with these rules but stamped unchecked.
	CheckedThrough = "2027-03-31"
	CheckedOn      = "22 December 2026"
)

// Sources, cited in the UI and the README rules table.
var Sources = map[string]string{
	"switch":     "https://www.incometax.gov.in/iec/foportal/help/all-topics/e-filing-services/tds-compliance",
	"393":        "https://www.aubsp.com/income-tax-act-2025-section-393",
	"402":        "https://www.aubsp.com/income-tax-act-2025-section-402",
	"code1031":   "https://help.tallysolutions.com/tds-nature-of-payment-income-tax-act/",
	"tcsEnded":   "https://www.incometaxindia.gov.in/w/tds-on-purchase-of-goods",
	"397":        "https://blog.tdsman.com/2026/12/higher-rate-of-tds-for-non-furnishing-of-pan-section-3972-206aa-206cc/",
	"forms":      "https://bcasonline.org/wp-content/uploads/2026/04/Convergence-Divergence-Provisions-Procedures-of-TDS-and-TCS-Changes-in-Income-Tax-Act-2025-vs-Income-Tax-Act-1961.pdf",
	"circ132021": "https://taxguru.in/income-tax/summary-cbdt-circular-no-13-2021-section-194q.html",
	"circ172020": "https://www.mondaq.com/india/tax-authorities/1616972/tcs-on-sale-of-goods-overview-and-faqs",
	"nonFiler":   "https://taxguru.in/income-tax/budget-2025-removal-higher-tds-tcs-non-filers-april-2025.html",
}

// nonFilerNote marks what this tool does not check for dates before
// 1 April 2025: the higher rate for a person taxed who had not filed returns.
func nonFilerNote(who, section string) string {
	return "Not checked by this tool: before " + TCSEndDate + " section " + section + " applied a higher rate where the " + who +
		" had not filed income-tax returns (omitted from " + TCSEndDate + "). If the " + who + " was such a non-filer, the tax shown here is too low."
}

// Tri is a yes/no answer that may not have been given. Unknown is never
// treated as no: an unknown turnover bracket gives "cannot decide".
type Tri string

const (
	Unknown Tri = ""
	Yes     Tri = "yes"
	No      Tri = "no"
)

func (t Tri) valid() bool { return t == Unknown || t == Yes || t == No }

// Facts are the per-year answers the decision turns on.
type Facts struct {
	BuyerOver      Tri `json:"buyerOver"`      // buyer's turnover in the preceding year over Rs 10 crore
	SellerOver     Tri `json:"sellerOver"`     // seller's, needed only before 1 April 2025
	SellerResident Tri `json:"sellerResident"` // the buyer's TDS covers purchases from a resident seller
}

// Who has to act.
type Who string

const (
	WhoBuyer     Who = "buyer-deducts"
	WhoSeller    Who = "seller-collects"
	WhoNone      Who = "none"
	WhoUndecided Who = "undecided"
	WhoOutside   Who = "outside"
)

// Basis says which events count towards the threshold.
type Basis string

const (
	BasisCreditOrPayment Basis = "credit-or-payment" // buyer TDS: invoice booked or advance paid, whichever is earlier
	BasisReceipt         Basis = "receipt"           // seller TCS: money received
)

// Verdict is the decision for one date and one set of facts, with the rule it
// came from. It is never a bare yes or no.
type Verdict struct {
	Who          Who      `json:"who"`
	Headline     string   `json:"headline"`
	Act          string   `json:"act"`
	Section      string   `json:"section"`
	PaymentCode  string   `json:"paymentCode"`
	Basis        Basis    `json:"basis"`
	NormalBP     int64    `json:"normalBP"`
	NoPANBP      int64    `json:"noPANBP"`
	NoPANSection string   `json:"noPANSection"`
	ReturnForm   string   `json:"returnForm"`
	Certificate  string   `json:"certificate"`
	Reasons      []string `json:"reasons"`
	Missing      []string `json:"missing"`
	Unchecked    string   `json:"unchecked"`
	Sources      []string `json:"sources"`
}

// Acts reports whether somebody must deduct or collect.
func (v Verdict) Acts() bool { return v.Who == WhoBuyer || v.Who == WhoSeller }

// RateBP is the rate for one entry, given whether a valid PAN was furnished.
func (v Verdict) RateBP(noPAN bool) int64 {
	if noPAN {
		return v.NoPANBP
	}
	return v.NormalBP
}

// ParseDate checks a YYYY-MM-DD date and returns it unchanged. ISO dates
// compare correctly as strings, which is how the rest of the package uses them.
func ParseDate(s string) (string, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return "", fmt.Errorf("%q is not a date: use YYYY-MM-DD", s)
	}
	return s, nil
}

// FY gives the Indian financial (tax) year a date falls in, as "2026-27".
func FY(date string) string {
	y, _ := strconv.Atoi(date[:4])
	if date[5:7] < "04" {
		y--
	}
	return fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

// FYStart gives the first day of a year written "2026-27", or an error.
func FYStart(fy string) (string, error) {
	if len(fy) != 7 || fy[4] != '-' {
		return "", fmt.Errorf("%q is not a financial year: write it as 2026-27", fy)
	}
	y, err := strconv.Atoi(fy[:4])
	n, err2 := strconv.Atoi(fy[5:])
	if err != nil || err2 != nil || n != (y+1)%100 {
		return "", fmt.Errorf("%q is not a financial year: write it as 2026-27", fy)
	}
	return fmt.Sprintf("%04d-04-01", y), nil
}

// ErrOutsideTable is returned for a date before the rule table starts.
var ErrOutsideTable = errors.New("outside this tool's rule table")

// Case is one question put to the decider.
type Case struct {
	Date string `json:"date"` // the earlier of credit and payment (buyer TDS) or the receipt date (seller TCS)
	Facts
	NoPAN          bool `json:"noPAN"`          // the deductee/collectee gave no valid, operative PAN
	OtherProvision bool `json:"otherProvision"` // TDS/TCS already applies to this transaction under another provision
}

// Decide says who must deduct or collect, under which Act and section, at
// what rate, and why.
func Decide(c Case) (Verdict, error) {
	if _, err := ParseDate(c.Date); err != nil {
		return Verdict{}, err
	}
	if !c.BuyerOver.valid() || !c.SellerOver.valid() || !c.SellerResident.valid() {
		return Verdict{}, errors.New("a turnover or residency answer must be yes, no or not known")
	}
	if c.Date < EarliestDate {
		return Verdict{}, fmt.Errorf("%s is %w, which starts on %s (the year 2022-23); work out earlier years by hand", c.Date, ErrOutsideTable, EarliestDate)
	}
	v := Verdict{Reasons: []string{}, Missing: []string{}, Sources: []string{}}
	if c.Date > CheckedThrough {
		v.Unchecked = fmt.Sprintf("These rules were checked on %s and cover dates up to %s. %s is later: check whether a Finance Act has changed the rate, threshold or section before relying on this.", CheckedOn, CheckedThrough, c.Date)
	}
	newAct := c.Date >= NewActDate
	tcsRuns := c.Date < TCSEndDate
	if newAct {
		v.Act = "Income-tax Act, 2025"
		v.Reasons = append(v.Reasons, fmt.Sprintf("The earlier of credit and payment is on or after %s, so the Income-tax Act 2025 applies and its section numbers and forms are used.", NewActDate))
	} else {
		v.Act = "Income-tax Act, 1961"
		v.Reasons = append(v.Reasons, fmt.Sprintf("The date is before %s, so the Income-tax Act 1961 and its section numbers and forms apply, including for any later correction.", NewActDate))
	}
	v.Sources = append(v.Sources, Sources["switch"])

	if c.OtherProvision {
		v.Who = WhoOutside
		v.Headline = "Not under this section: another TDS/TCS provision already applies to this transaction"
		v.Reasons = append(v.Reasons, "The buyer's TDS on purchase of goods does not apply where tax is already deductible or collectible on the same transaction under another provision. This tool does not compute that other tax.")
		v.Sources = append(v.Sources, Sources["393"])
		return v, nil
	}
	if c.SellerResident == No {
		v.Who = WhoOutside
		v.Headline = "Outside this tool: the seller is not resident in India"
		v.Reasons = append(v.Reasons, "The buyer's TDS on purchase of goods covers purchases from a resident seller. Purchases from a non-resident fall under other rules this tool does not cover.")
		return v, nil
	}

	switch c.BuyerOver {
	case Unknown:
		v.Who = WhoUndecided
		v.Headline = "Cannot decide yet: the buyer's turnover bracket is not known"
		v.Missing = append(v.Missing, "Was the buyer's turnover "+TurnoverTestText+"?")
		return v, nil
	case Yes:
		if c.SellerResident == Unknown {
			v.Who = WhoUndecided
			v.Headline = "Cannot decide yet: whether the seller is resident in India is not known"
			v.Missing = append(v.Missing, "Is the seller resident in India?")
			return v, nil
		}
		v.Who = WhoBuyer
		v.Basis = BasisCreditOrPayment
		v.NormalBP, v.NoPANBP = NormalBP, NoPANTDSBP
		if newAct {
			v.Section = "Section 393(1), Table Sl. No. 8(ii)"
			v.PaymentCode = "1031"
			v.NoPANSection = "Section 397(2)"
			v.ReturnForm, v.Certificate = "Form 140", "Form 131"
			v.Sources = append(v.Sources, Sources["393"], Sources["402"], Sources["code1031"], Sources["397"], Sources["forms"])
		} else {
			v.Section = "Section 194Q"
			v.NoPANSection = "Section 206AA"
			v.ReturnForm, v.Certificate = "Form 26Q", "Form 16A"
			v.Sources = append(v.Sources, Sources["circ132021"], Sources["397"])
		}
		v.Headline = "The buyer deducts TDS under " + v.Section
		v.Reasons = append(v.Reasons, "The buyer's turnover was "+TurnoverTestText+", so the buyer deducts "+FormatRate(NormalBP)+" on the part of the year's purchases from this seller that exceeds Rs 50,00,000, at the time of credit or payment, whichever is earlier.")
		if tcsRuns {
			v.Unchecked = nonFilerNote("seller", "206AB")
			v.Sources = append(v.Sources, Sources["nonFiler"])
			v.Reasons = append(v.Reasons, "Section 206C(1H) still ran on this date, but the buyer's TDS takes precedence: the seller does not also collect TCS where the buyer has deducted. If the buyer failed to deduct, the seller's exemption is in doubt; get advice.")
		} else {
			v.Reasons = append(v.Reasons, "The seller collects nothing: TCS under section 206C(1H) does not apply to receipts on or after "+TCSEndDate+".")
		}
		return v, nil
	}

	// The buyer is not over Rs 10 crore: no buyer TDS.
	v.Reasons = append(v.Reasons, "The buyer's turnover was not "+TurnoverTestText+", so the buyer does not deduct TDS on purchase of goods.")
	if !tcsRuns {
		v.Who = WhoNone
		v.Headline = "Neither side deducts or collects on this purchase"
		v.Reasons = append(v.Reasons, "The seller's TCS under section 206C(1H) does not apply to receipts on or after "+TCSEndDate+", and the 2025 Act's TCS table has no such entry. The seller's turnover does not matter.")
		v.Sources = append(v.Sources, Sources["tcsEnded"])
		return v, nil
	}
	switch c.SellerOver {
	case Unknown:
		v.Who = WhoUndecided
		v.Headline = "Cannot decide yet: the seller's turnover bracket is not known"
		v.Missing = append(v.Missing, "Was the seller's turnover "+TurnoverTestText+"? (Needed only for receipts before "+TCSEndDate+".)")
		return v, nil
	case No:
		v.Who = WhoNone
		v.Headline = "Neither side deducts or collects on this sale"
		v.Reasons = append(v.Reasons, "Neither turnover was over Rs 10 crore, so neither section 194Q nor section 206C(1H) applies.")
		return v, nil
	}
	v.Who = WhoSeller
	v.Basis = BasisReceipt
	v.NormalBP, v.NoPANBP = NormalBP, NoPANTCSBP
	v.Section = "Section 206C(1H)"
	v.NoPANSection = "Section 206CC"
	v.ReturnForm, v.Certificate = "Form 27EQ", "Form 27D"
	v.Headline = "The seller collects TCS under section 206C(1H) (ended for receipts from " + TCSEndDate + ")"
	v.Reasons = append(v.Reasons, "The seller's turnover was "+TurnoverTestText+" and the buyer does not deduct, so the seller collects "+FormatRate(NormalBP)+" on the part of the year's receipts from this buyer that exceeds Rs 50,00,000, at the time of receipt. The full amount received counts, GST included.")
	v.Unchecked = nonFilerNote("buyer", "206CCA")
	v.Sources = append(v.Sources, Sources["tcsEnded"], Sources["circ172020"], Sources["nonFiler"])
	return v, nil
}

// Split works out how much of an amount counted now falls above the
// threshold, given what was counted earlier in the same year.
func Split(before, now int64) (taxable int64) {
	over := func(x int64) int64 {
		if x > ThresholdPaise {
			return x - ThresholdPaise
		}
		return 0
	}
	return over(before+now) - over(before)
}

// Tax is the tax on a taxable amount at a rate in basis points, to the paisa,
// half up. It does not round to the rupee.
func Tax(taxable, bp int64) int64 { return MulDivHalfUp(taxable, bp, 10000) }

// RuleRow is one line of the rules table shown in the interface and README.
type RuleRow struct {
	Rule   string `json:"rule"`
	Figure string `json:"figure"`
	Source string `json:"source"`
}

// RuleTable lists what this file implements, each with its source.
func RuleTable() []RuleRow {
	return []RuleRow{
		{"Which Act: the earlier of credit and payment on or after 1 April 2026 falls under the Income-tax Act 2025; earlier dates, and their corrections, stay under the 1961 Act", "switch date " + NewActDate, Sources["switch"]},
		{"Buyer's TDS on purchase of goods: section 194Q (1961 Act); section 393(1), Table Sl. No. 8(ii) (2025 Act), payment code 1031", FormatRate(NormalBP) + " of the year's purchases from one seller exceeding " + FormatRupees(ThresholdPaise), Sources["393"]},
		{"Who is a buyer for this purpose", "turnover " + TurnoverTestText, Sources["402"]},
		{"Not applied where tax is already deductible or collectible on the same transaction under another provision", "flag per entry", Sources["393"]},
		{"Seller's TCS on sale of goods, section 206C(1H) (1961 Act): ended; kept only for receipts before " + TCSEndDate, FormatRate(NormalBP) + " of receipts exceeding " + FormatRupees(ThresholdPaise) + ", seller turnover over Rs 10 crore, only where the buyer does not deduct", Sources["tcsEnded"]},
		{"No valid PAN, buyer's TDS: section 206AA (1961 Act); section 397(2) (2025 Act)", FormatRate(NoPANTDSBP), Sources["397"]},
		{"No valid PAN, seller's TCS under 206C(1H): section 206CC (ended with the TCS)", FormatRate(NoPANTCSBP), Sources["397"]},
		{"Return and certificate: Form 26Q and 16A up to March 2026; Form 140 and 131 from April 2026 (TCS: Form 27EQ and 27D)", "by date of the entry", Sources["forms"]},
		{"Invoice: counted without GST where GST is shown separately; advance: whole amount (CBDT Circular 13/2021, 1961 Act; not confirmed for the 2025 Act, check current rules)", "invoice value excl. GST / whole advance", Sources["circ132021"]},
		{"206C(1H): the full amount received counts, GST included (CBDT Circular 17/2020)", "whole receipt", Sources["circ172020"]},
		{"Higher rate for non-filers, section 206AB (TDS) and 206CCA (TCS): omitted from " + TCSEndDate + "; not applied by this tool, and every verdict for an earlier date says so", "not applied", Sources["nonFiler"]},
		{"Rounding: this tool rounds tax to the paisa, half up, on each entry. It does not round to the rupee", "to the paisa", ""},
	}
}
