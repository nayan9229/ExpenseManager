package expenses_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

const (
	homeBuildFolder = "home-build-folder" // a Whole Book
	shopFolder      = "shop-folder"       // a Monthly Book
)

// withTwoBooks lists Home Build and Shop in the fixture's Family Ledger and
// gives each a Ledger of its own, laid out for its kind, with its own
// Categories and Expenses.
func withTwoBooks(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	f.ledger.Seed(ledger.Books,
		[]string{"Home Build", "whole", homeBuildFolder, "brass", "admin, parent"},
		[]string{"Shop", "monthly", shopFolder, "", ""},
		[]string{"", "whole", "", "", ""},
	)
	f.ledger.Seed(ledger.Expenses, expenseRow("fam-1", "2026-10-30", "Groceries & Vegetables", "450"))

	homeBuild := f.books.Book(homeBuildFolder).Ledger
	homeBuild.SpreadsheetID = "home-build-ledger"
	homeBuild.Seed(ledger.Expenses, expenseRow("home-1", "2026-10-29", "Steel", "45000"))
	homeBuild.Seed(ledger.Categories, []string{"Steel", "🔩", "#4A3728", "900000", "all"})
	homeBuild.Tab(ledger.Categories).Header[3] = "Budget_Limit"

	shop := f.books.Book(shopFolder).Ledger
	shop.SpreadsheetID = "shop-ledger"
	shop.Seed(ledger.Expenses, expenseRow("shop-1", "2026-10-28", "Stock", "1200"))
	shop.Seed(ledger.Categories, []string{"Stock", "📦", "#A98545", "20000", "admin"})
	shop.Seed(ledger.RecurringRules, []string{"shop-rent", "Shop rent", "8000", "Stock", "5"})
	return f
}

// expenseRow is an active Expense logged and paid by the Admin.
func expenseRow(id, date, category, amount string) []string {
	return []string{id, "2026-10-30T20:00:00+05:30", "2026-10-30T20:00:00+05:30", date, "admin", "admin", amount, "INR",
		category, "", "UPI", "", "", "", "none", "active", ""}
}

// readBook GETs the read model naming the Book in folder.
func readBook(t *testing.T, f fixture, folder string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, f.srv.URL+"/api/expenses?book="+folder, nil)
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

func names(t *testing.T, body map[string]any, key, field string) []any {
	t.Helper()
	out := []any{}
	for _, item := range list(t, body, key) {
		out = append(out, item[field])
	}
	return out
}

func TestAWholeBooksReadModelIsItsOwnMoneyAndTheFamilysMembers(t *testing.T) {
	f := withTwoBooks(t)
	shop := f.books.Book(shopFolder).Ledger
	shop.Err = errors.New("Shop's Ledger was read")

	status, body := readBook(t, f, homeBuildFolder)

	if status != http.StatusOK {
		t.Fatalf("status = %d %v, want 200", status, body)
	}
	if got := names(t, body, "members", "memberId"); !reflect.DeepEqual(got, []any{"admin", "ramesh", "kid1"}) {
		t.Errorf("members = %v, want the Household's from the Family Ledger", got)
	}
	if m := list(t, body, "members")[0]; m["pinHash"] != adminPinHash {
		t.Errorf("the Admin's pinHash = %v, want the one from the Family Ledger", m["pinHash"])
	}
	if got := names(t, body, "categories", "name"); !reflect.DeepEqual(got, []any{"Steel"}) {
		t.Errorf("categories = %v, want Home Build's own", got)
	}
	if c := list(t, body, "categories")[0]; c["monthlyBudgetLimit"] != 900000.0 {
		t.Errorf("Steel's Budget = %v, want 900000 in the field every Budget uses", c["monthlyBudgetLimit"])
	}
	if got := names(t, body, "expenses", "id"); !reflect.DeepEqual(got, []any{"home-1"}) {
		t.Errorf("expenses = %v, want Home Build's own", got)
	}
	if got := list(t, body, "recurringRules"); len(got) != 0 {
		t.Errorf("recurringRules = %v, want none in a Whole Book", got)
	}
	if body["ledgerUrl"] != ledger.URLFor("home-build-ledger") {
		t.Errorf("ledgerUrl = %v, want Home Build's Ledger", body["ledgerUrl"])
	}
	if got := names(t, body, "books", "id"); !reflect.DeepEqual(got, []any{homeBuildFolder, shopFolder}) {
		t.Errorf("books = %v, want the Household's list", got)
	}
	if got := list(t, body, "booksSkipped"); len(got) != 1 || got[0]["row"] != 4.0 {
		t.Errorf("booksSkipped = %v, want row 4", got)
	}
	if f.ledger.Writes != 0 || f.books.Book(homeBuildFolder).Ledger.Writes != 0 {
		t.Error("a read wrote to a Ledger")
	}
}

func TestAMonthlyBooksReadModelHasItsOwnRecurringRules(t *testing.T) {
	f := withTwoBooks(t)
	f.books.Book(homeBuildFolder).Ledger.Err = errors.New("Home Build's Ledger was read")

	status, body := readBook(t, f, shopFolder)

	if status != http.StatusOK {
		t.Fatalf("status = %d %v, want 200", status, body)
	}
	if got := names(t, body, "recurringRules", "ruleId"); !reflect.DeepEqual(got, []any{"shop-rent"}) {
		t.Errorf("recurringRules = %v, want Shop's own", got)
	}
	if got := names(t, body, "categories", "name"); !reflect.DeepEqual(got, []any{"Stock"}) {
		t.Errorf("categories = %v, want Shop's own", got)
	}
	if got := names(t, body, "expenses", "id"); !reflect.DeepEqual(got, []any{"shop-1"}) {
		t.Errorf("expenses = %v, want Shop's own", got)
	}
	if got := names(t, body, "members", "memberId"); !reflect.DeepEqual(got, []any{"admin", "ramesh", "kid1"}) {
		t.Errorf("members = %v, want the Household's", got)
	}
	if body["ledgerUrl"] != ledger.URLFor("shop-ledger") {
		t.Errorf("ledgerUrl = %v, want Shop's Ledger", body["ledgerUrl"])
	}
}

func TestTheReadModelNamingNoBookIsFamilysAndReadsNoOtherBook(t *testing.T) {
	f := withTwoBooks(t)
	f.books.Book(homeBuildFolder).Ledger.Err = errors.New("Home Build's Ledger was read")
	f.books.Book(shopFolder).Ledger.Err = errors.New("Shop's Ledger was read")

	body, _ := readModel(t, f)

	if got := names(t, body, "expenses", "id"); !reflect.DeepEqual(got, []any{"fam-1"}) {
		t.Errorf("expenses = %v, want Family's", got)
	}
	if got := names(t, body, "categories", "name"); !reflect.DeepEqual(got, []any{"Groceries & Vegetables", "Medical & Pharmacy"}) {
		t.Errorf("categories = %v, want Family's", got)
	}
	if got := names(t, body, "recurringRules", "ruleId"); !reflect.DeepEqual(got, []any{"rent"}) {
		t.Errorf("recurringRules = %v, want Family's", got)
	}
	if body["ledgerUrl"] != ledger.URLFor(ledger.FakeSpreadsheetID) {
		t.Errorf("ledgerUrl = %v, want Family's", body["ledgerUrl"])
	}
}

func TestABookNotBootstrappedYetHasNoLedger(t *testing.T) {
	f := withTwoBooks(t)
	f.ledger.Tab(ledger.Books).Rows = append(f.ledger.Tab(ledger.Books).Rows, []string{"Garden", "monthly", "garden-folder", "", ""})

	status, body := readBook(t, f, "garden-folder")

	if status != http.StatusNotFound || body["code"] != "LEDGER_NOT_FOUND" {
		t.Errorf("answer = %d %v, want 404 LEDGER_NOT_FOUND so the device Bootstraps", status, body)
	}
	if f.books.Book("garden-folder").Ledger.Writes != 0 || f.ledger.Writes != 0 {
		t.Error("a read Bootstrapped behind the Member's back")
	}
}

func TestTheReadModelOfAFolderThatIsNotABookIsUnknown(t *testing.T) {
	for name, folder := range map[string]string{"not in the list": "stranger-folder", "the Family folder": householdID, "a blank book": ""} {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)

			status, body := readBook(t, f, folder)

			if status != http.StatusNotFound || body["code"] != "UNKNOWN_BOOK" {
				t.Errorf("answer = %d %v, want 404 UNKNOWN_BOOK", status, body)
			}
		})
	}
}
