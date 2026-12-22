package exportsvc

import (
	"strings"
	"testing"
	"time"
)

// worksheetRegister has three April invoices: one ordinary export under the
// LUT, one exported on payment of tax, and one that fails the section 2(6)
// test.
func worksheetRegister(t *testing.T) *Register {
	t.Helper()
	r := sample(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-002", Date: MustParseDate("2026-04-20"), Client: "Globex Pte Ltd",
		Currency: "USD", ForeignMinor: 200000, INRPaise: 16600000,
		Route: RouteIGST, IGSTRate: 1800, Conditions: allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	broken := allMet()
	broken.PerformanceInIndia = AnswerYes
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-003", Date: MustParseDate("2026-04-25"), Client: "Umbrella SA",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000,
		Route: RouteLUT, IGSTRate: 1800, Conditions: broken,
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	return r
}

func TestWorksheetSplitsTheTwoRoutesAndTotalsBothTables(t *testing.T) {
	r := worksheetRegister(t)
	sheet := r.Worksheet(ReturnPeriod{Year: 2026, Month: time.April}, MustParseDate("2026-05-10"))

	if sheet.PeriodLabel != "April 2026" {
		t.Errorf("period label = %q", sheet.PeriodLabel)
	}
	if len(sheet.Rows) != 2 {
		t.Fatalf("%d rows in Table 6A: %+v", len(sheet.Rows), sheet.Rows)
	}
	// ₹4,15,000.00 under the LUT plus ₹1,66,000.00 on payment of tax.
	if sheet.Table6A.TaxableINRPaise != 58100000 {
		t.Errorf("Table 6A taxable = %s, want 5,81,000.00", FormatMinor(sheet.Table6A.TaxableINRPaise))
	}
	if sheet.Table6AWithout.TaxableINRPaise != 41500000 || sheet.Table6AWithout.IGSTPaise != 0 {
		t.Errorf("the without-payment split = %+v", sheet.Table6AWithout)
	}
	// 18% of ₹1,66,000.00 is ₹29,880.00, and it is the only tax in the table.
	if sheet.Table6AWith.IGSTPaise != 2988000 || sheet.Table6A.IGSTPaise != 2988000 {
		t.Errorf("tax in the table = %s", FormatMinor(sheet.Table6A.IGSTPaise))
	}
	if sheet.Table31B != sheet.Table6A {
		t.Errorf("GSTR-3B 3.1(b) should agree with Table 6A: %+v vs %+v", sheet.Table31B, sheet.Table6A)
	}
	if sheet.Table6A.TaxableINRText != "INR 5,81,000.00" {
		t.Errorf("the total prints as %q", sheet.Table6A.TaxableINRText)
	}

	// The invoice that fails the test is not in Table 6A at all.
	if len(sheet.Excluded) != 1 || sheet.Excluded[0].Invoice != "INV-2026-003" {
		t.Fatalf("excluded = %+v", sheet.Excluded)
	}
	if sheet.ExcludedINR != 8300000 {
		t.Errorf("excluded value = %s", FormatMinor(sheet.ExcludedINR))
	}
	warnings := strings.Join(sheet.Warnings, " ")
	if !strings.Contains(warnings, "section 2(6)") {
		t.Errorf("the warnings should name the failed condition: %q", warnings)
	}

	// The route codes the offline utility uses.
	byNumber := map[string]WorksheetRow{}
	for _, row := range sheet.Rows {
		byNumber[row.Invoice] = row
	}
	if byNumber["INV-2026-001"].RouteCode != "WOPAY" || byNumber["INV-2026-002"].RouteCode != "WPAY" {
		t.Errorf("route codes = %q and %q", byNumber["INV-2026-001"].RouteCode, byNumber["INV-2026-002"].RouteCode)
	}
	if byNumber["INV-2026-001"].IGSTPaise != 0 {
		t.Error("an export under the LUT carries no tax in the table")
	}
}

func TestWorksheetWarnsAboutAnInvoiceNoUndertakingCovered(t *testing.T) {
	r := sample(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-000", Date: MustParseDate("2026-04-01"), Client: "Acme Software Inc",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT, Conditions: allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	sheet := r.Worksheet(ReturnPeriod{Year: 2026, Month: time.April}, MustParseDate("2026-05-10"))
	warnings := strings.Join(sheet.Warnings, " ")
	if !strings.Contains(warnings, "no recorded Letter of Undertaking covered") {
		t.Errorf("warnings = %q", warnings)
	}
	// It is still in the table — it was an export, it just was not covered.
	if sheet.Table6A.Invoices != 2 {
		t.Errorf("%d invoices in the table", sheet.Table6A.Invoices)
	}
	var row WorksheetRow
	for _, candidate := range sheet.Rows {
		if candidate.Invoice == "INV-2026-000" {
			row = candidate
		}
	}
	if len(row.Warnings) == 0 || !strings.Contains(strings.Join(row.Warnings, " "), "before the export") {
		t.Errorf("the row itself should carry the warning: %+v", row.Warnings)
	}
}

func TestWorksheetNotesNameBothTables(t *testing.T) {
	r := sample(t)
	sheet := r.Worksheet(ReturnPeriod{Year: 2026, Month: time.April}, MustParseDate("2026-05-10"))
	notes := strings.Join(sheet.Notes, " ")
	for _, want := range []string{"Table 6A", "3.1(b)", "rule 34(2)", "no shipping bill"} {
		if !strings.Contains(notes, want) {
			t.Errorf("the notes do not mention %q: %q", want, notes)
		}
	}
}

func TestWorksheetWarnsAboutAnInvoiceWithNoRupeeValue(t *testing.T) {
	r := sample(t)
	inv, _ := r.FindInvoice("INV-2026-001")
	inv.INRPaise = 0
	if _, err := r.PutInvoice(inv); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	sheet := r.Worksheet(ReturnPeriod{Year: 2026, Month: time.April}, MustParseDate("2026-05-10"))
	if !strings.Contains(strings.Join(sheet.Warnings, " "), "no rupee value") {
		t.Errorf("warnings = %v", sheet.Warnings)
	}
	if sheet.Table6A.TaxableINRPaise != 0 {
		t.Errorf("an invoice with no rupee value adds nothing, got %s", FormatMinor(sheet.Table6A.TaxableINRPaise))
	}
}

func TestYearAddsThePeriodsUp(t *testing.T) {
	r := worksheetRegister(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-010", Date: MustParseDate("2026-07-05"), Client: "Acme Software Inc",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT, Conditions: allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	year := r.Year(2026, MustParseDate("2026-08-01"))
	if year.YearLabel != "2026-27" {
		t.Errorf("year label = %q", year.YearLabel)
	}
	if len(year.Periods) != 2 {
		t.Fatalf("%d periods: %+v", len(year.Periods), year.Periods)
	}
	if year.Periods[0].PeriodLabel != "April 2026" || year.Periods[1].PeriodLabel != "July 2026" {
		t.Errorf("periods = %s, %s", year.Periods[0].PeriodLabel, year.Periods[1].PeriodLabel)
	}
	// 5,81,000 in April plus 83,000 in July.
	if year.Table6A.TaxableINRPaise != 66400000 {
		t.Errorf("year total = %s, want 6,64,000.00", FormatMinor(year.Table6A.TaxableINRPaise))
	}
	if year.Excluded != 1 {
		t.Errorf("one invoice is left out of the year, got %d", year.Excluded)
	}
	// An invoice in the next financial year is not in this one.
	if other := r.Year(2027, MustParseDate("2026-08-01")); len(other.Periods) != 0 {
		t.Errorf("2027-28 has %d periods", len(other.Periods))
	}
}

func TestPeriodsAndFinancialYearsAreNewestFirst(t *testing.T) {
	r := worksheetRegister(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2027-001", Date: MustParseDate("2027-05-05"), Client: "Acme Software Inc",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT, Conditions: allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	periods := r.Periods()
	if len(periods) != 2 || periods[0].String() != "2027-05" {
		t.Errorf("periods = %v", periods)
	}
	years := r.FinancialYears()
	if len(years) != 2 || years[0] != 2027 {
		t.Errorf("years = %v", years)
	}
}

func TestAnIntermediaryIsInTable6AFrom30March2026(t *testing.T) {
	r := New()
	c := allMet()
	c.Intermediary = AnswerYes
	for number, day := range map[string]Date{"OLD": lastOldRuleDay, "NEW": firstNewRuleDay} {
		if _, err := r.PutInvoice(Invoice{Number: number, Date: day, Client: "Umbrella SA", Currency: "USD",
			ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT, Conditions: c}); err != nil {
			t.Fatalf("PutInvoice: %v", err)
		}
	}
	sheet := r.Worksheet(ReturnPeriod{Year: 2026, Month: time.March}, currentDay)
	if len(sheet.Rows) != 1 || sheet.Rows[0].Invoice != "NEW" || len(sheet.Excluded) != 1 || sheet.Excluded[0].Invoice != "OLD" {
		t.Fatalf("rows %+v, excluded %+v", sheet.Rows, sheet.Excluded)
	}
	if !strings.Contains(strings.Join(sheet.Rows[0].Warnings, " "), "old rule still holds") {
		t.Errorf("warnings = %v", sheet.Rows[0].Warnings)
	}
}
