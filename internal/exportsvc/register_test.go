package exportsvc

import (
	"strings"
	"testing"
)

// sample builds a register with one LUT, one invoice and one receipt, which is
// the shape most of these tests want.
func sample(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Business = Business{LegalName: "Vayu Design LLP", GSTIN: "29AAPFU0939F1Z5", ADBank: "A bank"}
	if _, err := r.PutLUT(LUT{FinancialYear: 2026, ARN: "AD290426000000X", FiledOn: MustParseDate("2026-04-02")}); err != nil {
		t.Fatalf("PutLUT: %v", err)
	}
	if _, err := r.PutInvoice(Invoice{
		Number:       "INV-2026-001",
		Date:         MustParseDate("2026-04-10"),
		Client:       "Acme Software Inc",
		Currency:     "USD",
		ForeignMinor: 500000,   // USD 5,000.00
		INRPaise:     41500000, // INR 4,15,000.00
		Route:        RouteLUT,
		IGSTRate:     1800,
		Conditions:   allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	if _, err := r.PutRemittance(Remittance{
		Ref:        "FIRC-001",
		Date:       MustParseDate("2026-05-20"),
		Remitter:   "ACME SOFTWARE INC",
		Currency:   "USD",
		GrossMinor: 300000, // USD 3,000.00
	}); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}
	return r
}

func TestPutInvoiceRefusesWhatItCannotUse(t *testing.T) {
	r := New()
	good := Invoice{
		Number: "A1", Date: MustParseDate("2026-04-10"), Client: "A client",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT,
	}
	cases := []struct {
		name  string
		edit  func(Invoice) Invoice
		wants string
	}{
		{"no number", func(i Invoice) Invoice { i.Number = " "; return i }, "number"},
		{"no date", func(i Invoice) Invoice { i.Date = Date{}; return i }, "date"},
		{"no client", func(i Invoice) Invoice { i.Client = ""; return i }, "client"},
		{"no currency", func(i Invoice) Invoice { i.Currency = ""; return i }, "currency"},
		{"bad currency", func(i Invoice) Invoice { i.Currency = "DOLLAR"; return i }, "three-letter"},
		{"no value", func(i Invoice) Invoice { i.ForeignMinor = 0; return i }, "value"},
		{"negative rupees", func(i Invoice) Invoice { i.INRPaise = -1; return i }, "negative"},
		{"igst route with no rate", func(i Invoice) Invoice { i.Route = RouteIGST; return i }, "rate"},
		{"extension before the invoice", func(i Invoice) Invoice {
			i.ExtendedTo = MustParseDate("2026-01-01")
			return i
		}, "before the invoice date"},
		{"a silly period", func(i Invoice) Invoice { i.Rule96AMonths = 500; return i }, "months"},
		{"a rate over 100%", func(i Invoice) Invoice { i.IGSTRate = 20000; return i }, "100 per cent"},
	}
	for _, c := range cases {
		if _, err := r.PutInvoice(c.edit(good)); err == nil {
			t.Errorf("%s was accepted", c.name)
		} else if !strings.Contains(err.Error(), c.wants) {
			t.Errorf("%s: error %q does not mention %q", c.name, err, c.wants)
		}
	}
	if _, err := r.PutInvoice(good); err != nil {
		t.Fatalf("the good invoice was refused: %v", err)
	}
	if len(r.Invoices) != 1 {
		t.Fatalf("%d invoices on the register, want 1", len(r.Invoices))
	}
}

func TestInvoiceNumbersAreOneCase(t *testing.T) {
	r := sample(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "inv-2026-001 ", Date: MustParseDate("2026-04-10"), Client: "Acme Software Inc",
		Currency: "USD", ForeignMinor: 600000, INRPaise: 1, Route: RouteLUT,
	}); err != nil {
		t.Fatalf("replacing an invoice by a differently-cased number: %v", err)
	}
	if len(r.Invoices) != 1 {
		t.Fatalf("%d invoices; \"inv-2026-001\" and \"INV-2026-001\" are the same invoice", len(r.Invoices))
	}
	if got, _ := r.FindInvoice("INV-2026-001"); got.ForeignMinor != 600000 {
		t.Errorf("the invoice was not replaced: %v", got)
	}
}

func TestAllocationStaysInsideBothSides(t *testing.T) {
	r := sample(t)
	// More than the receipt holds.
	err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 400000})
	if err == nil || !strings.Contains(err.Error(), "left to map") {
		t.Fatalf("mapping more than the receipt holds: %v", err)
	}
	// Inside both: fine.
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 300000}); err != nil {
		t.Fatalf("a good allocation was refused: %v", err)
	}
	if got := r.AllocatedToInvoice("INV-2026-001"); got != 300000 {
		t.Errorf("allocated %s to the invoice", FormatMinor(got))
	}
	// A second receipt cannot push the invoice past its own value.
	if _, err := r.PutRemittance(Remittance{
		Ref: "FIRC-002", Date: MustParseDate("2026-06-01"), Remitter: "ACME SOFTWARE INC",
		Currency: "USD", GrossMinor: 500000,
	}); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}
	err = r.Allocate(Allocation{Remittance: "FIRC-002", Invoice: "INV-2026-001", Minor: 300000})
	if err == nil || !strings.Contains(err.Error(), "outstanding") {
		t.Fatalf("mapping more than the invoice is worth: %v", err)
	}
	if err := r.Allocate(Allocation{Remittance: "FIRC-002", Invoice: "INV-2026-001", Minor: 200000}); err != nil {
		t.Fatalf("settling the rest of the invoice: %v", err)
	}
	if got := r.AllocatedToInvoice("INV-2026-001"); got != 500000 {
		t.Errorf("the invoice should now be settled in full, got %s", FormatMinor(got))
	}
	// Re-mapping the same pair replaces rather than adds.
	if err := r.Allocate(Allocation{Remittance: "FIRC-002", Invoice: "INV-2026-001", Minor: 100000}); err != nil {
		t.Fatalf("reducing an allocation: %v", err)
	}
	if got := r.AllocatedToInvoice("INV-2026-001"); got != 400000 {
		t.Errorf("after reducing the second mapping the invoice has %s", FormatMinor(got))
	}
	// Nought removes it.
	if err := r.Allocate(Allocation{Remittance: "FIRC-002", Invoice: "INV-2026-001", Minor: 0}); err != nil {
		t.Fatalf("removing an allocation: %v", err)
	}
	if len(r.AllocationsForRemittance("FIRC-002")) != 0 {
		t.Error("an allocation of nought should remove the mapping")
	}
}

func TestAllocationNeverCrossesCurrencies(t *testing.T) {
	r := sample(t)
	if _, err := r.PutRemittance(Remittance{
		Ref: "EUR-1", Date: MustParseDate("2026-05-01"), Remitter: "Acme",
		Currency: "EUR", GrossMinor: 100000,
	}); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}
	err := r.Allocate(Allocation{Remittance: "EUR-1", Invoice: "INV-2026-001", Minor: 100})
	if err == nil || !strings.Contains(err.Error(), "never converts") {
		t.Fatalf("a euro receipt was mapped to a dollar invoice: %v", err)
	}
}

func TestBankChargesDeductedAbroadCountTowardsRealisation(t *testing.T) {
	r := sample(t)
	// USD 3,000 arrived with USD 25 taken off by the correspondent bank: the
	// client paid 3,025 and that is what settles the invoice.
	rem, _ := r.FindRemittance("FIRC-001")
	rem.ChargesMinor = 2500
	if _, err := r.PutRemittance(rem); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}
	if got := rem.Allocatable(); got != 302500 {
		t.Fatalf("allocatable = %s, want 3,025.00", FormatMinor(got))
	}
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 302500}); err != nil {
		t.Fatalf("mapping the gross: %v", err)
	}
}

func TestAnEditCannotOrphanMoneyAlreadyMapped(t *testing.T) {
	r := sample(t)
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 300000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	inv, _ := r.FindInvoice("INV-2026-001")

	smaller := inv
	smaller.ForeignMinor = 100000
	if _, err := r.PutInvoice(smaller); err == nil || !strings.Contains(err.Error(), "already has") {
		t.Fatalf("shrinking an invoice below what is mapped to it: %v", err)
	}
	other := inv
	other.Currency = "EUR"
	if _, err := r.PutInvoice(other); err == nil || !strings.Contains(err.Error(), "unmap") {
		t.Fatalf("changing the currency under a mapping: %v", err)
	}

	rem, _ := r.FindRemittance("FIRC-001")
	rem.GrossMinor = 100000
	if _, err := r.PutRemittance(rem); err == nil || !strings.Contains(err.Error(), "already has") {
		t.Fatalf("shrinking a receipt below what is mapped out of it: %v", err)
	}

	// Growing either side is fine.
	bigger := inv
	bigger.ForeignMinor = 900000
	if _, err := r.PutInvoice(bigger); err != nil {
		t.Fatalf("growing an invoice: %v", err)
	}
}

func TestRemovingEitherSideTakesTheMappingWithIt(t *testing.T) {
	r := sample(t)
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 300000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	freed, ok := r.RemoveInvoice("INV-2026-001")
	if !ok || freed != 1 {
		t.Fatalf("RemoveInvoice freed %d mappings, ok=%v", freed, ok)
	}
	if len(r.Allocations) != 0 {
		t.Error("the mapping should have gone with the invoice")
	}
	if _, ok := r.FindRemittance("FIRC-001"); !ok {
		t.Error("the receipt itself should stay: the money did arrive")
	}
	if got := r.AllocatedFromRemittance("FIRC-001"); got != 0 {
		t.Errorf("the receipt should be unmapped again, got %s", FormatMinor(got))
	}
	if _, ok := r.RemoveInvoice("INV-2026-001"); ok {
		t.Error("removing it twice should report nothing found")
	}
}

func TestNormaliseDropsOrphanedAllocationsAndTidiesText(t *testing.T) {
	r := New()
	r.Allocations = []Allocation{{Remittance: "GONE", Invoice: "ALSO-GONE", Minor: 100}}
	r.Business.LegalName = "  Vayu   Design\tLLP  "
	r.Settings.Rule96AMonths = 0 // a hand-edited file
	r.Settings.FEMAMonths = 9999
	r.Normalise()
	if len(r.Allocations) != 0 {
		t.Error("an allocation pointing at nothing should be dropped")
	}
	if r.Business.LegalName != "Vayu   Design LLP" {
		t.Errorf("legal name = %q", r.Business.LegalName)
	}
	if r.Settings.Rule96AMonths != DefaultRule96AMonths || r.Settings.FEMAMonths != DefaultFEMAMonths {
		t.Errorf("a nonsense period should fall back to the default, got %d and %d", r.Settings.Rule96AMonths, r.Settings.FEMAMonths)
	}
}

func TestSettingsValidate(t *testing.T) {
	good := DefaultSettings()
	if err := good.Validate(); err != nil {
		t.Fatalf("the shipped settings do not validate: %v", err)
	}
	cases := []struct {
		name string
		edit func(Settings) Settings
	}{
		{"no realisation period", func(s Settings) Settings { s.Rule96AMonths = 0; return s }},
		{"a century of FEMA", func(s Settings) Settings { s.FEMAMonths = 5000; return s }},
		{"interest over 100%", func(s Settings) Settings { s.InterestRate = 20000; return s }},
		{"warnings the wrong way round", func(s Settings) Settings { s.WatchDays = 5; s.UrgentDays = 90; return s }},
		{"LUT reminders the wrong way round", func(s Settings) Settings { s.LUTReminderDays = 2; s.LUTUrgentDays = 40; return s }},
		{"a bad default currency", func(s Settings) Settings { s.DefaultCurrency = "DOLLARS"; return s }},
		{"a year of 400 days", func(s Settings) Settings { s.DaysInYear = 400; return s }},
	}
	for _, c := range cases {
		if err := c.edit(good).Validate(); err == nil {
			t.Errorf("%s was accepted", c.name)
		}
	}
}

func TestPutLUTNeedsTheDateItWasFurnished(t *testing.T) {
	r := New()
	if _, err := r.PutLUT(LUT{FinancialYear: 2026, ARN: "X"}); err == nil {
		t.Error("an LUT with no filing date was accepted; the date is what decides which invoices it covers")
	}
	if _, err := r.PutLUT(LUT{FiledOn: MustParseDate("2026-04-01")}); err == nil {
		t.Error("an LUT with no financial year was accepted")
	}
	if _, err := r.PutLUT(LUT{FinancialYear: 2026, FiledOn: MustParseDate("2026-04-02"), ARN: "A"}); err != nil {
		t.Fatalf("PutLUT: %v", err)
	}
	if _, err := r.PutLUT(LUT{FinancialYear: 2026, FiledOn: MustParseDate("2026-04-03"), ARN: "B"}); err != nil {
		t.Fatalf("replacing an LUT: %v", err)
	}
	if len(r.LUTs) != 1 {
		t.Fatalf("%d LUTs for one year", len(r.LUTs))
	}
	if got, _ := r.FindLUT(2026); got.ARN != "B" {
		t.Errorf("the LUT was not replaced: %v", got)
	}
	if !r.RemoveLUT(2026) || len(r.LUTs) != 0 {
		t.Error("RemoveLUT did not remove it")
	}
}

func TestValidateGSTINChecksShapeOnly(t *testing.T) {
	// The structure, checked against the sample GSTIN published with the
	// format: two digits, a ten-character PAN, then three more characters.
	if err := ValidateGSTIN("27AAPFU0939F1ZV"); err != nil {
		t.Errorf("a well-formed GSTIN was refused: %v", err)
	}
	if err := ValidateGSTIN(""); err != nil {
		t.Errorf("an absent GSTIN is allowed: %v", err)
	}
	for _, bad := range []string{"27AAPFU0939F1Z", "AAPFU0939F1ZV27", "27AAPFU09391F1ZV", "27AA#FU0939F1ZV"} {
		if err := ValidateGSTIN(bad); err == nil {
			t.Errorf("ValidateGSTIN(%q) was accepted", bad)
		}
	}
}

func TestCurrenciesAndClients(t *testing.T) {
	r := sample(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-002", Date: MustParseDate("2026-05-01"), Client: "Bonn Verlag GmbH",
		Currency: "EUR", ForeignMinor: 200000, INRPaise: 1800000, Route: RouteLUT,
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	got := r.Currencies()
	if len(got) != 2 || got[0] != "EUR" || got[1] != "USD" {
		t.Errorf("Currencies() = %v", got)
	}
	clients := r.Clients()
	if len(clients) != 2 {
		t.Errorf("Clients() = %v", clients)
	}
}
