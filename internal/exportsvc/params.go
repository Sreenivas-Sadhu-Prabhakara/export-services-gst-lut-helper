package exportsvc

import "time"

// Every figure this tool uses lives in this file. Each one is a default that
// the owner overrides in the interface, and each one is labelled in the
// interface with "check current rules".
//
// That is not caution for its own sake. A sibling tool in this catalogue
// shipped a realisation period as a constant, the Reserve Bank changed the
// period by circular, and the tool went on confidently printing due dates that
// were months out. A period, a rate or a threshold that an authority can
// change by notification is a *parameter* here, never a constant, and the
// arithmetic always follows the owner's figure once they have set one.
//
// What this file does NOT contain: any rate of GST for any service. There is
// no service-rate table here and there is not going to be one. The rate on
// your service is a question for your own classification, and the only figure
// this tool uses is the one you type in.

// ---------- rule 96A: the clock on an export made under an LUT ----------
//
// CGST Rules, 2017, rule 96A(1)(b). A person exporting a service without
// paying integrated tax binds themselves, in FORM GST RFD-11, to pay the tax
// with interest within fifteen days after the period for the payment to arrive
// has run out. The period runs from the date of issue of the invoice:
//
//   - until 9 July 2024: one year, or such further period as the Commissioner
//     may allow;
//   - from 10 July 2024 (Notification No. 12/2024 - Central Tax): one year, or
//     the period allowed under FEMA including any extension the Reserve Bank
//     permits, WHICHEVER IS LATER, or such further period as the Commissioner
//     may allow.
//
// Source: https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter10/rule96a_v1.00.html

const (
	// DefaultRule96AMonths is the one-year period in rule 96A(1)(b).
	// Editable per registration and per invoice — check current rules.
	DefaultRule96AMonths = 12
	// DefaultRule96AGraceDays is the fifteen days after the period inside
	// which the tax and interest are to be paid.
	DefaultRule96AGraceDays = 15
)

// Rule96AFollowsFEMAFrom is the first invoice date for which the tool lets the
// FEMA date carry the rule 96A date with it. The notification does not say
// what happens to an invoice raised before it, so those keep the one year.
var Rule96AFollowsFEMAFrom = NewDate(2024, time.July, 10)

// ---------- section 13(8)(b): the intermediary ----------
//
// Until 29 March 2026 the place of supply of an intermediary service was the
// location of the supplier (IGST Act, 2017, section 13(8)(b)), so an Indian
// intermediary could not be an exporter. Section 157 of the Finance Act, 2026
// omitted that clause with effect from 30 March 2026, and the general rule in
// section 13(2), the location of the recipient, applies from then.
//
// Source: https://www.grantthornton.in/en/insights/articles/gst-on-intermediary-services/

// IntermediaryRuleEnded is the first day without section 13(8)(b).
var IntermediaryRuleEnded = NewDate(2026, time.March, 30)

// ---------- FEMA: the clock the bank and the Reserve Bank watch ----------
//
// A separate deadline on the same money, and one that has changed three times
// in a year. For a service it runs from the invoice date. The period that
// applies is picked by that date from the table below; an owner's own figure,
// per registration or per invoice, always wins over the table.
//
// The last row is the Reserve Bank's own text: Foreign Exchange Management
// (Export and Import of Goods and Services) Regulations, 2026, Notification
// No. FEMA 23(R)/2026-RB, regulation 5(1), as amended on 22 September 2026.
// Source: https://www.rbi.org.in/scripts/BS_FemaNotifications.aspx?Id=13277
//
// The earlier rows were made under the 2015 Regulations it replaced, and the
// split by export date comes from a secondary source only:
// https://www.xflowpay.com/blog/realisation-and-repatriation-of-export-proceeds
// The Reserve Bank has not said in terms whether an export of the fifteen
// month window keeps its fifteen months, so that row is marked Unconfirmed and
// the tool shows the nine-month date beside it.

const (
	// DefaultFEMAMonths is nought: pick the period from the table by date.
	DefaultFEMAMonths = 0
	// OldDefaultFEMAMonths is what this tool shipped before 22 December 2026,
	// for every invoice whatever its date. It may be saved in somebody's
	// settings, where it still applies until they change it.
	OldDefaultFEMAMonths = 9
)

// FEMAPeriod is the realisation period for invoices dated From onwards.
type FEMAPeriod struct {
	From   Date
	Months int
	// INRMonths applies to an export invoiced or settled in Indian rupees.
	INRMonths int
	// UnconfirmedMonths is the shorter period the bank may hold you to where
	// the sources do not settle which one applies. Nought when settled.
	UnconfirmedMonths int
	Basis             string
}

var femaPeriods = []FEMAPeriod{
	{Date{}, 9, 9, 0, "invoices up to 13 November 2025, from a secondary source; confirm with your AD bank"},
	{NewDate(2025, time.November, 14), 15, 15, 9, "invoices from 14 November 2025 to 4 June 2026, from a secondary source; confirm with your AD bank"},
	{NewDate(2026, time.June, 5), 9, 9, 0, "invoices from 5 June to 30 September 2026, from a secondary source; confirm with your AD bank"},
	{NewDate(2026, time.October, 1), 9, 12, 0, "invoices from 1 October 2026, FEMA 23(R)/2026-RB, regulation 5(1)"},
}

// FEMAPeriodOn is the row of the table for an invoice date.
func FEMAPeriodOn(d Date) FEMAPeriod {
	out := femaPeriods[0]
	for _, p := range femaPeriods[1:] {
		if !d.Before(p.From) {
			out = p
		}
	}
	return out
}

// ---------- the export declaration (EDF) ----------
//
// From 1 October 2026 an exporter of services files an Export Declaration Form
// within thirty days from the end of the month of the invoice. One form may
// cover every service export of the month. For a service other than software
// it may be filed on or before the day the payment is received. It counts as
// filed once the bank has the receipt details, for a resident individual, and
// for anybody else where the inward remittance is not more than ten lakh
// rupees. The bank may allow more time.
//
// Regulation 3 of the same 2026 Regulations, as amended on 2 November 2026
// with effect from 1 October 2026. Check current rules.
// Source: https://www.rbi.org.in/scripts/BS_FemaNotifications.aspx?Id=13277

const (
	EDFDays            = 30
	EDFReceiptINRPaise = int64(10) * 100000 * MinorUnits
)

// EDFFrom is the first invoice date that needs a declaration.
var EDFFrom = NewDate(2026, time.October, 1)

// ---------- interest when the money does not arrive ----------
//
// Where rule 96A bites, the tax is payable with interest under section 50(1)
// of the CGST Act, 2017. The rate under that sub-section has been notified at
// eighteen per cent a year. It is a notified rate: it can be changed by
// notification, so it is a parameter.

const (
	// DefaultInterestRate is eighteen per cent a year, in hundredths of a per
	// cent. Editable — check current rules.
	DefaultInterestRate Rate = 1800
	// DefaultDaysInYear is the denominator used to apportion that annual rate
	// across the days of delay. A convention, not a rule.
	DefaultDaysInYear = 365
)

// ---------- the LUT year and its reminder ----------
//
// Notification No. 37/2017 – Central Tax, dated 4 October 2017, extended the
// Letter of Undertaking in place of a bond to all registered persons exporting
// without payment of integrated tax, except a person prosecuted for an offence
// under the GST Acts or an earlier law where the tax evaded exceeds two
// hundred and fifty lakh rupees. An LUT is furnished for, and is valid for,
// the financial year in which it is tendered — so a new one is needed from
// 1 April every year, and an export invoice raised before this year's LUT was
// furnished is not covered by it.

const (
	// DefaultLUTReminderDays is how many days before 31 March the tool starts
	// asking for next year's LUT. This tool's own convention.
	DefaultLUTReminderDays = 31
	// DefaultLUTUrgentDays is when it turns red.
	DefaultLUTUrgentDays = 7
	// LUTProsecutionThresholdLakh is the two hundred and fifty lakh rupees in
	// Notification 37/2017 above which a prosecuted person must furnish a bond
	// rather than an LUT. Stated for reference only: the tool never decides
	// anybody's eligibility, it asks.
	LUTProsecutionThresholdLakh = 250
)

// ---------- when the tool starts warning about an invoice ----------

const (
	// DefaultWatchDays is how far ahead of a realisation deadline an invoice
	// starts showing as one to chase. This tool's own convention.
	DefaultWatchDays = 90
	// DefaultUrgentDays is when it turns red.
	DefaultUrgentDays = 30
)

// ---------- sanity caps ----------

const (
	// MaxTextLen caps every free-text field, so a pasted document cannot
	// bloat the data file.
	MaxTextLen = 500
	// MaxInvoices and MaxRemittances cap the register. A small agency raises
	// a few hundred export invoices a year; the caps exist so a broken import
	// cannot fill the disk.
	MaxInvoices    = 5000
	MaxRemittances = 5000
	// MaxMonths caps a realisation period at ten years, far beyond anything
	// an authority has allowed, and short enough to catch a typo.
	MaxMonths = 120
	// MaxAmountMinor caps a single figure at one lakh crore in minor units,
	// which keeps every product in the rate arithmetic inside an int64 with
	// room to spare.
	MaxAmountMinor = int64(100000) * 10000000 * MinorUnits
)
