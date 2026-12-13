package ledger

import "strings"

// Layout is the tabs a Ledger holds and the header row of each. Every
// Book's Ledger has the same Expenses tab; what else it holds depends on
// whether it is Family's and on its kind (spec "A Book's Ledger and
// Bootstrap").
type Layout struct {
	// Tabs are the tabs Ensure makes, in creation order.
	Tabs []Tab
	// Headers is row 1 of each tab in Tabs. Columns may only be appended.
	Headers map[Tab][]string
	// Kind is the kind of Book the layout is for, which Ensure checks an
	// existing Ledger against (mismatched). Blank for Family's, which is
	// never checked.
	Kind BookKind
}

// FamilyLayout is the Family Book's Ledger: every tab, the Household's
// Members and its list of Books included.
var FamilyLayout = Layout{Tabs: Tabs, Headers: Columns}

// MonthlyLayout is a Monthly Book other than Family: Expenses, Categories
// headed as Family's, and Recurring Rules. No Members, no Books.
var MonthlyLayout = Layout{
	Tabs:    []Tab{Expenses, Categories, RecurringRules},
	Headers: Columns,
	Kind:    KindMonthly,
}

// WholeBudgetColumn heads the Budget column of a Whole Book's Categories:
// a Budget for the Book's whole life, not per month.
const WholeBudgetColumn = "Budget_Limit"

// WholeLayout is a Whole Book's Ledger: Expenses, and Categories whose
// Budget column is headed WholeBudgetColumn. No Members, no Recurring
// Rules, no Books.
var WholeLayout = Layout{
	Tabs: []Tab{Expenses, Categories},
	Headers: map[Tab][]string{
		Expenses:   Columns[Expenses],
		Categories: {"Category_Name", "Icon_Emoji", "Color_Hex", WholeBudgetColumn, "Visible_To_Roles"},
	},
	Kind: KindWhole,
}

// LayoutOf is the Ledger layout of a Book other than Family of kind.
func LayoutOf(kind BookKind) Layout {
	if kind == KindWhole {
		return WholeLayout
	}
	return MonthlyLayout
}

// Has reports whether the layout holds tab.
func (l Layout) Has(tab Tab) bool {
	for _, t := range l.Tabs {
		if t == tab {
			return true
		}
	}
	return false
}

// CheckHeader compares row 1 of tab with the layout's header for it,
// ignoring surrounding spaces.
func (l Layout) CheckHeader(tab Tab, row []string) HeaderState {
	return checkHeader(l.Headers[tab], row)
}

// mismatched reports whether row 1 of a found Categories tab shows the
// Ledger was set up as the other kind of Book than the layout's: a Book's
// kind is fixed by its first Bootstrap. Family's layout has no kind and is
// never mismatched.
func (l Layout) mismatched(categoriesHeader []string) bool {
	if l.Kind == "" {
		return false
	}
	kind, ok := KindOfCategories(categoriesHeader)
	return ok && kind != l.Kind
}

// MissingHeaders is what Ensure appends to a HeaderShort row 1 of tab.
func (l Layout) MissingHeaders(tab Tab, row []string) []string {
	return missingHeaders(l.Headers[tab], row)
}

// monthlyBudgetColumn heads the Budget column of a Monthly Book's
// Categories, Family's included.
const monthlyBudgetColumn = "Monthly_Budget_Limit"

// KindOfCategories is the kind of Book a Categories tab headed row was set
// up for, read from its Budget column (the 4th): Monthly_Budget_Limit is a
// Monthly Book's, Budget_Limit a Whole Book's (spaces and case ignored).
// ok is false when the column names neither, which says nothing about the
// kind.
func KindOfCategories(row []string) (kind BookKind, ok bool) {
	at := columnIndex(Categories, monthlyBudgetColumn)
	if len(row) <= at {
		return "", false
	}
	switch header := strings.TrimSpace(row[at]); {
	case strings.EqualFold(header, monthlyBudgetColumn):
		return KindMonthly, true
	case strings.EqualFold(header, WholeBudgetColumn):
		return KindWhole, true
	}
	return "", false
}
