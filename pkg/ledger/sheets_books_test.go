package ledger

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// familyTabs is what the read model asks the Family Book's Ledger for.
var familyTabs = []Tab{Expenses, Members, Categories, RecurringRules, Books}

// A Ledger Bootstrapped before the app knew about Books has the four older
// tabs only, and Google refuses a whole batch read that names a missing tab.
func TestALedgerWithNoBooksTabStillReadsWithNoBooksRows(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	delete(api.tabs, string(Books))
	ctx := context.Background()
	if err := ledger.Append(ctx, Expenses, [][]string{sampleExpense().Row()}); err != nil {
		t.Fatal(err)
	}
	api.tabs[string(Members)] = append(api.tabs[string(Members)], []any{"admin", "Admin", "admin", "UPI", "0123", "#6E7250"})

	snap, err := ledger.Read(ctx, familyTabs...)

	if err != nil {
		t.Fatalf("Read = %v, want the Ledger read without its Books tab", err)
	}
	if rows, ok := snap.Rows[Books]; !ok || rows == nil || len(rows) != 0 {
		t.Errorf("Books rows = %#v, want an empty list", snap.Rows[Books])
	}
	if got := ParseExpenses(snap.Rows[Expenses]); len(got) != 1 || got[0].ID != sampleExpense().ID {
		t.Errorf("Expenses = %+v, want the one appended", got)
	}
	if got := ParseMembers(snap.Rows[Members]); len(got) != 1 || got[0].MemberID != "admin" || got[0].PIN != "0123" {
		t.Errorf("Members = %+v, want the Admin", got)
	}
	if len(snap.Rows[Categories]) != 0 || len(snap.Rows[RecurringRules]) != 0 {
		t.Errorf("Categories = %q, Recurring Rules = %q, want both empty", snap.Rows[Categories], snap.Rows[RecurringRules])
	}
	if snap.URL != URLFor("sheet-1") {
		t.Errorf("URL = %q, want the Ledger's", snap.URL)
	}
	if api.batchGets > 2 {
		t.Errorf("Read took %d round-trips, want at most the refused one and one more", api.batchGets)
	}
}

func TestALedgerWithABooksTabIsReadInOneRoundTrip(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	api.tabs[string(Books)] = [][]any{
		toAny(Columns[Books]),
		{"Home Build", "whole", "folder-build", "mocha", "admin, parent"},
		{}, // a row the Admin left blank
		{"Shop", "monthly"},
	}

	snap, err := ledger.Read(context.Background(), familyTabs...)

	if err != nil {
		t.Fatal(err)
	}
	if api.batchGets != 1 {
		t.Errorf("Read took %d round-trips, want 1", api.batchGets)
	}
	books, skipped := ParseBooks(snap.Rows[Books], "family-folder")
	wantBooks := []Book{{FolderID: "folder-build", Name: "Home Build", Kind: KindWhole, Accent: AccentMocha, VisibleToRoles: []string{"admin", "parent"}}}
	if !reflect.DeepEqual(books, wantBooks) {
		t.Errorf("books = %+v, want %+v", books, wantBooks)
	}
	if want := []SkippedBookRow{{Row: 4, Reason: SkipNoFolderID}}; !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped = %+v, want %+v (the row number the sheet shows)", skipped, want)
	}
}

func TestATabOtherThanBooksThatIsMissingIsStillNoLedger(t *testing.T) {
	for _, withBooks := range []bool{true, false} {
		api, ledger := newFakeSheetsAPI(t)
		delete(api.tabs, string(Members))
		if !withBooks {
			delete(api.tabs, string(Books))
		}

		_, err := ledger.Read(context.Background(), familyTabs...)

		if !errors.Is(err, ErrNotFound) {
			t.Errorf("Books tab present %v: Read = %v, want ErrNotFound for the missing Members tab", withBooks, err)
		}
	}
}

func TestReadingOnlyAMissingBooksTabIsNoRowsNotAnError(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	delete(api.tabs, string(Books))

	snap, err := ledger.Read(context.Background(), Books)

	if err != nil || len(snap.Rows[Books]) != 0 || snap.Rows[Books] == nil {
		t.Errorf("Read = %#v, %v, want no Books rows and no error", snap.Rows, err)
	}
}
