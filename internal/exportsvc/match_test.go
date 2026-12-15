package exportsvc

import (
	"strings"
	"testing"
)

func TestBothClocksRunFromTheInvoiceDate(t *testing.T) {
	r := sample(t)
	inv, _ := r.FindInvoice("INV-2026-001")
	row := r.Realise(inv, MustParseDate("2026-05-01"))

	if row.Rule96ADue.String() != "2027-04-10" {
		t.Errorf("rule 96A due = %s, want 2027-04-10 (invoice date plus 12 months)", row.Rule96ADue)
	}
	if row.Rule96APayBy.String() != "2027-04-25" {
		t.Errorf("pay by = %s, want 2027-04-25 (15 days after)", row.Rule96APayBy)
	}
	if row.FEMADue.String() != "2027-01-10" {
		t.Errorf("FEMA due = %s, want 2027-01-10 (invoice date plus 9 months)", row.FEMADue)
	}
	if row.EarliestDue != row.FEMADue {
		t.Errorf("the earlier of the two is %s", row.EarliestDue)
	}
	if row.DaysToEarliest != DaysBetween(MustParseDate("2026-05-01"), row.FEMADue) {
		t.Errorf("days to earliest = %d", row.DaysToEarliest)
	}
	if !strings.Contains(row.FEMABasis, "check current rules") {
		t.Errorf("the FEMA basis has to say the period is a default: %q", row.FEMABasis)
	}
}

func TestAPerInvoicePeriodAndAnExtensionOverrideTheSettings(t *testing.T) {
	r := sample(t)
	inv, _ := r.FindInvoice("INV-2026-001")
	inv.Rule96AMonths = 15
	inv.FEMAMonths = 15
	if _, err := r.PutInvoice(inv); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	row := r.Realise(inv, MustParseDate("2026-05-01"))
	if row.Rule96ADue.String() != "2027-07-10" || row.FEMADue.String() != "2027-07-10" {
		t.Errorf("a 15-month period gives %s and %s", row.Rule96ADue, row.FEMADue)
	}

	inv.ExtendedTo = MustParseDate("2028-01-31")
	if _, err := r.PutInvoice(inv); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	row = r.Realise(inv, MustParseDate("2026-05-01"))
	if row.Rule96ADue.String() != "2028-01-31" {
		t.Errorf("an extension should replace the computed date, got %s", row.Rule96ADue)
	}
	if row.Rule96APayBy.String() != "2028-02-15" {
		t.Errorf("pay by should follow the extension, got %s", row.Rule96APayBy)
	}
	if !strings.Contains(row.Rule96ABasis, "further period") {
		t.Errorf("the basis should say an extension was recorded: %q", row.Rule96ABasis)
	}
}

func TestStagesMoveWithTheDate(t *testing.T) {
	r := sample(t)
	inv, _ := r.FindInvoice("INV-2026-001")
	cases := []struct {
		asOf string
		want Stage
	}{
		{"2026-05-01", StageOpen},           // 254 days to the FEMA date
		{"2026-12-01", StageWatch},          // 40 days: inside 90
		{"2027-01-05", StageDueSoon},        // 5 days: inside 30
		{"2027-02-01", StageFEMAOverdue},    // past the FEMA date, inside the year
		{"2027-05-01", StageRule96AOverdue}, // past the rule 96A date
	}
	for _, c := range cases {
		got := r.Realise(inv, MustParseDate(c.asOf)).Stage
		if got != c.want {
			t.Errorf("on %s the stage is %q, want %q", c.asOf, got, c.want)
		}
	}
	// Money in full beats every date.
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 300000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if got := r.Realise(inv, MustParseDate("2027-05-01")).Stage; got != StageRule96AOverdue {
		t.Errorf("part paid and past the year is still overdue, got %q", got)
	}
	if _, err := r.PutRemittance(Remittance{
		Ref: "FIRC-002", Date: MustParseDate("2026-06-01"), Remitter: "ACME SOFTWARE INC",
		Currency: "USD", GrossMinor: 200000, BRCNumber: "BRC-1", BRCDate: MustParseDate("2026-06-05"),
	}); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}
	if err := r.Allocate(Allocation{Remittance: "FIRC-002", Invoice: "INV-2026-001", Minor: 200000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	row := r.Realise(inv, MustParseDate("2027-05-01"))
	if row.Stage != StageRealised {
		t.Errorf("received in full, stage = %q", row.Stage)
	}
	if row.RealisedPercent != 100 || row.Outstanding.Minor != 0 {
		t.Errorf("realised %d%%, outstanding %s", row.RealisedPercent, row.Outstanding)
	}
	if len(row.Receipts) != 2 {
		t.Errorf("%d receipts behind the invoice, want 2", len(row.Receipts))
	}
	if row.Exposure != nil {
		t.Error("a realised invoice has no rule 96A exposure")
	}
}

func TestAFailedConditionOutranksEveryDate(t *testing.T) {
	r := sample(t)
	inv, _ := r.FindInvoice("INV-2026-001")
	inv.Conditions.Intermediary = AnswerYes
	if _, err := r.PutInvoice(inv); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	row := r.Realise(inv, MustParseDate("2026-05-01"))
	if row.Stage != StageNotExport {
		t.Fatalf("stage = %q, want not-export", row.Stage)
	}
	if !strings.Contains(row.NextAction, "taxable supply") {
		t.Errorf("the next action should say what it actually is: %q", row.NextAction)
	}
}

func TestRealisedPercentRoundsDown(t *testing.T) {
	r := sample(t)
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 299999}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	inv, _ := r.FindInvoice("INV-2026-001")
	row := r.Realise(inv, MustParseDate("2026-06-01"))
	if row.RealisedPercent != 59 {
		t.Errorf("299,999 of 500,000 is 59%% rounded down, got %d", row.RealisedPercent)
	}
}

func TestExposureIsTaxOnTheUnrealisedPartWithInterest(t *testing.T) {
	r := sample(t)
	inv, _ := r.FindInvoice("INV-2026-001")
	row := r.Realise(inv, MustParseDate("2027-05-01"))
	if row.Exposure == nil {
		t.Fatal("an unrealised invoice past the rule 96A date should carry an exposure")
	}
	e := row.Exposure
	// Nothing received, so the whole rupee value is unrealised: 18% of
	// ₹4,15,000.00 is ₹74,700.00.
	if e.UnrealisedINRPaise != 41500000 {
		t.Errorf("unrealised = %s", FormatMinor(e.UnrealisedINRPaise))
	}
	if e.TaxPaise != 7470000 {
		t.Errorf("tax = %s, want 74,700.00", FormatMinor(e.TaxPaise))
	}
	// Six days past 25 April 2027 at 18% a year.
	if e.InterestDays != 6 {
		t.Errorf("interest days = %d, want 6", e.InterestDays)
	}
	if e.InterestPaise != 22103 {
		t.Errorf("interest = %s, want 221.03", FormatMinor(e.InterestPaise))
	}
	if e.TotalPaise != e.TaxPaise+e.InterestPaise {
		t.Errorf("total %s is not tax plus interest", FormatMinor(e.TotalPaise))
	}
	if !strings.Contains(e.Note, "convention") || !strings.Contains(e.Note, "check current rules") {
		t.Errorf("the exposure note must own up to its convention and to the rate: %q", e.Note)
	}

	// Part paid: the exposure falls with the unrealised share.
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 300000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	e = r.Realise(inv, MustParseDate("2027-05-01")).Exposure
	if e == nil || e.UnrealisedINRPaise != 16600000 {
		t.Fatalf("two fifths of ₹4,15,000.00 is ₹1,66,000.00, got %v", e)
	}
	if e.TaxPaise != 2988000 {
		t.Errorf("tax on the unrealised part = %s, want 29,880.00", FormatMinor(e.TaxPaise))
	}
}

func TestExposureSaysSoWhenNoRateIsRecorded(t *testing.T) {
	r := sample(t)
	inv, _ := r.FindInvoice("INV-2026-001")
	inv.IGSTRate = 0
	if _, err := r.PutInvoice(inv); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	e := r.Realise(inv, MustParseDate("2027-05-01")).Exposure
	if e == nil || e.TaxPaise != 0 {
		t.Fatalf("with no rate there is no tax figure, got %v", e)
	}
	if !strings.Contains(e.Note, "No IGST rate") {
		t.Errorf("the note should say the rate is missing: %q", e.Note)
	}
}

func TestCoverFollowsTheFilingDateNotTheYear(t *testing.T) {
	r := sample(t) // the 2026-27 LUT was furnished on 2 April 2026
	early := Invoice{
		Number: "INV-2026-000", Date: MustParseDate("2026-04-01"), Client: "Acme Software Inc",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT, Conditions: allMet(),
	}
	if _, err := r.PutInvoice(early); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	cover := r.CoverFor(early)
	if cover.Status != "filed-after" || cover.Covered() {
		t.Fatalf("an invoice raised the day before the LUT was furnished is not covered: %+v", cover)
	}
	if !strings.Contains(cover.Note, "before the export") {
		t.Errorf("the note should say why: %q", cover.Note)
	}

	later, _ := r.FindInvoice("INV-2026-001")
	if c := r.CoverFor(later); c.Status != "covered" || !c.Covered() {
		t.Errorf("an invoice raised after the LUT was furnished is covered, got %+v", c)
	}

	// A year with no LUT at all.
	next := later
	next.Number = "INV-2027-001"
	next.Date = MustParseDate("2027-05-01")
	if _, err := r.PutInvoice(next); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	if c := r.CoverFor(next); c.Status != "missing" {
		t.Errorf("2027-28 has no LUT, got %+v", c)
	}

	// On the IGST route no LUT is needed.
	paid := later
	paid.Number = "INV-2026-009"
	paid.Route = RouteIGST
	paid.IGSTRate = 1800
	if _, err := r.PutInvoice(paid); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	if c := r.CoverFor(paid); c.Status != "with-tax" || !c.Covered() {
		t.Errorf("an export on payment of tax needs no undertaking, got %+v", c)
	}
}

func TestBoardIsWorstFirstAndCounted(t *testing.T) {
	r := sample(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-050", Date: MustParseDate("2026-09-01"), Client: "Globex Pte Ltd",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT,
		Conditions: func() Conditions { c := allMet(); c.Intermediary = AnswerYes; return c }(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	rows := r.Board(MustParseDate("2026-10-01"))
	if len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
	if rows[0].Stage != StageNotExport {
		t.Errorf("the worst row should be first, got %q", rows[0].Stage)
	}
	counts := Count(rows)
	if counts.Total != 2 || counts.NotExport != 1 {
		t.Errorf("counts = %+v", counts)
	}
	if counts.NoCover != 0 {
		t.Errorf("both invoices are covered by the 2026-27 LUT, got %d uncovered", counts.NoCover)
	}
}

func TestTotalsNeverAddTwoCurrenciesTogether(t *testing.T) {
	r := sample(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-002", Date: MustParseDate("2026-05-01"), Client: "Bonn Verlag GmbH",
		Currency: "EUR", ForeignMinor: 200000, INRPaise: 1800000, Route: RouteLUT, Conditions: allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 300000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	totals := r.Totals(MustParseDate("2026-06-01"))
	if len(totals) != 2 {
		t.Fatalf("%d currencies, want one row each for EUR and USD", len(totals))
	}
	byCode := map[string]CurrencyTotals{}
	for _, t := range totals {
		byCode[t.Currency] = t
	}
	if byCode["USD"].Expected.Minor != 500000 || byCode["USD"].Realised.Minor != 300000 || byCode["USD"].Outstanding.Minor != 200000 {
		t.Errorf("USD totals = %+v", byCode["USD"])
	}
	if byCode["EUR"].Expected.Minor != 200000 || byCode["EUR"].Realised.Minor != 0 {
		t.Errorf("EUR totals = %+v", byCode["EUR"])
	}
	if byCode["EUR"].Currency != "EUR" || byCode["EUR"].Expected.Currency != "EUR" {
		t.Error("every amount carries its own currency")
	}
}

func TestUnmappedMoneyIsReportedPerCurrency(t *testing.T) {
	r := sample(t)
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 100000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	unmapped := r.Unmapped(MustParseDate("2026-06-01"))
	if len(unmapped) != 1 || unmapped[0].Available.Minor != 200000 {
		t.Fatalf("unmapped = %+v", unmapped)
	}
	if unmapped[0].DaysHeld != DaysBetween(MustParseDate("2026-05-20"), MustParseDate("2026-06-01")) {
		t.Errorf("days held = %d", unmapped[0].DaysHeld)
	}
	totals := r.Totals(MustParseDate("2026-06-01"))
	if totals[0].Unmapped.Minor != 200000 {
		t.Errorf("unmapped in the totals = %s", totals[0].Unmapped)
	}
}

func TestSuggestPutsTheRemittersOwnInvoicesFirst(t *testing.T) {
	r := sample(t)
	// An older invoice for somebody else, with an earlier deadline.
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-000", Date: MustParseDate("2026-04-05"), Client: "Globex Pte Ltd",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT, Conditions: allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	s, err := r.Suggest("FIRC-001", MustParseDate("2026-05-21"))
	if err != nil {
		t.Fatalf("Suggest: %v", err)
	}
	// USD 3,000 all goes against the remitter's own USD 5,000 invoice, even
	// though the other invoice is older and falls due sooner. Nothing is left
	// for it, so it is not offered a line at all.
	if len(s.Lines) != 1 {
		t.Fatalf("%d lines proposed: %+v", len(s.Lines), s.Lines)
	}
	if s.Lines[0].Invoice != "INV-2026-001" {
		t.Errorf("the remitter's own invoice should come first, got %s", s.Lines[0].Invoice)
	}
	if !strings.Contains(s.Lines[0].Reason, "remitter looks like this client") {
		t.Errorf("reason = %q", s.Lines[0].Reason)
	}
	if s.Lines[0].Propose.Minor != 300000 {
		t.Errorf("proposed %s against the first invoice", s.Lines[0].Propose)
	}
	if !strings.Contains(s.Lines[0].Reason, "part payment") {
		t.Errorf("a part payment should say so: %q", s.Lines[0].Reason)
	}
	if s.Unassigned.Minor != 0 {
		t.Errorf("unassigned = %s", s.Unassigned)
	}

	if err := r.Apply(s); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := r.AllocatedToInvoice("INV-2026-001"); got != 300000 {
		t.Errorf("after applying, the invoice has %s against it", FormatMinor(got))
	}
	if got := r.AllocatedToInvoice("INV-2026-000"); got != 0 {
		t.Errorf("the other invoice should be untouched, got %s", FormatMinor(got))
	}
}

func TestSuggestOffersNothingInAnotherCurrency(t *testing.T) {
	r := sample(t)
	if _, err := r.PutRemittance(Remittance{
		Ref: "EUR-1", Date: MustParseDate("2026-05-01"), Remitter: "Acme Software Inc",
		Currency: "EUR", GrossMinor: 100000,
	}); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}
	s, err := r.Suggest("EUR-1", MustParseDate("2026-05-21"))
	if err != nil {
		t.Fatalf("Suggest: %v", err)
	}
	if len(s.Lines) != 0 {
		t.Errorf("a euro receipt should not be offered a dollar invoice: %+v", s.Lines)
	}
	if !strings.Contains(s.Note, "another currency") {
		t.Errorf("note = %q", s.Note)
	}
}

func TestSuggestSaysWhenAReceiptIsBiggerThanEverythingOutstanding(t *testing.T) {
	r := sample(t)
	if _, err := r.PutRemittance(Remittance{
		Ref: "BIG", Date: MustParseDate("2026-05-01"), Remitter: "Acme Software Inc",
		Currency: "USD", GrossMinor: 900000,
	}); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}
	s, err := r.Suggest("BIG", MustParseDate("2026-05-21"))
	if err != nil {
		t.Fatalf("Suggest: %v", err)
	}
	if s.Unassigned.Minor != 400000 {
		t.Errorf("unassigned = %s, want 4,000.00", s.Unassigned)
	}
	if !strings.Contains(s.Note, "advance") {
		t.Errorf("note = %q", s.Note)
	}
	if _, err := r.Suggest("NOT-A-REF", Today()); err == nil {
		t.Error("suggesting against a receipt that is not there should fail")
	}
}

func TestSameParty(t *testing.T) {
	yes := [][2]string{
		{"Acme Software Inc", "ACME SOFTWARE INC"},
		{"Acme Software, Inc.", "Acme Software"},
		{"Bonn Verlag GmbH", "BONN VERLAG"},
		{"Nordic Studio AB", "nordic studio ab"},
		{"Acme Software Inc", "Acme Holdings Ltd"}, // shares "acme": worth ranking, nothing more
	}
	for _, c := range yes {
		if !SameParty(c[0], c[1]) {
			t.Errorf("SameParty(%q, %q) = false", c[0], c[1])
		}
	}
	no := [][2]string{
		{"Acme Software Inc", "Globex Pte Ltd"},
		{"", "Acme"},
		{"Ltd", "Inc"}, // nothing but company forms
	}
	for _, c := range no {
		if SameParty(c[0], c[1]) {
			t.Errorf("SameParty(%q, %q) = true", c[0], c[1])
		}
	}
}

func TestFlagsSayWhatIsMissing(t *testing.T) {
	r := sample(t)
	if err := r.Allocate(Allocation{Remittance: "FIRC-001", Invoice: "INV-2026-001", Minor: 300000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	inv, _ := r.FindInvoice("INV-2026-001")
	flags := strings.Join(r.Realise(inv, MustParseDate("2026-06-01")).Flags, " ")
	if !strings.Contains(flags, "Part paid") {
		t.Errorf("a part-paid invoice should say so: %q", flags)
	}

	// Settled in full with no certificate reference anywhere.
	if _, err := r.PutRemittance(Remittance{
		Ref: "FIRC-002", Date: MustParseDate("2026-06-01"), Remitter: "Acme",
		Currency: "USD", GrossMinor: 200000,
	}); err != nil {
		t.Fatalf("PutRemittance: %v", err)
	}
	if err := r.Allocate(Allocation{Remittance: "FIRC-002", Invoice: "INV-2026-001", Minor: 200000}); err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	flags = strings.Join(r.Realise(inv, MustParseDate("2026-07-01")).Flags, " ")
	if !strings.Contains(flags, "no certificate reference") {
		t.Errorf("a realised invoice with no FIRC reference should say so: %q", flags)
	}
}
