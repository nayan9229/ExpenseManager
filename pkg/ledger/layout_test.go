package ledger

import (
	"reflect"
	"testing"
)

// A Whole Book's Budget is a number like a Monthly Book's: the column keeps
// no plain-text format whatever it is headed.
func TestAWholeBooksBudgetColumnStaysNumeric(t *testing.T) {
	var spans []span
	for _, req := range formatRequests(7, WholeLayout.Headers[Categories])[1:] {
		spans = append(spans, span{req.RepeatCell.Range.StartColumnIndex, req.RepeatCell.Range.EndColumnIndex})
	}

	if want := []span{{0, 3}, {4, 5}}; !reflect.DeepEqual(spans, want) {
		t.Errorf("Categories text spans = %v, want %v (Budget_Limit is column D)", spans, want)
	}
}

func TestEachKindOfBookHasItsOwnLayout(t *testing.T) {
	cases := map[BookKind][]Tab{
		KindWhole:   {Expenses, Categories},
		KindMonthly: {Expenses, Categories, RecurringRules},
	}
	for kind, want := range cases {
		layout := LayoutOf(kind)
		if !reflect.DeepEqual(layout.Tabs, want) {
			t.Errorf("%s tabs = %v, want %v", kind, layout.Tabs, want)
		}
		if layout.Has(Members) || layout.Has(Books) {
			t.Errorf("a %s Book's Ledger holds Members or Books", kind)
		}
		if !reflect.DeepEqual(layout.Headers[Expenses], Columns[Expenses]) {
			t.Errorf("a %s Book's Expenses are not laid out as every Ledger's", kind)
		}
	}
	if got := LayoutOf(KindWhole).Headers[Categories][3]; got != "Budget_Limit" {
		t.Errorf("a Whole Book's Budget column is headed %q, want Budget_Limit", got)
	}
	if got := LayoutOf(KindMonthly).Headers[Categories][3]; got != "Monthly_Budget_Limit" {
		t.Errorf("a Monthly Book's Budget column is headed %q, want Monthly_Budget_Limit", got)
	}
}
