package ledger

import (
	"context"
	"errors"
	"testing"
)

// A Book's kind is fixed by its first Bootstrap: Ensure of a Ledger whose
// Categories Budget column is headed as the other kind's refuses, from the
// header it reads anyway, before it adds or changes anything.
func TestEnsureOfALedgerSetUpAsTheOtherKindWritesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		layout Layout
		header string
	}{
		"a Whole Book's layout on a Monthly Ledger": {WholeLayout, "Monthly_Budget_Limit"},
		"a Monthly Book's layout on a Whole Ledger": {MonthlyLayout, "Budget_Limit"},
	} {
		t.Run(name, func(t *testing.T) {
			api, ledger := newFakeSheetsAPI(t)
			delete(api.tabs, string(RecurringRules))
			header := toAny(Columns[Categories])
			header[3] = c.header
			api.tabs[string(Categories)] = [][]any{header}

			_, err := ledger.Ensure(context.Background(), c.layout)

			if !errors.Is(err, ErrKindMismatch) {
				t.Fatalf("Ensure = %v, want ErrKindMismatch", err)
			}
			if api.batchUpdates != 0 || len(api.options) != 0 {
				t.Errorf("Ensure wrote: %d batch updates, %d value writes", api.batchUpdates, len(api.options))
			}
			if _, ok := api.tabs[string(RecurringRules)]; ok {
				t.Error("Ensure added Recurring_Rules")
			}
		})
	}
}

// Family's layout has no kind: its Categories are never taken for one.
func TestEnsureOfFamilysLedgerNeverChecksAKind(t *testing.T) {
	api, ledger := newFakeSheetsAPI(t)
	header := toAny(Columns[Categories])
	header[3] = WholeBudgetColumn
	api.tabs[string(Categories)] = [][]any{header}

	if _, err := ledger.Ensure(context.Background(), FamilyLayout); err != nil {
		t.Errorf("Ensure = %v, want Family's Ledger repaired as before", err)
	}
}
