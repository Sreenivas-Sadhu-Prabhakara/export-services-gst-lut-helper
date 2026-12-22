package exportsvc

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Register is everything the tool holds: the registration, the owner's own
// parameters, the Letters of Undertaking furnished so far, the export service
// invoices, the foreign inward remittances, and the mapping between the last
// two. It is one JSON file on the owner's machine.
//
// The mapping is many-to-many on purpose. A foreign client settling four
// months of retainers in one wire, and a single large invoice paid in three
// instalments, are both the ordinary case for an agency, and a model that
// allows only one remittance per invoice cannot describe either.
type Register struct {
	Business    Business     `json:"business"`
	Settings    Settings     `json:"settings"`
	LUTs        []LUT        `json:"luts"`
	Invoices    []Invoice    `json:"invoices"`
	Remittances []Remittance `json:"remittances"`
	Allocations []Allocation `json:"allocations"`
	// ChecklistTicks are the LUT filing checklist items ticked off, keyed by
	// financial year and item — "2026:witnesses". A map rather than a field
	// per item so that adding an item to the list does not change the file
	// format.
	ChecklistTicks map[string]bool `json:"checklistTicks"`
	// EDFDone is the months whose export declaration the owner has marked as
	// dealt with, keyed by return period — "2026-10".
	EDFDone map[string]EDFMark `json:"edfDone,omitempty"`
}

// New starts an empty register with the shipped defaults.
func New() *Register {
	return &Register{
		Settings:       DefaultSettings(),
		LUTs:           []LUT{},
		Invoices:       []Invoice{},
		Remittances:    []Remittance{},
		Allocations:    []Allocation{},
		ChecklistTicks: map[string]bool{},
	}
}

// Business is the registered person doing the exporting.
type Business struct {
	LegalName string `json:"legalName"`
	// GSTIN is checked for shape only. Whether it is the right registration
	// for the place the service was supplied from is not a question a string
	// can answer.
	GSTIN string `json:"gstin"`
	// ADBank is the authorised dealer bank the remittances land in — the
	// office that answers every question about a realisation period.
	ADBank string `json:"adBank"`
	Notes  string `json:"notes"`
}

// Settings are the owner's own figures. Every one of them starts at a default
// in params.go and every one is labelled "check current rules" in the
// interface, because every one of them is a period or a rate that an authority
// can change by notification.
type Settings struct {
	// Rule96AMonths is the period in rule 96A(1)(b) — one year by default.
	Rule96AMonths int `json:"rule96AMonths"`
	// Rule96AGraceDays is the fifteen days after that period inside which the
	// tax and interest fall due.
	Rule96AGraceDays int `json:"rule96AGraceDays"`
	// FEMAMonths is one realisation period for every invoice. Nought, the
	// default, picks the period by invoice date from the table in params.go.
	FEMAMonths int `json:"femaMonths"`
	// InterestRate is the section 50(1) rate used to price a rule 96A
	// liability, per year.
	InterestRate Rate `json:"interestRate"`
	DaysInYear   int  `json:"daysInYear"`
	// WatchDays and UrgentDays are when an unrealised invoice starts showing
	// amber and red before its earliest deadline. This tool's own convention.
	WatchDays  int `json:"watchDays"`
	UrgentDays int `json:"urgentDays"`
	// LUTReminderDays and LUTUrgentDays are the same idea for next year's LUT,
	// counted back from 31 March.
	LUTReminderDays int `json:"lutReminderDays"`
	LUTUrgentDays   int `json:"lutUrgentDays"`
	// DefaultCurrency is what a new invoice starts in.
	DefaultCurrency string `json:"defaultCurrency"`
	// DefaultIGSTRate is the rate a new invoice starts with for the two cases
	// where a rate is needed: an export made on payment of integrated tax, and
	// an invoice the section 2(6) test says is not an export at all. The tool
	// asserts no rate for any service; this is whatever you tell it.
	DefaultIGSTRate Rate `json:"defaultIgstRate"`
	// DefaultConditions are the answers a new invoice starts with.
	DefaultConditions Conditions `json:"defaultConditions"`
}

// DefaultSettings are the shipped starting figures.
func DefaultSettings() Settings {
	return Settings{
		Rule96AMonths:     DefaultRule96AMonths,
		Rule96AGraceDays:  DefaultRule96AGraceDays,
		FEMAMonths:        DefaultFEMAMonths,
		InterestRate:      DefaultInterestRate,
		DaysInYear:        DefaultDaysInYear,
		WatchDays:         DefaultWatchDays,
		UrgentDays:        DefaultUrgentDays,
		LUTReminderDays:   DefaultLUTReminderDays,
		LUTUrgentDays:     DefaultLUTUrgentDays,
		DefaultCurrency:   "USD",
		DefaultIGSTRate:   0,
		DefaultConditions: DefaultConditions(),
	}
}

// Validate keeps every figure inside its cap and in the right order.
func (s Settings) Validate() error {
	if s.Rule96AMonths < 1 || s.Rule96AMonths > MaxMonths {
		return fmt.Errorf("the rule 96A realisation period is %d months; it has to be between 1 and %d", s.Rule96AMonths, MaxMonths)
	}
	if s.FEMAMonths < 0 || s.FEMAMonths > MaxMonths {
		return fmt.Errorf("the FEMA realisation period is %d months; leave it blank to go by the invoice date, or enter 1 to %d", s.FEMAMonths, MaxMonths)
	}
	if s.Rule96AGraceDays < 0 || s.Rule96AGraceDays > 365 {
		return fmt.Errorf("the days allowed after the rule 96A period is %d; it has to be between 0 and 365", s.Rule96AGraceDays)
	}
	if err := s.InterestRate.Validate("interest rate"); err != nil {
		return err
	}
	if err := s.DefaultIGSTRate.Validate("default IGST rate"); err != nil {
		return err
	}
	if s.DaysInYear < 360 || s.DaysInYear > 366 {
		return fmt.Errorf("the days in a year is %d; it has to be between 360 and 366", s.DaysInYear)
	}
	if s.WatchDays < s.UrgentDays {
		return fmt.Errorf("the first warning (%d days) cannot come later than the final one (%d days)", s.WatchDays, s.UrgentDays)
	}
	if s.UrgentDays < 0 || s.WatchDays > 3650 {
		return errors.New("the warning points have to be between 0 and 3650 days before the deadline")
	}
	if s.LUTReminderDays < s.LUTUrgentDays {
		return fmt.Errorf("the first LUT reminder (%d days) cannot come later than the final one (%d days)", s.LUTReminderDays, s.LUTUrgentDays)
	}
	if s.LUTUrgentDays < 0 || s.LUTReminderDays > 365 {
		return errors.New("the LUT reminders have to be between 0 and 365 days before 31 March")
	}
	if s.DefaultCurrency != "" {
		if err := ValidateCurrency(s.DefaultCurrency); err != nil {
			return err
		}
	}
	return s.DefaultConditions.Validate()
}

// StaleFEMA describes one FEMA period saved in the settings for every invoice,
// such as this tool's old default. Nothing changes until the owner takes the dated periods.
type StaleFEMA struct {
	Text string `json:"text"`
	// Changes names each unpaid invoice whose dates would move.
	Changes []string `json:"changes"`
}

// StaleFEMA is nil unless the settings hold one period for every invoice and
// it is the old default, or gives an unpaid invoice another date than the
// dated table does.
func (r *Register) StaleFEMA() *StaleFEMA {
	months := r.Settings.FEMAMonths
	if months == 0 {
		return nil
	}
	shipped := ""
	if months == OldDefaultFEMAMonths {
		shipped = " This tool used to ship that figure."
	}
	out := &StaleFEMA{
		Text:    fmt.Sprintf("Your saved FEMA period is %d months for every invoice.%s One figure has not fitted them all since 14 November 2025: fifteen months were allowed for a time, and from 1 October 2026 it is 9 months, or 12 for an export invoiced or settled in rupees. Your figure still applies until you change it. If your bank confirmed %d months for a particular invoice, enter it on that invoice first.", months, shipped, months),
		Changes: []string{},
	}
	dated := *r
	dated.Settings.FEMAMonths = DefaultFEMAMonths
	for _, inv := range r.Invoices {
		if r.AllocatedToInvoice(inv.Number) >= inv.ForeignMinor {
			continue
		}
		now, then := r.Realise(inv, inv.Date), dated.Realise(inv, inv.Date)
		if now.FEMADue.Equal(then.FEMADue) {
			continue
		}
		line := fmt.Sprintf("%s: FEMA date %s becomes %s", inv.Number, now.FEMADue, then.FEMADue)
		if !now.Rule96ADue.Equal(then.Rule96ADue) {
			line += fmt.Sprintf(", rule 96A date %s becomes %s", now.Rule96ADue, then.Rule96ADue)
		}
		if !then.FEMAShorter.Zero() {
			line += ", to be confirmed with your bank"
		}
		out.Changes = append(out.Changes, line)
	}
	if shipped == "" && len(out.Changes) == 0 {
		return nil
	}
	return out
}

// LUT is one Letter of Undertaking, FORM GST RFD-11, furnished for one
// financial year. Notification No. 37/2017 – Central Tax makes it valid for
// the financial year in which it is tendered, so a year is the unit here.
//
// This tool records the LUT and watches the year. Building the RFD-11
// submission pack itself — the witnesses, the undertakings, the portal steps —
// is a sibling tool's job and is not duplicated here; see the README.
type LUT struct {
	FinancialYear FinancialYear `json:"financialYear"`
	// ARN is the acknowledgement reference number the portal returns. Stored
	// as typed: its format is the portal's business, not this tool's.
	ARN string `json:"arn"`
	// FiledOn is the date it was furnished. Cover starts on this date, not on
	// 1 April: rule 96A wants the undertaking furnished before the export.
	FiledOn Date   `json:"filedOn"`
	Notes   string `json:"notes"`
}

// Route is how an export was made.
type Route string

const (
	// RouteLUT: exported without paying integrated tax, under a bond or LUT —
	// IGST Act section 16 with CGST Rules rule 96A.
	RouteLUT Route = "lut"
	// RouteIGST: exported on payment of integrated tax, with a refund of the
	// tax paid claimed afterwards.
	RouteIGST Route = "igst"
)

// ParseRoute reads a route from the interface or a CSV.
func ParseRoute(raw string) (Route, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "lut", "bond", "without payment":
		return RouteLUT, nil
	case "igst", "with payment", "paid":
		return RouteIGST, nil
	}
	return "", fmt.Errorf("%q is not a route: use lut (without payment of tax) or igst (on payment of tax)", raw)
}

// Label is the route in the words a return uses.
func (r Route) Label() string {
	if r == RouteIGST {
		return "On payment of integrated tax"
	}
	return "Without payment of tax, under LUT or bond"
}

// Invoice is one export service invoice.
//
// Two values are held, not one. ForeignMinor is what the client was billed, in
// their currency, and it is the figure the remittances are matched against.
// INRPaise is the same supply in rupees, and it is the figure that goes into
// the return. The tool never converts between them and holds no exchange rate:
// CGST Rules rule 34(2) puts the rate for a service at the rate under
// generally accepted accounting principles on the date of the time of supply,
// which is a question for the books, so the rupee figure is typed in from the
// invoice as it was raised.
type Invoice struct {
	Number string `json:"number"`
	Date   Date   `json:"date"`
	Client string `json:"client"`
	// ClientCountry is free text. It is shown with the invoice and never used
	// to decide anything: a country name cannot settle where a recipient is
	// located for section 2(6).
	ClientCountry string `json:"clientCountry"`
	Description   string `json:"description"`
	Currency      string `json:"currency"`
	ForeignMinor  int64  `json:"foreignMinor"`
	INRPaise      int64  `json:"inrPaise"`
	Route         Route  `json:"route"`
	// IGSTRate is the rate on this supply, needed on the IGST route and used
	// to price the exposure when a condition of section 2(6) fails or rule 96A
	// bites. Nought until the owner sets it.
	IGSTRate   Rate       `json:"igstRate"`
	Conditions Conditions `json:"conditions"`
	// Rule96AMonths and FEMAMonths override the settings for this invoice,
	// for the case where a further period has been allowed. Nought means use
	// the setting.
	Rule96AMonths int `json:"rule96AMonths"`
	FEMAMonths    int `json:"femaMonths"`
	// ExtendedTo is a date a further period runs to, replacing the computed
	// rule 96A due date. Record what was actually allowed, in writing.
	ExtendedTo Date `json:"extendedTo"`
	// FEMAExtendedTo is the date the bank extended the FEMA period to. It
	// replaces the FEMA date, and rule 96A follows it when it is the later.
	FEMAExtendedTo Date   `json:"femaExtendedTo"`
	Notes          string `json:"notes"`
}

// Remittance is one foreign inward remittance as the bank reported it.
type Remittance struct {
	// Ref is the FIRC number, the inward remittance advice reference or the
	// bank's own reference — whatever identifies it on the statement.
	Ref      string `json:"ref"`
	Date     Date   `json:"date"`
	Remitter string `json:"remitter"`
	Currency string `json:"currency"`
	// GrossMinor is the amount in foreign currency the advice shows as
	// received.
	GrossMinor int64 `json:"grossMinor"`
	// ChargesMinor is anything the remitting or intermediary bank deducted
	// abroad, in the same currency. It is added back when working out how much
	// of an invoice this receipt settles, because the client paid it and the
	// bank's advice evidences the deduction — confirm with your AD bank how
	// they report it before relying on it.
	ChargesMinor int64 `json:"chargesMinor"`
	// INRCreditedPaise is what landed in the account, for reconciling the bank
	// statement. It is never used in the realisation arithmetic.
	INRCreditedPaise int64 `json:"inrCreditedPaise"`
	// PurposeCode is the Reserve Bank purpose code the bank reported the
	// receipt under, copied from the advice. The tool stores it and asserts
	// nothing about which code is right for your service — your AD bank
	// decides that.
	PurposeCode string `json:"purposeCode"`
	// BRCNumber and BRCDate are the bank realisation certificate, where one
	// has been issued for the receipt.
	BRCNumber string `json:"brcNumber"`
	BRCDate   Date   `json:"brcDate"`
	Notes     string `json:"notes"`
}

// Allocatable is how much of a receipt counts towards settling invoices.
func (r Remittance) Allocatable() int64 { return r.GrossMinor + r.ChargesMinor }

// Allocation maps part of one remittance to one invoice.
type Allocation struct {
	Remittance string `json:"remittance"`
	Invoice    string `json:"invoice"`
	// Minor is in the shared currency of the two. An allocation across
	// currencies is refused rather than converted.
	Minor int64  `json:"minor"`
	Notes string `json:"notes"`
}

// ---------- keys and tidying ----------

// key is how a document reference is compared: trimmed and upper-cased, so
// "inv-2026-04" and "INV-2026-04 " are the same invoice and cannot both be on
// the register.
func key(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func clean(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if r < 0x20 {
			return -1
		}
		return r
	}, s)
	if len(s) > MaxTextLen {
		s = strings.TrimSpace(s[:MaxTextLen])
	}
	return s
}

// Normalise tidies everything loaded from disk or typed in: text trimmed,
// currency codes upper-cased, settings clamped to something usable, rows
// sorted and orphaned allocations dropped.
func (r *Register) Normalise() {
	r.Business.LegalName = clean(r.Business.LegalName)
	r.Business.GSTIN = key(r.Business.GSTIN)
	r.Business.ADBank = clean(r.Business.ADBank)
	r.Business.Notes = clean(r.Business.Notes)

	defaults := DefaultSettings()
	if r.Settings.Rule96AMonths < 1 || r.Settings.Rule96AMonths > MaxMonths {
		r.Settings.Rule96AMonths = defaults.Rule96AMonths
	}
	if r.Settings.FEMAMonths < 0 || r.Settings.FEMAMonths > MaxMonths {
		r.Settings.FEMAMonths = defaults.FEMAMonths
	}
	if r.Settings.Rule96AGraceDays < 0 || r.Settings.Rule96AGraceDays > 365 {
		r.Settings.Rule96AGraceDays = defaults.Rule96AGraceDays
	}
	if r.Settings.DaysInYear < 360 || r.Settings.DaysInYear > 366 {
		r.Settings.DaysInYear = defaults.DaysInYear
	}
	if r.Settings.InterestRate < 0 || r.Settings.InterestRate > MaxRate {
		r.Settings.InterestRate = defaults.InterestRate
	}
	if r.Settings.DefaultIGSTRate < 0 || r.Settings.DefaultIGSTRate > MaxRate {
		r.Settings.DefaultIGSTRate = defaults.DefaultIGSTRate
	}
	if r.Settings.WatchDays < 0 || r.Settings.WatchDays > 3650 {
		r.Settings.WatchDays = defaults.WatchDays
	}
	if r.Settings.UrgentDays < 0 || r.Settings.UrgentDays > r.Settings.WatchDays {
		r.Settings.UrgentDays = defaults.UrgentDays
		if r.Settings.UrgentDays > r.Settings.WatchDays {
			r.Settings.UrgentDays = r.Settings.WatchDays
		}
	}
	if r.Settings.LUTReminderDays < 0 || r.Settings.LUTReminderDays > 365 {
		r.Settings.LUTReminderDays = defaults.LUTReminderDays
	}
	if r.Settings.LUTUrgentDays < 0 || r.Settings.LUTUrgentDays > r.Settings.LUTReminderDays {
		r.Settings.LUTUrgentDays = defaults.LUTUrgentDays
		if r.Settings.LUTUrgentDays > r.Settings.LUTReminderDays {
			r.Settings.LUTUrgentDays = r.Settings.LUTReminderDays
		}
	}
	r.Settings.DefaultCurrency = NormaliseCurrency(r.Settings.DefaultCurrency)
	if ValidateCurrency(r.Settings.DefaultCurrency) != nil {
		r.Settings.DefaultCurrency = defaults.DefaultCurrency
	}

	for i := range r.LUTs {
		r.LUTs[i].ARN = clean(r.LUTs[i].ARN)
		r.LUTs[i].Notes = clean(r.LUTs[i].Notes)
	}
	for i := range r.Invoices {
		inv := &r.Invoices[i]
		inv.Number = clean(inv.Number)
		inv.Client = clean(inv.Client)
		inv.ClientCountry = clean(inv.ClientCountry)
		inv.Description = clean(inv.Description)
		inv.Notes = clean(inv.Notes)
		inv.Currency = NormaliseCurrency(inv.Currency)
		if inv.Route != RouteIGST {
			inv.Route = RouteLUT
		}
		if inv.Rule96AMonths < 0 || inv.Rule96AMonths > MaxMonths {
			inv.Rule96AMonths = 0
		}
		if inv.FEMAMonths < 0 || inv.FEMAMonths > MaxMonths {
			inv.FEMAMonths = 0
		}
	}
	for i := range r.Remittances {
		rem := &r.Remittances[i]
		rem.Ref = clean(rem.Ref)
		rem.Remitter = clean(rem.Remitter)
		rem.PurposeCode = key(rem.PurposeCode)
		rem.BRCNumber = clean(rem.BRCNumber)
		rem.Notes = clean(rem.Notes)
		rem.Currency = NormaliseCurrency(rem.Currency)
	}

	// Drop allocations whose invoice or remittance is no longer here. A data
	// file edited by hand is the usual way this happens.
	kept := r.Allocations[:0]
	for _, a := range r.Allocations {
		if _, ok := r.FindInvoice(a.Invoice); !ok {
			continue
		}
		if _, ok := r.FindRemittance(a.Remittance); !ok {
			continue
		}
		a.Invoice = clean(a.Invoice)
		a.Remittance = clean(a.Remittance)
		a.Notes = clean(a.Notes)
		kept = append(kept, a)
	}
	r.Allocations = kept

	sort.SliceStable(r.LUTs, func(i, j int) bool { return r.LUTs[i].FinancialYear > r.LUTs[j].FinancialYear })
	sort.SliceStable(r.Invoices, func(i, j int) bool {
		if !r.Invoices[i].Date.Equal(r.Invoices[j].Date) {
			return r.Invoices[i].Date.Before(r.Invoices[j].Date)
		}
		return key(r.Invoices[i].Number) < key(r.Invoices[j].Number)
	})
	sort.SliceStable(r.Remittances, func(i, j int) bool {
		if !r.Remittances[i].Date.Equal(r.Remittances[j].Date) {
			return r.Remittances[i].Date.Before(r.Remittances[j].Date)
		}
		return key(r.Remittances[i].Ref) < key(r.Remittances[j].Ref)
	})
	sort.SliceStable(r.Allocations, func(i, j int) bool {
		if key(r.Allocations[i].Invoice) != key(r.Allocations[j].Invoice) {
			return key(r.Allocations[i].Invoice) < key(r.Allocations[j].Invoice)
		}
		return key(r.Allocations[i].Remittance) < key(r.Allocations[j].Remittance)
	})

	if r.LUTs == nil {
		r.LUTs = []LUT{}
	}
	if r.Invoices == nil {
		r.Invoices = []Invoice{}
	}
	if r.Remittances == nil {
		r.Remittances = []Remittance{}
	}
	if r.Allocations == nil {
		r.Allocations = []Allocation{}
	}
	if r.ChecklistTicks == nil {
		r.ChecklistTicks = map[string]bool{}
	}
	r.pruneChecklist()
}

// ---------- lookups ----------

// FindInvoice returns the invoice with that number, matched case-insensitively.
func (r *Register) FindInvoice(number string) (Invoice, bool) {
	want := key(number)
	for _, inv := range r.Invoices {
		if key(inv.Number) == want {
			return inv, true
		}
	}
	return Invoice{}, false
}

// FindRemittance returns the remittance with that reference.
func (r *Register) FindRemittance(ref string) (Remittance, bool) {
	want := key(ref)
	for _, rem := range r.Remittances {
		if key(rem.Ref) == want {
			return rem, true
		}
	}
	return Remittance{}, false
}

// FindLUT returns the LUT furnished for a financial year.
func (r *Register) FindLUT(fy FinancialYear) (LUT, bool) {
	for _, l := range r.LUTs {
		if l.FinancialYear == fy {
			return l, true
		}
	}
	return LUT{}, false
}

// AllocatedToInvoice is how much of an invoice has been settled, in the
// invoice's own currency.
func (r *Register) AllocatedToInvoice(number string) int64 {
	want := key(number)
	var total int64
	for _, a := range r.Allocations {
		if key(a.Invoice) == want {
			total += a.Minor
		}
	}
	return total
}

// AllocatedFromRemittance is how much of a receipt has been mapped to
// invoices.
func (r *Register) AllocatedFromRemittance(ref string) int64 {
	want := key(ref)
	var total int64
	for _, a := range r.Allocations {
		if key(a.Remittance) == want {
			total += a.Minor
		}
	}
	return total
}

// AllocationsForInvoice lists the receipts behind one invoice, oldest first.
func (r *Register) AllocationsForInvoice(number string) []Allocation {
	want := key(number)
	out := []Allocation{}
	for _, a := range r.Allocations {
		if key(a.Invoice) == want {
			out = append(out, a)
		}
	}
	r.sortAllocationsByRemittanceDate(out)
	return out
}

// AllocationsForRemittance lists the invoices one receipt was spread across.
func (r *Register) AllocationsForRemittance(ref string) []Allocation {
	want := key(ref)
	out := []Allocation{}
	for _, a := range r.Allocations {
		if key(a.Remittance) == want {
			out = append(out, a)
		}
	}
	return out
}

func (r *Register) sortAllocationsByRemittanceDate(rows []Allocation) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, _ := r.FindRemittance(rows[i].Remittance)
		b, _ := r.FindRemittance(rows[j].Remittance)
		return a.Date.Before(b.Date)
	})
}

// ---------- edits ----------

// PutInvoice adds an invoice or replaces the one with the same number. It
// refuses an edit that would leave the invoice worth less than the receipts
// already mapped to it, or in a currency those receipts are not in — the
// mapping is the evidence that the money arrived, and silently invalidating it
// is worse than refusing the edit.
func (r *Register) PutInvoice(in Invoice) (Invoice, error) {
	in.Number = clean(in.Number)
	in.Client = clean(in.Client)
	in.ClientCountry = clean(in.ClientCountry)
	in.Description = clean(in.Description)
	in.Notes = clean(in.Notes)
	in.Currency = NormaliseCurrency(in.Currency)

	if in.Number == "" {
		return Invoice{}, errors.New("an invoice needs its number")
	}
	if in.Date.Zero() {
		return Invoice{}, fmt.Errorf("invoice %s needs its date: every deadline in this tool is counted from it", in.Number)
	}
	if in.Client == "" {
		return Invoice{}, fmt.Errorf("invoice %s needs the client it was raised on", in.Number)
	}
	if err := ValidateCurrency(in.Currency); err != nil {
		return Invoice{}, fmt.Errorf("invoice %s: %w", in.Number, err)
	}
	if in.ForeignMinor <= 0 {
		return Invoice{}, fmt.Errorf("invoice %s needs its value in %s", in.Number, in.Currency)
	}
	if in.ForeignMinor > MaxAmountMinor || in.INRPaise > MaxAmountMinor {
		return Invoice{}, fmt.Errorf("invoice %s is larger than this tool will hold", in.Number)
	}
	if in.INRPaise < 0 {
		return Invoice{}, fmt.Errorf("invoice %s cannot have a negative rupee value", in.Number)
	}
	if _, err := ParseRoute(string(in.Route)); err != nil {
		return Invoice{}, err
	}
	if err := in.IGSTRate.Validate("IGST rate"); err != nil {
		return Invoice{}, fmt.Errorf("invoice %s: %w", in.Number, err)
	}
	if err := in.Conditions.Validate(); err != nil {
		return Invoice{}, fmt.Errorf("invoice %s: %w", in.Number, err)
	}
	if in.Rule96AMonths < 0 || in.Rule96AMonths > MaxMonths || in.FEMAMonths < 0 || in.FEMAMonths > MaxMonths {
		return Invoice{}, fmt.Errorf("invoice %s: a realisation period has to be between 1 and %d months", in.Number, MaxMonths)
	}
	if !in.ExtendedTo.Zero() && in.ExtendedTo.Before(in.Date) {
		return Invoice{}, fmt.Errorf("invoice %s: the extended date %s is before the invoice date %s", in.Number, in.ExtendedTo, in.Date)
	}
	if !in.FEMAExtendedTo.Zero() && in.FEMAExtendedTo.Before(in.Date) {
		return Invoice{}, fmt.Errorf("invoice %s: the bank's extended date %s is before the invoice date %s", in.Number, in.FEMAExtendedTo, in.Date)
	}
	if in.Route == RouteIGST && in.IGSTRate == 0 {
		return Invoice{}, fmt.Errorf("invoice %s was exported on payment of integrated tax, so it needs the rate the tax was paid at", in.Number)
	}

	for i, existing := range r.Invoices {
		if key(existing.Number) != key(in.Number) {
			continue
		}
		mapped := r.AllocatedToInvoice(in.Number)
		if mapped > 0 && existing.Currency != in.Currency {
			return Invoice{}, fmt.Errorf("invoice %s has %s mapped to it in %s; unmap the receipts before changing its currency",
				in.Number, FormatMinor(mapped), existing.Currency)
		}
		if mapped > in.ForeignMinor {
			return Invoice{}, fmt.Errorf("invoice %s already has %s %s mapped to it, which is more than the new value of %s",
				in.Number, existing.Currency, FormatMinor(mapped), FormatMinor(in.ForeignMinor))
		}
		r.Invoices[i] = in
		return in, nil
	}

	if len(r.Invoices) >= MaxInvoices {
		return Invoice{}, fmt.Errorf("this register already holds %d invoices, which is as many as the tool keeps", MaxInvoices)
	}
	r.Invoices = append(r.Invoices, in)
	r.Normalise()
	saved, _ := r.FindInvoice(in.Number)
	return saved, nil
}

// RemoveInvoice deletes an invoice and every allocation to it. The receipts
// themselves stay: the money did arrive, and it goes back to being unmapped.
func (r *Register) RemoveInvoice(number string) (int, bool) {
	want := key(number)
	found := false
	kept := r.Invoices[:0]
	for _, inv := range r.Invoices {
		if key(inv.Number) == want {
			found = true
			continue
		}
		kept = append(kept, inv)
	}
	if !found {
		return 0, false
	}
	r.Invoices = kept
	freed := 0
	keptAllocations := r.Allocations[:0]
	for _, a := range r.Allocations {
		if key(a.Invoice) == want {
			freed++
			continue
		}
		keptAllocations = append(keptAllocations, a)
	}
	r.Allocations = keptAllocations
	return freed, true
}

// PutRemittance adds a receipt or replaces the one with the same reference,
// under the same rule as an invoice: an edit cannot leave it smaller than what
// has already been mapped out of it.
func (r *Register) PutRemittance(in Remittance) (Remittance, error) {
	in.Ref = clean(in.Ref)
	in.Remitter = clean(in.Remitter)
	in.PurposeCode = key(in.PurposeCode)
	in.BRCNumber = clean(in.BRCNumber)
	in.Notes = clean(in.Notes)
	in.Currency = NormaliseCurrency(in.Currency)

	if in.Ref == "" {
		return Remittance{}, errors.New("a receipt needs the reference on the bank's advice")
	}
	if in.Date.Zero() {
		return Remittance{}, fmt.Errorf("receipt %s needs the date the bank credited it", in.Ref)
	}
	if err := ValidateCurrency(in.Currency); err != nil {
		return Remittance{}, fmt.Errorf("receipt %s: %w", in.Ref, err)
	}
	if in.GrossMinor <= 0 {
		return Remittance{}, fmt.Errorf("receipt %s needs the amount received in %s", in.Ref, in.Currency)
	}
	if in.ChargesMinor < 0 {
		return Remittance{}, fmt.Errorf("receipt %s cannot have negative bank charges", in.Ref)
	}
	if in.GrossMinor > MaxAmountMinor || in.ChargesMinor > MaxAmountMinor || in.INRCreditedPaise > MaxAmountMinor {
		return Remittance{}, fmt.Errorf("receipt %s is larger than this tool will hold", in.Ref)
	}
	if in.INRCreditedPaise < 0 {
		return Remittance{}, fmt.Errorf("receipt %s cannot have a negative rupee credit", in.Ref)
	}
	if !in.BRCDate.Zero() && in.BRCDate.Before(in.Date) {
		return Remittance{}, fmt.Errorf("receipt %s: the certificate is dated %s, before the money arrived on %s", in.Ref, in.BRCDate, in.Date)
	}

	for i, existing := range r.Remittances {
		if key(existing.Ref) != key(in.Ref) {
			continue
		}
		mapped := r.AllocatedFromRemittance(in.Ref)
		if mapped > 0 && existing.Currency != in.Currency {
			return Remittance{}, fmt.Errorf("receipt %s has %s mapped out of it in %s; unmap it before changing its currency",
				in.Ref, FormatMinor(mapped), existing.Currency)
		}
		if mapped > in.Allocatable() {
			return Remittance{}, fmt.Errorf("receipt %s already has %s %s mapped out of it, which is more than the new amount of %s",
				in.Ref, existing.Currency, FormatMinor(mapped), FormatMinor(in.Allocatable()))
		}
		r.Remittances[i] = in
		return in, nil
	}

	if len(r.Remittances) >= MaxRemittances {
		return Remittance{}, fmt.Errorf("this register already holds %d receipts, which is as many as the tool keeps", MaxRemittances)
	}
	r.Remittances = append(r.Remittances, in)
	r.Normalise()
	saved, _ := r.FindRemittance(in.Ref)
	return saved, nil
}

// RemoveRemittance deletes a receipt and every allocation from it, which puts
// the invoices it was settling back to unrealised.
func (r *Register) RemoveRemittance(ref string) (int, bool) {
	want := key(ref)
	found := false
	kept := r.Remittances[:0]
	for _, rem := range r.Remittances {
		if key(rem.Ref) == want {
			found = true
			continue
		}
		kept = append(kept, rem)
	}
	if !found {
		return 0, false
	}
	r.Remittances = kept
	freed := 0
	keptAllocations := r.Allocations[:0]
	for _, a := range r.Allocations {
		if key(a.Remittance) == want {
			freed++
			continue
		}
		keptAllocations = append(keptAllocations, a)
	}
	r.Allocations = keptAllocations
	return freed, true
}

// Allocate maps an amount of a receipt to an invoice, replacing any existing
// mapping between the same two. An amount of nought removes the mapping.
//
// Four things are checked, and each of them is a way a reconciliation goes
// quietly wrong: the two have to be in the same currency; the amount cannot
// exceed what is left of the receipt; it cannot exceed what is left of the
// invoice; and neither side may be unknown.
func (r *Register) Allocate(a Allocation) error {
	a.Invoice = clean(a.Invoice)
	a.Remittance = clean(a.Remittance)
	a.Notes = clean(a.Notes)

	invoice, ok := r.FindInvoice(a.Invoice)
	if !ok {
		return fmt.Errorf("there is no invoice %s on the register", a.Invoice)
	}
	remittance, ok := r.FindRemittance(a.Remittance)
	if !ok {
		return fmt.Errorf("there is no receipt %s on the register", a.Remittance)
	}
	if a.Minor < 0 {
		return errors.New("an allocation cannot be negative")
	}
	if invoice.Currency != remittance.Currency {
		return fmt.Errorf("invoice %s is in %s and receipt %s is in %s: this tool never converts between currencies, so record the receipt in the currency the invoice was raised in or raise a separate invoice",
			invoice.Number, invoice.Currency, remittance.Ref, remittance.Currency)
	}

	existing := int64(0)
	index := -1
	for i, row := range r.Allocations {
		if key(row.Invoice) == key(a.Invoice) && key(row.Remittance) == key(a.Remittance) {
			existing = row.Minor
			index = i
			break
		}
	}

	freeOnReceipt := remittance.Allocatable() - (r.AllocatedFromRemittance(remittance.Ref) - existing)
	if a.Minor > freeOnReceipt {
		return fmt.Errorf("receipt %s has only %s %s left to map; %s was asked for",
			remittance.Ref, remittance.Currency, FormatMinor(freeOnReceipt), FormatMinor(a.Minor))
	}
	freeOnInvoice := invoice.ForeignMinor - (r.AllocatedToInvoice(invoice.Number) - existing)
	if a.Minor > freeOnInvoice {
		return fmt.Errorf("invoice %s has only %s %s left outstanding; %s was asked for. If the client overpaid, leave the excess unmapped or put it against the next invoice",
			invoice.Number, invoice.Currency, FormatMinor(freeOnInvoice), FormatMinor(a.Minor))
	}

	// Store the canonical references rather than what was typed, so the rows
	// read consistently and a later lookup by either one finds it.
	a.Invoice = invoice.Number
	a.Remittance = remittance.Ref

	switch {
	case a.Minor == 0 && index >= 0:
		r.Allocations = append(r.Allocations[:index], r.Allocations[index+1:]...)
	case a.Minor == 0:
		// Nothing to do: removing a mapping that is not there is not an error.
	case index >= 0:
		r.Allocations[index] = a
	default:
		r.Allocations = append(r.Allocations, a)
	}
	return nil
}

// PutLUT records a Letter of Undertaking for a financial year, replacing the
// one already held for that year.
func (r *Register) PutLUT(in LUT) (LUT, error) {
	in.ARN = clean(in.ARN)
	in.Notes = clean(in.Notes)
	if in.FinancialYear == 0 {
		return LUT{}, errors.New("a Letter of Undertaking needs the financial year it was furnished for")
	}
	if in.FinancialYear < 2017 || in.FinancialYear > 2200 {
		return LUT{}, fmt.Errorf("%s is not a financial year this tool will record", in.FinancialYear)
	}
	if in.FiledOn.Zero() {
		return LUT{}, errors.New("a Letter of Undertaking needs the date it was furnished: rule 96A wants it furnished before the export, so the date is what decides which invoices it covers")
	}
	for i, existing := range r.LUTs {
		if existing.FinancialYear == in.FinancialYear {
			r.LUTs[i] = in
			return in, nil
		}
	}
	r.LUTs = append(r.LUTs, in)
	r.Normalise()
	return in, nil
}

// RemoveLUT deletes the record for a financial year.
func (r *Register) RemoveLUT(fy FinancialYear) bool {
	kept := r.LUTs[:0]
	found := false
	for _, l := range r.LUTs {
		if l.FinancialYear == fy {
			found = true
			continue
		}
		kept = append(kept, l)
	}
	r.LUTs = kept
	return found
}

// Currencies lists every currency on the register, so the interface can show
// exposure per currency without ever adding two of them together.
func (r *Register) Currencies() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, inv := range r.Invoices {
		if !seen[inv.Currency] {
			seen[inv.Currency] = true
			out = append(out, inv.Currency)
		}
	}
	for _, rem := range r.Remittances {
		if !seen[rem.Currency] {
			seen[rem.Currency] = true
			out = append(out, rem.Currency)
		}
	}
	sort.Strings(out)
	return out
}

// Clients lists every client on the register.
func (r *Register) Clients() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, inv := range r.Invoices {
		if inv.Client != "" && !seen[key(inv.Client)] {
			seen[key(inv.Client)] = true
			out = append(out, inv.Client)
		}
	}
	sort.Strings(out)
	return out
}

// ValidateGSTIN checks the shape of a GSTIN: fifteen characters, a two-digit
// state code, a ten-character PAN, then the entity number, a letter and the
// check character.
//
// The shape only. Verifying the check character is a sibling tool's job and
// the two would be two places for the same arithmetic; here a GSTIN is a label
// printed on the returns, not something the tool computes with.
func ValidateGSTIN(raw string) error {
	gstin := key(raw)
	if gstin == "" {
		return nil // optional: the tool is useful before the registration is to hand
	}
	if len(gstin) != 15 {
		return fmt.Errorf("a GSTIN is 15 characters; %q is %d", raw, len(gstin))
	}
	isDigit := func(b byte) bool { return b >= '0' && b <= '9' }
	isLetter := func(b byte) bool { return b >= 'A' && b <= 'Z' }
	for i := 0; i < 15; i++ {
		b := gstin[i]
		switch {
		case i < 2:
			if !isDigit(b) {
				return fmt.Errorf("a GSTIN starts with a two-digit state code; %q does not", raw)
			}
		case i < 7, i == 11:
			if !isLetter(b) {
				return fmt.Errorf("%q does not have a PAN in positions 3 to 12", raw)
			}
		case i < 11:
			if !isDigit(b) {
				return fmt.Errorf("%q does not have a PAN in positions 3 to 12", raw)
			}
		default:
			if !isDigit(b) && !isLetter(b) {
				return fmt.Errorf("%q has a character in it that a GSTIN cannot hold", raw)
			}
		}
	}
	return nil
}
