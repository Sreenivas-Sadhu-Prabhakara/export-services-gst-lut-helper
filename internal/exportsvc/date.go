package exportsvc

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone. Every date here is a day
// printed on a document — the date of an export invoice, the date a bank
// credited a remittance — and a clock or a zone has no business near it.
// Comparing two time.Time values parsed in different zones is the classic way
// to be a day out on a deadline, so the type carries only the three numbers.
type Date struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
	Day   int        `json:"day"`
}

// ISO is the only format read or written: YYYY-MM-DD, which is what an
// <input type="date"> sends and what a spreadsheet sorts correctly.
const ISO = "2006-01-02"

// NewDate normalises as it builds, so NewDate(2026, 13, 1) is January 2027.
// Callers that need the stricter behaviour use ParseDate, which rejects a day
// that does not exist in its month.
func NewDate(year int, month time.Month, day int) Date {
	return fromTime(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func fromTime(t time.Time) Date {
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// Time is the midnight UTC instant of the day, used only as the engine for
// date arithmetic. It never escapes this package as a time.
func (d Date) Time() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// Zero reports whether the date was never set. "Not recorded" is a meaningful
// state here: an invoice with no payment recorded against it is exactly the
// row this tool exists to surface.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

// String renders YYYY-MM-DD, or an empty string for a date never set.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return d.Time().Format(ISO)
}

func (d Date) Before(o Date) bool { return d.Time().Before(o.Time()) }
func (d Date) After(o Date) bool  { return d.Time().After(o.Time()) }
func (d Date) Equal(o Date) bool  { return d == o }

// ParseDate reads YYYY-MM-DD and rejects a day that does not exist in its
// month, so 2026-02-30 is an error rather than quietly becoming March. An
// empty string parses to the zero date without complaint.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.ParseInLocation(ISO, raw, time.UTC)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in YYYY-MM-DD form", raw)
	}
	// time.Parse normalises an impossible day instead of refusing it, so the
	// only reliable check is to format it back and compare.
	if t.Format(ISO) != raw {
		return Date{}, fmt.Errorf("%q is not a real date", raw)
	}
	return fromTime(t), nil
}

// MustParseDate is for tests and literals in this repository, where a bad date
// is a bug rather than bad input.
func MustParseDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// MarshalJSON writes the ISO string, and the zero date as "" rather than a
// 0000-00-00 that no date input will accept.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON accepts the ISO string, and also the year/month/day object a
// data file written by an older build may hold.
func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		parsed, err := ParseDate(s)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	var shape struct {
		Year  int        `json:"year"`
		Month time.Month `json:"month"`
		Day   int        `json:"day"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return fmt.Errorf("could not read a date from %s", string(raw))
	}
	if shape.Year == 0 && shape.Month == 0 && shape.Day == 0 {
		*d = Date{}
		return nil
	}
	*d = NewDate(shape.Year, shape.Month, shape.Day)
	return nil
}

// Today is the day on this machine, in this machine's own zone — the day that
// matters for an Indian filing deadline.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// DaysBetween counts whole days from a to b, negative when b is earlier. It is
// exact across February in a leap year because it works in days of UTC
// midnight, where every day is the same length.
func DaysBetween(a, b Date) int {
	if a.Zero() || b.Zero() {
		return 0
	}
	return int(b.Time().Sub(a.Time()).Hours() / 24)
}

// AddDays moves a date by whole days.
func AddDays(d Date, days int) Date {
	if d.Zero() {
		return d
	}
	return fromTime(d.Time().AddDate(0, 0, days))
}

// AddMonths moves a date by whole months and clamps to the end of the target
// month instead of overflowing into the next one. Go's own AddDate would turn
// 31 May plus nine months into 3 March; for a realisation period reckoned in
// months that is a day or two of someone's deadline given away by arithmetic,
// so it clamps to the end of February instead.
func AddMonths(d Date, months int) Date {
	if d.Zero() {
		return d
	}
	year := d.Year
	month := int(d.Month) + months
	// Normalise the month into 1..12, carrying into the year. Go's integer
	// division truncates towards zero, so a negative month needs the floor.
	year += (month - 1) / 12
	month = (month - 1) % 12
	if month < 0 {
		month += 12
		year--
	}
	month++

	day := d.Day
	if last := DaysInMonth(year, time.Month(month)); day > last {
		day = last
	}
	return Date{Year: year, Month: time.Month(month), Day: day}
}

// DaysInMonth is the length of one month, 29 for February in a leap year.
func DaysInMonth(year int, month time.Month) int {
	// The zeroth day of the next month is the last day of this one.
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// FinancialYear is an Indian financial year, named by the April it starts in.
// A Letter of Undertaking is furnished for one of these and lapses with it.
type FinancialYear int

// FinancialYearOf is the financial year a date falls in: 1 April to 31 March.
func FinancialYearOf(d Date) FinancialYear {
	if d.Zero() {
		return 0
	}
	if d.Month < time.April {
		return FinancialYear(d.Year - 1)
	}
	return FinancialYear(d.Year)
}

// String renders the year the way a GST portal does: 2026-27.
func (fy FinancialYear) String() string {
	if fy == 0 {
		return ""
	}
	return fmt.Sprintf("%d-%02d", int(fy), (int(fy)+1)%100)
}

// Start is 1 April, End is 31 March of the following calendar year.
func (fy FinancialYear) Start() Date { return NewDate(int(fy), time.April, 1) }
func (fy FinancialYear) End() Date   { return NewDate(int(fy)+1, time.March, 31) }

// Covers reports whether a date falls inside the financial year.
func (fy FinancialYear) Covers(d Date) bool {
	if d.Zero() || fy == 0 {
		return false
	}
	return !d.Before(fy.Start()) && !d.After(fy.End())
}

// ParseFinancialYear accepts 2026-27, 2026-2027 or a bare 2026, all meaning
// the year beginning 1 April 2026. An empty string is the zero year.
func ParseFinancialYear(raw string) (FinancialYear, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	start := raw
	if cut := strings.IndexAny(raw, "-/"); cut >= 0 {
		start = raw[:cut]
	}
	var year int
	if _, err := fmt.Sscanf(start, "%d", &year); err != nil {
		return 0, fmt.Errorf("%q is not a financial year such as 2026-27", raw)
	}
	if year < 2017 || year > 2200 {
		// GST itself started on 1 July 2017, so there is no earlier Indian
		// financial year in which an LUT could have been furnished.
		return 0, fmt.Errorf("%q is not a financial year between 2017-18 and 2200-01", raw)
	}
	return FinancialYear(year), nil
}

// ReturnPeriod is the month a GST return covers, which is how both GSTR-1 and
// GSTR-3B are filed by a monthly filer.
type ReturnPeriod struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
}

// ReturnPeriodOf is the month an invoice date falls in.
func ReturnPeriodOf(d Date) ReturnPeriod {
	if d.Zero() {
		return ReturnPeriod{}
	}
	return ReturnPeriod{Year: d.Year, Month: d.Month}
}

// Zero reports a period that was never set.
func (p ReturnPeriod) Zero() bool { return p.Year == 0 }

// String renders the period the way the portal labels it: 2026-07.
func (p ReturnPeriod) String() string {
	if p.Zero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d", p.Year, int(p.Month))
}

// Label renders the period for a human: July 2026.
func (p ReturnPeriod) Label() string {
	if p.Zero() {
		return ""
	}
	return fmt.Sprintf("%s %d", p.Month.String(), p.Year)
}

// Before orders two periods.
func (p ReturnPeriod) Before(o ReturnPeriod) bool {
	if p.Year != o.Year {
		return p.Year < o.Year
	}
	return p.Month < o.Month
}

// ParseReturnPeriod accepts 2026-07 and 2026-7.
func ParseReturnPeriod(raw string) (ReturnPeriod, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ReturnPeriod{}, nil
	}
	var year, month int
	if n, err := fmt.Sscanf(raw, "%d-%d", &year, &month); err != nil || n != 2 {
		return ReturnPeriod{}, fmt.Errorf("%q is not a return period such as 2026-07", raw)
	}
	if year < 2017 || year > 2200 || month < 1 || month > 12 {
		return ReturnPeriod{}, fmt.Errorf("%q is not a return period such as 2026-07", raw)
	}
	return ReturnPeriod{Year: year, Month: time.Month(month)}, nil
}
