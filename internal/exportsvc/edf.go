package exportsvc

import (
	"fmt"
	"strings"
)

// The Export Declaration Form for services, one line per month of invoices.
// The rule, its source and its figures are in params.go. The tool files
// nothing: it says which months need a declaration and keeps the owner's mark.

// EDFMark records that a month was dealt with, and which invoices it covered,
// so that an invoice added to the month later is not taken as declared.
type EDFMark struct {
	On       Date     `json:"on"`
	Invoices []string `json:"invoices"`
}

// EDFMonth is one month of invoices and where its declaration stands.
type EDFMonth struct {
	Period      string `json:"period"`
	PeriodLabel string `json:"periodLabel"`
	Due         Date   `json:"due"`
	Invoices    int    `json:"invoices"`
	State       string `json:"state"` // done | file | past | receipt-details
	StateLabel  string `json:"stateLabel"`
	Text        string `json:"text"`
}

// edfInvoices are the invoices of a month that need a declaration. FEMA has no
// intermediary or place of supply test, so only a client in India drops out.
func (r *Register) edfInvoices(p ReturnPeriod) []Invoice {
	out := []Invoice{}
	for _, inv := range r.Invoices {
		if ReturnPeriodOf(inv.Date) == p && !inv.Date.Before(EDFFrom) && inv.Conditions.RecipientOutsideIndia != AnswerNo {
			out = append(out, inv)
		}
	}
	return out
}

// EDFMonths lists every month up to a date that needs a declaration, newest
// first.
func (r *Register) EDFMonths(asOf Date) []EDFMonth {
	out := []EDFMonth{}
	for _, p := range r.Periods() {
		invoices := r.edfInvoices(p)
		if len(invoices) == 0 || ReturnPeriodOf(asOf).Before(p) {
			continue
		}
		out = append(out, r.edfMonth(p, invoices, asOf))
	}
	return out
}

func (r *Register) edfMonth(p ReturnPeriod, invoices []Invoice, asOf Date) EDFMonth {
	monthEnd := NewDate(p.Year, p.Month, DaysInMonth(p.Year, p.Month))
	m := EDFMonth{Period: p.String(), PeriodLabel: p.Label(), Due: AddDays(monthEnd, EDFDays), Invoices: len(invoices)}

	mark, marked := r.EDFDone[p.String()]
	covered := map[string]bool{}
	for _, number := range mark.Invoices {
		covered[key(number)] = true
	}
	added, noValue, unvalued := []string{}, 0, map[string]bool{}
	large := false
	for _, inv := range invoices {
		if !covered[key(inv.Number)] {
			added = append(added, inv.Number)
		}
		if inv.INRPaise == 0 {
			noValue++
		}
		if inv.INRPaise > EDFReceiptINRPaise {
			large = true
		}
		for _, a := range r.AllocationsForInvoice(inv.Number) {
			rem, ok := r.FindRemittance(a.Remittance)
			if !ok {
				continue
			}
			paise := rem.INRCreditedPaise
			if paise == 0 && rem.Currency == "INR" {
				paise = rem.GrossMinor
			}
			if paise > EDFReceiptINRPaise {
				large = true
			}
			if paise == 0 {
				unvalued[key(rem.Ref)] = true
			}
		}
	}
	noValue += len(unvalued)
	if marked && len(added) == 0 {
		m.State, m.StateLabel = "done", "Dealt with"
		m.Text = fmt.Sprintf("You marked this month as dealt with on %s.", mark.On)
		if large {
			m.Text += " An invoice or receipt here is above ₹10,00,000. Where one receipt is above that, a company, LLP or partnership needs the form itself: the receipt details are not enough."
		}
		return m
	}

	file := fmt.Sprintf("file one Export Declaration Form for the month by %s, or, for a service that is not software (designs, drawings, databases, audio, video and other information sent electronically count as software), by the day the payment is received. The bank can allow more time.", m.Due)
	if large {
		m.State, m.StateLabel = "file", "EDF by "+m.Due.String()
		m.Text = "An invoice or receipt here is above ₹10,00,000. Where one receipt is above that, a company, LLP or partnership has to " + file + " A resident individual, sole proprietors included, does not: giving the bank the receipt details counts as the declaration."
		if asOf.After(m.Due) {
			m.State, m.StateLabel = "past", "30 days over on "+m.Due.String()
		}
	} else {
		m.State, m.StateLabel = "receipt-details", "Give the bank the receipt details"
		m.Text = "No invoice or receipt here is above ₹10,00,000. Giving the bank the receipt details counts as the declaration. If one receipt above ₹10,00,000 will cover several invoices, a company, LLP or partnership has to " + file
		if noValue > 0 {
			m.Text = fmt.Sprintf("%d invoice(s) or receipt(s) have no rupee value, so check them against the limit yourself. ", noValue) + strings.Replace(m.Text, "No invoice or receipt here is", "Nothing else recorded here is", 1)
		}
	}
	if marked {
		m.Text = fmt.Sprintf("You marked this month on %s, but %s came after that. ", mark.On, strings.Join(added, ", ")) + m.Text
	}
	return m
}

// MarkEDF marks a month as dealt with, or takes the mark away.
func (r *Register) MarkEDF(p ReturnPeriod, done bool, on Date) error {
	if !done {
		delete(r.EDFDone, p.String())
		return nil
	}
	invoices := r.edfInvoices(p)
	if len(invoices) == 0 {
		return fmt.Errorf("no invoice in %s needs an export declaration", p.Label())
	}
	mark := EDFMark{On: on, Invoices: []string{}}
	for _, inv := range invoices {
		mark.Invoices = append(mark.Invoices, inv.Number)
	}
	if r.EDFDone == nil {
		r.EDFDone = map[string]EDFMark{}
	}
	r.EDFDone[p.String()] = mark
	return nil
}
