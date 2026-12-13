package expenses_test

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// wholeLedger is the window Admin Mode asks for in a Whole Book (device:
// adminData.ts): every date an Expense can carry.
const wholeLedger = "from=0001-01-01&to=9999-12-31"

// readWindow GETs the read model of the Book in folder with the query q.
func readWindow(t *testing.T, f fixture, folder, q string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, f.srv.URL+"/api/expenses?"+q+"&book="+folder, nil)
	req.AddCookie(pairedCookie(t))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return res.StatusCode, body
}

func TestTheWholeLedgerWindowReadsEveryActiveExpenseOfAWholeBook(t *testing.T) {
	f := withTwoBooks(t)
	homeBuild := f.books.Book(homeBuildFolder).Ledger
	deleted := expenseRow("home-deleted", "2026-10-20", "Steel", "99999")
	deleted[15] = "deleted"
	homeBuild.Seed(ledger.Expenses,
		expenseRow("home-1", "2026-10-29", "Steel", "45000"),
		expenseRow("home-2021", "2021-03-15", "Steel", "120000"), // long before the 90-day window
		expenseRow("home-ahead", "2027-01-05", "Steel", "8000"),  // typed into the sheet with a date ahead
		deleted,
	)

	status, body := readWindow(t, f, homeBuildFolder, wholeLedger)

	if status != http.StatusOK {
		t.Fatalf("status = %d %v, want 200", status, body)
	}
	if got := names(t, body, "expenses", "id"); !reflect.DeepEqual(got, []any{"home-ahead", "home-1", "home-2021"}) {
		t.Errorf("expenses = %v, want every active Expense of Home Build, newest first, and no soft-deleted one", got)
	}
	if got := names(t, body, "categories", "name"); !reflect.DeepEqual(got, []any{"Steel"}) {
		t.Errorf("categories = %v, want Home Build's own", got)
	}
}
