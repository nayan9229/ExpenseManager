package ledger

import "strings"

// BookKind says what period a Book's Budgets cover (GLOSSARY: Monthly Book,
// Whole Book).
type BookKind string

const (
	KindMonthly BookKind = "monthly"
	KindWhole   BookKind = "whole"
)

// BookAccent is the colour a Book other than Family shows its name and main
// buttons in. Olive stays Family's alone.
type BookAccent string

const (
	AccentBrass BookAccent = "brass"
	AccentMocha BookAccent = "mocha"
)

// Book is one valid row of the Books tab: a Book other than Family.
type Book struct {
	// FolderID is the Book's Drive folder and its identity (ADR-0005).
	FolderID string
	Name     string
	Kind     BookKind
	Accent   BookAccent
	// VisibleToRoles is `all` or the Roles that may open the Book, read as a
	// Category's Visible_To_Roles is.
	VisibleToRoles []string
}

// BookSkipReason is why a Books row is not a Book. The values are the codes
// the read model sends; the device turns them into words for the Admin.
type BookSkipReason string

const (
	SkipNoName          BookSkipReason = "NO_NAME"
	SkipNoFolderID      BookSkipReason = "NO_FOLDER_ID"
	SkipUnknownKind     BookSkipReason = "UNKNOWN_KIND"
	SkipDuplicateFolder BookSkipReason = "DUPLICATE_FOLDER"
	SkipFamilyFolder    BookSkipReason = "FAMILY_FOLDER"
)

// SkippedBookRow is a Books row the Admin has to fix.
type SkippedBookRow struct {
	// Row is the row number the Admin sees in the sheet: the header is row
	// 1, so the first row below it is 2.
	Row    int
	Reason BookSkipReason
}

// ParseBooks reads the Books tab of the Family Book's Ledger: rows are what
// Read returns for it (everything below the header) and familyFolderID is
// the Family Book's Drive folder, which no row may name. It returns the
// valid Books in tab order and, for the Admin, each row it skipped with one
// reason: the first that applies of no name, no folder ID, a Kind that is
// neither `monthly` nor `whole`, the Family folder, and a folder an earlier
// row already names (whether or not that row was itself skipped). A row
// whose five cells are all blank is not reported. Like every parser of a
// hand-edited tab (ADR-0001) it never fails; both lists are non-nil.
func ParseBooks(rows [][]string, familyFolderID string) ([]Book, []SkippedBookRow) {
	books := []Book{}
	skipped := []SkippedBookRow{}
	familyFolderID = strings.TrimSpace(familyFolderID)
	named := map[string]bool{}
	for i, row := range rows {
		row = padRow(row, len(Columns[Books]))[:len(Columns[Books])]
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		b := Book{
			FolderID:       strings.TrimSpace(row[2]),
			Name:           strings.TrimSpace(row[0]),
			Accent:         parseAccent(row[3]),
			VisibleToRoles: parseRoles(row[4]),
		}
		kind, kindOK := parseBookKind(row[1])
		b.Kind = kind
		repeated := named[b.FolderID]
		if b.FolderID != "" {
			named[b.FolderID] = true
		}
		var reason BookSkipReason
		switch {
		case b.Name == "":
			reason = SkipNoName
		case b.FolderID == "":
			reason = SkipNoFolderID
		case !kindOK:
			reason = SkipUnknownKind
		case b.FolderID == familyFolderID:
			reason = SkipFamilyFolder
		case repeated:
			reason = SkipDuplicateFolder
		}
		if reason != "" {
			skipped = append(skipped, SkippedBookRow{Row: i + 2, Reason: reason})
			continue
		}
		books = append(books, b)
	}
	return books, skipped
}

// parseBookKind reads Kind ignoring case and spaces.
func parseBookKind(cell string) (BookKind, bool) {
	switch kind := BookKind(strings.ToLower(strings.Join(strings.Fields(cell), ""))); kind {
	case KindMonthly, KindWhole:
		return kind, true
	default:
		return "", false
	}
}

// parseAccent reads Accent_Color: `brass`, or `mocha` for anything else
// (brass is too faint on Warm White to be the default).
func parseAccent(cell string) BookAccent {
	if BookAccent(strings.ToLower(strings.TrimSpace(cell))) == AccentBrass {
		return AccentBrass
	}
	return AccentMocha
}
