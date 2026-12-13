package bootstrap_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// repairOf posts to bootstrap for the Book in folder ("" is Family, sent
// with no `book`, as the device sends it) and answers the report.
func (h household) repairOf(t *testing.T, folder string) map[string]any {
	t.Helper()
	address := h.srv.URL + "/api/bootstrap"
	if folder != "" {
		address += "?book=" + folder
	}
	req, _ := http.NewRequest(http.MethodPost, address, nil)
	req.AddCookie(pairedCookie(t))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %v, want 200", res.StatusCode, body)
	}
	return body
}

// A Ledger set up by v1.3.0 has 17 Expenses columns, ending at
// Receipt_Number. Repair (the existing trailing-header repair) appends
// Payee to row 1 of every Book's Expenses tab, Family's included, and
// touches no Expense.
func TestRepairAppendsPayeeToTheExpensesTabOfEveryLedger(t *testing.T) {
	v13 := ledger.Columns[ledger.Expenses][:17]
	if v13[16] != "Receipt_Number" {
		t.Fatalf("Expenses columns = %q, want Receipt_Number as the 17th", ledger.Columns[ledger.Expenses])
	}
	oldRow := []string{"e1", "", "", "2026-10-30", "admin", "admin", "450", "INR", "Other", "milk", "UPI", "", "", "", "none", "active", "INV-7"}

	for _, c := range []struct{ name, folder string }{{"Family", ""}, {"Home Build", homeBuildFolder}, {"Shop", shopFolder}} {
		t.Run(c.name, func(t *testing.T) {
			h := newHousehold(t)
			book := h.books.Family().Ledger
			if c.folder != "" {
				h.repairOf(t, c.folder) // the Book's first open under v1.3.0
				book = h.books.Book(c.folder).Ledger
			}
			expenses := book.Tab(ledger.Expenses)
			expenses.Header = append([]string(nil), v13...)
			expenses.Rows = [][]string{append([]string(nil), oldRow...)}

			report := h.repairOf(t, c.folder)

			if got := book.Tab(ledger.Expenses); !reflect.DeepEqual(got.Header, ledger.Columns[ledger.Expenses]) || got.Header[17] != "Payee" {
				t.Errorf("Expenses header = %q, want it to end with Payee", got.Header)
			}
			if rows := book.Tab(ledger.Expenses).Rows; !reflect.DeepEqual(rows, [][]string{oldRow}) {
				t.Errorf("Expenses rows = %q, want them untouched", rows)
			}
			want := []any{map[string]any{"tab": "Expenses", "added": []any{"Payee"}}}
			if got := report["headersExtended"]; !reflect.DeepEqual(got, want) {
				t.Errorf("headersExtended = %v, want %v", got, want)
			}

			writes := book.Writes
			again := h.repairOf(t, c.folder)
			if got := again["headersExtended"]; !reflect.DeepEqual(got, []any{}) || book.Writes != writes {
				t.Errorf("second Repair: headersExtended = %v, writes %d -> %d, want nothing", got, writes, book.Writes)
			}
		})
	}
}
