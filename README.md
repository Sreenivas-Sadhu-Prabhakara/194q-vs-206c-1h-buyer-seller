# 194Q vs 206C(1H) Buyer/Seller TDS-TCS Decider & Ledger

A free, single-binary tool for Indian traders, manufacturers and wholesalers. It decides **who must deduct or collect tax on a large purchase of goods**, **from which rupee the Rs 50 lakh threshold bites**, and **at what rate**. It also keeps an **append-only per-party ledger** with the tax due on the next invoice.

It is part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free software for micro and small businesses in India and the Philippines.

## What it does

- **Decide one case.** You give the date, the buyer's turnover bracket (over Rs 10 crore in the preceding year or not), the seller's bracket (needed only before 1 April 2025), the seller's residency, PAN status, the value already counted this year with this party, and this invoice or advance. It answers who acts, under which Act and section (with payment code where one exists), at what rate, how much of this amount is above the threshold, the tax, and the return and certificate form. Each answer lists the reasons and sources. If an answer it needs is "not known", the result is *cannot decide yet*, never *nothing to deduct*.
- **Party ledger.** Each party gets a ledger for each financial year. For each year it shows the value counted, what is left before tax starts, the entry on which the threshold was crossed and by how much, tax due, tax actually deducted or collected, and the shortfall or excess. A shortfall carries a warning that interest is running.
- **Tax on the next invoice.** It works out the tax on a proposed invoice without recording it, and keeps any earlier shortfall separate.
- **Corrections without rewriting history.** Nothing is edited or deleted. A correction is a new entry that replaces an earlier one; a cancellation is a new entry too. Totals are replayed from the entries in the order of their dates, so an invoice recorded late gives the same totals as one recorded in order. Turnover answers are entries as well. Before any entry that changes the tax due on entries already recorded is saved, the tool lists every one of those entries, and the server refuses the entry until you confirm.
- **One party typed two ways.** "Asha Traders" and "ASHA TRADERS." are refused as duplicates, because names are compared without case, spaces or punctuation. Near look-alikes ("Asha Trader") are shown beside the year they affect, because two names for one seller would split one Rs 50 lakh threshold into two.

### The law has moved

The catalog entry for this tool describes a buyer-versus-seller overlap. For current trade that overlap is gone:

- **Section 206C(1H) seller TCS does not apply to receipts on or after 1 April 2025.** The tool keeps it only for receipts from 1 April 2022 to 31 March 2025, so past years can be reconciled. In those years the buyer's TDS takes precedence where the buyer deducts.
- **From 1 April 2026 the buyer's TDS is section 393(1), Table Sl. No. 8(ii) of the Income-tax Act 2025.** It uses payment code 1031, return Form 140 and certificate Form 131. The Act is chosen from the earlier of credit and payment. Dates up to 31 March 2026 keep section 194Q and Forms 26Q and 16A, including for corrections.
- **No-PAN rate:** 5% for purchase of goods (section 397(2), earlier 206AA). The entry's "1%" was the 206C(1H) no-PAN rate under 206CC, which has ended with the TCS.

## Who it's for

Traders, manufacturers and wholesalers with any supplier or customer crossing Rs 50 lakh of goods in a year. It fits both sides. As a buyer you see what to deduct. As a seller you see what your customer should have deducted from you, so you can check it reaches your annual tax statement.

## The named rules it implements

All figures live in one file, `internal/tds/rules.go`. They are compiled in, not editable on screen, so that a figure changed later cannot silently re-read past entries. The law check behind them was done on 22 December 2026 and confirmed by a second agent. GST treatment is taken from the CBDT circulars named below, read via secondary sources on 29 December 2026.

| Rule | Figure | Source (date read) |
| --- | --- | --- |
| Act by date: earlier of credit and payment on or after 1 April 2026 → Income-tax Act 2025; earlier → 1961 Act, including corrections | 2026-04-01 | [incometax.gov.in TDS compliance](https://www.incometax.gov.in/iec/foportal/help/all-topics/e-filing-services/tds-compliance) (22 Dec 2026) |
| Buyer's TDS on purchase of goods: s. 194Q (1961); s. 393(1) Table Sl. No. 8(ii) (2025), payment code 1031 | 0.1% of the year's purchases from one seller exceeding Rs 50,00,000 | [aubsp.com s. 393](https://www.aubsp.com/income-tax-act-2025-section-393); [Tally payment codes](https://help.tallysolutions.com/tds-nature-of-payment-income-tax-act/) (22 Dec 2026) |
| Buyer turnover test | more than Rs 10 crore in the preceding year | [aubsp.com s. 402](https://www.aubsp.com/income-tax-act-2025-section-402) (22 Dec 2026) |
| Not applied where tax is already deductible or collectible on the same transaction under another provision | flag per entry | [aubsp.com s. 393](https://www.aubsp.com/income-tax-act-2025-section-393) (22 Dec 2026) |
| Seller's TCS, s. 206C(1H): ended for receipts on or after 1 April 2025 | 0.1% of receipts exceeding Rs 50,00,000; seller turnover over Rs 10 crore | [incometaxindia.gov.in](https://www.incometaxindia.gov.in/w/tds-on-purchase-of-goods) (22 Dec 2026) |
| No valid PAN, buyer's TDS: s. 206AA (1961); s. 397(2) (2025) | 5% | [TDSMAN, s. 397(2)](https://blog.tdsman.com/2026/12/higher-rate-of-tds-for-non-furnishing-of-pan-section-3972-206aa-206cc/) (22 Dec 2026) |
| No valid PAN, s. 206C(1H) TCS: s. 206CC | 1% | same (22 Dec 2026) |
| Forms: 26Q / 16A up to March 2026; 140 / 131 from April 2026; TCS 27EQ / 27D | by entry date | [BCAS comparison](https://bcasonline.org/wp-content/uploads/2026/04/Convergence-Divergence-Provisions-Procedures-of-TDS-and-TCS-Changes-in-Income-Tax-Act-2025-vs-Income-Tax-Act-1961.pdf) (22 Dec 2026) |
| Invoice counted without GST shown separately; advance counted whole (CBDT Circular 13/2021, 1961 Act) | — | [TaxGuru summary](https://taxguru.in/income-tax/summary-cbdt-circular-no-13-2021-section-194q.html) (29 Dec 2026). **Not confirmed for the 2025 Act: check current rules** |
| 206C(1H): full receipt counted, GST included (CBDT Circular 17/2020) | — | [Mondaq](https://www.mondaq.com/india/tax-authorities/1616972/tcs-on-sale-of-goods-overview-and-faqs) (29 Dec 2026) |
| Higher rate for non-filers, ss. 206AB / 206CCA: omitted from 1 April 2025 (Finance Act 2025). Not applied; every verdict dated before 1 April 2025 is marked "not checked" for it | — | [TaxGuru, Finance Bill 2025 memorandum](https://taxguru.in/income-tax/budget-2025-removal-higher-tds-tcs-non-filers-april-2025.html) (29 Dec 2026) |
| Interest for tax not deducted, quoted in a warning and not computed: s. 398 (2025), 201(1A) before | 1% a month or part | [aubsp.com s. 398](https://www.aubsp.com/income-tax-act-2025-section-398) (22 Dec 2026) |

Rounding is the tool's own choice: tax is rounded to the paisa, half up, on each entry, and never to the rupee. If the threshold is crossed by so little that the tax rounds to nil, the tool says so.

## Install and run

You need Go 1.25 or later. The tool uses the standard library only.

```sh
go run . -addr 127.0.0.1:8080 -data ./194q-vs-206c-1h-buyer-seller-data.json
# or
go build && ./194q-vs-206c-1h-buyer-seller
```

Open http://127.0.0.1:8080. Tests: `gofmt -l . && go vet ./... && go test ./...`.

The data file is written with owner-only permissions (0600). It holds party names, invoice numbers and amounts, but no PAN numbers: the tool asks only whether a valid PAN was given. Anyone who can log in as your user account, or who can read your backups, can read it. Writes are atomic. An empty, cut-off or damaged file is refused at start-up and never opened as an empty ledger. The tool makes no outbound network connection.

## Scope and accuracy: what it does not do

- It does not work out interest, the late-statement fee (s. 427) or deposit due dates.
- It does not handle purchase returns, discounts or debit notes. Correct the invoice entry, and check the treatment with your adviser.
- It does not verify a PAN with the department. Each entry says whether a valid, operative PAN was given.
- It does not apply the old non-filer higher rate (ss. 206AB / 206CCA) to past years; each verdict dated before 1 April 2025 says so. It does not cover non-resident sellers, e-commerce operators, or goods taxed under other TDS/TCS heads; those are flagged as outside, and no tax is worked out on them. It assumes your own business is resident in India.
- Years before 2022-23 are refused as outside its rule table.
- Dates after 31 March 2027 are worked out with these rules but stamped as not checked, because a Finance Act may change them.
- It prepares no return, certificate or challan.
- It is a working aid, not tax advice, and it does not make anyone compliant.

Related Open MSME tools: [TDS section & rate picker](https://sreenivas-sadhu-prabhakara.github.io/tds-section-rate-picker-pan-206ab/) for other kinds of payment, and [Quarterly tax set-aside](https://sreenivas-sadhu-prabhakara.github.io/quarterly-tax-set-aside-tax-jar/).

## Licence

MIT. See [LICENSE](LICENSE).
