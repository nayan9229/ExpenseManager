package bootstrap

import "github.com/nayan9229/ExpenseManager/pkg/ledger"

// Palette colours (spec: "Design system"); the same six the app's CSS tokens
// define. Seeds only ever use these.
const (
	oliveSage  = "#6E7250"
	terracotta = "#A9603F"
	brass      = "#A98545"
	mocha      = "#4A3728"
	sand       = "#D8C9AE"
)

// seedCategories are the eight Categories a fresh Household starts with
// (spec: "Bootstrap"). Budget 0 means no Burn Rate bar until the Admin sets one.
var seedCategories = []ledger.Category{
	{Name: "Groceries & Vegetables", Emoji: "🥬", ColorHex: oliveSage},
	{Name: "Medical & Pharmacy", Emoji: "💊", ColorHex: terracotta},
	{Name: "Utilities & Bills", Emoji: "💡", ColorHex: brass},
	{Name: "School & Kids", Emoji: "🎒", ColorHex: mocha},
	{Name: "Household & Help", Emoji: "🧹", ColorHex: sand},
	{Name: "Dining & Outings", Emoji: "🍽️", ColorHex: terracotta},
	{Name: "Petrol & Transport", Emoji: "🚗", ColorHex: brass},
	{Name: "Other", Emoji: "📦", ColorHex: oliveSage},
}

// wholeSeedCategories are the fourteen Categories a new Whole Book (a
// build) starts with (spec "A Book's Ledger and Bootstrap"). Budget 0 until
// the Admin has quotes; colours from the palette, none in terracotta, which
// means over Budget.
var wholeSeedCategories = []ledger.Category{
	{Name: "Cement & Concrete", Emoji: "🧱", ColorHex: mocha},
	{Name: "Steel", Emoji: "🔩", ColorHex: mocha},
	{Name: "Bricks & Blocks", Emoji: "🏗️", ColorHex: brass},
	{Name: "Sand & Aggregate", Emoji: "⛏️", ColorHex: sand},
	{Name: "Labour", Emoji: "👷", ColorHex: oliveSage},
	{Name: "Plumbing", Emoji: "🚰", ColorHex: brass},
	{Name: "Electrical", Emoji: "🔌", ColorHex: brass},
	{Name: "Tiles & Flooring", Emoji: "🟫", ColorHex: sand},
	{Name: "Wood & Carpentry", Emoji: "🪚", ColorHex: mocha},
	{Name: "Paint", Emoji: "🎨", ColorHex: oliveSage},
	{Name: "Fixtures & Fittings", Emoji: "🚿", ColorHex: brass},
	{Name: "Architect & Engineer", Emoji: "📐", ColorHex: oliveSage},
	{Name: "Approvals & Fees", Emoji: "📝", ColorHex: mocha},
	{Name: "Other", Emoji: "📦", ColorHex: oliveSage},
}

// seedAdmin is the one Member every Household starts with. The PIN is blank
// on purpose: the Admin sets it in the Ledger, and the app says so until then.
var seedAdmin = ledger.Member{
	MemberID:             "admin",
	Name:                 "Admin",
	Role:                 ledger.RoleAdmin,
	DefaultPaymentMethod: ledger.UPI,
	AvatarColor:          oliveSage,
}

// seedRows returns the rows to write into a tab of a Book of kind that is
// empty. Tabs without seeds (Expenses, Recurring_Rules, Books) return nil.
// A Monthly Book, Family included, starts with Family's Categories.
func seedRows(tab ledger.Tab, kind ledger.BookKind) [][]string {
	switch tab {
	case ledger.Categories:
		categories := seedCategories
		if kind == ledger.KindWhole {
			categories = wholeSeedCategories
		}
		rows := make([][]string, 0, len(categories))
		for _, c := range categories {
			c.VisibleToRoles = []string{"all"}
			rows = append(rows, c.Row())
		}
		return rows
	case ledger.Members:
		return [][]string{seedAdmin.Row()}
	default:
		return nil
	}
}
