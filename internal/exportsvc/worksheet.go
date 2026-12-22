package exportsvc

import (
	"fmt"
	"sort"
)

// The worksheet is what goes into the return, and the checks that should
// happen before it does.
//
// A zero-rated export of service is reported twice: invoice by invoice in
// Table 6A of FORM GSTR-1, and in total in Table 3.1(b) of FORM GSTR-3B. The
// two have to agree, and both have to agree with the invoices actually raised.
// This file builds both from the same rows so they cannot drift, and puts the
// warnings next to the figures rather than in a separate report nobody opens.
//
// It is a worksheet, not a return. The tool files nothing and connects to no
// portal. Check the current format of both tables before you key anything in:
// the tables are renumbered and re-cut from time to time.

// WorksheetRow is one invoice as it would be keyed into Table 6A.
type WorksheetRow struct {
	Invoice  string `json:"invoice"`
	Date     Date   `json:"date"`
	Client   string `json:"client"`
	Currency string `json:"currency"`
	// ForeignValue is shown for the owner's own check against the invoice; it
	// is not a figure the return asks for.
	ForeignValue Money `json:"foreignValue"`
	// TaxableINRPaise is the figure Table 6A wants: the value of the supply in
	// rupees.
	TaxableINRPaise int64  `json:"taxableInrPaise"`
	TaxableINRText  string `json:"taxableInrText"`
	Route           Route  `json:"route"`
	// RouteCode is how the offline utility labels the two routes — WPAY for an
	// export on payment of integrated tax, WOPAY for one without. Check the
	// current format of the utility before relying on the label.
	RouteCode  string `json:"routeCode"`
	IGSTRate   Rate   `json:"igstRate"`
	IGSTPaise  int64  `json:"igstPaise"`
	IGSTText   string `json:"igstText"`
	Realised   Money  `json:"realised"`
	StageLabel string `json:"stageLabel"`
	// Include says whether the row belongs in Table 6A at all. An invoice the
	// section 2(6) test says is not an export does not.
	Include  bool     `json:"include"`
	Warnings []string `json:"warnings"`
}

// TableTotals is the total of a table, so GSTR-1 Table 6A and GSTR-3B Table
// 3.1(b) can be read off the same rows.
type TableTotals struct {
	Invoices        int    `json:"invoices"`
	TaxableINRPaise int64  `json:"taxableInrPaise"`
	TaxableINRText  string `json:"taxableInrText"`
	IGSTPaise       int64  `json:"igstPaise"`
	IGSTText        string `json:"igstText"`
}

func (t *TableTotals) add(taxable, igst int64) {
	t.Invoices++
	t.TaxableINRPaise += taxable
	t.IGSTPaise += igst
}

func (t *TableTotals) finish() {
	t.TaxableINRText = "INR " + FormatMinor(t.TaxableINRPaise)
	t.IGSTText = "INR " + FormatMinor(t.IGSTPaise)
}

// Worksheet is one return period.
type Worksheet struct {
	Period      ReturnPeriod   `json:"period"`
	PeriodLabel string         `json:"periodLabel"`
	Rows        []WorksheetRow `json:"rows"`
	// Table6A is the export invoices, split by route because the two are
	// reported as different kinds of supply.
	Table6A        TableTotals `json:"table6A"`
	Table6AWithout TableTotals `json:"table6AWithout"`
	Table6AWith    TableTotals `json:"table6AWith"`
	// Table31B is the zero-rated line of GSTR-3B for the same period.
	Table31B TableTotals `json:"table31B"`
	// Excluded is the invoices in the period that this tool would not put in
	// Table 6A, with the reason.
	Excluded    []WorksheetRow `json:"excluded"`
	ExcludedINR int64          `json:"excludedInrPaise"`
	Warnings    []string       `json:"warnings"`
	Notes       []string       `json:"notes"`
}

// Worksheet builds the worksheet for one return period.
func (r *Register) Worksheet(period ReturnPeriod, asOf Date) Worksheet {
	out := Worksheet{
		Period:      period,
		PeriodLabel: period.Label(),
		Rows:        []WorksheetRow{},
		Excluded:    []WorksheetRow{},
		Warnings:    []string{},
		Notes: []string{
			"FORM GSTR-1, Table 6A — exports. A service export has no shipping bill and no port code; the columns that ask for them do not apply to it. Check the current format of the table and of the offline utility.",
			"FORM GSTR-3B, Table 3.1(b) — outward taxable supplies, zero rated. The total below should agree with what you key there for these invoices.",
			"The rupee value of each invoice is the one you typed in from the invoice as raised. CGST Rules, 2017, rule 34(2) puts the rate of exchange for a service at the rate under generally accepted accounting principles on the date of the time of supply, which is a question for your books; this tool holds no exchange rate and converts nothing.",
		},
	}

	var noCover, notExport, unanswered, noValue, overdue int
	for _, inv := range r.Invoices {
		if ReturnPeriodOf(inv.Date) != period {
			continue
		}
		row := r.worksheetRow(inv, asOf)
		if row.Include {
			out.Rows = append(out.Rows, row)
			out.Table6A.add(row.TaxableINRPaise, row.IGSTPaise)
			if inv.Route == RouteIGST {
				out.Table6AWith.add(row.TaxableINRPaise, row.IGSTPaise)
			} else {
				out.Table6AWithout.add(row.TaxableINRPaise, row.IGSTPaise)
			}
			out.Table31B.add(row.TaxableINRPaise, row.IGSTPaise)
		} else {
			out.Excluded = append(out.Excluded, row)
			out.ExcludedINR += row.TaxableINRPaise
		}

		realisation := r.Realise(inv, asOf)
		if inv.Route != RouteIGST && !realisation.Cover.Covered() {
			noCover++
		}
		switch realisation.Eligibility.Verdict {
		case "not-export":
			notExport++
		case "unanswered":
			unanswered++
		}
		if inv.INRPaise == 0 {
			noValue++
		}
		if realisation.Stage == StageRule96AOverdue {
			overdue++
		}
	}

	sort.SliceStable(out.Rows, func(i, j int) bool {
		if !out.Rows[i].Date.Equal(out.Rows[j].Date) {
			return out.Rows[i].Date.Before(out.Rows[j].Date)
		}
		return key(out.Rows[i].Invoice) < key(out.Rows[j].Invoice)
	})
	out.Table6A.finish()
	out.Table6AWith.finish()
	out.Table6AWithout.finish()
	out.Table31B.finish()

	if noCover > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%d invoice(s) in this period were raised without integrated tax on a day no recorded Letter of Undertaking covered. Rule 96A wants the undertaking furnished before the export: check the dates and take advice before filing.", noCover))
	}
	if notExport > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%d invoice(s) in this period fail a condition of section 2(6) on your own answers. They are not exports of service and are left out of Table 6A here — an ordinary taxable supply belongs in Table 4 or 5 at the rate that applies to it, which this tool does not compute.", notExport))
	}
	if unanswered > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%d invoice(s) in this period still have unanswered section 2(6) questions. They are included here, but the test has not actually been passed.", unanswered))
	}
	if noValue > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%d invoice(s) in this period have no rupee value recorded, so they add nothing to the totals.", noValue))
	}
	if overdue > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%d invoice(s) in this period are past the rule 96A period with money still outstanding. The tax on the unrealised part, with interest, is a separate payment and does not belong in this worksheet — see the board.", overdue))
	}
	return out
}

func (r *Register) worksheetRow(inv Invoice, asOf Date) WorksheetRow {
	realisation := r.Realise(inv, asOf)
	row := WorksheetRow{
		Invoice:         inv.Number,
		Date:            inv.Date,
		Client:          inv.Client,
		Currency:        inv.Currency,
		ForeignValue:    NewMoney(inv.Currency, inv.ForeignMinor),
		TaxableINRPaise: inv.INRPaise,
		TaxableINRText:  "INR " + FormatMinor(inv.INRPaise),
		Route:           inv.Route,
		RouteCode:       "WOPAY",
		IGSTRate:        inv.IGSTRate,
		Realised:        realisation.Realised,
		StageLabel:      realisation.StageLabel,
		Include:         true,
		Warnings:        []string{},
	}
	if inv.Route == RouteIGST {
		row.RouteCode = "WPAY"
		// On this route the tax was actually paid and is reported with the
		// invoice. Rounded per invoice, half up, so the lines add to the total
		// that is filed.
		row.IGSTPaise = inv.IGSTRate.Apply(inv.INRPaise)
	}
	row.IGSTText = "INR " + FormatMinor(row.IGSTPaise)

	if realisation.Eligibility.Verdict == "not-export" {
		row.Include = false
		row.Warnings = append(row.Warnings, "Fails a condition of section 2(6) on your own answers, so it is not an export of service. Left out of Table 6A.")
	}
	if inv.Route != RouteIGST && !realisation.Cover.Covered() {
		row.Warnings = append(row.Warnings, realisation.Cover.Note)
	}
	if inv.INRPaise == 0 {
		row.Warnings = append(row.Warnings, "No rupee value recorded.")
	}
	if row.Include && inv.Conditions.Intermediary == AnswerYes {
		row.Warnings = append(row.Warnings, intermediaryNow)
	}
	if realisation.Eligibility.Verdict == "unanswered" {
		row.Warnings = append(row.Warnings, "The section 2(6) questions have not all been answered for this invoice.")
	}
	return row
}

// PeriodSummary is one line of the year view.
type PeriodSummary struct {
	Period      ReturnPeriod `json:"period"`
	PeriodLabel string       `json:"periodLabel"`
	Table6A     TableTotals  `json:"table6A"`
	Table31B    TableTotals  `json:"table31B"`
	Excluded    int          `json:"excluded"`
	Warnings    int          `json:"warnings"`
}

// Year is every return period of a financial year, with a total — the view an
// accountant wants in April when the year's zero-rated turnover has to tie up.
type Year struct {
	FinancialYear FinancialYear   `json:"financialYear"`
	YearLabel     string          `json:"yearLabel"`
	Periods       []PeriodSummary `json:"periods"`
	Table6A       TableTotals     `json:"table6A"`
	Table31B      TableTotals     `json:"table31B"`
	Excluded      int             `json:"excluded"`
	Notes         []string        `json:"notes"`
}

// Year builds the twelve periods of a financial year that have invoices in
// them, with the year's totals.
func (r *Register) Year(fy FinancialYear, asOf Date) Year {
	out := Year{
		FinancialYear: fy,
		YearLabel:     fy.String(),
		Periods:       []PeriodSummary{},
		Notes: []string{
			"A monthly filer reports each of these months in its own GSTR-1 and GSTR-3B. A quarterly filer under the QRMP scheme reports the quarter; this tool shows the months and leaves the grouping to you. Check the filing frequency that applies to you.",
		},
	}
	seen := map[ReturnPeriod]bool{}
	for _, inv := range r.Invoices {
		if FinancialYearOf(inv.Date) != fy {
			continue
		}
		seen[ReturnPeriodOf(inv.Date)] = true
	}
	periods := make([]ReturnPeriod, 0, len(seen))
	for p := range seen {
		periods = append(periods, p)
	}
	sort.Slice(periods, func(i, j int) bool { return periods[i].Before(periods[j]) })

	for _, p := range periods {
		w := r.Worksheet(p, asOf)
		out.Periods = append(out.Periods, PeriodSummary{
			Period:      p,
			PeriodLabel: p.Label(),
			Table6A:     w.Table6A,
			Table31B:    w.Table31B,
			Excluded:    len(w.Excluded),
			Warnings:    len(w.Warnings),
		})
		out.Table6A.Invoices += w.Table6A.Invoices
		out.Table6A.TaxableINRPaise += w.Table6A.TaxableINRPaise
		out.Table6A.IGSTPaise += w.Table6A.IGSTPaise
		out.Table31B.Invoices += w.Table31B.Invoices
		out.Table31B.TaxableINRPaise += w.Table31B.TaxableINRPaise
		out.Table31B.IGSTPaise += w.Table31B.IGSTPaise
		out.Excluded += len(w.Excluded)
	}
	out.Table6A.finish()
	out.Table31B.finish()
	return out
}

// Periods lists every return period with an invoice in it, newest first, so
// the interface can offer them rather than making the owner type one.
func (r *Register) Periods() []ReturnPeriod {
	seen := map[ReturnPeriod]bool{}
	for _, inv := range r.Invoices {
		seen[ReturnPeriodOf(inv.Date)] = true
	}
	out := make([]ReturnPeriod, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[j].Before(out[i]) })
	return out
}

// FinancialYears lists every financial year with an invoice or an undertaking
// in it, newest first.
func (r *Register) FinancialYears() []FinancialYear {
	seen := map[FinancialYear]bool{}
	for _, inv := range r.Invoices {
		seen[FinancialYearOf(inv.Date)] = true
	}
	for _, lut := range r.LUTs {
		seen[lut.FinancialYear] = true
	}
	out := make([]FinancialYear, 0, len(seen))
	for fy := range seen {
		out = append(out, fy)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}
