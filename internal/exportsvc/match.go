package exportsvc

import (
	"fmt"
	"sort"
	"strings"
)

// This file answers "where does each invoice stand?" — the part of the job a
// spreadsheet of invoices and a spreadsheet of bank credits cannot do, because
// the answer depends on which credit settled which invoice and on two
// deadlines that run from the invoice date at different lengths.

// Stage is where one invoice stands on the day being asked about.
type Stage string

const (
	// StageRealised: the whole invoice has been received.
	StageRealised Stage = "realised"
	// StageOpen: money outstanding, both deadlines comfortably ahead.
	StageOpen Stage = "open"
	// StageWatch: inside the first warning window before the earlier deadline.
	StageWatch Stage = "watch"
	// StageDueSoon: inside the final warning window.
	StageDueSoon Stage = "due-soon"
	// StageFEMAOverdue: past the realisation period the AD bank works to, but
	// still inside the rule 96A period.
	StageFEMAOverdue Stage = "fema-overdue"
	// StageRule96AOverdue: past the rule 96A period. Integrated tax with
	// interest falls due on the unrealised part.
	StageRule96AOverdue Stage = "rule96a-overdue"
	// StageNotExport: a condition of section 2(6) was answered no, so
	// zero-rating does not apply at all and the realisation clock is beside
	// the point.
	StageNotExport Stage = "not-export"
)

// Rank orders the stages worst first, which is the order the board shows.
func (s Stage) Rank() int {
	switch s {
	case StageNotExport:
		return 0
	case StageRule96AOverdue:
		return 1
	case StageFEMAOverdue:
		return 2
	case StageDueSoon:
		return 3
	case StageWatch:
		return 4
	case StageOpen:
		return 5
	default:
		return 6
	}
}

// Label is the stage in words.
func (s Stage) Label() string {
	switch s {
	case StageRealised:
		return "Realised"
	case StageOpen:
		return "Open"
	case StageWatch:
		return "Chase"
	case StageDueSoon:
		return "Due very soon"
	case StageFEMAOverdue:
		return "Past the FEMA period"
	case StageRule96AOverdue:
		return "Past the rule 96A period"
	case StageNotExport:
		return "Not an export of service"
	default:
		return string(s)
	}
}

// Cover is whether an invoice was covered by a Letter of Undertaking on the
// day it was raised.
type Cover struct {
	Status        string        `json:"status"` // covered | filed-after | missing | with-tax
	FinancialYear FinancialYear `json:"financialYear"`
	ARN           string        `json:"arn"`
	FiledOn       Date          `json:"filedOn"`
	Note          string        `json:"note"`
}

// Covered reports whether the invoice could lawfully be raised without tax.
func (c Cover) Covered() bool { return c.Status == "covered" || c.Status == "with-tax" }

// CoverFor works out the LUT position of one invoice.
//
// Two things decide it. Notification No. 37/2017 – Central Tax makes an LUT
// valid for the financial year in which it is tendered, so the year of the
// invoice date is the year whose LUT matters. Rule 96A wants the undertaking
// furnished before the export, so an LUT furnished after the invoice was
// raised does not cover that invoice however early in the year it was.
func (r *Register) CoverFor(inv Invoice) Cover {
	fy := FinancialYearOf(inv.Date)
	if inv.Route == RouteIGST {
		return Cover{
			Status:        "with-tax",
			FinancialYear: fy,
			Note:          "Exported on payment of integrated tax, so no Letter of Undertaking is needed for it. The refund claimed is of the tax paid.",
		}
	}
	lut, ok := r.FindLUT(fy)
	if !ok {
		return Cover{
			Status:        "missing",
			FinancialYear: fy,
			Note:          fmt.Sprintf("No Letter of Undertaking is recorded for %s. An export invoice raised without tax and without an LUT or bond in force is the position rule 96A does not allow — check whether one was in fact furnished, and record it.", fy),
		}
	}
	if lut.FiledOn.After(inv.Date) {
		return Cover{
			Status:        "filed-after",
			FinancialYear: fy,
			ARN:           lut.ARN,
			FiledOn:       lut.FiledOn,
			Note:          fmt.Sprintf("The %s Letter of Undertaking was furnished on %s, after this invoice was raised on %s. Rule 96A wants the undertaking furnished before the export.", fy, lut.FiledOn, inv.Date),
		}
	}
	return Cover{
		Status:        "covered",
		FinancialYear: fy,
		ARN:           lut.ARN,
		FiledOn:       lut.FiledOn,
		Note:          fmt.Sprintf("Covered by the %s Letter of Undertaking, furnished on %s.", fy, lut.FiledOn),
	}
}

// Receipt is one remittance as it appears against an invoice.
type Receipt struct {
	Ref         string `json:"ref"`
	Date        Date   `json:"date"`
	Remitter    string `json:"remitter"`
	Applied     Money  `json:"applied"`
	PurposeCode string `json:"purposeCode"`
	BRCNumber   string `json:"brcNumber"`
	BRCDate     Date   `json:"brcDate"`
}

// Exposure is what an unrealised invoice would cost if rule 96A bites: the
// integrated tax on the part that has not been received, with interest from
// the day it fell due.
//
// The apportionment — tax on the unrealised fraction of the rupee value — is
// this tool's own convention and is labelled as one. Rule 96A says the tax is
// payable where the payment is not received; it does not spell out the
// arithmetic for a part payment. Ask your adviser before paying on this basis.
type Exposure struct {
	// UnrealisedINRPaise is the rupee value of the part not received.
	UnrealisedINRPaise int64  `json:"unrealisedInrPaise"`
	UnrealisedINRText  string `json:"unrealisedInrText"`
	Rate               Rate   `json:"rate"`
	TaxPaise           int64  `json:"taxPaise"`
	TaxText            string `json:"taxText"`
	InterestRate       Rate   `json:"interestRate"`
	InterestDays       int    `json:"interestDays"`
	InterestPaise      int64  `json:"interestPaise"`
	InterestText       string `json:"interestText"`
	TotalPaise         int64  `json:"totalPaise"`
	TotalText          string `json:"totalText"`
	PayBy              Date   `json:"payBy"`
	Note               string `json:"note"`
}

// Realisation is one invoice as at a date.
type Realisation struct {
	Invoice       string `json:"invoice"`
	Date          Date   `json:"date"`
	Client        string `json:"client"`
	ClientCountry string `json:"clientCountry"`
	Route         Route  `json:"route"`
	RouteLabel    string `json:"routeLabel"`
	Currency      string `json:"currency"`
	Expected      Money  `json:"expected"`
	Realised      Money  `json:"realised"`
	Outstanding   Money  `json:"outstanding"`
	// RealisedPercent is rounded down, so 99 means "not quite all of it".
	RealisedPercent int    `json:"realisedPercent"`
	INRPaise        int64  `json:"inrPaise"`
	INRText         string `json:"inrText"`

	Rule96ADue   Date   `json:"rule96ADue"`
	Rule96APayBy Date   `json:"rule96APayBy"`
	Rule96ABasis string `json:"rule96ABasis"`
	FEMADue      Date   `json:"femaDue"`
	FEMABasis    string `json:"femaBasis"`
	// FEMAShorter is the date the shorter period would give, set only while
	// nobody has confirmed which period applies: see params.go.
	FEMAShorter Date `json:"femaShorter"`
	// EarliestDue is whichever of the two comes first, and DaysToEarliest is
	// the countdown shown on the board. Negative means it has gone by.
	EarliestDue    Date `json:"earliestDue"`
	DaysToEarliest int  `json:"daysToEarliest"`

	Stage       Stage       `json:"stage"`
	StageLabel  string      `json:"stageLabel"`
	NextAction  string      `json:"nextAction"`
	Cover       Cover       `json:"cover"`
	Eligibility Eligibility `json:"eligibility"`
	Receipts    []Receipt   `json:"receipts"`
	Exposure    *Exposure   `json:"exposure"`
	Flags       []string    `json:"flags"`
}

// Realise works out where one invoice stands on a date.
func (r *Register) Realise(inv Invoice, asOf Date) Realisation {
	s := r.Settings
	realised := r.AllocatedToInvoice(inv.Number)
	out := Realisation{
		Invoice:       inv.Number,
		Date:          inv.Date,
		Client:        inv.Client,
		ClientCountry: inv.ClientCountry,
		Route:         inv.Route,
		RouteLabel:    inv.Route.Label(),
		Currency:      inv.Currency,
		Expected:      NewMoney(inv.Currency, inv.ForeignMinor),
		Realised:      NewMoney(inv.Currency, realised),
		Outstanding:   NewMoney(inv.Currency, inv.ForeignMinor-realised),
		INRPaise:      inv.INRPaise,
		INRText:       "INR " + FormatMinor(inv.INRPaise),
		Cover:         r.CoverFor(inv),
		Eligibility:   Assess(inv.Conditions, inv.Date),
		Receipts:      []Receipt{},
		Flags:         []string{},
	}
	if inv.ForeignMinor > 0 {
		out.RealisedPercent = int(realised * 100 / inv.ForeignMinor)
	}

	for _, a := range r.AllocationsForInvoice(inv.Number) {
		rem, ok := r.FindRemittance(a.Remittance)
		if !ok {
			continue
		}
		out.Receipts = append(out.Receipts, Receipt{
			Ref:         rem.Ref,
			Date:        rem.Date,
			Remitter:    rem.Remitter,
			Applied:     NewMoney(rem.Currency, a.Minor),
			PurposeCode: rem.PurposeCode,
			BRCNumber:   rem.BRCNumber,
			BRCDate:     rem.BRCDate,
		})
	}

	// The two clocks. Both run from the invoice date. FEMA comes first, because
	// for an invoice from 10 July 2024 rule 96A follows it when it is later. A
	// further period the Commissioner allowed replaces the rule 96A date.
	months96A := inv.Rule96AMonths
	if months96A == 0 {
		months96A = s.Rule96AMonths
	}
	out.FEMADue, out.FEMABasis, out.FEMAShorter = femaDue(inv, s)
	out.Rule96ADue = AddMonths(inv.Date, months96A)
	out.Rule96ABasis = fmt.Sprintf("invoice date plus %d months (rule 96A(1)(b) — check current rules)", months96A)
	if !inv.ExtendedTo.Zero() {
		out.Rule96ADue = inv.ExtendedTo
		out.Rule96ABasis = fmt.Sprintf("a further period allowed, to %s, in place of the %d months", inv.ExtendedTo, months96A)
	}
	own96A := out.Rule96ADue
	follow := out.FEMADue
	if s.FEMAMonths > 0 && inv.FEMAMonths == 0 && inv.FEMAExtendedTo.Zero() {
		// One figure saved for every invoice is not a period allowed for this
		// one, so it carries rule 96A no further than the dated table does.
		dated := s
		dated.FEMAMonths = 0
		if table, _, _ := femaDue(inv, dated); table.Before(follow) {
			follow = table
		}
	}
	if !inv.Date.Before(Rule96AFollowsFEMAFrom) && follow.After(out.Rule96ADue) {
		out.Rule96ADue = follow
		out.Rule96ABasis = fmt.Sprintf("the FEMA date, because it is later than the %d months or further period on this invoice (rule 96A(1)(b) since 10 July 2024 — check current rules)", months96A)
	}
	out.Rule96APayBy = AddDays(out.Rule96ADue, s.Rule96AGraceDays)

	out.EarliestDue = out.Rule96ADue
	if out.FEMADue.Before(out.EarliestDue) {
		out.EarliestDue = out.FEMADue
	}
	out.DaysToEarliest = DaysBetween(asOf, out.EarliestDue)

	outstanding := inv.ForeignMinor - realised
	switch {
	case out.Eligibility.Verdict == "not-export":
		out.Stage = StageNotExport
		out.NextAction = "Get this one looked at. On the answers recorded it is not an export of service, so it is an ordinary taxable supply and the tax on it is yours whether or not the client was charged it."
	case outstanding <= 0:
		out.Stage = StageRealised
		out.NextAction = "Received in full. Keep the bank's advice, or the certificate where one was issued, with the invoice."
	case asOf.After(out.Rule96ADue):
		out.Stage = StageRule96AOverdue
		out.NextAction = fmt.Sprintf("Past the rule 96A period. Integrated tax on the unrealised part, with interest, was to be paid by %s. Ask your adviser, and ask whether a further period can still be sought from the Commissioner. If your bank has extended the FEMA date, record it on the invoice.", out.Rule96APayBy)
	case asOf.After(out.FEMADue):
		out.Stage = StageFEMAOverdue
		out.NextAction = "Past the realisation period your AD bank works to, with the rule 96A period still running. Talk to the bank about an extension, and chase the client."
	case !out.FEMAShorter.Zero() && asOf.After(own96A):
		out.Stage = StageDueSoon
		out.NextAction = fmt.Sprintf("Ask your bank today which FEMA period applies to this invoice, and enter it there. If it says nine months, the rule 96A period ended on %s, with integrated tax and interest payable by %s.", own96A, AddDays(own96A, s.Rule96AGraceDays))
	case out.DaysToEarliest <= s.UrgentDays:
		out.Stage = StageDueSoon
		out.NextAction = "Chase the client now, and ask the bank what it needs if the money is going to be late."
	case !out.FEMAShorter.Zero() && DaysBetween(asOf, out.FEMAShorter) <= s.WatchDays:
		out.Stage = StageWatch
		out.NextAction = fmt.Sprintf("Ask your bank which FEMA period applies to this invoice, and chase the client meanwhile. On the shorter reading the date is %s.", out.FEMAShorter)
	case out.DaysToEarliest <= s.WatchDays:
		out.Stage = StageWatch
		out.NextAction = "Chase the client."
	default:
		out.Stage = StageOpen
		out.NextAction = "Nothing to do yet."
		if !out.FEMAShorter.Zero() {
			out.NextAction = "Ask your bank which FEMA period applies to this invoice, and enter it there."
		}
	}
	out.StageLabel = out.Stage.Label()

	// Price the exposure for anything unrealised and past the rule 96A date.
	if outstanding > 0 && asOf.After(out.Rule96ADue) {
		out.Exposure = r.exposure(inv, outstanding, asOf, out.Rule96APayBy)
	}

	// Flags are the things worth saying whatever the stage is.
	if !out.Cover.Covered() {
		out.Flags = append(out.Flags, out.Cover.Note)
	}
	if outstanding > 0 && !out.FEMAShorter.Zero() {
		out.Flags = append(out.Flags, fmt.Sprintf("FEMA date not confirmed. The Reserve Bank allowed fifteen months from 14 November 2025 and went back to nine on 5 June 2026, without saying what an invoice in between keeps. This tool shows %s. If your bank says nine months, the FEMA date is %s and the rule 96A date is %s. Enter the period the bank confirms on the invoice.",
			out.FEMADue, out.FEMAShorter, own96A))
	}
	out.Flags = append(out.Flags, intermediaryNotes(inv.Conditions, inv.Date)...)
	if out.Eligibility.Verdict == "unanswered" {
		out.Flags = append(out.Flags, fmt.Sprintf("%d of the section 2(6) questions have not been answered for this invoice.", len(out.Eligibility.Unanswered)))
	}
	if inv.INRPaise == 0 {
		out.Flags = append(out.Flags, "No rupee value is recorded, so this invoice contributes nothing to the GSTR-1 and GSTR-3B worksheet.")
	}
	if realised > 0 && realised < inv.ForeignMinor {
		out.Flags = append(out.Flags, fmt.Sprintf("Part paid: %s %s of %s.", inv.Currency, FormatMinor(realised), FormatMinor(inv.ForeignMinor)))
	}
	if outstanding <= 0 {
		missing := true
		for _, rec := range out.Receipts {
			if rec.BRCNumber != "" {
				missing = false
				break
			}
		}
		if missing {
			out.Flags = append(out.Flags, "Fully received, but no certificate reference is recorded against any of the receipts. Condition (iv) of section 2(6) is proved by the bank's document, so keep the FIRC or advice reference here.")
		}
	}
	return out
}

// femaDue works out the FEMA date of one invoice, what it rests on, and the
// shorter date where the period is not settled. The bank's own extension wins,
// then a period on the invoice, then one in the settings, then the table.
func femaDue(inv Invoice, s Settings) (due Date, basis string, shorter Date) {
	if !inv.FEMAExtendedTo.Zero() {
		return inv.FEMAExtendedTo, fmt.Sprintf("extended by your bank to %s", inv.FEMAExtendedTo), Date{}
	}
	if inv.FEMAMonths > 0 {
		return AddMonths(inv.Date, inv.FEMAMonths), fmt.Sprintf("invoice date plus %d months, the FEMA period entered on this invoice", inv.FEMAMonths), Date{}
	}
	if s.FEMAMonths > 0 {
		return AddMonths(inv.Date, s.FEMAMonths), fmt.Sprintf("invoice date plus %d months, the FEMA period in your settings — check current rules with your AD bank", s.FEMAMonths), Date{}
	}
	p := FEMAPeriodOn(inv.Date)
	months, basis := p.Months, p.Basis
	if p.INRMonths != p.Months {
		if inv.Currency == "INR" {
			months, basis = p.INRMonths, basis+", invoiced in rupees"
		} else {
			basis += fmt.Sprintf("; if it is settled in rupees the period is %d months, so enter that on the invoice", p.INRMonths)
		}
	}
	if p.UnconfirmedMonths > 0 {
		shorter = AddMonths(inv.Date, p.UnconfirmedMonths)
	}
	return AddMonths(inv.Date, months), fmt.Sprintf("invoice date plus %d months (%s — check current rules)", months, basis), shorter
}

func (r *Register) exposure(inv Invoice, outstanding int64, asOf, payBy Date) *Exposure {
	s := r.Settings
	// Apportion the rupee value by the unrealised share of the invoice.
	unrealisedINR := mulDiv(inv.INRPaise, outstanding, inv.ForeignMinor)
	rate := inv.IGSTRate
	tax := rate.Apply(unrealisedINR)
	days := DaysBetween(payBy, asOf)
	if days < 0 {
		days = 0
	}
	interest := s.InterestRate.ApplyFor(tax, days, s.DaysInYear)
	e := &Exposure{
		UnrealisedINRPaise: unrealisedINR,
		UnrealisedINRText:  "INR " + FormatMinor(unrealisedINR),
		Rate:               rate,
		TaxPaise:           tax,
		TaxText:            "INR " + FormatMinor(tax),
		InterestRate:       s.InterestRate,
		InterestDays:       days,
		InterestPaise:      interest,
		InterestText:       "INR " + FormatMinor(interest),
		TotalPaise:         tax + interest,
		TotalText:          "INR " + FormatMinor(tax+interest),
		PayBy:              payBy,
		Note: fmt.Sprintf("Integrated tax at %s on the unrealised %s, with interest at %s a year for %d days past %s. The apportionment by unrealised share is this tool's convention, not a rule; the interest rate is the section 50(1) rate as notified — check current rules. This is an indication of the exposure, not a computation of your liability.",
			rate, "INR "+FormatMinor(unrealisedINR), s.InterestRate, days, payBy),
	}
	if rate == 0 {
		e.Note = "No IGST rate is recorded against this invoice, so the tax cannot be worked out. Set the rate that applies to your service on the invoice. " + e.Note
	}
	return e
}

// Board is every invoice as at a date, worst first.
func (r *Register) Board(asOf Date) []Realisation {
	out := make([]Realisation, 0, len(r.Invoices))
	for _, inv := range r.Invoices {
		out = append(out, r.Realise(inv, asOf))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Stage.Rank() != out[j].Stage.Rank() {
			return out[i].Stage.Rank() < out[j].Stage.Rank()
		}
		if out[i].DaysToEarliest != out[j].DaysToEarliest {
			return out[i].DaysToEarliest < out[j].DaysToEarliest
		}
		return out[i].Date.Before(out[j].Date)
	})
	return out
}

// CurrencyTotals is the exposure in one currency. Currencies are never added
// together, so the board reports one of these per currency.
type CurrencyTotals struct {
	Currency    string `json:"currency"`
	Invoices    int    `json:"invoices"`
	Expected    Money  `json:"expected"`
	Realised    Money  `json:"realised"`
	Outstanding Money  `json:"outstanding"`
	// Overdue is the outstanding part of invoices past either deadline.
	Overdue Money `json:"overdue"`
	// Unmapped is money that arrived and has not been put against an invoice.
	Unmapped Money `json:"unmapped"`
}

// Totals summarises the board per currency, plus the receipts not yet mapped.
func (r *Register) Totals(asOf Date) []CurrencyTotals {
	byCurrency := map[string]*CurrencyTotals{}
	get := func(code string) *CurrencyTotals {
		if t, ok := byCurrency[code]; ok {
			return t
		}
		t := &CurrencyTotals{
			Currency:    code,
			Expected:    NewMoney(code, 0),
			Realised:    NewMoney(code, 0),
			Outstanding: NewMoney(code, 0),
			Overdue:     NewMoney(code, 0),
			Unmapped:    NewMoney(code, 0),
		}
		byCurrency[code] = t
		return t
	}

	for _, row := range r.Board(asOf) {
		t := get(row.Currency)
		t.Invoices++
		t.Expected.Minor += row.Expected.Minor
		t.Realised.Minor += row.Realised.Minor
		t.Outstanding.Minor += row.Outstanding.Minor
		if row.Stage == StageRule96AOverdue || row.Stage == StageFEMAOverdue {
			t.Overdue.Minor += row.Outstanding.Minor
		}
	}
	for _, rem := range r.Remittances {
		free := rem.Allocatable() - r.AllocatedFromRemittance(rem.Ref)
		if free > 0 {
			get(rem.Currency).Unmapped.Minor += free
		}
	}

	out := make([]CurrencyTotals, 0, len(byCurrency))
	for _, t := range byCurrency {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

// StageCounts is how many invoices sit at each stage, for the summary line.
type StageCounts struct {
	Realised       int `json:"realised"`
	Open           int `json:"open"`
	Watch          int `json:"watch"`
	DueSoon        int `json:"dueSoon"`
	FEMAOverdue    int `json:"femaOverdue"`
	Rule96AOverdue int `json:"rule96AOverdue"`
	NotExport      int `json:"notExport"`
	// NoCover counts invoices raised without tax that no LUT covers, whatever
	// stage they are at. It is the number that costs the most to find late.
	NoCover int `json:"noCover"`
	Total   int `json:"total"`
}

// Count summarises a board.
func Count(rows []Realisation) StageCounts {
	var c StageCounts
	for _, row := range rows {
		c.Total++
		switch row.Stage {
		case StageRealised:
			c.Realised++
		case StageOpen:
			c.Open++
		case StageWatch:
			c.Watch++
		case StageDueSoon:
			c.DueSoon++
		case StageFEMAOverdue:
			c.FEMAOverdue++
		case StageRule96AOverdue:
			c.Rule96AOverdue++
		case StageNotExport:
			c.NotExport++
		}
		if !row.Cover.Covered() {
			c.NoCover++
		}
	}
	return c
}

// ---------- suggesting a mapping ----------

// SuggestionLine is one invoice a receipt could be put against.
type SuggestionLine struct {
	Invoice     string `json:"invoice"`
	Date        Date   `json:"date"`
	Client      string `json:"client"`
	Outstanding Money  `json:"outstanding"`
	Propose     Money  `json:"propose"`
	EarliestDue Date   `json:"earliestDue"`
	Reason      string `json:"reason"`
}

// Suggestion is a proposed spread of one receipt across invoices. The tool
// proposes; nothing is saved until the owner says so. A bank credit is
// evidence of what arrived, not of what it was for, and only the exporter
// knows which invoice a client meant to settle.
type Suggestion struct {
	Remittance  string           `json:"remittance"`
	Currency    string           `json:"currency"`
	Received    Money            `json:"received"`
	AlreadyUsed Money            `json:"alreadyUsed"`
	Available   Money            `json:"available"`
	Lines       []SuggestionLine `json:"lines"`
	Unassigned  Money            `json:"unassigned"`
	Note        string           `json:"note"`
}

// Suggest proposes how to spread one receipt: invoices of a client whose name
// looks like the remitter first, then whichever deadline falls earliest, then
// the oldest invoice. Only invoices in the receipt's own currency with
// something outstanding are offered.
func (r *Register) Suggest(ref string, asOf Date) (Suggestion, error) {
	rem, ok := r.FindRemittance(ref)
	if !ok {
		return Suggestion{}, fmt.Errorf("there is no receipt %s on the register", ref)
	}
	used := r.AllocatedFromRemittance(rem.Ref)
	available := rem.Allocatable() - used
	out := Suggestion{
		Remittance:  rem.Ref,
		Currency:    rem.Currency,
		Received:    NewMoney(rem.Currency, rem.Allocatable()),
		AlreadyUsed: NewMoney(rem.Currency, used),
		Available:   NewMoney(rem.Currency, available),
		Lines:       []SuggestionLine{},
		Unassigned:  NewMoney(rem.Currency, available),
	}
	if available <= 0 {
		out.Note = "Every bit of this receipt is already mapped."
		return out, nil
	}

	type candidate struct {
		row         Realisation
		outstanding int64
		matches     bool
	}
	candidates := []candidate{}
	for _, inv := range r.Invoices {
		if inv.Currency != rem.Currency {
			continue
		}
		row := r.Realise(inv, asOf)
		if row.Outstanding.Minor <= 0 {
			continue
		}
		candidates = append(candidates, candidate{
			row:         row,
			outstanding: row.Outstanding.Minor,
			matches:     SameParty(inv.Client, rem.Remitter),
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].matches != candidates[j].matches {
			return candidates[i].matches
		}
		if !candidates[i].row.EarliestDue.Equal(candidates[j].row.EarliestDue) {
			return candidates[i].row.EarliestDue.Before(candidates[j].row.EarliestDue)
		}
		return candidates[i].row.Date.Before(candidates[j].row.Date)
	})

	left := available
	for _, c := range candidates {
		if left <= 0 {
			break
		}
		take := c.outstanding
		if take > left {
			take = left
		}
		reason := "earliest deadline first"
		if c.matches {
			reason = "the remitter looks like this client, earliest deadline first"
		}
		if take < c.outstanding {
			reason += "; part payment, the rest of the invoice stays outstanding"
		}
		out.Lines = append(out.Lines, SuggestionLine{
			Invoice:     c.row.Invoice,
			Date:        c.row.Date,
			Client:      c.row.Client,
			Outstanding: NewMoney(rem.Currency, c.outstanding),
			Propose:     NewMoney(rem.Currency, take),
			EarliestDue: c.row.EarliestDue,
			Reason:      reason,
		})
		left -= take
	}
	out.Unassigned = NewMoney(rem.Currency, left)

	switch {
	case len(out.Lines) == 0:
		out.Note = fmt.Sprintf("Nothing outstanding in %s to put this against. Either the invoice has not been entered yet, or it was raised in another currency — in which case record the receipt in the currency the invoice was raised in rather than letting the tool convert, because it will not.", rem.Currency)
	case left > 0:
		out.Note = fmt.Sprintf("%s %s of this receipt is more than every outstanding %s invoice on the register. Check whether an invoice is missing, or whether this is an advance against work not yet billed.", rem.Currency, FormatMinor(left), rem.Currency)
	default:
		out.Note = "A proposal only — check it against the client's remittance advice before saving it. The bank's credit says what arrived, not what it was for."
	}
	return out, nil
}

// Apply saves a suggestion's lines as allocations. It is all or nothing: the
// register validates every line and the first failure stops the lot, so a
// half-applied mapping cannot happen.
func (r *Register) Apply(s Suggestion) error {
	for _, line := range s.Lines {
		if line.Propose.Minor <= 0 {
			continue
		}
		if err := r.Allocate(Allocation{
			Remittance: s.Remittance,
			Invoice:    line.Invoice,
			Minor:      line.Propose.Minor,
			Notes:      "suggested: " + line.Reason,
		}); err != nil {
			return err
		}
	}
	return nil
}

// SameParty reports whether a client name and a remitter name look like the
// same party. A remittance advice rarely carries the client's name exactly as
// the invoice does — "ACME SOFTWARE INC" against "Acme Software, Inc." —
// so the comparison strips punctuation, case and the company-form words, and
// then asks whether one side contains the other.
//
// It only ever orders a suggestion. Nothing is saved on the strength of it.
func SameParty(a, b string) bool {
	x, y := partyKey(a), partyKey(b)
	if x == "" || y == "" {
		return false
	}
	if strings.Contains(x, y) || strings.Contains(y, x) {
		return true
	}
	// Otherwise, a shared word of four letters or more. "Acme Software" and
	// "Acme Holdings" share "acme", which is enough to put the invoice near
	// the top of a list a human then reads.
	for _, word := range strings.Fields(x) {
		if len(word) < 4 {
			continue
		}
		for _, other := range strings.Fields(y) {
			if word == other {
				return true
			}
		}
	}
	return false
}

// companyForms are the words that say nothing about which company this is.
var companyForms = map[string]bool{
	"inc": true, "incorporated": true, "ltd": true, "limited": true, "llc": true,
	"llp": true, "plc": true, "gmbh": true, "ag": true, "bv": true, "nv": true,
	"sa": true, "sarl": true, "srl": true, "spa": true, "ab": true, "as": true,
	"oy": true, "pte": true, "pty": true, "pvt": true, "private": true,
	"co": true, "company": true, "corp": true, "corporation": true, "group": true,
	"holdings": true, "the": true, "and": true,
}

func partyKey(s string) string {
	lowered := strings.ToLower(s)
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		default:
			return ' '
		}
	}, lowered)
	words := []string{}
	for _, w := range strings.Fields(cleaned) {
		if companyForms[w] {
			continue
		}
		words = append(words, w)
	}
	return strings.Join(words, " ")
}

// UnmappedReceipt is a receipt with money left to put against an invoice.
type UnmappedReceipt struct {
	Ref       string `json:"ref"`
	Date      Date   `json:"date"`
	Remitter  string `json:"remitter"`
	Received  Money  `json:"received"`
	Available Money  `json:"available"`
	DaysHeld  int    `json:"daysHeld"`
}

// Unmapped lists every receipt with something left on it, oldest first. These
// are the rows that make a reconciliation disagree with the bank.
func (r *Register) Unmapped(asOf Date) []UnmappedReceipt {
	out := []UnmappedReceipt{}
	for _, rem := range r.Remittances {
		free := rem.Allocatable() - r.AllocatedFromRemittance(rem.Ref)
		if free <= 0 {
			continue
		}
		out = append(out, UnmappedReceipt{
			Ref:       rem.Ref,
			Date:      rem.Date,
			Remitter:  rem.Remitter,
			Received:  NewMoney(rem.Currency, rem.Allocatable()),
			Available: NewMoney(rem.Currency, free),
			DaysHeld:  DaysBetween(rem.Date, asOf),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}
