package ledger

import (
	"context"
	"reflect"
	"testing"
)

// The Budget column's header, which tells a Monthly Book's Categories from a
// Whole Book's, comes back from the same round-trip as the rows.
func TestReadReturnsEachTabsHeaderRowInTheSameRoundTrip(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	whole := toAny(WholeLayout.Headers[Categories])
	api.tabs[string(Categories)] = [][]any{whole, {"Steel", "🔩", "#4A3728", 900000.0, "all"}}

	snap, err := ledger.Read(context.Background(), Expenses, Categories)

	if err != nil {
		t.Fatal(err)
	}
	if api.batchGets != 1 {
		t.Errorf("Read took %d round-trips, want 1", api.batchGets)
	}
	if want := WholeLayout.Headers[Categories]; !reflect.DeepEqual(snap.Headers[Categories], want) {
		t.Errorf("Categories header = %q, want %q", snap.Headers[Categories], want)
	}
	if !reflect.DeepEqual(snap.Headers[Expenses], Columns[Expenses]) {
		t.Errorf("Expenses header = %q, want %q", snap.Headers[Expenses], Columns[Expenses])
	}
	if len(snap.Rows[Categories]) != 1 || snap.Rows[Categories][0][0] != "Steel" {
		t.Errorf("Categories rows = %q, want Steel alone below the header", snap.Rows[Categories])
	}
}

func TestTheBudgetColumnSaysWhichKindTheCategoriesWereSetUpFor(t *testing.T) {
	for _, c := range []struct {
		header string
		want   BookKind
		ok     bool
	}{
		{"Monthly_Budget_Limit", KindMonthly, true},
		{" budget_limit ", KindWhole, true},
		{"Budget (whole build)", "", false},
		{"", "", false},
	} {
		row := []string{"Category_Name", "Icon_Emoji", "Color_Hex", c.header, "Visible_To_Roles"}
		if kind, ok := KindOfCategories(row); kind != c.want || ok != c.ok {
			t.Errorf("KindOfCategories(%q) = %q %v, want %q %v", c.header, kind, ok, c.want, c.ok)
		}
	}
	if _, ok := KindOfCategories([]string{"Category_Name"}); ok {
		t.Error("a header row with no Budget column has a kind")
	}
}
