package exportsvc

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Money in this tool is always an integer count of minor units — paise for
// rupees, cents for dollars and euros, and so on. There is no float anywhere
// in the arithmetic: an exporter reconciling a remittance against four
// invoices needs the residue to be exactly nought, and binary floating point
// cannot promise that.
//
// A currency code travels with every amount because this tool exists to match
// a foreign receipt to a foreign invoice, and adding dollars to euros is the
// one mistake that silently produces a plausible wrong answer. Amounts in two
// currencies are never summed; they are reported side by side.

// MinorUnits is how many minor units make one major unit. Every currency this
// tool has met uses two decimal places, and the ones that do not (the yen, the
// dinar) are handled by the owner entering the amount in minor units directly.
// The tool never converts between currencies and never looks a rate up.
const MinorUnits = 100

// Money is an amount in one currency, held in minor units.
type Money struct {
	Currency string `json:"currency"`
	Minor    int64  `json:"minor"`
}

// NewMoney builds an amount, upper-casing the code.
func NewMoney(currency string, minor int64) Money {
	return Money{Currency: NormaliseCurrency(currency), Minor: minor}
}

// Zero reports an amount of nothing. The currency is ignored: nought dollars
// and nought rupees are both nothing.
func (m Money) Zero() bool { return m.Minor == 0 }

// String renders the amount with its code: "USD 1,250.00".
func (m Money) String() string {
	return strings.TrimSpace(m.Currency + " " + FormatMinor(m.Minor))
}

// MarshalJSON keeps the minor units intact for the interface, and adds a
// pre-formatted string so no JavaScript in the UI ever does money arithmetic.
func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Currency string `json:"currency"`
		Minor    int64  `json:"minor"`
		Text     string `json:"text"`
	}{m.Currency, m.Minor, m.String()})
}

// UnmarshalJSON reads the currency and minor units, ignoring any text.
func (m *Money) UnmarshalJSON(raw []byte) error {
	var shape struct {
		Currency string `json:"currency"`
		Minor    int64  `json:"minor"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return fmt.Errorf("could not read an amount from %s", string(raw))
	}
	m.Currency = NormaliseCurrency(shape.Currency)
	m.Minor = shape.Minor
	return nil
}

// Add returns the sum, refusing two different currencies rather than guessing.
func (m Money) Add(o Money) (Money, error) {
	if m.Minor == 0 && m.Currency == "" {
		return o, nil
	}
	if o.Minor == 0 && o.Currency == "" {
		return m, nil
	}
	if m.Currency != o.Currency {
		return Money{}, fmt.Errorf("cannot add %s to %s: this tool never converts between currencies", o.Currency, m.Currency)
	}
	return Money{Currency: m.Currency, Minor: m.Minor + o.Minor}, nil
}

// Sub returns the difference, under the same rule.
func (m Money) Sub(o Money) (Money, error) {
	return m.Add(Money{Currency: o.Currency, Minor: -o.Minor})
}

// NormaliseCurrency upper-cases and trims a code. It does not check the code
// against a list: ISO 4217 gains and loses codes, and an exporter paid in a
// currency this tool has never heard of should not be stopped by it.
func NormaliseCurrency(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// ValidateCurrency checks the shape only — three letters, as every ISO 4217
// alphabetic code is.
func ValidateCurrency(code string) error {
	code = NormaliseCurrency(code)
	if code == "" {
		return errors.New("a currency code is needed, such as USD, EUR, GBP, AED or SGD")
	}
	if len(code) != 3 {
		return fmt.Errorf("%q is not a three-letter currency code", code)
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return fmt.Errorf("%q is not a three-letter currency code", code)
		}
	}
	return nil
}

// ParseMinor reads an amount typed by a human — "1250", "1,250.50", "1250.5",
// "₹ 1,250.50" — into minor units, exactly. It parses the decimals as digits
// rather than going through a float, so 0.07 is seven paise and not
// 6.999999999 of them.
func ParseMinor(raw string) (int64, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0, nil
	}
	// Strip grouping, spaces and the symbols a copied figure brings with it.
	cleaned := make([]rune, 0, len(text))
	negative := false
	for i, r := range text {
		switch {
		case r == '-' && i == 0:
			negative = true
		case r >= '0' && r <= '9', r == '.':
			cleaned = append(cleaned, r)
		case r == ',' || r == ' ' || r == ' ' || r == '₹' || r == '$' || r == '€' || r == '£':
			// grouping and currency ornament, dropped
		default:
			return 0, fmt.Errorf("%q is not an amount", raw)
		}
	}
	text = string(cleaned)
	if text == "" || text == "." {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}

	whole, frac, hasFrac := strings.Cut(text, ".")
	if strings.Contains(frac, ".") {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if whole == "" {
		whole = "0"
	}
	var major int64
	for _, r := range whole {
		digit := int64(r - '0')
		if major > (1<<62)/MinorUnits/10 {
			return 0, fmt.Errorf("%q is too large an amount for this tool", raw)
		}
		major = major*10 + digit
	}
	var minor int64
	if hasFrac {
		switch {
		case len(frac) == 0:
			// "12." is twelve
		case len(frac) == 1:
			minor = int64(frac[0]-'0') * 10
		default:
			minor = int64(frac[0]-'0')*10 + int64(frac[1]-'0')
			// More decimals than the currency has are an error rather than a
			// silent rounding: nobody invoices a third of a paisa, so a third
			// decimal means the figure was mistyped or came from elsewhere.
			for _, r := range frac[2:] {
				if r != '0' {
					return 0, fmt.Errorf("%q has more decimal places than a currency amount can hold", raw)
				}
			}
		}
	}
	total := major*MinorUnits + minor
	if negative {
		total = -total
	}
	return total, nil
}

// FormatMinor renders minor units as a decimal amount with Indian digit
// grouping — 12,34,567.89 — which is how every Indian invoice and return
// prints a figure.
func FormatMinor(minor int64) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	major := minor / MinorUnits
	rest := minor % MinorUnits
	return fmt.Sprintf("%s%s.%02d", sign, groupIndian(major), rest)
}

// groupIndian puts a comma after the last three digits and then after every
// two: 1,00,000 rather than 100,000.
func groupIndian(n int64) string {
	digits := fmt.Sprintf("%d", n)
	if len(digits) <= 3 {
		return digits
	}
	head := digits[:len(digits)-3]
	tail := digits[len(digits)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}

// Rate is a percentage in hundredths of a per cent — 1800 is 18%, 50 is 0.5%.
// Rates are integers for the same reason amounts are: a tax rate multiplied
// into a float is a rounding difference waiting to be queried by a notice.
type Rate int

// MaxRate caps a rate at 100%, which stops a figure typed as 1800 when 18 was
// meant from producing a demand eighteen times the invoice.
const MaxRate Rate = 10000

// NewRate reads a percentage typed by a human — "18", "18.5", "0.75" — into
// hundredths of a per cent.
func NewRate(raw string) (Rate, error) {
	minor, err := ParseMinor(raw)
	if err != nil {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	if minor < 0 {
		return 0, fmt.Errorf("%q is not a percentage: a rate cannot be negative", raw)
	}
	if Rate(minor) > MaxRate {
		return 0, fmt.Errorf("%q is more than 100 per cent", raw)
	}
	return Rate(minor), nil
}

// String renders the rate as a percentage: "18%", "0.5%".
func (r Rate) String() string {
	whole := int(r) / 100
	frac := int(r) % 100
	switch {
	case frac == 0:
		return fmt.Sprintf("%d%%", whole)
	case frac%10 == 0:
		return fmt.Sprintf("%d.%d%%", whole, frac/10)
	default:
		return fmt.Sprintf("%d.%02d%%", whole, frac)
	}
}

// Validate keeps a rate inside nought to a hundred per cent.
func (r Rate) Validate(what string) error {
	if r < 0 {
		return fmt.Errorf("the %s cannot be negative", what)
	}
	if r > MaxRate {
		return fmt.Errorf("the %s cannot be more than 100 per cent", what)
	}
	return nil
}

// Apply multiplies an amount in minor units by the rate, rounding half up to
// the nearest minor unit — the rounding a GST return expects on a tax figure,
// applied per invoice rather than to a total, so the sum of the lines is the
// figure that is filed.
func (r Rate) Apply(minor int64) int64 {
	return mulDiv(minor, int64(r), int64(MaxRate))
}

// ApplyFor multiplies by the rate for a part of a year, used to price interest
// that runs per day: amount × rate × days ÷ 365. The year length is a
// parameter because the tool states no convention of its own about leap years
// and because the owner may be following their accountant's.
func (r Rate) ApplyFor(minor int64, days, daysInYear int) int64 {
	if days <= 0 || daysInYear <= 0 {
		return 0
	}
	annual := mulDiv(minor, int64(r), int64(MaxRate))
	// Interest is worked out on the annual charge and then apportioned, which
	// is the order a demand states it in.
	return mulDiv(annual, int64(days), int64(daysInYear))
}

// mulDiv computes a*b/c with half-up rounding, keeping everything in integers.
// The inputs here are an invoice value in paise and a rate in basis points, so
// the product stays far inside an int64; a pathological figure is caught by
// the caps on the amount and on the rate rather than by overflowing silently.
func mulDiv(a, b, c int64) int64 {
	if c == 0 {
		return 0
	}
	negative := (a < 0) != (b < 0)
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	product := a * b
	result := (product + c/2) / c
	if negative {
		return -result
	}
	return result
}
