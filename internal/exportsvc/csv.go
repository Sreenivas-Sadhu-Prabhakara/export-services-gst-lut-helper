package exportsvc

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Spreadsheets in and out. An agency's invoices are already in something — a
// billing tool, an accounting package, a sheet — and its remittances are on a
// bank statement, so the quickest way to get a year into this tool is to paste
// the columns rather than retype them.
//
// A bad row produces a warning naming the line and the rest of the file is
// still imported. Refusing a whole file because row 40 has a stray character
// is the behaviour that makes people give up on an import.

var invoiceColumns = []string{
	"invoice", "date", "client", "country", "description", "currency", "value",
	"inr_value", "route", "igst_rate", "supplier_in_india", "recipient_outside_india",
	"place_of_supply_outside_india", "not_distinct_person", "intermediary",
	"performed_in_india", "rule96a_months", "fema_months", "extended_to", "notes",
	"fema_extended_to",
}

// WriteInvoicesCSV writes the invoice register, in the shape ReadInvoicesCSV
// reads back.
func WriteInvoicesCSV(w io.Writer, r *Register) error {
	out := csv.NewWriter(w)
	if err := out.Write(invoiceColumns); err != nil {
		return err
	}
	for _, inv := range r.Invoices {
		row := []string{
			inv.Number,
			inv.Date.String(),
			inv.Client,
			inv.ClientCountry,
			inv.Description,
			inv.Currency,
			FormatMinor(inv.ForeignMinor),
			FormatMinor(inv.INRPaise),
			string(inv.Route),
			inv.IGSTRate.String(),
			string(inv.Conditions.SupplierInIndia),
			string(inv.Conditions.RecipientOutsideIndia),
			string(inv.Conditions.PlaceOfSupplyOutsideIndia),
			string(inv.Conditions.NotDistinctPerson),
			string(inv.Conditions.Intermediary),
			string(inv.Conditions.PerformanceInIndia),
			intOrBlank(inv.Rule96AMonths),
			intOrBlank(inv.FEMAMonths),
			inv.ExtendedTo.String(),
			inv.Notes,
			inv.FEMAExtendedTo.String(),
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// ReadInvoicesCSV reads invoices, returning the good rows and a warning for
// each bad one. The header is matched by name, so columns may be in any order
// and the ones a billing export does not have can simply be absent.
func ReadInvoicesCSV(src io.Reader) ([]Invoice, []string, error) {
	rows, header, warnings, err := readTable(src, "invoice")
	if err != nil {
		return nil, warnings, err
	}
	out := []Invoice{}
	for _, row := range rows {
		get := func(name string) string { return field(header, row.cells, name) }
		inv := Invoice{
			Number:        get("invoice"),
			Client:        get("client"),
			ClientCountry: get("country"),
			Description:   get("description"),
			Currency:      get("currency"),
			Notes:         get("notes"),
		}
		fail := func(err error) { warnings = append(warnings, fmt.Sprintf("line %d: %v", row.line, err)) }

		date, err := ParseDate(get("date"))
		if err != nil {
			fail(err)
			continue
		}
		inv.Date = date
		if inv.ExtendedTo, err = ParseDate(get("extended_to")); err != nil {
			fail(err)
			continue
		}
		if inv.FEMAExtendedTo, err = ParseDate(get("fema_extended_to")); err != nil {
			fail(err)
			continue
		}
		if inv.ForeignMinor, err = ParseMinor(get("value")); err != nil {
			fail(err)
			continue
		}
		if inv.INRPaise, err = ParseMinor(get("inr_value")); err != nil {
			fail(err)
			continue
		}
		if inv.Route, err = ParseRoute(get("route")); err != nil {
			fail(err)
			continue
		}
		if raw := strings.TrimSpace(get("igst_rate")); raw != "" {
			rate, err := NewRate(strings.TrimSuffix(raw, "%"))
			if err != nil {
				fail(err)
				continue
			}
			inv.IGSTRate = rate
		}
		conditions, err := readConditions(get)
		if err != nil {
			fail(err)
			continue
		}
		inv.Conditions = conditions
		if inv.Rule96AMonths, err = readMonths(get("rule96a_months")); err != nil {
			fail(err)
			continue
		}
		if inv.FEMAMonths, err = readMonths(get("fema_months")); err != nil {
			fail(err)
			continue
		}
		out = append(out, inv)
	}
	return out, warnings, nil
}

func readConditions(get func(string) string) (Conditions, error) {
	var c Conditions
	var err error
	if c.SupplierInIndia, err = ParseAnswer(get("supplier_in_india")); err != nil {
		return c, err
	}
	if c.RecipientOutsideIndia, err = ParseAnswer(get("recipient_outside_india")); err != nil {
		return c, err
	}
	if c.PlaceOfSupplyOutsideIndia, err = ParseAnswer(get("place_of_supply_outside_india")); err != nil {
		return c, err
	}
	if c.NotDistinctPerson, err = ParseAnswer(get("not_distinct_person")); err != nil {
		return c, err
	}
	if c.Intermediary, err = ParseAnswer(get("intermediary")); err != nil {
		return c, err
	}
	if c.PerformanceInIndia, err = ParseAnswer(get("performed_in_india")); err != nil {
		return c, err
	}
	return c, nil
}

func readMonths(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	months, err := strconv.Atoi(raw)
	if err != nil || months < 0 || months > MaxMonths {
		return 0, fmt.Errorf("%q is not a number of months between 1 and %d", raw, MaxMonths)
	}
	return months, nil
}

var remittanceColumns = []string{
	"reference", "date", "remitter", "currency", "amount", "bank_charges",
	"inr_credited", "purpose_code", "brc_number", "brc_date", "notes",
}

// WriteRemittancesCSV writes the receipts register.
func WriteRemittancesCSV(w io.Writer, r *Register) error {
	out := csv.NewWriter(w)
	if err := out.Write(remittanceColumns); err != nil {
		return err
	}
	for _, rem := range r.Remittances {
		row := []string{
			rem.Ref,
			rem.Date.String(),
			rem.Remitter,
			rem.Currency,
			FormatMinor(rem.GrossMinor),
			FormatMinor(rem.ChargesMinor),
			FormatMinor(rem.INRCreditedPaise),
			rem.PurposeCode,
			rem.BRCNumber,
			rem.BRCDate.String(),
			rem.Notes,
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// ReadRemittancesCSV reads receipts, with a warning per bad row.
func ReadRemittancesCSV(src io.Reader) ([]Remittance, []string, error) {
	rows, header, warnings, err := readTable(src, "reference")
	if err != nil {
		return nil, warnings, err
	}
	out := []Remittance{}
	for _, row := range rows {
		get := func(name string) string { return field(header, row.cells, name) }
		rem := Remittance{
			Ref:         get("reference"),
			Remitter:    get("remitter"),
			Currency:    get("currency"),
			PurposeCode: get("purpose_code"),
			BRCNumber:   get("brc_number"),
			Notes:       get("notes"),
		}
		fail := func(err error) { warnings = append(warnings, fmt.Sprintf("line %d: %v", row.line, err)) }

		var err error
		if rem.Date, err = ParseDate(get("date")); err != nil {
			fail(err)
			continue
		}
		if rem.BRCDate, err = ParseDate(get("brc_date")); err != nil {
			fail(err)
			continue
		}
		if rem.GrossMinor, err = ParseMinor(get("amount")); err != nil {
			fail(err)
			continue
		}
		if rem.ChargesMinor, err = ParseMinor(get("bank_charges")); err != nil {
			fail(err)
			continue
		}
		if rem.INRCreditedPaise, err = ParseMinor(get("inr_credited")); err != nil {
			fail(err)
			continue
		}
		out = append(out, rem)
	}
	return out, warnings, nil
}

// WriteBoardCSV writes the realisation board as at a date.
func WriteBoardCSV(w io.Writer, rows []Realisation) error {
	out := csv.NewWriter(w)
	header := []string{
		"stage", "invoice", "date", "client", "currency", "expected", "realised",
		"outstanding", "realised_percent", "inr_value", "route", "lut_cover",
		"rule96a_due", "fema_due", "earliest_due", "days_to_earliest",
		"section_2_6", "next_action", "flags",
	}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		cells := []string{
			row.StageLabel,
			row.Invoice,
			row.Date.String(),
			row.Client,
			row.Currency,
			FormatMinor(row.Expected.Minor),
			FormatMinor(row.Realised.Minor),
			FormatMinor(row.Outstanding.Minor),
			strconv.Itoa(row.RealisedPercent),
			FormatMinor(row.INRPaise),
			string(row.Route),
			row.Cover.Status,
			row.Rule96ADue.String(),
			row.FEMADue.String(),
			row.EarliestDue.String(),
			strconv.Itoa(row.DaysToEarliest),
			row.Eligibility.Verdict,
			row.NextAction,
			strings.Join(row.Flags, " | "),
		}
		if err := out.Write(cells); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// WriteWorksheetCSV writes the Table 6A worksheet for one period, with the
// totals and the excluded rows underneath it, so the sheet carried to the
// filing is the whole picture rather than the convenient part of it.
func WriteWorksheetCSV(w io.Writer, sheet Worksheet) error {
	out := csv.NewWriter(w)
	rows := [][]string{
		{"FORM GSTR-1 Table 6A worksheet", sheet.PeriodLabel},
		{"Check the current format of the table before keying this in. A service export has no shipping bill or port code."},
		{},
		{"invoice", "date", "client", "currency", "invoice_value", "taxable_value_inr", "route", "route_code", "igst_rate", "igst_inr", "realised", "stage", "warnings"},
	}
	for _, row := range sheet.Rows {
		rows = append(rows, []string{
			row.Invoice,
			row.Date.String(),
			row.Client,
			row.Currency,
			FormatMinor(row.ForeignValue.Minor),
			FormatMinor(row.TaxableINRPaise),
			string(row.Route),
			row.RouteCode,
			row.IGSTRate.String(),
			FormatMinor(row.IGSTPaise),
			FormatMinor(row.Realised.Minor),
			row.StageLabel,
			strings.Join(row.Warnings, " | "),
		})
	}
	rows = append(rows,
		[]string{},
		[]string{"Table 6A total", "", "", "", "", FormatMinor(sheet.Table6A.TaxableINRPaise), "", "", "", FormatMinor(sheet.Table6A.IGSTPaise)},
		[]string{"  of which without payment of tax", "", "", "", "", FormatMinor(sheet.Table6AWithout.TaxableINRPaise)},
		[]string{"  of which on payment of tax", "", "", "", "", FormatMinor(sheet.Table6AWith.TaxableINRPaise), "", "", "", FormatMinor(sheet.Table6AWith.IGSTPaise)},
		[]string{"GSTR-3B Table 3.1(b) zero rated", "", "", "", "", FormatMinor(sheet.Table31B.TaxableINRPaise), "", "", "", FormatMinor(sheet.Table31B.IGSTPaise)},
	)
	if len(sheet.Excluded) > 0 {
		rows = append(rows, []string{}, []string{"Left out of Table 6A by this tool"})
		for _, row := range sheet.Excluded {
			rows = append(rows, []string{
				row.Invoice, row.Date.String(), row.Client, row.Currency,
				FormatMinor(row.ForeignValue.Minor), FormatMinor(row.TaxableINRPaise),
				"", "", "", "", "", "", strings.Join(row.Warnings, " | "),
			})
		}
	}
	if len(sheet.Warnings) > 0 {
		rows = append(rows, []string{}, []string{"Check before filing"})
		for _, warning := range sheet.Warnings {
			rows = append(rows, []string{warning})
		}
	}
	for _, row := range rows {
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// ---------- reading a table ----------

type tableRow struct {
	line  int
	cells []string
}

// readTable reads a CSV whose first row is a header, and matches the columns
// by name. It accepts a tab-separated file too, because that is what a copied
// block of spreadsheet cells is.
func readTable(src io.Reader, requiredColumn string) ([]tableRow, map[string]int, []string, error) {
	raw, err := io.ReadAll(src)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("could not read the file: %w", err)
	}
	text := strings.TrimPrefix(string(raw), "\ufeff") // a spreadsheet's byte order mark
	if strings.TrimSpace(text) == "" {
		return nil, nil, nil, fmt.Errorf("that file is empty")
	}

	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	// A pasted block of spreadsheet cells is tab separated. Pick the separator
	// from the header line rather than asking the owner which they have.
	firstLine, _, _ := strings.Cut(text, "\n")
	if strings.Count(firstLine, "\t") > strings.Count(firstLine, ",") {
		reader.Comma = '\t'
	}

	records, err := reader.ReadAll()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("that file is not a readable CSV: %w", err)
	}
	if len(records) == 0 {
		return nil, nil, nil, fmt.Errorf("that file is empty")
	}

	header := map[string]int{}
	for i, name := range records[0] {
		header[columnKey(name)] = i
	}
	if _, ok := header[requiredColumn]; !ok {
		return nil, nil, nil, fmt.Errorf("the first row has to be a header with a %q column; the columns this tool writes are %s",
			requiredColumn, strings.Join(headerNamesFor(requiredColumn), ", "))
	}

	warnings := []string{}
	rows := []tableRow{}
	for i, cells := range records[1:] {
		line := i + 2 // the header is line 1
		blank := true
		for _, cell := range cells {
			if strings.TrimSpace(cell) != "" {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		rows = append(rows, tableRow{line: line, cells: cells})
	}
	return rows, header, warnings, nil
}

func headerNamesFor(requiredColumn string) []string {
	if requiredColumn == "reference" {
		return remittanceColumns
	}
	return invoiceColumns
}

// columnKey normalises a header cell, so "Invoice No.", "invoice_no" and
// "INVOICE" all land on the same column.
func columnKey(name string) string {
	lowered := strings.ToLower(strings.TrimSpace(name))
	mapped := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r == ' ', r == '_', r == '-', r == '.':
			return '_'
		default:
			return -1
		}
	}, lowered)
	for strings.Contains(mapped, "__") {
		mapped = strings.ReplaceAll(mapped, "__", "_")
	}
	mapped = strings.Trim(mapped, "_")
	switch mapped {
	case "invoice_no", "invoice_number", "number", "bill_no":
		return "invoice"
	case "invoice_date":
		return "date"
	case "customer", "client_name", "buyer":
		return "client"
	case "amount_fcy", "invoice_value", "value_fcy":
		return "value"
	case "inr", "value_inr", "rupee_value", "taxable_value":
		return "inr_value"
	case "firc", "firc_no", "ref", "advice_no", "irm":
		return "reference"
	case "credited_on", "value_date", "credit_date":
		return "date"
	case "payer", "sender", "remitter_name":
		return "remitter"
	case "amount_received", "gross", "gross_amount", "amount":
		return "amount"
	case "charges", "bank_charges_fcy":
		return "bank_charges"
	}
	return mapped
}

func field(header map[string]int, cells []string, name string) string {
	i, ok := header[name]
	if !ok || i >= len(cells) {
		return ""
	}
	return strings.TrimSpace(cells[i])
}

func intOrBlank(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}
