package exportsvc

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDateRejectsADayThatDoesNotExist(t *testing.T) {
	for _, raw := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "31-03-2026", "2026/03/31", "today"} {
		if _, err := ParseDate(raw); err == nil {
			t.Errorf("ParseDate(%q) was accepted; it is not a date", raw)
		}
	}
	if d, err := ParseDate("2028-02-29"); err != nil || d.Day != 29 {
		t.Errorf("ParseDate(2028-02-29) = %v, %v; 2028 is a leap year", d, err)
	}
	if d, err := ParseDate("  "); err != nil || !d.Zero() {
		t.Errorf("an empty date should parse to the zero date, got %v, %v", d, err)
	}
}

func TestAddMonthsClampsToTheEndOfAShorterMonth(t *testing.T) {
	cases := []struct {
		from   string
		months int
		want   string
	}{
		// The nine-month realisation period on a 31 May invoice lands in
		// February. Go's own AddDate would say 3 March.
		{"2026-05-31", 9, "2027-02-28"},
		{"2027-05-31", 9, "2028-02-29"}, // 2028 is a leap year
		{"2026-01-31", 1, "2026-02-28"},
		{"2026-04-15", 12, "2027-04-15"},
		{"2026-12-31", 1, "2027-01-31"},
		{"2026-03-15", -3, "2025-12-15"},
	}
	for _, c := range cases {
		got := AddMonths(MustParseDate(c.from), c.months)
		if got.String() != c.want {
			t.Errorf("AddMonths(%s, %d) = %s, want %s", c.from, c.months, got, c.want)
		}
	}
}

func TestDaysBetweenIsExactAcrossALeapDay(t *testing.T) {
	got := DaysBetween(MustParseDate("2028-02-28"), MustParseDate("2028-03-01"))
	if got != 2 {
		t.Errorf("28 February to 1 March 2028 is 2 days, got %d", got)
	}
	if got := DaysBetween(MustParseDate("2026-04-10"), MustParseDate("2026-04-01")); got != -9 {
		t.Errorf("a date in the past should count negative, got %d", got)
	}
	if got := DaysBetween(Date{}, MustParseDate("2026-04-01")); got != 0 {
		t.Errorf("a zero date has no distance, got %d", got)
	}
}

func TestFinancialYearRunsAprilToMarch(t *testing.T) {
	cases := []struct {
		date string
		want string
	}{
		{"2026-03-31", "2025-26"},
		{"2026-04-01", "2026-27"},
		{"2026-12-31", "2026-27"},
		{"2027-01-01", "2026-27"},
		{"2027-03-31", "2026-27"},
		{"2027-04-01", "2027-28"},
		{"2099-05-01", "2099-00"},
	}
	for _, c := range cases {
		got := FinancialYearOf(MustParseDate(c.date))
		if got.String() != c.want {
			t.Errorf("FinancialYearOf(%s) = %s, want %s", c.date, got, c.want)
		}
	}
	fy := FinancialYearOf(MustParseDate("2026-06-01"))
	if fy.Start().String() != "2026-04-01" || fy.End().String() != "2027-03-31" {
		t.Errorf("the 2026-27 year runs %s to %s", fy.Start(), fy.End())
	}
	if !fy.Covers(MustParseDate("2027-03-31")) || fy.Covers(MustParseDate("2027-04-01")) {
		t.Error("Covers should include 31 March and exclude 1 April")
	}
}

func TestParseFinancialYear(t *testing.T) {
	for _, raw := range []string{"2026-27", "2026-2027", "2026", "2026/27"} {
		fy, err := ParseFinancialYear(raw)
		if err != nil || fy != 2026 {
			t.Errorf("ParseFinancialYear(%q) = %v, %v; want 2026", raw, fy, err)
		}
	}
	for _, raw := range []string{"2016-17", "not a year", "9999"} {
		if _, err := ParseFinancialYear(raw); err == nil {
			t.Errorf("ParseFinancialYear(%q) was accepted", raw)
		}
	}
	if fy, err := ParseFinancialYear(""); err != nil || fy != 0 {
		t.Errorf("an empty financial year should be the zero year, got %v, %v", fy, err)
	}
}

func TestReturnPeriod(t *testing.T) {
	p := ReturnPeriodOf(MustParseDate("2026-07-18"))
	if p.String() != "2026-07" || p.Label() != "July 2026" {
		t.Errorf("period of an 18 July invoice = %s / %s", p, p.Label())
	}
	parsed, err := ParseReturnPeriod("2026-7")
	if err != nil || parsed != p {
		t.Errorf("ParseReturnPeriod(2026-7) = %v, %v; want %v", parsed, err, p)
	}
	if _, err := ParseReturnPeriod("2026-13"); err == nil {
		t.Error("there is no thirteenth month")
	}
	march := ReturnPeriod{Year: 2026, Month: time.March}
	if !march.Before(p) {
		t.Error("March 2026 comes before July 2026")
	}
}

func TestDateJSONRoundTrip(t *testing.T) {
	type wrapper struct {
		D Date `json:"d"`
	}
	raw, err := json.Marshal(wrapper{MustParseDate("2026-04-01")})
	if err != nil || string(raw) != `{"d":"2026-04-01"}` {
		t.Fatalf("marshalled to %s, %v", raw, err)
	}
	var back wrapper
	if err := json.Unmarshal([]byte(`{"d":"2026-04-01"}`), &back); err != nil || back.D.String() != "2026-04-01" {
		t.Fatalf("unmarshalled to %v, %v", back.D, err)
	}
	// A data file written by an older build held the three numbers.
	if err := json.Unmarshal([]byte(`{"d":{"year":2026,"month":4,"day":1}}`), &back); err != nil || back.D.String() != "2026-04-01" {
		t.Fatalf("the object form unmarshalled to %v, %v", back.D, err)
	}
	var zero wrapper
	if raw, err := json.Marshal(zero); err != nil || string(raw) != `{"d":""}` {
		t.Fatalf("the zero date should marshal to \"\", got %s, %v", raw, err)
	}
}
