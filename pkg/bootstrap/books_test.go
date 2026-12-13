package bootstrap_test

import (
	"reflect"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

var booksHeader = []string{"Book_Name", "Kind", "Drive_Folder_ID", "Accent_Color", "Visible_To_Roles"}

// seedBeforeBooks gives the fixture a Family Ledger as a Bootstrap left it
// before the app knew about Books: the four older tabs, in use.
func seedBeforeBooks(f fixture) {
	f.ledger.Seed(ledger.Expenses, []string{"e1", "", "", "2026-10-30", "admin", "admin", "450"})
	f.ledger.Seed(ledger.Members, []string{"admin", "Admin", "admin", "UPI", "", "#6E7250"})
	f.ledger.Seed(ledger.Categories, []string{"Groceries", "🥦", "#6E7250", "5000", "all"})
	f.ledger.Seed(ledger.RecurringRules, []string{"rent", "Rent", "25000", "Household & Help", "1"})
}

func TestBootstrapAddsAnEmptyBooksTabToAnExistingFamilyLedger(t *testing.T) {
	f := newFixture(t)
	seedBeforeBooks(f)
	before := f.ledger.Dump()

	report := run(t, f)

	books := f.ledger.Tab(ledger.Books)
	if books == nil {
		t.Fatal("no Books tab after Bootstrap")
	}
	if !reflect.DeepEqual(books.Header, booksHeader) || !books.Frozen || len(books.Rows) != 0 {
		t.Errorf("Books tab = %+v, want the frozen header %q and no rows", books, booksHeader)
	}
	if !created(t, report, "tabs", "Books") {
		t.Errorf("tabs.Books.created = false, want true: %v", report)
	}
	after := f.ledger.Dump()
	delete(after, ledger.Books)
	if !reflect.DeepEqual(after, before) {
		t.Errorf("Bootstrap changed the other tabs:\nbefore %v\nafter  %v", before, after)
	}
	for _, tab := range []string{"Expenses", "Members", "Categories", "Recurring_Rules"} {
		if created(t, report, "tabs", tab) {
			t.Errorf("tabs.%s.created = true for a tab that was there", tab)
		}
	}
	for tab, n := range report["seeded"].(map[string]any) {
		if n != 0.0 {
			t.Errorf("seeded %v rows into %s, want none", n, tab)
		}
	}
}

func TestASecondBootstrapLeavesTheBooksTabAndItsRowsAlone(t *testing.T) {
	f := newFixture(t)
	seedBeforeBooks(f)
	run(t, f)
	homeBuild := []string{"Home Build", "whole", "folder-build", "mocha", "admin, parent"}
	f.ledger.Tab(ledger.Books).Rows = [][]string{homeBuild, {"", "whole", "", "", ""}}
	before := f.ledger.Dump()
	writes := f.ledger.Writes + f.store.Writes

	report := run(t, f)

	if created(t, report, "tabs", "Books") {
		t.Errorf("second run reports the Books tab created: %v", report)
	}
	if !reflect.DeepEqual(f.ledger.Dump(), before) {
		t.Errorf("second run changed the Ledger:\nbefore %v\nafter  %v", before, f.ledger.Dump())
	}
	if got := f.ledger.Writes + f.store.Writes; got != writes {
		t.Errorf("second run made %d more writes, want 0", got-writes)
	}
}

func TestANewFamilyLedgerStartsWithAnEmptyBooksTab(t *testing.T) {
	f := newFixture(t)

	report := run(t, f)

	books := f.ledger.Tab(ledger.Books)
	if books == nil || !reflect.DeepEqual(books.Header, booksHeader) || len(books.Rows) != 0 {
		t.Errorf("Books tab = %+v, want the header %q and no rows", books, booksHeader)
	}
	if !created(t, report, "tabs", "Books") {
		t.Errorf("tabs.Books.created = false, want true: %v", report)
	}
	if n := report["seeded"].(map[string]any)["Books"]; n != 0.0 {
		t.Errorf("seeded.Books = %v, want 0", n)
	}
}

func TestBootstrapRepairsTheBooksTabsHeaderLikeAnyOther(t *testing.T) {
	f := newFixture(t)
	seedAll(f)
	homeBuild := []string{"Home Build", "whole", "folder-build", "", ""}
	f.ledger.Seed(ledger.Books, homeBuild)
	f.ledger.Tab(ledger.Books).Header = []string{"Book_Name", "Kind"}

	report := run(t, f)

	books := f.ledger.Tab(ledger.Books)
	if !reflect.DeepEqual(books.Header, booksHeader) || !reflect.DeepEqual(books.Rows, [][]string{homeBuild}) {
		t.Errorf("Books tab = %+v, want the full header and the row untouched", books)
	}
	want := []any{map[string]any{"tab": "Books", "added": []any{"Drive_Folder_ID", "Accent_Color", "Visible_To_Roles"}}}
	if got := list(t, report, "headersExtended"); !reflect.DeepEqual(got, want) {
		t.Errorf("headersExtended = %v, want %v", got, want)
	}
}
