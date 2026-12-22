package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/export-services-gst-lut-helper/internal/exportsvc"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return NewServer(store, os.DirFS("web"))
}

func do(t *testing.T, s *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("could not read the response: %v\n%s", err, rec.Body.String())
	}
	return out
}

const invoiceBody = `{
  "number":"INV-2026-001","date":"2026-04-10","client":"Acme Software Inc",
  "clientCountry":"United States","description":"Design retainer","currency":"USD",
  "value":"5,000.00","inrValue":"4,15,000.00","route":"lut","igstRate":"18%",
  "conditions":{"supplierInIndia":"yes","recipientOutsideIndia":"yes",
    "placeOfSupplyOutsideIndia":"yes","notDistinctPerson":"yes",
    "intermediary":"no","performanceInIndia":"no"},
  "rule96AMonths":0,"femaMonths":0,"extendedTo":"","notes":""
}`

const lutBody = `{"financialYear":"2026-27","arn":"AD290426000000X","filedOn":"2026-04-02","notes":""}`

func TestStateStartsEmptyAndCarriesTheDefaults(t *testing.T) {
	s := testServer(t)
	out := decode[stateResponse](t, do(t, s, "GET", "/api/state", ""), http.StatusOK)
	if len(out.Invoices) != 0 || len(out.Remittances) != 0 || len(out.LUTs) != 0 {
		t.Errorf("a fresh register is not empty: %+v", out)
	}
	if out.Settings.Rule96AMonths != exportsvc.DefaultRule96AMonths || out.Settings.FEMAMonths != exportsvc.DefaultFEMAMonths {
		t.Errorf("settings = %+v", out.Settings)
	}
	if out.Defaults != exportsvc.DefaultSettings() {
		t.Error("the shipped defaults should be sent so the interface can offer a reset")
	}
	if out.DataFile == "" || out.Today.Zero() {
		t.Errorf("the state should say which file and what day: %+v", out)
	}
	if out.CurrentYear.Label == "" {
		t.Error("the current financial year should be named")
	}
}

func TestAmountsTravelAsTextAndArriveExact(t *testing.T) {
	s := testServer(t)
	got := decode[invoiceView](t, do(t, s, "PUT", "/api/invoice", invoiceBody), http.StatusOK)
	if got.ForeignMinor != 500000 {
		t.Errorf("USD 5,000.00 arrived as %d minor units", got.ForeignMinor)
	}
	if got.INRPaise != 41500000 {
		t.Errorf("INR 4,15,000.00 arrived as %d paise", got.INRPaise)
	}
	if got.IGSTRate != 1800 {
		t.Errorf("18%% arrived as %v", got.IGSTRate)
	}
	if got.ValueText != "5,000.00" || got.INRValueText != "4,15,000.00" || got.RateText != "18%" {
		t.Errorf("the view should carry the rendered text: %+v", got)
	}
}

func TestBadInputComesBackAsABadRequestWithAReason(t *testing.T) {
	s := testServer(t)
	cases := []struct {
		name  string
		body  string
		wants string
	}{
		{"not an amount", strings.Replace(invoiceBody, `"5,000.00"`, `"five thousand"`, 1), "invoice value"},
		{"no date", strings.Replace(invoiceBody, `"2026-04-10"`, `""`, 1), "date"},
		{"a day that does not exist", strings.Replace(invoiceBody, `"2026-04-10"`, `"2026-02-30"`, 1), "is not a date"},
		{"an unknown field", `{"number":"A","mystery":1}`, "could not read the request"},
		{"not JSON at all", `hello`, "could not read the request"},
	}
	for _, c := range cases {
		rec := do(t, s, "PUT", "/api/invoice", c.body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", c.name, rec.Code)
			continue
		}
		if !strings.Contains(rec.Body.String(), c.wants) {
			t.Errorf("%s: %s does not mention %q", c.name, rec.Body.String(), c.wants)
		}
	}
}

func TestTheBoardAnswersForADateYouChoose(t *testing.T) {
	s := testServer(t)
	decode[exportsvc.LUT](t, do(t, s, "PUT", "/api/lut", lutBody), http.StatusOK)
	decode[invoiceView](t, do(t, s, "PUT", "/api/invoice", invoiceBody), http.StatusOK)

	early := decode[boardResponse](t, do(t, s, "GET", "/api/board?asOf=2026-05-01", ""), http.StatusOK)
	if len(early.Rows) != 1 || early.Rows[0].Stage != exportsvc.StageOpen {
		t.Fatalf("on 1 May 2026 the invoice is open, got %+v", early.Rows)
	}
	if early.Counts.Total != 1 || early.Counts.NoCover != 0 {
		t.Errorf("counts = %+v", early.Counts)
	}
	if early.LUTStatus.State != exportsvc.LUTCovered {
		t.Errorf("the board should carry the LUT position, got %q", early.LUTStatus.State)
	}

	late := decode[boardResponse](t, do(t, s, "GET", "/api/board?asOf=2027-08-01", ""), http.StatusOK)
	if late.Rows[0].Stage != exportsvc.StageRule96AOverdue {
		t.Fatalf("past 10 July 2027 it is past the rule 96A date, got %q", late.Rows[0].Stage)
	}
	if late.Rows[0].Exposure == nil || late.Rows[0].Exposure.TaxPaise != 7470000 {
		t.Errorf("exposure = %+v", late.Rows[0].Exposure)
	}

	if rec := do(t, s, "GET", "/api/board?asOf=not-a-date", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a bad asOf gave %d", rec.Code)
	}
}

func TestMappingAReceiptEndToEnd(t *testing.T) {
	s := testServer(t)
	decode[invoiceView](t, do(t, s, "PUT", "/api/invoice", invoiceBody), http.StatusOK)
	decode[remittanceView](t, do(t, s, "PUT", "/api/remittance", `{
	  "ref":"FIRC-001","date":"2026-05-20","remitter":"ACME SOFTWARE INC","currency":"USD",
	  "amount":"3,000.00","charges":"25.00","inrCredited":"2,47,500.00","purposeCode":"P0000",
	  "brcNumber":"","brcDate":"","notes":""}`), http.StatusOK)

	suggestion := decode[exportsvc.Suggestion](t, do(t, s, "GET", "/api/suggest?ref=FIRC-001&asOf=2026-05-21", ""), http.StatusOK)
	if len(suggestion.Lines) != 1 || suggestion.Lines[0].Propose.Minor != 302500 {
		t.Fatalf("suggestion = %+v", suggestion.Lines)
	}

	state := decode[stateResponse](t, do(t, s, "POST", "/api/suggest?ref=FIRC-001&asOf=2026-05-21", ""), http.StatusOK)
	if len(state.Allocations) != 1 || state.Allocations[0].Minor != 302500 {
		t.Fatalf("after applying, allocations = %+v", state.Allocations)
	}
	if state.Allocations[0].Currency != "USD" || state.Allocations[0].AmountText != "3,025.00" {
		t.Errorf("the allocation view = %+v", state.Allocations[0])
	}
	if state.Remittances[0].Available != 0 {
		t.Errorf("the receipt should be fully mapped, %s is still free", state.Remittances[0].AvailableText)
	}

	// Mapping by hand on top of that cannot exceed the invoice.
	rec := do(t, s, "PUT", "/api/allocation", `{"remittance":"FIRC-001","invoice":"INV-2026-001","amount":"9,000.00","notes":""}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "left to map") {
		t.Errorf("over-mapping gave %d: %s", rec.Code, rec.Body.String())
	}

	// Unmapping it puts the money back.
	state = decode[stateResponse](t, do(t, s, "PUT", "/api/allocation",
		`{"remittance":"FIRC-001","invoice":"INV-2026-001","amount":"0","notes":""}`), http.StatusOK)
	if len(state.Allocations) != 0 || state.Remittances[0].Available != 302500 {
		t.Errorf("after unmapping: %d allocations, %s available", len(state.Allocations), state.Remittances[0].AvailableText)
	}
}

func TestDeletingAnInvoiceReportsTheMappingsItFreed(t *testing.T) {
	s := testServer(t)
	decode[invoiceView](t, do(t, s, "PUT", "/api/invoice", invoiceBody), http.StatusOK)
	decode[remittanceView](t, do(t, s, "PUT", "/api/remittance", `{
	  "ref":"FIRC-001","date":"2026-05-20","remitter":"Acme","currency":"USD",
	  "amount":"3,000.00","charges":"","inrCredited":"","purposeCode":"","brcNumber":"","brcDate":"","notes":""}`), http.StatusOK)
	do(t, s, "PUT", "/api/allocation", `{"remittance":"FIRC-001","invoice":"INV-2026-001","amount":"3,000.00","notes":""}`)

	out := decode[map[string]any](t, do(t, s, "DELETE", "/api/invoice?number=INV-2026-001", ""), http.StatusOK)
	if out["mappingsFreed"].(float64) != 1 {
		t.Errorf("response = %+v", out)
	}
	if rec := do(t, s, "DELETE", "/api/invoice?number=INV-2026-001", ""); rec.Code != http.StatusNotFound {
		t.Errorf("deleting it twice gave %d", rec.Code)
	}
	state := decode[stateResponse](t, do(t, s, "GET", "/api/state", ""), http.StatusOK)
	if len(state.Remittances) != 1 || state.Remittances[0].Available != 300000 {
		t.Error("the receipt should be back to unmapped")
	}
}

func TestLUTEndpointCarriesTheChecklist(t *testing.T) {
	s := testServer(t)
	decode[exportsvc.LUT](t, do(t, s, "PUT", "/api/lut", lutBody), http.StatusOK)

	out := decode[lutResponse](t, do(t, s, "GET", "/api/lut?asOf=2026-09-01", ""), http.StatusOK)
	if out.Status.State != exportsvc.LUTCovered || out.YearLabel != "2026-27" {
		t.Fatalf("%+v", out.Status)
	}
	if len(out.Checklist) == 0 || out.Done != 0 {
		t.Fatalf("checklist = %d items, %d done", len(out.Checklist), out.Done)
	}

	items := decode[[]exportsvc.ChecklistItem](t, do(t, s, "PUT", "/api/checklist",
		`{"financialYear":"2027-28","item":"witnesses","done":true}`), http.StatusOK)
	ticked := 0
	for _, item := range items {
		if item.Done {
			ticked++
		}
	}
	if ticked != 1 {
		t.Errorf("%d items ticked after one tick", ticked)
	}
	// The tick belongs to 2027-28, not to 2026-27.
	out = decode[lutResponse](t, do(t, s, "GET", "/api/lut?asOf=2026-09-01&fy=2026-27", ""), http.StatusOK)
	if out.Done != 0 {
		t.Errorf("a tick on next year showed up on this year: %d", out.Done)
	}

	if rec := do(t, s, "PUT", "/api/checklist", `{"financialYear":"2027-28","item":"nope","done":true}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown checklist item gave %d", rec.Code)
	}
	if rec := do(t, s, "DELETE", "/api/lut?fy=2030-31", ""); rec.Code != http.StatusNotFound {
		t.Errorf("deleting an LUT that is not there gave %d", rec.Code)
	}
	if rec := do(t, s, "DELETE", "/api/lut?fy=2026-27", ""); rec.Code != http.StatusOK {
		t.Errorf("deleting the LUT gave %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAssessRunsTheTestWithoutSavingAnything(t *testing.T) {
	s := testServer(t)
	query := "/api/assess?supplierInIndia=yes&recipientOutsideIndia=yes&placeOfSupplyOutsideIndia=yes" +
		"&notDistinctPerson=yes&intermediary=yes&performanceInIndia=no"
	if now := decode[exportsvc.Eligibility](t, do(t, s, "GET", query+"&date=2026-03-30", ""), http.StatusOK); now.Verdict != "export" {
		t.Errorf("from 30 March 2026: %q", now.Verdict)
	}
	out := decode[exportsvc.Eligibility](t, do(t, s, "GET", query+"&date=2026-03-29", ""), http.StatusOK)
	if out.Verdict != "not-export" || len(out.Failed) != 1 {
		t.Fatalf("%+v", out)
	}
	state := decode[stateResponse](t, do(t, s, "GET", "/api/state", ""), http.StatusOK)
	if len(state.Invoices) != 0 {
		t.Error("assessing a supply must not save anything")
	}
	if rec := do(t, s, "GET", "/api/assess?intermediary=perhaps", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a nonsense answer gave %d", rec.Code)
	}
}

// A data file written by the version published before 22 December 2026 opens
// with every date as it was, says what is out of date, and moves on one click.
func TestAnOlderDataFileKeepsItsDatesUntilAsked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	old := `{"business":{"legalName":"Vayu","gstin":"","adBank":"","notes":""},
	 "settings":{"rule96AMonths":12,"rule96AGraceDays":15,"femaMonths":9,"interestRate":1800,"daysInYear":365,
	  "watchDays":90,"urgentDays":30,"lutReminderDays":31,"lutUrgentDays":7,"defaultCurrency":"USD","defaultIgstRate":0,
	  "defaultConditions":{"supplierInIndia":"yes","recipientOutsideIndia":"","placeOfSupplyOutsideIndia":"","notDistinctPerson":"yes","intermediary":"no","performanceInIndia":"no"}},
	 "luts":[],"remittances":[],"allocations":[],"checklistTicks":{},
	 "invoices":[{"number":"OLD-1","date":"2026-04-10","client":"Acme","clientCountry":"","description":"","currency":"USD",
	  "foreignMinor":500000,"inrPaise":41500000,"route":"lut","igstRate":1800,"conditions":{},"rule96AMonths":0,"femaMonths":0,"extendedTo":"","notes":""}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	s := NewServer(store, os.DirFS("web"))
	dates := func() string {
		row := decode[boardResponse](t, do(t, s, "GET", "/api/board?asOf=2026-12-22", ""), http.StatusOK).Rows[0]
		return row.FEMADue.String() + " " + row.Rule96ADue.String()
	}
	if got := dates(); got != "2027-01-10 2027-04-10" {
		t.Errorf("opened with %s", got)
	}
	state := decode[stateResponse](t, do(t, s, "GET", "/api/state", ""), http.StatusOK)
	if state.StaleFEMA == nil || len(state.StaleFEMA.Changes) != 1 {
		t.Fatalf("no notice about the saved nine months: %+v", state.StaleFEMA)
	}
	state = decode[stateResponse](t, do(t, s, "POST", "/api/settings/fema-by-date", ""), http.StatusOK)
	if state.StaleFEMA != nil || state.Settings.FEMAMonths != 0 || state.Settings.WatchDays != 90 {
		t.Errorf("after the click: %+v, notice %+v", state.Settings, state.StaleFEMA)
	}
	if got := dates(); got != "2027-07-10 2027-07-10" {
		t.Errorf("after the click the dates are %s", got)
	}
}

func TestMarkingAnExportDeclaration(t *testing.T) {
	s := testServer(t)
	body := strings.Replace(invoiceBody, "2026-04-10", "2026-10-10", 1)
	decode[invoiceView](t, do(t, s, "PUT", "/api/invoice", body), http.StatusOK)
	if rec := do(t, s, "PUT", "/api/edf", `{"period":"2026-10","done":true}`); rec.Code != http.StatusOK {
		t.Fatalf("marking gave %d: %s", rec.Code, rec.Body.String())
	}
	board := decode[boardResponse](t, do(t, s, "GET", "/api/board?asOf=2026-11-05", ""), http.StatusOK)
	if len(board.EDF) != 1 || board.EDF[0].State != "done" {
		t.Errorf("edf = %+v", board.EDF)
	}
	if rec := do(t, s, "PUT", "/api/edf", `{"period":"","done":true}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a blank month gave %d", rec.Code)
	}
}

func TestSettingsAreValidatedBeforeTheyAreStored(t *testing.T) {
	s := testServer(t)
	body := func(interest string, months int) string {
		return `{"settings":{"rule96AMonths":` + strconv.Itoa(months) + `,"rule96AGraceDays":15,"femaMonths":9,` +
			`"interestRate":"` + interest + `","daysInYear":365,"watchDays":90,"urgentDays":30,` +
			`"lutReminderDays":31,"lutUrgentDays":7,"defaultCurrency":"USD","defaultIgstRate":"18",` +
			`"defaultConditions":{"supplierInIndia":"yes","recipientOutsideIndia":"","placeOfSupplyOutsideIndia":"",` +
			`"notDistinctPerson":"yes","intermediary":"no","performanceInIndia":"no"}}}`
	}
	if rec := do(t, s, "PUT", "/api/settings", body("1800", 12)); rec.Code != http.StatusBadRequest {
		t.Errorf("an interest rate of 1800%% gave %d: %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, s, "PUT", "/api/settings", body("18", 0)); rec.Code != http.StatusBadRequest {
		t.Errorf("a realisation period of nought gave %d", rec.Code)
	}
	state := decode[stateResponse](t, do(t, s, "PUT", "/api/settings", body("18", 15)), http.StatusOK)
	if state.Settings.Rule96AMonths != 15 || state.Settings.InterestRate != 1800 {
		t.Errorf("settings = %+v", state.Settings)
	}
	// A GSTIN of the wrong shape is refused with the business details.
	if rec := do(t, s, "PUT", "/api/settings", `{"business":{"legalName":"X","gstin":"NOPE","adBank":"","notes":""}}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a malformed GSTIN gave %d", rec.Code)
	}
}

func TestImportMergesAndReportsBadRows(t *testing.T) {
	s := testServer(t)
	csv := "invoice,date,client,currency,value,inr_value,route\n" +
		"A-1,2026-04-10,Acme,USD,5000.00,415000.00,lut\n" +
		"A-2,2026-02-30,Acme,USD,1000.00,83000.00,lut\n"
	out := decode[importResponse](t, do(t, s, "POST", "/api/invoices.csv?mode=merge", csv), http.StatusOK)
	if out.Saved != 1 || out.Read != 1 || len(out.Warnings) != 1 {
		t.Fatalf("import = %+v", out)
	}
	if !strings.Contains(out.Warnings[0], "line 3") {
		t.Errorf("the warning should name the line: %q", out.Warnings[0])
	}

	// A replace with a row the register will not take changes nothing.
	bad := "invoice,date,client,currency,value,inr_value,route\nB-1,2026-04-10,,USD,100.00,8300.00,lut\n"
	rec := do(t, s, "POST", "/api/invoices.csv?mode=replace", bad)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "nothing was replaced") {
		t.Fatalf("a bad replace gave %d: %s", rec.Code, rec.Body.String())
	}
	state := decode[stateResponse](t, do(t, s, "GET", "/api/state", ""), http.StatusOK)
	if len(state.Invoices) != 1 || state.Invoices[0].Number != "A-1" {
		t.Errorf("the register was changed by a refused replace: %+v", state.Invoices)
	}
	if rec := do(t, s, "POST", "/api/invoices.csv?mode=sideways", csv); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown mode gave %d", rec.Code)
	}

	receipts := "reference,date,remitter,currency,amount\nFIRC-9,2026-05-01,Acme,USD,3000.00\n"
	got := decode[importResponse](t, do(t, s, "POST", "/api/remittances.csv?mode=replace", receipts), http.StatusOK)
	if got.Saved != 1 {
		t.Errorf("receipts import = %+v", got)
	}
}

func TestDownloadsAreCSVAttachments(t *testing.T) {
	s := testServer(t)
	decode[invoiceView](t, do(t, s, "PUT", "/api/invoice", invoiceBody), http.StatusOK)
	for _, target := range []string{
		"/api/invoices.csv", "/api/remittances.csv",
		"/api/board.csv?asOf=2026-05-01", "/api/worksheet.csv?period=2026-04&asOf=2026-05-01",
	} {
		rec := do(t, s, "GET", target, "")
		if rec.Code != http.StatusOK {
			t.Errorf("%s gave %d", target, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
			t.Errorf("%s served %q", target, ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
			t.Errorf("%s disposition %q", target, cd)
		}
	}
	rec := do(t, s, "GET", "/api/worksheet.csv?period=2026-04&asOf=2026-05-01", "")
	if !strings.Contains(rec.Body.String(), "Table 6A total") {
		t.Errorf("the worksheet CSV looks wrong:\n%s", rec.Body.String())
	}
}

func TestWorksheetAndYearEndpoints(t *testing.T) {
	s := testServer(t)
	decode[exportsvc.LUT](t, do(t, s, "PUT", "/api/lut", lutBody), http.StatusOK)
	decode[invoiceView](t, do(t, s, "PUT", "/api/invoice", invoiceBody), http.StatusOK)

	sheet := decode[exportsvc.Worksheet](t, do(t, s, "GET", "/api/worksheet?period=2026-04&asOf=2026-05-10", ""), http.StatusOK)
	if sheet.Table6A.TaxableINRPaise != 41500000 || sheet.Table31B.TaxableINRPaise != 41500000 {
		t.Errorf("worksheet totals = %+v", sheet.Table6A)
	}
	year := decode[exportsvc.Year](t, do(t, s, "GET", "/api/year?fy=2026-27&asOf=2026-05-10", ""), http.StatusOK)
	if len(year.Periods) != 1 || year.Table6A.TaxableINRPaise != 41500000 {
		t.Errorf("year = %+v", year)
	}
	if rec := do(t, s, "GET", "/api/worksheet?period=2026-13", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a thirteenth month gave %d", rec.Code)
	}
	detail := decode[exportsvc.Realisation](t, do(t, s, "GET", "/api/invoice?number=inv-2026-001&asOf=2026-05-10", ""), http.StatusOK)
	if detail.Invoice != "INV-2026-001" || detail.Cover.Status != "covered" {
		t.Errorf("detail = %+v", detail)
	}
	if rec := do(t, s, "GET", "/api/invoice?number=nope", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown invoice gave %d", rec.Code)
	}
}

func TestTheInterfaceIsServedAndTheHeadersAreSet(t *testing.T) {
	s := testServer(t)
	rec := do(t, s, "GET", "/", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("the interface gave %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<title>") {
		t.Error("the page served has no title")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff is not set")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the interface should not be cached: it is somebody's data")
	}
}
