package exportsvc

import "testing"

func TestParseMinorIsExact(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
	}{
		{"1250", 125000},
		{"1,250.50", 125050},
		{"1250.5", 125050},
		{"0.07", 7},
		{"0.01", 1},
		{"₹ 12,34,567.89", 123456789},
		{"$1,000.00", 100000},
		{"12.", 1200},
		{".75", 75},
		{"", 0},
		{"-500.25", -50025},
		{"1250.000", 125000},
	}
	for _, c := range cases {
		got, err := ParseMinor(c.raw)
		if err != nil || got != c.want {
			t.Errorf("ParseMinor(%q) = %d, %v; want %d", c.raw, got, err, c.want)
		}
	}
	for _, raw := range []string{"abc", "1.2.3", "12.345", "1 000 kr"} {
		if got, err := ParseMinor(raw); err == nil {
			t.Errorf("ParseMinor(%q) = %d; it is not an amount this tool will guess at", raw, got)
		}
	}
}

func TestFormatMinorGroupsTheIndianWay(t *testing.T) {
	cases := []struct {
		minor int64
		want  string
	}{
		{0, "0.00"},
		{7, "0.07"},
		{125050, "1,250.50"},
		{100000000, "10,00,000.00"},
		{123456789, "12,34,567.89"},
		{-50025, "-500.25"},
		{100000, "1,000.00"},
	}
	for _, c := range cases {
		if got := FormatMinor(c.minor); got != c.want {
			t.Errorf("FormatMinor(%d) = %q, want %q", c.minor, got, c.want)
		}
	}
}

func TestMoneyRefusesToMixCurrencies(t *testing.T) {
	usd := NewMoney("usd", 100000)
	if usd.Currency != "USD" {
		t.Errorf("a currency code should be upper-cased, got %q", usd.Currency)
	}
	if _, err := usd.Add(NewMoney("EUR", 100)); err == nil {
		t.Fatal("adding euros to dollars was allowed")
	}
	sum, err := usd.Add(NewMoney("USD", 2550))
	if err != nil || sum.Minor != 102550 {
		t.Fatalf("USD 1,000.00 + USD 25.50 = %v, %v", sum, err)
	}
	// The zero value adds to anything, so a running total can start empty.
	start, err := Money{}.Add(usd)
	if err != nil || start != usd {
		t.Fatalf("the zero amount should add to anything, got %v, %v", start, err)
	}
	if usd.String() != "USD 1,000.00" {
		t.Errorf("String() = %q", usd.String())
	}
}

func TestValidateCurrency(t *testing.T) {
	for _, code := range []string{"USD", "eur", " gbp ", "AED"} {
		if err := ValidateCurrency(code); err != nil {
			t.Errorf("ValidateCurrency(%q) = %v", code, err)
		}
	}
	for _, code := range []string{"", "US", "USDD", "US1", "$"} {
		if err := ValidateCurrency(code); err == nil {
			t.Errorf("ValidateCurrency(%q) was accepted", code)
		}
	}
}

func TestRateRoundsHalfUp(t *testing.T) {
	eighteen := Rate(1800)
	if eighteen.String() != "18%" {
		t.Errorf("18%% printed as %q", eighteen)
	}
	// 18% of ₹1,000.00 is ₹180.00, exactly.
	if got := eighteen.Apply(100000); got != 18000 {
		t.Errorf("18%% of 1,000.00 = %s", FormatMinor(got))
	}
	// 18% of ₹100.03 is ₹18.0054 — eighteen rupees and one paisa, half up.
	if got := eighteen.Apply(10003); got != 1801 {
		t.Errorf("18%% of 100.03 = %s, want 18.01", FormatMinor(got))
	}
	// A rate that lands exactly on half a paisa rounds up, not to even.
	if got := Rate(50).Apply(101); got != 1 {
		t.Errorf("0.5%% of 1.01 = %d minor units, want 1", got)
	}
	if got := Rate(0).Apply(123456); got != 0 {
		t.Errorf("no rate means no tax, got %d", got)
	}
}

func TestRateApplyForApportionsByDays(t *testing.T) {
	// ₹18,000.00 of tax at 18% a year for 365 days is ₹3,240.00.
	if got := Rate(1800).ApplyFor(1800000, 365, 365); got != 324000 {
		t.Errorf("a full year of interest = %s, want 3,240.00", FormatMinor(got))
	}
	// Half a year is half of it.
	if got := Rate(1800).ApplyFor(1800000, 182, 365); got != 161556 {
		t.Errorf("182 days of interest = %s", FormatMinor(got))
	}
	if got := Rate(1800).ApplyFor(1800000, 0, 365); got != 0 {
		t.Errorf("no days means no interest, got %s", FormatMinor(got))
	}
	if got := Rate(1800).ApplyFor(1800000, -5, 365); got != 0 {
		t.Errorf("a negative delay means no interest, got %s", FormatMinor(got))
	}
}

func TestNewRate(t *testing.T) {
	for _, c := range []struct {
		raw  string
		want Rate
	}{{"18", 1800}, {"18.5", 1850}, {"0.75", 75}, {"5", 500}} {
		got, err := NewRate(c.raw)
		if err != nil || got != c.want {
			t.Errorf("NewRate(%q) = %v, %v; want %v", c.raw, got, err, c.want)
		}
	}
	for _, raw := range []string{"-5", "101", "eighteen"} {
		if _, err := NewRate(raw); err == nil {
			t.Errorf("NewRate(%q) was accepted", raw)
		}
	}
	if Rate(1850).String() != "18.5%" || Rate(75).String() != "0.75%" {
		t.Errorf("rates printed as %q and %q", Rate(1850), Rate(75))
	}
}
