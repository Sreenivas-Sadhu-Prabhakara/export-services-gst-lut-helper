package exportsvc

import (
	"strings"
	"testing"
)

func edfRegister(t *testing.T) *Register {
	t.Helper()
	r := New()
	for _, inv := range []Invoice{
		{Number: "SEP", Date: MustParseDate("2026-09-30"), INRPaise: 200000000},
		{Number: "OCT", Date: MustParseDate("2026-10-01"), INRPaise: 100000001}, // one paisa over ten lakh
		{Number: "NOV", Date: MustParseDate("2026-11-30"), INRPaise: 100000000}, // ten lakh exactly
	} {
		inv.Client, inv.Currency, inv.ForeignMinor, inv.Conditions = "Acme", "USD", 1000000, allMet()
		if _, err := r.PutInvoice(inv); err != nil {
			t.Fatalf("PutInvoice: %v", err)
		}
	}
	return r
}

func TestEDFStartsInOctober2026(t *testing.T) {
	r := edfRegister(t)
	months := r.EDFMonths(MustParseDate("2026-11-30"))
	if len(months) != 2 || months[0].Period != "2026-11" || months[1].Period != "2026-10" {
		t.Fatalf("September needs no declaration, October and November do: %+v", months)
	}
	nov, oct := months[0], months[1]
	if oct.Due.String() != "2026-11-30" || nov.Due.String() != "2026-12-30" {
		t.Errorf("30 days from the end of the month: %s and %s", oct.Due, nov.Due)
	}
	if oct.State != "file" || nov.State != "receipt-details" {
		t.Errorf("above ten lakh: %q; ten lakh exactly: %q", oct.State, nov.State)
	}
	if !strings.Contains(oct.Text, "sole proprietors included, does not") {
		t.Errorf("the individual's exception is missing: %q", oct.Text)
	}
	if got := r.EDFMonths(MustParseDate("2026-12-01"))[1].State; got != "past" {
		t.Errorf("the day after it is due: %q", got)
	}
	if got := len(r.EDFMonths(MustParseDate("2026-10-31"))); got != 1 {
		t.Errorf("a month still to come is listed: %d", got)
	}
}

func TestEDFMarkDoesNotCoverALaterInvoice(t *testing.T) {
	r := edfRegister(t)
	oct, day := ReturnPeriod{Year: 2026, Month: 10}, MustParseDate("2026-11-20")
	if err := r.MarkEDF(oct, true, day); err != nil {
		t.Fatalf("MarkEDF: %v", err)
	}
	if got := r.EDFMonths(day)[1].State; got != "done" {
		t.Fatalf("marked, got %q", got)
	}
	if _, err := r.PutInvoice(Invoice{Number: "OCT-2", Date: MustParseDate("2026-10-20"), Client: "Acme", Currency: "USD", ForeignMinor: 100}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	got := r.EDFMonths(day)[1]
	if got.State == "done" || !strings.Contains(got.Text, "OCT-2 came after") {
		t.Errorf("an invoice added after the mark is not declared: %+v", got)
	}
	if err := r.MarkEDF(ReturnPeriod{Year: 2026, Month: 9}, true, day); err == nil {
		t.Error("a month that needs nothing was marked")
	}
}

func TestEDFDoesNotVouchForAReceiptWithNoRupeeValue(t *testing.T) {
	r := New()
	day := MustParseDate("2026-12-10")
	for _, n := range []string{"A", "B", "C"} {
		if _, err := r.PutInvoice(Invoice{Number: n, Date: MustParseDate("2026-11-05"), Client: "Acme", Currency: "USD", ForeignMinor: 500000, INRPaise: 41500000}); err != nil {
			t.Fatalf("PutInvoice: %v", err)
		}
	}
	rem := Remittance{Ref: "WIRE", Date: day, Currency: "USD", GrossMinor: 1500000}
	put := func() {
		t.Helper()
		if _, err := r.PutRemittance(rem); err != nil {
			t.Fatalf("PutRemittance: %v", err)
		}
	}
	put()
	for _, n := range []string{"A", "B", "C"} {
		if err := r.Allocate(Allocation{Remittance: "WIRE", Invoice: n, Minor: 500000}); err != nil {
			t.Fatalf("Allocate: %v", err)
		}
	}
	nov := ReturnPeriod{Year: 2026, Month: 11}
	if got := r.EDFMonths(day)[0]; !strings.HasPrefix(got.Text, "1 invoice(s) or receipt(s) have no rupee value") {
		t.Errorf("one wire of unknown rupee value covers the month: %q", got.Text)
	}
	if err := r.MarkEDF(nov, true, day); err != nil {
		t.Fatalf("MarkEDF: %v", err)
	}
	rem.INRCreditedPaise = 124500000
	put()
	if got := r.EDFMonths(day)[0]; got.State != "done" || !strings.Contains(got.Text, "needs the form itself") {
		t.Errorf("a mark made before the large receipt was known: %+v", got)
	}
	_ = r.MarkEDF(nov, false, day)
	if got := r.EDFMonths(day)[0]; got.State != "file" || !strings.Contains(got.Text, "designs, drawings") {
		t.Errorf("a receipt above ten lakh: %+v", got)
	}
}
