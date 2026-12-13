// Package ledger is the Ledger seam: the Google Sheet that holds Expenses,
// Members, Categories, Recurring Rules and the Household's list of Books
// (GLOSSARY: Ledger; ADR-0001).
// Sheets is the production implementation; Fake is what handler tests inject.
//
// The package also owns the schema (tab names and column order are the
// contract), the tolerant row parsing ADR-0001 demands, and the struct-to-row
// mapping that keeps column order in one place.
package ledger

import (
	"context"
	"strings"
	"time"
)

// Tab names a sheet inside the Ledger.
type Tab string

const (
	Expenses       Tab = "Expenses"
	Members        Tab = "Members"
	Categories     Tab = "Categories"
	RecurringRules Tab = "Recurring_Rules"
	// Books is the Household's list of Books other than Family, typed by the
	// Admin into the Family Book's Ledger (ADR-0005).
	Books Tab = "Books"
)

// Tabs lists every tab Bootstrap ensures, in creation order.
var Tabs = []Tab{Expenses, Members, Categories, RecurringRules, Books}

// Columns is the header row of each tab. The order is the contract (spec:
// "Ledger schema"); new columns may only be appended.
var Columns = map[Tab][]string{
	Expenses: {
		"ID", "Created_At", "Updated_At", "Expense_Date", "Logged_By", "Paid_By", "Amount", "Currency",
		"Category", "Merchant_Note", "Payment_Method", "Drive_File_ID", "Drive_View_URL", "File_Hash",
		"Reimbursement_Status", "Status", "Receipt_Number", "Payee",
	},
	Members:        {"Member_ID", "Name", "Role", "Default_Payment_Method", "PIN_Code", "Avatar_Color"},
	Categories:     {"Category_Name", "Icon_Emoji", "Color_Hex", "Monthly_Budget_Limit", "Visible_To_Roles"},
	RecurringRules: {"Rule_ID", "Title", "Amount", "Category", "Due_Day_Of_Month"},
	Books:          {"Book_Name", "Kind", "Drive_Folder_ID", "Accent_Color", "Visible_To_Roles"},
}

// addedLater are the tabs a Ledger may lack because it was made before the
// app had them and Bootstrap has not run since. Read answers no rows for a
// missing one instead of ErrNotFound, so an upgrade never fails a read.
var addedLater = map[Tab]bool{Books: true}

// SpreadsheetName is what Bootstrap calls the Ledger it creates when no
// sheet ID is configured.
const SpreadsheetName = "Expenses_Database"

// Ledger is what the handlers talk to. Every method is one or two Google
// round-trips; callers batch by asking for several tabs at once.
type Ledger interface {
	// Ensure finds or creates the Ledger spreadsheet, then every missing tab
	// of layout with its header row written and frozen. A tab the layout
	// does not hold is neither made nor touched. An existing tab is repaired:
	// row 1 is frozen, an empty row 1 gets the headers, and a row 1 that is
	// the headers with only trailing ones missing (a Ledger made before a
	// column was appended) gets the missing ones written at its end; any
	// other row 1 is left alone and reported. Running it twice changes
	// nothing. A Ledger whose Categories tab shows it was set up as the other
	// kind of Book than the layout's is ErrKindMismatch, and nothing is
	// written.
	Ensure(ctx context.Context, layout Layout) (Report, error)
	// Read returns the data rows (everything below the header) of each tab
	// in one round-trip. Rows are padded to the tab's column count and blank
	// rows are kept, so an index into Rows[tab] is stable for Update. A
	// missing tab is ErrNotFound, except the Books tab: a Ledger without one
	// reads as having no rows there (at the cost of a second round-trip).
	Read(ctx context.Context, tabs ...Tab) (Snapshot, error)
	// Append adds rows after the last row of a tab. Cells are parsed as the
	// Admin would type them (numbers stay numbers) but never as a formula.
	Append(ctx context.Context, tab Tab, rows [][]string) error
	// Update rewrites one data row; index 0 is the first row below the header.
	// A row shorter than the tab writes only its own cells and leaves the
	// ones after it as they are. The same no-formula rule as Append applies.
	Update(ctx context.Context, tab Tab, index int, row []string) error
}

// Report says what Ensure found and what it had to create.
type Report struct {
	SpreadsheetID      string
	URL                string
	SpreadsheetCreated bool
	// TabCreated is true for a tab this call added, false for one it found.
	TabCreated map[Tab]bool
	// HeaderWritten is true for a found tab whose empty row 1 this call
	// filled with the headers.
	HeaderWritten map[Tab]bool
	// HeaderExtended holds, for each found tab whose row 1 lacked only
	// trailing headers, the headers this call wrote after them.
	HeaderExtended map[Tab][]string
	// HeaderMismatch holds row 1 of each found tab whose row 1 is neither
	// empty nor the headers; Ensure did not touch it.
	HeaderMismatch map[Tab][]string
}

// HeaderState is what row 1 of a found tab holds.
type HeaderState int

const (
	// HeaderOK is the schema's header, perhaps followed by columns the Admin
	// appended.
	HeaderOK HeaderState = iota
	// HeaderEmpty is a blank row 1: Ensure writes the headers.
	HeaderEmpty
	// HeaderShort is the schema's header with only trailing columns
	// missing: Ensure writes them at the end of row 1.
	HeaderShort
	// HeaderMismatched is anything else: Ensure leaves it for the Admin.
	HeaderMismatched
)

// CheckHeader compares row 1 of tab with Columns[tab] (Family's layout),
// ignoring surrounding spaces.
func CheckHeader(tab Tab, row []string) HeaderState {
	return checkHeader(Columns[tab], row)
}

func checkHeader(want, row []string) HeaderState {
	if strings.TrimSpace(strings.Join(row, "")) == "" {
		return HeaderEmpty
	}
	for i, col := range want {
		if i >= len(row) {
			return HeaderShort
		}
		if strings.TrimSpace(row[i]) != col {
			return HeaderMismatched
		}
	}
	return HeaderOK
}

// MissingHeaders is what Ensure appends to a HeaderShort row 1 of a tab in
// Family's layout.
func MissingHeaders(tab Tab, row []string) []string {
	return missingHeaders(Columns[tab], row)
}

func missingHeaders(want, row []string) []string {
	if len(row) >= len(want) {
		return nil
	}
	return append([]string(nil), want[len(row):]...)
}

// Snapshot is what Read returns: the rows per requested tab plus the
// Ledger's URL for humans.
type Snapshot struct {
	URL  string
	Rows map[Tab][][]string
	// Headers is row 1 of each requested tab as it stands in the sheet
	// (nil for a tab the Ledger lacks), from the same round-trip as Rows.
	Headers map[Tab][]string
}

// URLFor is the browser link to a spreadsheet.
func URLFor(spreadsheetID string) string {
	return "https://docs.google.com/spreadsheets/d/" + spreadsheetID
}

// padRow returns row extended with blanks to width cells.
func padRow(row []string, width int) []string {
	if len(row) >= width {
		return row
	}
	padded := make([]string, width)
	copy(padded, row)
	return padded
}

// IsBlank reports whether every cell of row is empty.
func IsBlank(row []string) bool {
	for _, cell := range row {
		if cell != "" {
			return false
		}
	}
	return true
}

// IST is the Household's clock: every server timestamp is written in it.
var IST = time.FixedZone("IST", 5*60*60+30*60)
