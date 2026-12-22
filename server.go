package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/export-services-gst-lut-helper/internal/exportsvc"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large, and a CSV of a few thousand invoices is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's client list.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/invoice", s.handleInvoiceDetail)
	s.mux.HandleFunc("GET /api/lut", s.handleLUT)
	s.mux.HandleFunc("GET /api/assess", s.handleAssess)
	s.mux.HandleFunc("GET /api/suggest", s.handleSuggest)
	s.mux.HandleFunc("GET /api/worksheet", s.handleWorksheet)
	s.mux.HandleFunc("GET /api/year", s.handleYear)
	s.mux.HandleFunc("GET /api/invoices.csv", s.handleExportInvoices)
	s.mux.HandleFunc("GET /api/remittances.csv", s.handleExportRemittances)
	s.mux.HandleFunc("GET /api/board.csv", s.handleExportBoard)
	s.mux.HandleFunc("GET /api/worksheet.csv", s.handleExportWorksheet)

	s.mux.HandleFunc("PUT /api/invoice", s.handlePutInvoice)
	s.mux.HandleFunc("DELETE /api/invoice", s.handleDeleteInvoice)
	s.mux.HandleFunc("PUT /api/remittance", s.handlePutRemittance)
	s.mux.HandleFunc("DELETE /api/remittance", s.handleDeleteRemittance)
	s.mux.HandleFunc("PUT /api/allocation", s.handlePutAllocation)
	s.mux.HandleFunc("POST /api/suggest", s.handleApplySuggestion)
	s.mux.HandleFunc("PUT /api/lut", s.handlePutLUT)
	s.mux.HandleFunc("DELETE /api/lut", s.handleDeleteLUT)
	s.mux.HandleFunc("PUT /api/checklist", s.handlePutChecklist)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("POST /api/settings/fema-by-date", s.handleFEMAByDate)
	s.mux.HandleFunc("PUT /api/edf", s.handlePutEDF)
	s.mux.HandleFunc("POST /api/invoices.csv", s.handleImportInvoices)
	s.mux.HandleFunc("POST /api/remittances.csv", s.handleImportRemittances)
}

// ---------- views ----------
//
// Every amount leaves the server with the text already rendered beside the
// minor units, and every amount arrives as text. No money arithmetic happens
// in the browser, where the only number is a float.

type invoiceView struct {
	exportsvc.Invoice
	ValueText    string `json:"valueText"`
	INRValueText string `json:"inrValueText"`
	RateText     string `json:"rateText"`
	// Verdict is the section 2(6) test in a word or two, for the register.
	Verdict string `json:"verdict"`
}

func viewInvoice(inv exportsvc.Invoice) invoiceView {
	verdict := "met"
	switch e := exportsvc.Assess(inv.Conditions, inv.Date); e.Verdict {
	case "not-export":
		verdict = "fails"
	case "unanswered":
		verdict = fmt.Sprintf("%d unanswered", len(e.Unanswered))
	}
	return invoiceView{
		Invoice:      inv,
		ValueText:    exportsvc.FormatMinor(inv.ForeignMinor),
		INRValueText: exportsvc.FormatMinor(inv.INRPaise),
		RateText:     inv.IGSTRate.String(),
		Verdict:      verdict,
	}
}

type remittanceView struct {
	exportsvc.Remittance
	AmountText      string `json:"amountText"`
	ChargesText     string `json:"chargesText"`
	INRCreditedText string `json:"inrCreditedText"`
	AllocatedText   string `json:"allocatedText"`
	AvailableText   string `json:"availableText"`
	Allocated       int64  `json:"allocated"`
	Available       int64  `json:"available"`
}

func viewRemittance(r *exportsvc.Register, rem exportsvc.Remittance) remittanceView {
	allocated := r.AllocatedFromRemittance(rem.Ref)
	available := rem.Allocatable() - allocated
	return remittanceView{
		Remittance:      rem,
		AmountText:      exportsvc.FormatMinor(rem.GrossMinor),
		ChargesText:     exportsvc.FormatMinor(rem.ChargesMinor),
		INRCreditedText: exportsvc.FormatMinor(rem.INRCreditedPaise),
		AllocatedText:   exportsvc.FormatMinor(allocated),
		AvailableText:   exportsvc.FormatMinor(available),
		Allocated:       allocated,
		Available:       available,
	}
}

// ---------- reads ----------

type stateResponse struct {
	Today          exportsvc.Date        `json:"today"`
	DataFile       string                `json:"dataFile"`
	Business       exportsvc.Business    `json:"business"`
	Settings       exportsvc.Settings    `json:"settings"`
	Defaults       exportsvc.Settings    `json:"defaults"`
	StaleFEMA      *exportsvc.StaleFEMA  `json:"staleFema"`
	LUTs           []exportsvc.LUT       `json:"luts"`
	Invoices       []invoiceView         `json:"invoices"`
	Remittances    []remittanceView      `json:"remittances"`
	Allocations    []allocationView      `json:"allocations"`
	Currencies     []string              `json:"currencies"`
	Clients        []string              `json:"clients"`
	Periods        []periodOption        `json:"periods"`
	FinancialYears []financialYearOption `json:"financialYears"`
	CurrentYear    financialYearOption   `json:"currentYear"`
}

type allocationView struct {
	exportsvc.Allocation
	AmountText string `json:"amountText"`
	Currency   string `json:"currency"`
}

type periodOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type financialYearOption struct {
	Value int    `json:"value"`
	Label string `json:"label"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:          exportsvc.Today(),
		DataFile:       s.store.Path(),
		Defaults:       exportsvc.DefaultSettings(),
		LUTs:           []exportsvc.LUT{},
		Invoices:       []invoiceView{},
		Remittances:    []remittanceView{},
		Allocations:    []allocationView{},
		Currencies:     []string{},
		Clients:        []string{},
		Periods:        []periodOption{},
		FinancialYears: []financialYearOption{},
	}
	s.store.Read(func(register *exportsvc.Register) {
		out.Business = register.Business
		out.Settings = register.Settings
		out.StaleFEMA = register.StaleFEMA()
		out.LUTs = append(out.LUTs, register.LUTs...)
		for _, inv := range register.Invoices {
			out.Invoices = append(out.Invoices, viewInvoice(inv))
		}
		for _, rem := range register.Remittances {
			out.Remittances = append(out.Remittances, viewRemittance(register, rem))
		}
		for _, a := range register.Allocations {
			currency := ""
			if inv, ok := register.FindInvoice(a.Invoice); ok {
				currency = inv.Currency
			}
			out.Allocations = append(out.Allocations, allocationView{
				Allocation: a,
				AmountText: exportsvc.FormatMinor(a.Minor),
				Currency:   currency,
			})
		}
		out.Currencies = append(out.Currencies, register.Currencies()...)
		out.Clients = append(out.Clients, register.Clients()...)
		for _, p := range register.Periods() {
			out.Periods = append(out.Periods, periodOption{Value: p.String(), Label: p.Label()})
		}
		for _, fy := range register.FinancialYears() {
			out.FinancialYears = append(out.FinancialYears, financialYearOption{Value: int(fy), Label: fy.String()})
		}
	})
	current := exportsvc.FinancialYearOf(out.Today)
	out.CurrentYear = financialYearOption{Value: int(current), Label: current.String()}
	writeJSON(w, http.StatusOK, out)
}

type boardResponse struct {
	AsOf      exportsvc.Date              `json:"asOf"`
	Rows      []exportsvc.Realisation     `json:"rows"`
	Counts    exportsvc.StageCounts       `json:"counts"`
	Totals    []exportsvc.CurrencyTotals  `json:"totals"`
	Unmapped  []exportsvc.UnmappedReceipt `json:"unmapped"`
	LUTStatus exportsvc.LUTStatus         `json:"lutStatus"`
	EDF       []exportsvc.EDFMonth        `json:"edf"`
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := boardResponse{AsOf: asOf, Rows: []exportsvc.Realisation{}}
	s.store.Read(func(register *exportsvc.Register) {
		out.Rows = append(out.Rows, register.Board(asOf)...)
		out.Totals = register.Totals(asOf)
		out.Unmapped = register.Unmapped(asOf)
		out.LUTStatus = register.LUTStatusOn(asOf)
		out.EDF = register.EDFMonths(asOf)
	})
	out.Counts = exportsvc.Count(out.Rows)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleInvoiceDetail(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	number := strings.TrimSpace(r.URL.Query().Get("number"))
	var row exportsvc.Realisation
	found := false
	s.store.Read(func(register *exportsvc.Register) {
		inv, ok := register.FindInvoice(number)
		if !ok {
			return
		}
		found = true
		row = register.Realise(inv, asOf)
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no invoice %q on the register", number))
		return
	}
	writeJSON(w, http.StatusOK, row)
}

type lutResponse struct {
	Status    exportsvc.LUTStatus       `json:"status"`
	Year      int                       `json:"year"`
	YearLabel string                    `json:"yearLabel"`
	Checklist []exportsvc.ChecklistItem `json:"checklist"`
	Done      int                       `json:"done"`
	Total     int                       `json:"total"`
	Years     []exportsvc.LUTYear       `json:"years"`
}

func (s *Server) handleLUT(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// The checklist is usually wanted for the year being furnished, which is
	// not always the year we are in.
	fy := exportsvc.FinancialYearOf(asOf)
	if raw := strings.TrimSpace(r.URL.Query().Get("fy")); raw != "" {
		parsed, err := exportsvc.ParseFinancialYear(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		fy = parsed
	}
	out := lutResponse{Year: int(fy), YearLabel: fy.String(), Checklist: []exportsvc.ChecklistItem{}}
	s.store.Read(func(register *exportsvc.Register) {
		out.Status = register.LUTStatusOn(asOf)
		out.Checklist = register.Checklist(fy)
		out.Done, out.Total = register.ChecklistProgress(fy)
		out.Years = register.LUTYears()
	})
	writeJSON(w, http.StatusOK, out)
}

// handleAssess runs the section 2(6) test on answers given in the query, for
// the owner checking a supply before they raise the invoice for it. The rules
// that apply are the ones on the date given, or today's.
func (s *Server) handleAssess(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	read := func(name string) (exportsvc.Answer, error) { return exportsvc.ParseAnswer(query.Get(name)) }
	var c exportsvc.Conditions
	var err error
	for name, target := range map[string]*exportsvc.Answer{
		"supplierInIndia":           &c.SupplierInIndia,
		"recipientOutsideIndia":     &c.RecipientOutsideIndia,
		"placeOfSupplyOutsideIndia": &c.PlaceOfSupplyOutsideIndia,
		"notDistinctPerson":         &c.NotDistinctPerson,
		"intermediary":              &c.Intermediary,
		"performanceInIndia":        &c.PerformanceInIndia,
	} {
		if *target, err = read(name); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%s: %w", name, err))
			return
		}
	}
	on, err := exportsvc.ParseDate(query.Get("date"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if on.Zero() {
		on = exportsvc.Today()
	}
	writeJSON(w, http.StatusOK, exportsvc.Assess(c, on))
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	var out exportsvc.Suggestion
	var suggestErr error
	s.store.Read(func(register *exportsvc.Register) {
		out, suggestErr = register.Suggest(ref, asOf)
	})
	if suggestErr != nil {
		writeError(w, http.StatusNotFound, suggestErr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) worksheet(r *http.Request) (exportsvc.Worksheet, error) {
	asOf, err := asOfParam(r)
	if err != nil {
		return exportsvc.Worksheet{}, err
	}
	period, err := exportsvc.ParseReturnPeriod(r.URL.Query().Get("period"))
	if err != nil {
		return exportsvc.Worksheet{}, err
	}
	if period.Zero() {
		period = exportsvc.ReturnPeriodOf(asOf)
	}
	var out exportsvc.Worksheet
	s.store.Read(func(register *exportsvc.Register) { out = register.Worksheet(period, asOf) })
	return out, nil
}

func (s *Server) handleWorksheet(w http.ResponseWriter, r *http.Request) {
	sheet, err := s.worksheet(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, sheet)
}

func (s *Server) handleYear(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	fy := exportsvc.FinancialYearOf(asOf)
	if raw := strings.TrimSpace(r.URL.Query().Get("fy")); raw != "" {
		parsed, err := exportsvc.ParseFinancialYear(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		fy = parsed
	}
	var out exportsvc.Year
	s.store.Read(func(register *exportsvc.Register) { out = register.Year(fy, asOf) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- exports ----------
//
// The status line goes out with the first byte, so a write that fails
// part-way can only stop. Nothing is lost: an export does not touch the data
// file and the owner simply downloads it again.

func (s *Server) handleExportInvoices(w http.ResponseWriter, r *http.Request) {
	attach(w, "export-invoices.csv")
	s.store.Read(func(register *exportsvc.Register) {
		_ = exportsvc.WriteInvoicesCSV(w, register)
	})
}

func (s *Server) handleExportRemittances(w http.ResponseWriter, r *http.Request) {
	attach(w, "export-remittances.csv")
	s.store.Read(func(register *exportsvc.Register) {
		_ = exportsvc.WriteRemittancesCSV(w, register)
	})
}

func (s *Server) handleExportBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	attach(w, "export-realisation-board.csv")
	s.store.Read(func(register *exportsvc.Register) {
		_ = exportsvc.WriteBoardCSV(w, register.Board(asOf))
	})
}

func (s *Server) handleExportWorksheet(w http.ResponseWriter, r *http.Request) {
	sheet, err := s.worksheet(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	attach(w, fmt.Sprintf("gstr1-table-6a-%s.csv", sheet.Period))
	_ = exportsvc.WriteWorksheetCSV(w, sheet)
}

func attach(w http.ResponseWriter, filename string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
}

// ---------- writes ----------

type invoiceRequest struct {
	Number        string               `json:"number"`
	Date          string               `json:"date"`
	Client        string               `json:"client"`
	ClientCountry string               `json:"clientCountry"`
	Description   string               `json:"description"`
	Currency      string               `json:"currency"`
	Value         string               `json:"value"`
	INRValue      string               `json:"inrValue"`
	Route         string               `json:"route"`
	IGSTRate      string               `json:"igstRate"`
	Conditions    exportsvc.Conditions `json:"conditions"`
	Rule96AMonths int                  `json:"rule96AMonths"`
	FEMAMonths    int                  `json:"femaMonths"`
	ExtendedTo    string               `json:"extendedTo"`
	FEMAExtended  string               `json:"femaExtendedTo"`
	Notes         string               `json:"notes"`
}

func (in invoiceRequest) invoice() (exportsvc.Invoice, error) {
	out := exportsvc.Invoice{
		Number:        in.Number,
		Client:        in.Client,
		ClientCountry: in.ClientCountry,
		Description:   in.Description,
		Currency:      in.Currency,
		Conditions:    in.Conditions,
		Rule96AMonths: in.Rule96AMonths,
		FEMAMonths:    in.FEMAMonths,
		Notes:         in.Notes,
	}
	var err error
	if out.Date, err = exportsvc.ParseDate(in.Date); err != nil {
		return out, err
	}
	if out.ExtendedTo, err = exportsvc.ParseDate(in.ExtendedTo); err != nil {
		return out, err
	}
	if out.FEMAExtendedTo, err = exportsvc.ParseDate(in.FEMAExtended); err != nil {
		return out, err
	}
	if out.ForeignMinor, err = exportsvc.ParseMinor(in.Value); err != nil {
		return out, fmt.Errorf("the invoice value: %w", err)
	}
	if out.INRPaise, err = exportsvc.ParseMinor(in.INRValue); err != nil {
		return out, fmt.Errorf("the rupee value: %w", err)
	}
	if out.Route, err = exportsvc.ParseRoute(in.Route); err != nil {
		return out, err
	}
	if raw := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(in.IGSTRate), "%")); raw != "" {
		if out.IGSTRate, err = exportsvc.NewRate(raw); err != nil {
			return out, fmt.Errorf("the IGST rate: %w", err)
		}
	}
	return out, nil
}

func (s *Server) handlePutInvoice(w http.ResponseWriter, r *http.Request) {
	var in invoiceRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	invoice, err := in.invoice()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved exportsvc.Invoice
	if err := s.store.Write(func(register *exportsvc.Register) error {
		var err error
		saved, err = register.PutInvoice(invoice)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, viewInvoice(saved))
}

func (s *Server) handleDeleteInvoice(w http.ResponseWriter, r *http.Request) {
	number := strings.TrimSpace(r.URL.Query().Get("number"))
	freed := 0
	if err := s.store.Write(func(register *exportsvc.Register) error {
		count, ok := register.RemoveInvoice(number)
		if !ok {
			return fmt.Errorf("there is no invoice %q on the register", number)
		}
		freed = count
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": number, "mappingsFreed": freed})
}

type remittanceRequest struct {
	Ref         string `json:"ref"`
	Date        string `json:"date"`
	Remitter    string `json:"remitter"`
	Currency    string `json:"currency"`
	Amount      string `json:"amount"`
	Charges     string `json:"charges"`
	INRCredited string `json:"inrCredited"`
	PurposeCode string `json:"purposeCode"`
	BRCNumber   string `json:"brcNumber"`
	BRCDate     string `json:"brcDate"`
	Notes       string `json:"notes"`
}

func (in remittanceRequest) remittance() (exportsvc.Remittance, error) {
	out := exportsvc.Remittance{
		Ref:         in.Ref,
		Remitter:    in.Remitter,
		Currency:    in.Currency,
		PurposeCode: in.PurposeCode,
		BRCNumber:   in.BRCNumber,
		Notes:       in.Notes,
	}
	var err error
	if out.Date, err = exportsvc.ParseDate(in.Date); err != nil {
		return out, err
	}
	if out.BRCDate, err = exportsvc.ParseDate(in.BRCDate); err != nil {
		return out, err
	}
	if out.GrossMinor, err = exportsvc.ParseMinor(in.Amount); err != nil {
		return out, fmt.Errorf("the amount received: %w", err)
	}
	if out.ChargesMinor, err = exportsvc.ParseMinor(in.Charges); err != nil {
		return out, fmt.Errorf("the bank charges: %w", err)
	}
	if out.INRCreditedPaise, err = exportsvc.ParseMinor(in.INRCredited); err != nil {
		return out, fmt.Errorf("the rupees credited: %w", err)
	}
	return out, nil
}

func (s *Server) handlePutRemittance(w http.ResponseWriter, r *http.Request) {
	var in remittanceRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	remittance, err := in.remittance()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved exportsvc.Remittance
	if err := s.store.Write(func(register *exportsvc.Register) error {
		var err error
		saved, err = register.PutRemittance(remittance)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out remittanceView
	s.store.Read(func(register *exportsvc.Register) { out = viewRemittance(register, saved) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteRemittance(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	freed := 0
	if err := s.store.Write(func(register *exportsvc.Register) error {
		count, ok := register.RemoveRemittance(ref)
		if !ok {
			return fmt.Errorf("there is no receipt %q on the register", ref)
		}
		freed = count
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": ref, "mappingsFreed": freed})
}

type allocationRequest struct {
	Remittance string `json:"remittance"`
	Invoice    string `json:"invoice"`
	Amount     string `json:"amount"`
	Notes      string `json:"notes"`
}

func (s *Server) handlePutAllocation(w http.ResponseWriter, r *http.Request) {
	var in allocationRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	minor, err := exportsvc.ParseMinor(in.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the amount to map: %w", err))
		return
	}
	if err := s.store.Write(func(register *exportsvc.Register) error {
		return register.Allocate(exportsvc.Allocation{
			Remittance: in.Remittance,
			Invoice:    in.Invoice,
			Minor:      minor,
			Notes:      in.Notes,
		})
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleApplySuggestion(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if err := s.store.Write(func(register *exportsvc.Register) error {
		suggestion, err := register.Suggest(ref, asOf)
		if err != nil {
			return err
		}
		if len(suggestion.Lines) == 0 {
			return fmt.Errorf("there is nothing to map this receipt against: %s", suggestion.Note)
		}
		return register.Apply(suggestion)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type lutRequest struct {
	FinancialYear string `json:"financialYear"`
	ARN           string `json:"arn"`
	FiledOn       string `json:"filedOn"`
	Notes         string `json:"notes"`
}

func (s *Server) handlePutLUT(w http.ResponseWriter, r *http.Request) {
	var in lutRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	fy, err := exportsvc.ParseFinancialYear(in.FinancialYear)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	filedOn, err := exportsvc.ParseDate(in.FiledOn)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved exportsvc.LUT
	if err := s.store.Write(func(register *exportsvc.Register) error {
		var err error
		saved, err = register.PutLUT(exportsvc.LUT{
			FinancialYear: fy,
			ARN:           in.ARN,
			FiledOn:       filedOn,
			Notes:         in.Notes,
		})
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteLUT(w http.ResponseWriter, r *http.Request) {
	fy, err := exportsvc.ParseFinancialYear(r.URL.Query().Get("fy"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *exportsvc.Register) error {
		if !register.RemoveLUT(fy) {
			return fmt.Errorf("no Letter of Undertaking is recorded for %s", fy)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": fy.String()})
}

type checklistRequest struct {
	FinancialYear string `json:"financialYear"`
	Item          string `json:"item"`
	Done          bool   `json:"done"`
}

func (s *Server) handlePutChecklist(w http.ResponseWriter, r *http.Request) {
	var in checklistRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	fy, err := exportsvc.ParseFinancialYear(in.FinancialYear)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out []exportsvc.ChecklistItem
	if err := s.store.Write(func(register *exportsvc.Register) error {
		if err := register.SetChecklistItem(fy, in.Item, in.Done); err != nil {
			return err
		}
		out = register.Checklist(fy)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type settingsRequest struct {
	Business *exportsvc.Business `json:"business"`
	Settings *settingsPayload    `json:"settings"`
}

// settingsPayload takes the rates as text for the same reason the amounts are
// text: a percentage typed into a browser must not travel as a float.
type settingsPayload struct {
	Rule96AMonths     int                  `json:"rule96AMonths"`
	Rule96AGraceDays  int                  `json:"rule96AGraceDays"`
	FEMAMonths        int                  `json:"femaMonths"`
	InterestRate      string               `json:"interestRate"`
	DaysInYear        int                  `json:"daysInYear"`
	WatchDays         int                  `json:"watchDays"`
	UrgentDays        int                  `json:"urgentDays"`
	LUTReminderDays   int                  `json:"lutReminderDays"`
	LUTUrgentDays     int                  `json:"lutUrgentDays"`
	DefaultCurrency   string               `json:"defaultCurrency"`
	DefaultIGSTRate   string               `json:"defaultIgstRate"`
	DefaultConditions exportsvc.Conditions `json:"defaultConditions"`
}

func (in settingsPayload) settings() (exportsvc.Settings, error) {
	out := exportsvc.Settings{
		Rule96AMonths:     in.Rule96AMonths,
		Rule96AGraceDays:  in.Rule96AGraceDays,
		FEMAMonths:        in.FEMAMonths,
		DaysInYear:        in.DaysInYear,
		WatchDays:         in.WatchDays,
		UrgentDays:        in.UrgentDays,
		LUTReminderDays:   in.LUTReminderDays,
		LUTUrgentDays:     in.LUTUrgentDays,
		DefaultCurrency:   in.DefaultCurrency,
		DefaultConditions: in.DefaultConditions,
	}
	rate, err := readRate(in.InterestRate)
	if err != nil {
		return out, fmt.Errorf("the interest rate: %w", err)
	}
	out.InterestRate = rate
	if out.DefaultIGSTRate, err = readRate(in.DefaultIGSTRate); err != nil {
		return out, fmt.Errorf("the default IGST rate: %w", err)
	}
	return out, nil
}

func readRate(raw string) (exportsvc.Rate, error) {
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
	if trimmed == "" {
		return 0, nil
	}
	return exportsvc.NewRate(trimmed)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *exportsvc.Register) error {
		if in.Business != nil {
			if err := exportsvc.ValidateGSTIN(in.Business.GSTIN); err != nil {
				return err
			}
			register.Business = *in.Business
		}
		if in.Settings != nil {
			settings, err := in.Settings.settings()
			if err != nil {
				return err
			}
			// Validate before storing, so a figure typed as 1800 when 18 was
			// meant is refused at the form rather than quietly producing a
			// demand eighteen times too large later.
			if err := settings.Validate(); err != nil {
				return err
			}
			register.Settings = settings
		}
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// handleFEMAByDate drops the single FEMA period saved in the settings, so the
// dated periods apply. It touches nothing else.
func (s *Server) handleFEMAByDate(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Write(func(register *exportsvc.Register) error {
		register.Settings.FEMAMonths = exportsvc.DefaultFEMAMonths
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

type edfRequest struct {
	Period string `json:"period"`
	Done   bool   `json:"done"`
}

func (s *Server) handlePutEDF(w http.ResponseWriter, r *http.Request) {
	var in edfRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	period, err := exportsvc.ParseReturnPeriod(in.Period)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *exportsvc.Register) error {
		return register.MarkEDF(period, in.Done, exportsvc.Today())
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"period": period.String()})
}

type importResponse struct {
	Mode     string   `json:"mode"`
	Read     int      `json:"read"`
	Saved    int      `json:"saved"`
	Warnings []string `json:"warnings"`
}

func (s *Server) handleImportInvoices(w http.ResponseWriter, r *http.Request) {
	body, mode, err := importBody(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	invoices, warnings, err := exportsvc.ReadInvoicesCSV(strings.NewReader(body))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := importResponse{Mode: mode, Read: len(invoices), Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}

	switch mode {
	case "replace":
		// Validate every row before anything is replaced: a replace that
		// half-works would lose the register it replaced.
		check := exportsvc.New()
		for _, inv := range invoices {
			if _, err := check.PutInvoice(inv); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("nothing was replaced: %w", err))
				return
			}
		}
		if err := s.store.ReplaceInvoices(check.Invoices); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		out.Saved = len(check.Invoices)
	case "merge":
		if err := s.store.Write(func(register *exportsvc.Register) error {
			for _, inv := range invoices {
				if _, err := register.PutInvoice(inv); err != nil {
					out.Warnings = append(out.Warnings, err.Error())
					continue
				}
				out.Saved++
			}
			return nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleImportRemittances(w http.ResponseWriter, r *http.Request) {
	body, mode, err := importBody(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	receipts, warnings, err := exportsvc.ReadRemittancesCSV(strings.NewReader(body))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := importResponse{Mode: mode, Read: len(receipts), Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}

	switch mode {
	case "replace":
		check := exportsvc.New()
		for _, rem := range receipts {
			if _, err := check.PutRemittance(rem); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("nothing was replaced: %w", err))
				return
			}
		}
		if err := s.store.ReplaceRemittances(check.Remittances); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		out.Saved = len(check.Remittances)
	case "merge":
		if err := s.store.Write(func(register *exportsvc.Register) error {
			for _, rem := range receipts {
				if _, err := register.PutRemittance(rem); err != nil {
					out.Warnings = append(out.Warnings, err.Error())
					continue
				}
				out.Saved++
			}
			return nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func importBody(w http.ResponseWriter, r *http.Request) (body, mode string, err error) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		return "", "", fmt.Errorf("that file is too large to import: %w", err)
	}
	mode = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "merge"
	}
	if mode != "merge" && mode != "replace" {
		return "", "", fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode)
	}
	return string(raw), mode, nil
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead — "where will this
// invoice stand in March?" — or back.
func asOfParam(r *http.Request) (exportsvc.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return exportsvc.Today(), nil
	}
	parsed, err := exportsvc.ParseDate(raw)
	if err != nil {
		return exportsvc.Date{}, err
	}
	if parsed.Zero() {
		return exportsvc.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
