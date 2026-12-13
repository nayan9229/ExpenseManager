package ledger

// Layout is the tabs a Ledger holds and the header row of each. Every
// Book's Ledger has the same Expenses tab; what else it holds depends on
// whether it is Family's and on its kind (spec "A Book's Ledger and
// Bootstrap").
type Layout struct {
	// Tabs are the tabs Ensure makes, in creation order.
	Tabs []Tab
	// Headers is row 1 of each tab in Tabs. Columns may only be appended.
	Headers map[Tab][]string
}

// FamilyLayout is the Family Book's Ledger: every tab, the Household's
// Members and its list of Books included.
var FamilyLayout = Layout{Tabs: Tabs, Headers: Columns}

// MonthlyLayout is a Monthly Book other than Family: Expenses, Categories
// headed as Family's, and Recurring Rules. No Members, no Books.
var MonthlyLayout = Layout{
	Tabs:    []Tab{Expenses, Categories, RecurringRules},
	Headers: Columns,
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

// MissingHeaders is what Ensure appends to a HeaderShort row 1 of tab.
func (l Layout) MissingHeaders(tab Tab, row []string) []string {
	return missingHeaders(l.Headers[tab], row)
}
