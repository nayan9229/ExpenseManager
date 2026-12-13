package expenses_test

import (
	"reflect"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

func TestTheReadModelListsTheBooksOfTheBooksTabInTabOrder(t *testing.T) {
	f := newFixture(t)
	f.ledger.Seed(ledger.Books,
		[]string{"Home Build", "whole", "folder-build", "mocha", "admin, parent"},
		[]string{"Shop", "monthly", "folder-shop", "", ""},
	)

	body, _ := readModel(t, f)

	want := []map[string]any{
		{"id": "folder-build", "name": "Home Build", "kind": "whole", "accent": "mocha", "roles": []any{"admin", "parent"}},
		{"id": "folder-shop", "name": "Shop", "kind": "monthly", "accent": "brass", "roles": []any{"all"}},
	}
	if got := list(t, body, "books"); !reflect.DeepEqual(got, want) {
		t.Errorf("books = %v\nwant    %v", got, want)
	}
	if got := list(t, body, "booksSkipped"); len(got) != 0 {
		t.Errorf("booksSkipped = %v, want none", got)
	}
}

// A Family Ledger made before the app knew about Books has no Books tab. The
// fixture's Ledger is one: it holds the four older tabs only.
func TestAFamilyLedgerWithNoBooksTabReadsAsAHouseholdWithNoOtherBooks(t *testing.T) {
	f := newFixture(t)
	if f.ledger.Tab(ledger.Books) != nil {
		t.Fatal("the fixture's Ledger should have no Books tab")
	}

	body, raw := readModel(t, f)

	if got := list(t, body, "books"); len(got) != 0 {
		t.Errorf("books = %v, want none: %s", got, raw)
	}
	if got := list(t, body, "booksSkipped"); len(got) != 0 {
		t.Errorf("booksSkipped = %v, want none: %s", got, raw)
	}
	if got := list(t, body, "members"); len(got) != 3 {
		t.Errorf("members = %v, want the Household's three", got)
	}
	if f.ledger.Writes != 0 || f.ledger.Tab(ledger.Books) != nil {
		t.Errorf("the read changed the Ledger (%d writes); it must not Bootstrap behind the Member's back", f.ledger.Writes)
	}
}

// The fixture's Household lives in the Drive folder householdID, so a row
// naming that folder is the Family Book itself.
func TestTheReadModelSaysWhichBooksRowsWereSkippedAndWhy(t *testing.T) {
	f := newFixture(t)
	f.ledger.Seed(ledger.Books,
		[]string{"Home Build", "whole", "folder-build", "mocha", "admin, parent"}, // row 2
		[]string{"Shop", "monthly", "", "", ""},                                   // row 3
		[]string{},                                                                // row 4, blank
		[]string{"Family again", "monthly", householdID, "", ""},                  // row 5
		[]string{"Farm", "yearly", "folder-farm", "", ""},                         // row 6
	)

	body, raw := readModel(t, f)

	wantSkipped := []map[string]any{
		{"row": 3.0, "reason": "NO_FOLDER_ID"},
		{"row": 5.0, "reason": "FAMILY_FOLDER"},
		{"row": 6.0, "reason": "UNKNOWN_KIND"},
	}
	if got := list(t, body, "booksSkipped"); !reflect.DeepEqual(got, wantSkipped) {
		t.Errorf("booksSkipped = %v\nwant           %v", got, wantSkipped)
	}
	books := list(t, body, "books")
	if len(books) != 1 || books[0]["id"] != "folder-build" {
		t.Errorf("books = %v, want only Home Build: %s", books, raw)
	}
}

func TestAHandCorruptedBooksTabNeverFailsAFamilyRead(t *testing.T) {
	f := newFixture(t)
	f.ledger.Seed(ledger.Expenses, row("milk", "2026-10-30", "2026-10-30T08:00:00+05:30", ledger.StatusActive))
	f.ledger.Seed(ledger.Books,
		[]string{"Book_Name", "Kind", "Drive_Folder_ID", "Accent_Color", "Visible_To_Roles"}, // the header pasted twice
		[]string{"=IMPORTRANGE(\"x\")", "#REF!", "#N/A", "TRUE", "42"},
		[]string{"Home Build"},
		[]string{"", "", "", "", "", "", "", "a stray note far to the right"},
		[]string{"Home Build", "whole", "folder-build", "mocha", "nobody, at all"},
	)
	f.ledger.Tab(ledger.Books).Header = []string{"something", "else"}

	body, raw := readModel(t, f)

	if got := ids(t, body); !reflect.DeepEqual(got, []string{"milk"}) {
		t.Errorf("expenses = %v, want [milk]: %s", got, raw)
	}
	if got := list(t, body, "members"); len(got) != 3 {
		t.Errorf("members = %v, want the Household's three", got)
	}
	books := list(t, body, "books")
	if len(books) != 1 || books[0]["id"] != "folder-build" || !reflect.DeepEqual(books[0]["roles"], []any{"nobody", "at all"}) {
		t.Errorf("books = %v, want Home Build with its Roles as typed", books)
	}
	wantSkipped := []map[string]any{
		{"row": 2.0, "reason": "UNKNOWN_KIND"},
		{"row": 3.0, "reason": "UNKNOWN_KIND"},
		{"row": 4.0, "reason": "NO_FOLDER_ID"},
	}
	if got := list(t, body, "booksSkipped"); !reflect.DeepEqual(got, wantSkipped) {
		t.Errorf("booksSkipped = %v\nwant           %v", got, wantSkipped)
	}
}

func TestTheReadModelGainsOnlyBooksAndBooksSkipped(t *testing.T) {
	f := newFixture(t)

	body, _ := readModel(t, f)

	want := map[string]bool{
		"expenses": true, "members": true, "categories": true, "recurringRules": true, "ledgerUrl": true, "serverTime": true,
		"books": true, "booksSkipped": true,
	}
	for key := range body {
		if !want[key] {
			t.Errorf("the read model has an unexpected field %q", key)
		}
		delete(want, key)
	}
	for key := range want {
		t.Errorf("the read model lacks %q", key)
	}
}

func TestBooksAreListedWhateverWindowIsRead(t *testing.T) {
	f := newFixture(t)
	f.ledger.Seed(ledger.Books, []string{"Home Build", "whole", "folder-build", "", ""}, []string{"Shop", "", "folder-shop"})

	for _, query := range []string{"?from=2026-01-01&to=2026-01-31", "?reimbursement=pending"} {
		status, body, raw := getPath(t, f, query)
		if status != 200 {
			t.Fatalf("%s: status = %d body = %s", query, status, raw)
		}
		if got := list(t, body, "books"); len(got) != 1 || got[0]["name"] != "Home Build" {
			t.Errorf("%s: books = %v, want Home Build", query, got)
		}
		if got := list(t, body, "booksSkipped"); len(got) != 1 || got[0]["row"] != 3.0 {
			t.Errorf("%s: booksSkipped = %v, want row 3", query, got)
		}
	}
}
