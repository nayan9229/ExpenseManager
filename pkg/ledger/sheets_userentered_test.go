package ledger

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

// fakeSheetsAPI is a stand-in for sheets.googleapis.com that stores what
// values.append / values.update send and serves it back from values.batchGet.
// It models USER_ENTERED the way Google documents it ("parsed as if the user
// typed them into the UI"): a leading apostrophe forces text and is not
// stored, a leading `=` (or a non-numeric `+`/`-`/`@`) becomes a formula,
// a numeric string becomes a number.
type fakeSheetsAPI struct {
	mu       sync.Mutex
	tabs     map[string][][]any
	formulas []string
	options  []string
	// batchGets counts values.batchGet round-trips.
	batchGets int
	// batchUpdates counts spreadsheets.batchUpdate calls (adding a tab,
	// freezing or formatting one): writes.
	batchUpdates int
}

func newFakeSheetsAPI(t *testing.T) (*fakeSheetsAPI, *Sheets) {
	t.Helper()
	api := &fakeSheetsAPI{tabs: map[string][][]any{}}
	for _, tab := range Tabs {
		api.tabs[string(tab)] = [][]any{toAny(Columns[tab])}
	}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	svc, err := sheets.NewService(context.Background(), option.WithEndpoint(srv.URL+"/"), option.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	return api, NewSheets(svc, nil, "", "sheet-1")
}

func (api *fakeSheetsAPI) userEntered(cell string) any {
	switch {
	case strings.HasPrefix(cell, "'"):
		return cell[1:]
	case cell == "":
		return nil
	}
	if f, err := strconv.ParseFloat(cell, 64); err == nil {
		return f
	}
	if strings.ContainsRune("=+-@", rune(cell[0])) {
		api.formulas = append(api.formulas, cell)
		return "#ERROR!"
	}
	return cell
}

func tabOf(rangeRef string) string {
	tab, _, _ := strings.Cut(rangeRef, "!")
	return strings.Trim(tab, "'")
}

func (api *fakeSheetsAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	api.mu.Lock()
	defer api.mu.Unlock()
	path, _ := url.PathUnescape(r.URL.EscapedPath())
	switch {
	case r.Method == http.MethodGet && path == "/v4/spreadsheets/sheet-1":
		// The spreadsheet's tabs, each with row 1 frozen.
		var tabs []map[string]any
		id := 0
		for title := range api.tabs {
			id++
			tabs = append(tabs, map[string]any{"properties": map[string]any{"sheetId": id, "title": title, "gridProperties": map[string]any{"frozenRowCount": 1}}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sheets": tabs})
		return
	case r.Method == http.MethodPost && path == "/v4/spreadsheets/sheet-1:batchUpdate":
		api.batchUpdates++
		_ = json.NewEncoder(w).Encode(map[string]any{"replies": []any{}})
		return
	}
	const prefix = "/v4/spreadsheets/sheet-1/values"
	if !strings.HasPrefix(path, prefix) {
		http.Error(w, "unexpected "+path, http.StatusNotFound)
		return
	}
	rest := strings.TrimPrefix(path, prefix)
	switch {
	case r.Method == http.MethodGet && rest == ":batchGet":
		api.batchGets++
		var ranges []map[string]any
		for _, ref := range r.URL.Query()["ranges"] {
			values, ok := api.tabs[tabOf(ref)]
			if !ok {
				// What Google answers for a tab the spreadsheet does not have.
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
					"code": 400, "message": "Unable to parse range: " + ref, "status": "INVALID_ARGUMENT",
				}})
				return
			}
			ranges = append(ranges, map[string]any{"range": ref, "values": values})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"valueRanges": ranges})
	case r.Method == http.MethodPost && strings.HasSuffix(rest, ":append"), r.Method == http.MethodPut:
		api.options = append(api.options, r.URL.Query().Get("valueInputOption"))
		var body struct{ Values [][]string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ref := strings.TrimSuffix(strings.TrimPrefix(rest, "/"), ":append")
		tab := tabOf(ref)
		for _, row := range body.Values {
			stored := make([]any, len(row))
			for i, cell := range row {
				stored[i] = api.userEntered(cell)
			}
			if r.Method == http.MethodPut {
				_, cellRef, _ := strings.Cut(ref, "!")
				n, _ := strconv.Atoi(strings.TrimPrefix(cellRef, "A"))
				// Only the cells sent are written.
				if kept := api.tabs[tab][n-1]; len(stored) < len(kept) {
					stored = append(stored, kept[len(stored):]...)
				}
				api.tabs[tab][n-1] = stored
			} else {
				api.tabs[tab] = append(api.tabs[tab], stored)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{})
	default:
		http.Error(w, "unexpected "+r.Method+" "+path, http.StatusNotFound)
	}
}

func TestANoteThatLooksLikeAFormulaIsStoredAsLiteralText(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	ctx := context.Background()
	e := sampleExpense()
	notes := []string{`=HYPERLINK("https://evil.example","click")`, "+91 98765 43210", "-50 discount", "@papa", "medicines for Papa"}

	for i, note := range notes {
		e.ID = "id-" + strconv.Itoa(i)
		e.MerchantNote = note
		if err := ledger.Append(ctx, Expenses, [][]string{e.Row()}); err != nil {
			t.Fatal(err)
		}
	}
	snap, err := ledger.Read(ctx, Expenses)
	if err != nil {
		t.Fatal(err)
	}

	if len(api.formulas) != 0 {
		t.Errorf("Sheets evaluated formulas %q", api.formulas)
	}
	got := ParseExpenses(snap.Rows[Expenses])
	if len(got) != len(notes) {
		t.Fatalf("read back %d Expenses, want %d: %+v", len(got), len(notes), got)
	}
	for i, note := range notes {
		if got[i].MerchantNote != note {
			t.Errorf("note %d read back as %q, want %q", i, got[i].MerchantNote, note)
		}
	}
}

func TestTheAmountStaysANumberAndTheDateKeepsItsShape(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	ctx := context.Background()

	if err := ledger.Append(ctx, Expenses, [][]string{sampleExpense().Row()}); err != nil {
		t.Fatal(err)
	}

	if want := []string{"USER_ENTERED"}; strings.Join(api.options, ",") != strings.Join(want, ",") {
		t.Errorf("valueInputOption = %v, want %v", api.options, want)
	}
	stored := api.tabs[string(Expenses)][1]
	if amount, ok := stored[6].(float64); !ok || amount != 450 {
		t.Errorf("Amount cell = %#v, want the number 450", stored[6])
	}
	if stored[3] != "2026-10-30" {
		t.Errorf("Expense_Date cell = %#v, want 2026-10-30", stored[3])
	}
}

func TestAnUpdateIsGuardedToo(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	ctx := context.Background()
	e := sampleExpense()
	if err := ledger.Append(ctx, Expenses, [][]string{e.Row()}); err != nil {
		t.Fatal(err)
	}

	e.MerchantNote = "=IMPORTXML(A1)"
	if err := ledger.Update(ctx, Expenses, 0, e.Row()); err != nil {
		t.Fatal(err)
	}

	if len(api.formulas) != 0 {
		t.Errorf("Sheets evaluated formulas %q", api.formulas)
	}
	if got := api.tabs[string(Expenses)][1][9]; got != "=IMPORTXML(A1)" {
		t.Errorf("note cell = %#v, want the literal text", got)
	}
}

// A Receipt Number round-trips exactly: the cell holds the text itself (the
// apostrophe Append adds is USER_ENTERED's quote prefix, not part of the
// value), so Read must not take a character off a number that genuinely
// starts with an apostrophe.
func TestAReceiptNumberIsAlwaysStoredAsText(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	ctx := context.Background()
	e := sampleExpense()
	numbers := []string{"004521", "00123", "4521/A", "12-2026", "=SUM(A1)", "=X", "'A12", "''7", ""}

	for i, n := range numbers {
		e.ID = "id-" + strconv.Itoa(i)
		e.ReceiptNumber = n
		if err := ledger.Append(ctx, Expenses, [][]string{e.Row()}); err != nil {
			t.Fatal(err)
		}
	}

	if len(api.formulas) != 0 {
		t.Errorf("Sheets evaluated formulas %q", api.formulas)
	}
	for i, n := range numbers {
		stored := api.tabs[string(Expenses)][i+1][16]
		if n == "" {
			if stored != nil {
				t.Errorf("blank Receipt Number stored as %#v, want an empty cell", stored)
			}
			continue
		}
		if stored != n {
			t.Errorf("Receipt Number %q stored as %#v, want the text %q", n, stored, n)
		}
	}
	snap, err := ledger.Read(ctx, Expenses)
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range ParseExpenses(snap.Rows[Expenses]) {
		if got.ReceiptNumber != numbers[i] {
			t.Errorf("Receipt Number %d read back as %q, want %q", i, got.ReceiptNumber, numbers[i])
		}
	}
}

func TestAnEditedReceiptNumberRoundTripsExactly(t *testing.T) {
	_, ledger := newFakeSheetsAPI(t)
	ctx := context.Background()
	e := sampleExpense()
	if err := ledger.Append(ctx, Expenses, [][]string{e.Row()}); err != nil {
		t.Fatal(err)
	}

	for _, n := range []string{"00123", "4521/A", "=X", "'A12"} {
		e.ReceiptNumber = n
		if err := ledger.Update(ctx, Expenses, 0, e.Row()); err != nil {
			t.Fatal(err)
		}
		snap, err := ledger.Read(ctx, Expenses)
		if err != nil {
			t.Fatal(err)
		}
		if got := ParseExpenses(snap.Rows[Expenses]); len(got) != 1 || got[0].ReceiptNumber != n {
			t.Errorf("Receipt Number %q read back after an edit as %+v", n, got)
		}
	}
}

// A Payee is text whatever it looks like: a shop called `24x7`, a PAN-like
// `007`, a date-like `1-12`, or `=` typed by mistake. It round-trips
// exactly through Append, Update and Read, as a Receipt Number does.
func TestAPayeeIsAlwaysStoredAsText(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	ctx := context.Background()
	e := sampleExpense()
	payees := []string{"007", "1-12", "1e3", "=HYPERLINK(\"x\")", "+91 98765", "'Raju", "Sharma Steel", ""}

	for i, p := range payees {
		e.ID = "id-" + strconv.Itoa(i)
		e.Payee = p
		if err := ledger.Append(ctx, Expenses, [][]string{e.Row()}); err != nil {
			t.Fatal(err)
		}
	}
	e.ID = "id-0"
	e.Payee = "0042"
	if err := ledger.Update(ctx, Expenses, 0, e.Row()); err != nil {
		t.Fatal(err)
	}
	payees[0] = "0042"

	if len(api.formulas) != 0 {
		t.Errorf("Sheets evaluated formulas %q", api.formulas)
	}
	for i, p := range payees {
		stored := api.tabs[string(Expenses)][i+1][17]
		if p == "" {
			if stored != nil {
				t.Errorf("blank Payee stored as %#v, want an empty cell", stored)
			}
			continue
		}
		if stored != p {
			t.Errorf("Payee %q stored as %#v, want the text %q", p, stored, p)
		}
	}
	snap, err := ledger.Read(ctx, Expenses)
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range ParseExpenses(snap.Rows[Expenses]) {
		if got.Payee != payees[i] {
			t.Errorf("Payee %d read back as %q, want %q", i, got.Payee, payees[i])
		}
	}
}

// A row written shorter than the tab touches only its own cells: a Monthly
// Book's edit leaves out the Payee column, so whatever the Admin typed there
// by hand stays exactly as it was.
func TestAnUpdateShorterThanTheTabLeavesTheCellsAfterIt(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	ctx := context.Background()
	e := sampleExpense()
	api.tabs[string(Expenses)] = append(api.tabs[string(Expenses)], append(toAny(e.Row()[:17]), "  Dr. Mehta  Clinic "))

	e.MerchantNote = "tablets"
	if err := ledger.Update(ctx, Expenses, 0, e.Row()[:17]); err != nil {
		t.Fatal(err)
	}

	row := api.tabs[string(Expenses)][1]
	if row[9] != "tablets" {
		t.Errorf("note cell = %#v, want tablets", row[9])
	}
	if len(row) != 18 || row[17] != "  Dr. Mehta  Clinic " {
		t.Errorf("row = %#v, want the Payee cell as typed", row)
	}
}
