package exportsvc

import (
	"fmt"
	"sort"
	"strings"
)

// A Letter of Undertaking is an annual thing that is easy to forget precisely
// because nothing happens when you forget it. The portal does not stop you
// raising an invoice, the client does not ask, and the discovery comes when
// somebody looks at an invoice dated April and asks which undertaking covered
// it.
//
// This file watches the year and keeps the filing checklist. It deliberately
// stops short of building the RFD-11 submission pack itself — the witnesses,
// the undertakings in plain language, the portal walkthrough — because a
// sibling tool in this catalogue does that and two tools with the same form in
// them is two tools to keep current. See the README.

// LUTState is where the undertaking stands on a day.
type LUTState string

const (
	// LUTCovered: an undertaking for this financial year is on the register
	// and was furnished on or before the day being asked about.
	LUTCovered LUTState = "covered"
	// LUTRenewalDue: covered for now, and the year is close enough to its end
	// that next year's is worth doing.
	LUTRenewalDue LUTState = "renewal-due"
	// LUTRenewalUrgent: covered for now, and the year ends within days.
	LUTRenewalUrgent LUTState = "renewal-urgent"
	// LUTFiledLater: an undertaking exists for this year but was furnished
	// after the day being asked about, so it did not cover that day.
	LUTFiledLater LUTState = "filed-later"
	// LUTMissing: nothing on the register for this financial year.
	LUTMissing LUTState = "missing"
)

// Label is the state in words.
func (s LUTState) Label() string {
	switch s {
	case LUTCovered:
		return "In force"
	case LUTRenewalDue:
		return "In force — next year's is due"
	case LUTRenewalUrgent:
		return "In force — next year's is due within days"
	case LUTFiledLater:
		return "Not in force on that date"
	case LUTMissing:
		return "Nothing recorded"
	default:
		return string(s)
	}
}

// LUTStatus is the answer to "can we raise an export invoice without tax
// today, under an undertaking we have actually furnished?"
type LUTStatus struct {
	AsOf          Date          `json:"asOf"`
	FinancialYear FinancialYear `json:"financialYear"`
	YearLabel     string        `json:"yearLabel"`
	State         LUTState      `json:"state"`
	StateLabel    string        `json:"stateLabel"`
	Headline      string        `json:"headline"`
	ARN           string        `json:"arn"`
	FiledOn       Date          `json:"filedOn"`
	YearEnds      Date          `json:"yearEnds"`
	DaysToYearEnd int           `json:"daysToYearEnd"`
	// NextYear is the year that has to be furnished next, and NextYearFiled
	// says whether it already has been.
	NextYear      FinancialYear `json:"nextYear"`
	NextYearLabel string        `json:"nextYearLabel"`
	NextYearFiled bool          `json:"nextYearFiled"`
	// UncoveredInvoices is how many invoices on the register were raised
	// without tax on a day no undertaking covered. This is the number that
	// costs money.
	UncoveredInvoices int      `json:"uncoveredInvoices"`
	Actions           []string `json:"actions"`
	Cites             []string `json:"cites"`
}

// LUTStatusOn works out the position on a date.
func (r *Register) LUTStatusOn(asOf Date) LUTStatus {
	fy := FinancialYearOf(asOf)
	out := LUTStatus{
		AsOf:          asOf,
		FinancialYear: fy,
		YearLabel:     fy.String(),
		YearEnds:      fy.End(),
		DaysToYearEnd: DaysBetween(asOf, fy.End()),
		NextYear:      fy + 1,
		NextYearLabel: (fy + 1).String(),
		Actions:       []string{},
		Cites: []string{
			"IGST Act, 2017, section 16 — export of services is a zero-rated supply.",
			"CGST Rules, 2017, rule 96A — export without payment of integrated tax on furnishing a bond or Letter of Undertaking in FORM GST RFD-11, furnished before the export.",
			"Notification No. 37/2017 – Central Tax, 4 October 2017 — the Letter of Undertaking in place of a bond, valid for the financial year in which it is tendered. Check current rules.",
		},
	}
	_, out.NextYearFiled = r.FindLUT(fy + 1)

	for _, inv := range r.Invoices {
		if inv.Route == RouteIGST {
			continue
		}
		if !r.CoverFor(inv).Covered() {
			out.UncoveredInvoices++
		}
	}

	lut, ok := r.FindLUT(fy)
	switch {
	case !ok:
		out.State = LUTMissing
		out.Headline = fmt.Sprintf("No Letter of Undertaking is recorded for %s. An export invoice raised without integrated tax needs one furnished before the export.", fy)
		out.Actions = append(out.Actions,
			fmt.Sprintf("Check whether an LUT for %s was in fact furnished — look for the acknowledgement on the GST portal — and record it here with its date.", fy),
			"If it was not, furnish it before raising any further export invoice without tax, and take advice on the invoices already raised.")
	case lut.FiledOn.After(asOf):
		out.State = LUTFiledLater
		out.ARN = lut.ARN
		out.FiledOn = lut.FiledOn
		out.Headline = fmt.Sprintf("The %s Letter of Undertaking was furnished on %s, which is after %s. It did not cover that day.", fy, lut.FiledOn, asOf)
		out.Actions = append(out.Actions, fmt.Sprintf("Check which invoices were raised between 1 April and %s: on this register they are the ones with no cover.", lut.FiledOn))
	default:
		out.ARN = lut.ARN
		out.FiledOn = lut.FiledOn
		out.State = LUTCovered
		out.Headline = fmt.Sprintf("The %s Letter of Undertaking was furnished on %s and runs to %s.", fy, lut.FiledOn, fy.End())
		switch {
		case out.NextYearFiled:
			out.Actions = append(out.Actions, fmt.Sprintf("Next year's (%s) is already recorded. Nothing to do.", fy+1))
		case out.DaysToYearEnd <= r.Settings.LUTUrgentDays:
			out.State = LUTRenewalUrgent
			out.Headline = fmt.Sprintf("%s ends in %d days and nothing is recorded for %s. Every export invoice you raise from 1 April needs the new undertaking to have been furnished first.", fy, out.DaysToYearEnd, fy+1)
			out.Actions = append(out.Actions, fmt.Sprintf("Furnish the %s Letter of Undertaking now, before the first April invoice.", fy+1))
		case out.DaysToYearEnd <= r.Settings.LUTReminderDays:
			out.State = LUTRenewalDue
			out.Headline = fmt.Sprintf("%s ends in %d days. Nothing is recorded for %s yet.", fy, out.DaysToYearEnd, fy+1)
			out.Actions = append(out.Actions, fmt.Sprintf("Furnish the %s Letter of Undertaking in good time: the portal can be furnished from the start of the year, and the undertaking has to be in before the export.", fy+1))
		}
	}
	out.StateLabel = out.State.Label()

	if out.UncoveredInvoices > 0 {
		out.Actions = append(out.Actions, fmt.Sprintf("%d invoice(s) on this register were raised without tax on a day no recorded undertaking covered. They are flagged on the board.", out.UncoveredInvoices))
	}
	return out
}

// ---------- the filing checklist ----------

// ChecklistItem is one thing to have in hand before furnishing the RFD-11.
type ChecklistItem struct {
	Key  string `json:"key"`
	Text string `json:"text"`
	// Cite is the provision behind the item, where there is one. An item with
	// no citation is a practical step, and says so.
	Cite string `json:"cite"`
	Done bool   `json:"done"`
}

// checklistItems is the shipped list. It is deliberately short: this is what
// to have ready, not a walkthrough of the form.
var checklistItems = []ChecklistItem{
	{
		Key:  "route",
		Text: "Decide the route for the year: export without payment of integrated tax under a Letter of Undertaking, or export on payment of integrated tax and claim a refund of the tax paid.",
		Cite: "IGST Act, 2017, section 16 — zero-rated supply",
	},
	{
		Key:  "eligible",
		Text: "Check you may furnish an LUT rather than a bond. A person prosecuted for an offence under the GST Acts or an earlier law where the tax evaded exceeds ₹250 lakh has to furnish a bond with a bank guarantee instead.",
		Cite: "Notification No. 37/2017 – Central Tax, 4 October 2017 — check current rules",
	},
	{
		Key:  "previous",
		Text: "Have the previous year's acknowledgement to hand: the form asks for the earlier LUT's reference.",
		Cite: "FORM GST RFD-11",
	},
	{
		Key:  "witnesses",
		Text: "Two witnesses, with the name, address and occupation of each. They are part of the form and a missing occupation is the usual reason a submission stalls.",
		Cite: "FORM GST RFD-11",
	},
	{
		Key:  "signatory",
		Text: "The authorised signatory, with a working digital signature or the EVC mobile and email registered against the GSTIN.",
		Cite: "A practical step, not a rule",
	},
	{
		Key:  "undertakings",
		Text: "Read what you are undertaking: to export within the time allowed, to pay the integrated tax with interest if the payment for a service is not received in convertible foreign exchange, or in rupees where the Reserve Bank permits, within one year or the FEMA period with any extension, whichever is later, and to abide by the law. It is an undertaking, not a formality.",
		Cite: "CGST Rules, 2017, rule 96A(1)",
	},
	{
		Key:  "furnish",
		Text: "Furnish it on the GST portal for the new financial year, under User Services, before the first export invoice of the year is raised.",
		Cite: "Rule 96A — furnished prior to export. The portal's menus change; check the current path.",
	},
	{
		Key:  "record",
		Text: "Save the acknowledgement and record the ARN and the filing date here, so every invoice in the year can be checked against it.",
		Cite: "A practical step, not a rule",
	},
	{
		Key:  "endorse",
		Text: "Set up the invoice wording for the year: an export invoice carries an endorsement saying whether the supply is made with or without payment of integrated tax. Check the current wording required.",
		Cite: "CGST Rules, 2017, rule 46 — check current rules",
	},
}

// Checklist is the list for one financial year, with the owner's ticks.
func (r *Register) Checklist(fy FinancialYear) []ChecklistItem {
	out := make([]ChecklistItem, 0, len(checklistItems))
	for _, item := range checklistItems {
		item.Done = r.ChecklistTicks[checklistKey(fy, item.Key)]
		out = append(out, item)
	}
	return out
}

// SetChecklistItem ticks or unticks one item for one year.
func (r *Register) SetChecklistItem(fy FinancialYear, itemKey string, done bool) error {
	if fy == 0 {
		return fmt.Errorf("the checklist belongs to a financial year")
	}
	known := false
	for _, item := range checklistItems {
		if item.Key == itemKey {
			known = true
			break
		}
	}
	if !known {
		return fmt.Errorf("%q is not an item on the checklist", itemKey)
	}
	if r.ChecklistTicks == nil {
		r.ChecklistTicks = map[string]bool{}
	}
	k := checklistKey(fy, itemKey)
	if done {
		r.ChecklistTicks[k] = true
	} else {
		delete(r.ChecklistTicks, k)
	}
	return nil
}

// ChecklistProgress is how much of the list is ticked off.
func (r *Register) ChecklistProgress(fy FinancialYear) (done, total int) {
	for _, item := range r.Checklist(fy) {
		total++
		if item.Done {
			done++
		}
	}
	return done, total
}

func checklistKey(fy FinancialYear, item string) string {
	return fmt.Sprintf("%d:%s", int(fy), item)
}

// pruneChecklist drops ticks whose item or year this build does not know, so a
// hand-edited data file cannot grow without limit.
func (r *Register) pruneChecklist() {
	if len(r.ChecklistTicks) == 0 {
		return
	}
	known := map[string]bool{}
	for _, item := range checklistItems {
		known[item.Key] = true
	}
	for k := range r.ChecklistTicks {
		year, item, ok := strings.Cut(k, ":")
		if !ok || !known[item] {
			delete(r.ChecklistTicks, k)
			continue
		}
		if fy, err := ParseFinancialYear(year); err != nil || fy == 0 {
			delete(r.ChecklistTicks, k)
		}
	}
}

// LUTYears lists the years recorded, newest first, with the invoices and value
// that rode on each. It is the history view.
type LUTYear struct {
	FinancialYear FinancialYear `json:"financialYear"`
	YearLabel     string        `json:"yearLabel"`
	ARN           string        `json:"arn"`
	FiledOn       Date          `json:"filedOn"`
	Notes         string        `json:"notes"`
	Invoices      int           `json:"invoices"`
	Uncovered     int           `json:"uncovered"`
	INRPaise      int64         `json:"inrPaise"`
	INRText       string        `json:"inrText"`
	ChecklistDone int           `json:"checklistDone"`
	ChecklistAll  int           `json:"checklistAll"`
}

// LUTYears is every financial year that has either an undertaking or an
// invoice on it, newest first.
func (r *Register) LUTYears() []LUTYear {
	years := map[FinancialYear]*LUTYear{}
	get := func(fy FinancialYear) *LUTYear {
		if y, ok := years[fy]; ok {
			return y
		}
		y := &LUTYear{FinancialYear: fy, YearLabel: fy.String()}
		y.ChecklistDone, y.ChecklistAll = r.ChecklistProgress(fy)
		years[fy] = y
		return y
	}
	for _, lut := range r.LUTs {
		y := get(lut.FinancialYear)
		y.ARN = lut.ARN
		y.FiledOn = lut.FiledOn
		y.Notes = lut.Notes
	}
	for _, inv := range r.Invoices {
		y := get(FinancialYearOf(inv.Date))
		y.Invoices++
		y.INRPaise += inv.INRPaise
		if inv.Route != RouteIGST && !r.CoverFor(inv).Covered() {
			y.Uncovered++
		}
	}
	out := make([]LUTYear, 0, len(years))
	for _, y := range years {
		y.INRText = "INR " + FormatMinor(y.INRPaise)
		out = append(out, *y)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FinancialYear > out[j].FinancialYear })
	return out
}
