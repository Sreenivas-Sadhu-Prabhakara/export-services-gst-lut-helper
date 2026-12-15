package exportsvc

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
// CGST Rules, 2017, rule 96A — a registered person exporting without paying
// integrated tax furnishes a bond or a Letter of Undertaking in FORM GST
// RFD-11, binding themselves to pay the tax with interest if, for a service,
// the payment is not received in convertible foreign exchange (or in Indian
// rupees where the Reserve Bank permits) within ONE YEAR from the date of
// issue of the invoice, or such further period as the Commissioner may allow.
// The tax and interest fall due within fifteen days after the period expires.
//
// The one year is reckoned from the invoice date, which is why this tool
// treats the invoice date and not the date the work was done as the start of
// the clock.

const (
	// DefaultRule96AMonths is the one-year period in rule 96A(1)(b).
	// Editable per registration and per invoice — check current rules.
	DefaultRule96AMonths = 12
	// DefaultRule96AGraceDays is the fifteen days after the period inside
	// which the tax and interest are to be paid.
	DefaultRule96AGraceDays = 15
)

// ---------- FEMA: the clock the bank and the Reserve Bank watch ----------
//
// A separate deadline on the same money. Under the Foreign Exchange Management
// Act, 1999 and the Foreign Exchange Management (Export of Goods and Services)
// Regulations, 2015, the full value of an export is to be realised and
// repatriated within the period the Reserve Bank prescribes. The general
// period has been nine months from the date of invoice for a service, and the
// Reserve Bank has changed it before — it was relaxed to fifteen months for
// exports made up to 31 July 2020 — and it may differ for a special economic
// zone unit, a status holder or an exporter to a warehouse abroad.
//
// So the nine months below is a DEFAULT and not a fact about today. Confirm
// the period that applies to you with your authorised dealer bank. The tool
// shows both clocks side by side because they expire on different days and
// have different consequences: the GST one costs tax and interest, the FEMA
// one is a matter between you, your bank and the Reserve Bank.

const (
	// DefaultFEMAMonths is the general realisation period, in months from the
	// invoice date. Editable per registration and per invoice — check current
	// rules with your AD bank.
	DefaultFEMAMonths = 9
)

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
