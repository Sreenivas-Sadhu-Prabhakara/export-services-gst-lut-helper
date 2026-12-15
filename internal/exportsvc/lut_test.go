package exportsvc

import (
	"strings"
	"testing"
)

func TestLUTStatusThroughTheYear(t *testing.T) {
	r := sample(t) // 2026-27 furnished on 2 April 2026, reminders at 31 and 7 days

	cases := []struct {
		asOf string
		want LUTState
	}{
		{"2026-04-01", LUTFiledLater},    // the day before it was furnished
		{"2026-04-02", LUTCovered},       // the day it was furnished
		{"2026-09-01", LUTCovered},       // the middle of the year
		{"2027-02-28", LUTRenewalDue},    // 31 days to 31 March
		{"2027-03-28", LUTRenewalUrgent}, // 3 days
		{"2027-04-01", LUTMissing},       // the new year, nothing furnished
	}
	for _, c := range cases {
		got := r.LUTStatusOn(MustParseDate(c.asOf))
		if got.State != c.want {
			t.Errorf("on %s the state is %q, want %q (%s)", c.asOf, got.State, c.want, got.Headline)
		}
	}

	// Once next year is recorded the reminders stop.
	if _, err := r.PutLUT(LUT{FinancialYear: 2027, ARN: "AD2903", FiledOn: MustParseDate("2027-03-20")}); err != nil {
		t.Fatalf("PutLUT: %v", err)
	}
	got := r.LUTStatusOn(MustParseDate("2027-03-28"))
	if got.State != LUTCovered || !got.NextYearFiled {
		t.Errorf("with next year furnished the state is %q, nextYearFiled=%v", got.State, got.NextYearFiled)
	}
	if strings.Join(got.Actions, " ") == "" {
		t.Error("there should still be a line saying there is nothing to do")
	}
}

func TestLUTStatusCountsInvoicesNoUndertakingCovered(t *testing.T) {
	r := sample(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2026-000", Date: MustParseDate("2026-04-01"), Client: "Acme Software Inc",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT, Conditions: allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	got := r.LUTStatusOn(MustParseDate("2026-09-01"))
	if got.UncoveredInvoices != 1 {
		t.Errorf("uncovered invoices = %d, want 1", got.UncoveredInvoices)
	}
	if !strings.Contains(strings.Join(got.Actions, " "), "no recorded undertaking covered") {
		t.Errorf("actions = %v", got.Actions)
	}
	if len(got.Cites) != 3 {
		t.Errorf("the status should carry its three citations, got %d", len(got.Cites))
	}
}

func TestLUTStatusOnAYearWithNothingRecorded(t *testing.T) {
	r := New()
	got := r.LUTStatusOn(MustParseDate("2026-06-01"))
	if got.State != LUTMissing {
		t.Fatalf("state = %q", got.State)
	}
	if got.YearLabel != "2026-27" || got.NextYearLabel != "2027-28" {
		t.Errorf("years = %s and %s", got.YearLabel, got.NextYearLabel)
	}
	if len(got.Actions) != 2 {
		t.Errorf("actions = %v", got.Actions)
	}
}

func TestChecklistTicksArePerYear(t *testing.T) {
	r := New()
	items := r.Checklist(2026)
	if len(items) < 5 {
		t.Fatalf("the checklist has %d items", len(items))
	}
	for _, item := range items {
		if item.Done {
			t.Errorf("%s starts ticked", item.Key)
		}
		if item.Text == "" || item.Cite == "" {
			t.Errorf("%s has no text or no citation: %+v", item.Key, item)
		}
	}
	if err := r.SetChecklistItem(2026, "witnesses", true); err != nil {
		t.Fatalf("SetChecklistItem: %v", err)
	}
	done, total := r.ChecklistProgress(2026)
	if done != 1 || total != len(items) {
		t.Errorf("progress = %d/%d", done, total)
	}
	if done, _ := r.ChecklistProgress(2027); done != 0 {
		t.Error("a tick in one year should not show in the next")
	}
	if err := r.SetChecklistItem(2026, "witnesses", false); err != nil {
		t.Fatalf("un-ticking: %v", err)
	}
	if done, _ := r.ChecklistProgress(2026); done != 0 {
		t.Error("un-ticking did not take")
	}
	if err := r.SetChecklistItem(2026, "not-an-item", true); err == nil {
		t.Error("an item the list does not have was accepted")
	}
	if err := r.SetChecklistItem(0, "witnesses", true); err == nil {
		t.Error("a tick with no financial year was accepted")
	}
}

func TestNormalisePrunesChecklistTicksItDoesNotKnow(t *testing.T) {
	r := New()
	r.ChecklistTicks = map[string]bool{
		"2026:witnesses":       true,
		"2026:not-an-item":     true,
		"not-a-year:signatory": true,
		"nonsense":             true,
	}
	r.Normalise()
	if len(r.ChecklistTicks) != 1 || !r.ChecklistTicks["2026:witnesses"] {
		t.Errorf("ticks after a tidy = %v", r.ChecklistTicks)
	}
}

func TestLUTYearsIsTheHistory(t *testing.T) {
	r := sample(t)
	if _, err := r.PutInvoice(Invoice{
		Number: "INV-2027-001", Date: MustParseDate("2027-06-01"), Client: "Acme Software Inc",
		Currency: "USD", ForeignMinor: 100000, INRPaise: 8300000, Route: RouteLUT, Conditions: allMet(),
	}); err != nil {
		t.Fatalf("PutInvoice: %v", err)
	}
	years := r.LUTYears()
	if len(years) != 2 {
		t.Fatalf("%d years: %+v", len(years), years)
	}
	if years[0].FinancialYear != 2027 {
		t.Errorf("the newest year should be first, got %s", years[0].YearLabel)
	}
	if years[0].ARN != "" || years[0].Uncovered != 1 {
		t.Errorf("2027-28 has an invoice and no LUT: %+v", years[0])
	}
	if years[1].ARN == "" || years[1].Invoices != 1 || years[1].Uncovered != 0 {
		t.Errorf("2026-27 has the LUT and one covered invoice: %+v", years[1])
	}
	if years[1].INRPaise != 41500000 || !strings.Contains(years[1].INRText, "4,15,000.00") {
		t.Errorf("the year's rupee value = %s", years[1].INRText)
	}
}
