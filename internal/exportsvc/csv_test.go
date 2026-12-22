package exportsvc

import (
	"strings"
	"testing"
	"time"
)

func TestInvoicesRoundTripThroughCSV(t *testing.T) {
	r := worksheetRegister(t)
	r.Invoices[0].FEMAExtendedTo = MustParseDate("2027-12-31")
	var out strings.Builder
	if err := WriteInvoicesCSV(&out, r); err != nil {
		t.Fatalf("WriteInvoicesCSV: %v", err)
	}

	back, warnings, err := ReadInvoicesCSV(strings.NewReader(out.String()))
	if err != nil {
		t.Fatalf("ReadInvoicesCSV: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings on our own output: %v", warnings)
	}
	if len(back) != len(r.Invoices) {
		t.Fatalf("read %d invoices, wrote %d", len(back), len(r.Invoices))
	}

	fresh := New()
	for _, inv := range back {
		if _, err := fresh.PutInvoice(inv); err != nil {
			t.Fatalf("the register refused an invoice it had just written: %v", err)
		}
	}
	for i, want := range r.Invoices {
		got := fresh.Invoices[i]
		if got.Number != want.Number || got.Date != want.Date || got.Currency != want.Currency ||
			got.ForeignMinor != want.ForeignMinor || got.INRPaise != want.INRPaise ||
			got.Route != want.Route || got.IGSTRate != want.IGSTRate || got.Conditions != want.Conditions ||
			got.FEMAExtendedTo != want.FEMAExtendedTo {
			t.Errorf("invoice %s did not survive the round trip:\n got %+v\nwant %+v", want.Number, got, want)
		}
	}
}

func TestRemittancesRoundTripThroughCSV(t *testing.T) {
	r := sample(t)
	rem, _ := r.FindRemittance("FIRC-001")
	rem.ChargesMinor = 2500
	rem.INRCreditedPaise = 24750000
	rem.PurposeCode = "P0000"
	rem.BRCNumber = "BRC/1"
	rem.BRCDate = MustParseDate("2026-05-25")
	if _, err := r.PutRemittance(rem); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}

	var out strings.Builder
	if err := WriteRemittancesCSV(&out, r); err != nil {
		t.Fatalf("WriteRemittancesCSV: %v", err)
	}
	back, warnings, err := ReadRemittancesCSV(strings.NewReader(out.String()))
	if err != nil || len(warnings) != 0 {
		t.Fatalf("ReadRemittancesCSV: %v, %v", err, warnings)
	}
	if len(back) != 1 {
		t.Fatalf("read %d receipts", len(back))
	}
	if back[0] != rem {
		t.Errorf("the receipt did not survive the round trip:\n got %+v\nwant %+v", back[0], rem)
	}
}

func TestABadRowIsAWarningNotARefusedFile(t *testing.T) {
	csv := strings.Join([]string{
		"invoice,date,client,currency,value,inr_value,route",
		"A-1,2026-04-10,Acme,USD,5000.00,415000.00,lut",
		"A-2,2026-02-30,Acme,USD,1000.00,83000.00,lut", // no such day
		"A-3,2026-04-12,Acme,USD,abc,83000.00,lut",     // not an amount
		"A-4,2026-04-13,Acme,USD,1000.00,83000.00,mystery",
		"",
		"A-5,2026-04-14,Acme,USD,1000.00,83000.00,igst",
	}, "\n")
	invoices, warnings, err := ReadInvoicesCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("ReadInvoicesCSV refused the whole file: %v", err)
	}
	if len(invoices) != 2 {
		t.Fatalf("read %d good invoices, want A-1 and A-5: %+v", len(invoices), invoices)
	}
	if len(warnings) != 3 {
		t.Fatalf("warnings = %v", warnings)
	}
	for _, want := range []string{"line 3", "line 4", "line 5"} {
		if !strings.Contains(strings.Join(warnings, " "), want) {
			t.Errorf("the warnings should name the line, got %v", warnings)
		}
	}
	if invoices[1].Route != RouteIGST {
		t.Errorf("the blank line should be skipped without shifting anything: %+v", invoices[1])
	}
}

func TestReadAcceptsPastedSpreadsheetColumns(t *testing.T) {
	// Tab separated, with the header names a billing export actually uses.
	pasted := "Invoice No.\tInvoice Date\tCustomer\tCurrency\tInvoice Value\tValue INR\n" +
		"INV-9\t2026-04-10\tAcme Software Inc\tUSD\t5,000.00\t4,15,000.00\n"
	invoices, warnings, err := ReadInvoicesCSV(strings.NewReader(pasted))
	if err != nil {
		t.Fatalf("ReadInvoicesCSV: %v", err)
	}
	if len(warnings) != 0 || len(invoices) != 1 {
		t.Fatalf("read %+v with warnings %v", invoices, warnings)
	}
	got := invoices[0]
	if got.Number != "INV-9" || got.Client != "Acme Software Inc" || got.ForeignMinor != 500000 || got.INRPaise != 41500000 {
		t.Errorf("read %+v", got)
	}
	if got.Route != RouteLUT {
		t.Errorf("a missing route should default to the LUT route, got %q", got.Route)
	}
}

func TestReadNeedsAHeaderItRecognises(t *testing.T) {
	if _, _, err := ReadInvoicesCSV(strings.NewReader("a,b,c\n1,2,3\n")); err == nil {
		t.Error("a file with no invoice column was accepted")
	} else if !strings.Contains(err.Error(), "invoice") {
		t.Errorf("the error should say which column is needed: %v", err)
	}
	if _, _, err := ReadInvoicesCSV(strings.NewReader("   ")); err == nil {
		t.Error("an empty file was accepted")
	}
	if _, _, err := ReadRemittancesCSV(strings.NewReader("invoice,date\nA,2026-04-01\n")); err == nil {
		t.Error("the invoice file was accepted as a receipts file")
	}
}

func TestAByteOrderMarkDoesNotBreakTheHeader(t *testing.T) {
	withBOM := "\ufeffreference,date,remitter,currency,amount\nFIRC-9,2026-05-01,Acme,USD,3000.00\n"
	receipts, warnings, err := ReadRemittancesCSV(strings.NewReader(withBOM))
	if err != nil || len(warnings) != 0 || len(receipts) != 1 {
		t.Fatalf("read %+v with %v, %v", receipts, warnings, err)
	}
	if receipts[0].Ref != "FIRC-9" || receipts[0].GrossMinor != 300000 {
		t.Errorf("read %+v", receipts[0])
	}
}

func TestBoardCSVCarriesBothDeadlines(t *testing.T) {
	r := sample(t)
	var out strings.Builder
	if err := WriteBoardCSV(&out, r.Board(MustParseDate("2026-06-01"))); err != nil {
		t.Fatalf("WriteBoardCSV: %v", err)
	}
	text := out.String()
	for _, want := range []string{"rule96a_due", "fema_due", "2027-07-10", "INV-2026-001", "5,000.00"} {
		if !strings.Contains(text, want) {
			t.Errorf("the board CSV is missing %q:\n%s", want, text)
		}
	}
}

func TestWorksheetCSVCarriesTheTotalsAndTheExcludedRows(t *testing.T) {
	r := worksheetRegister(t)
	sheet := r.Worksheet(ReturnPeriod{Year: 2026, Month: time.April}, MustParseDate("2026-05-10"))
	var out strings.Builder
	if err := WriteWorksheetCSV(&out, sheet); err != nil {
		t.Fatalf("WriteWorksheetCSV: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"FORM GSTR-1 Table 6A worksheet", "April 2026", "WPAY", "WOPAY",
		"Table 6A total", "5,81,000.00", "GSTR-3B Table 3.1(b) zero rated",
		"Left out of Table 6A by this tool", "INV-2026-003", "Check before filing",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the worksheet CSV is missing %q:\n%s", want, text)
		}
	}
}
