package ledger

import (
	"reflect"
	"testing"
)

const familyFolder = "family-folder"

func TestABooksRowBecomesABookIdentifiedByItsFolder(t *testing.T) {
	books, skipped := ParseBooks([][]string{
		{"Home Build", "whole", "folder-build", "mocha", "admin, parent"},
		{"Shop", "monthly", "folder-shop", "brass", "all"},
	}, familyFolder)

	want := []Book{
		{FolderID: "folder-build", Name: "Home Build", Kind: KindWhole, Accent: AccentMocha, VisibleToRoles: []string{"admin", "parent"}},
		{FolderID: "folder-shop", Name: "Shop", Kind: KindMonthly, Accent: AccentBrass, VisibleToRoles: []string{"all"}},
	}
	if !reflect.DeepEqual(books, want) {
		t.Errorf("books = %+v\nwant    %+v", books, want)
	}
	if len(skipped) != 0 {
		t.Errorf("skipped = %+v, want none", skipped)
	}
}

func TestABooksRowIsSkippedWithItsSheetRowNumberAndAReason(t *testing.T) {
	good := []string{"Home Build", "whole", "folder-build", "", ""}
	cases := []struct {
		name string
		row  []string
		want BookSkipReason
	}{
		{"no name", []string{"", "whole", "folder-x", "brass", "all"}, SkipNoName},
		{"a name of spaces", []string{"   ", "whole", "folder-x"}, SkipNoName},
		{"no folder ID", []string{"Shop", "monthly", ""}, SkipNoFolderID},
		{"a folder ID of spaces", []string{"Shop", "monthly", "  "}, SkipNoFolderID},
		{"a row that stops after the name", []string{"Shop"}, SkipNoFolderID},
		{"an unknown kind", []string{"Shop", "yearly", "folder-x"}, SkipUnknownKind},
		{"no kind", []string{"Shop", "", "folder-x"}, SkipUnknownKind},
		{"an earlier row's folder", []string{"Shop", "monthly", "folder-build"}, SkipDuplicateFolder},
		{"an earlier row's folder, with spaces", []string{"Shop", "monthly", " folder-build "}, SkipDuplicateFolder},
		{"the Family folder", []string{"Shop", "monthly", familyFolder}, SkipFamilyFolder},
		{"the Family folder, with spaces", []string{"Shop", "monthly", "  " + familyFolder + " "}, SkipFamilyFolder},
	}
	for _, c := range cases {
		books, skipped := ParseBooks([][]string{good, c.row}, familyFolder)

		if want := []SkippedBookRow{{Row: 3, Reason: c.want}}; !reflect.DeepEqual(skipped, want) {
			t.Errorf("%s: skipped = %+v, want %+v", c.name, skipped, want)
		}
		if len(books) != 1 || books[0].FolderID != "folder-build" {
			t.Errorf("%s: books = %+v, want only the good row", c.name, books)
		}
	}
}

func TestTheSkipReasonsAreTheContractsCodes(t *testing.T) {
	want := map[BookSkipReason]string{
		SkipNoName:          "NO_NAME",
		SkipNoFolderID:      "NO_FOLDER_ID",
		SkipUnknownKind:     "UNKNOWN_KIND",
		SkipDuplicateFolder: "DUPLICATE_FOLDER",
		SkipFamilyFolder:    "FAMILY_FOLDER",
	}
	for reason, code := range want {
		if string(reason) != code {
			t.Errorf("reason %q, want %q", reason, code)
		}
	}
}

func TestOneBadBooksRowDoesNotHideTheOthers(t *testing.T) {
	books, skipped := ParseBooks([][]string{
		{"", "whole", "folder-a"},            // row 2
		{"Home Build", "whole", "folder-b"},  // row 3
		{},                                   // row 4: blank, ignored silently
		{" ", "  ", "", " ", ""},             // row 5: blank cells, ignored silently
		{"Shop", "monthly", "folder-b"},      // row 6
		{"Farm", "monthly", "folder-c"},      // row 7
		{"Farm again", "weekly", "folder-c"}, // row 8
	}, familyFolder)

	wantSkipped := []SkippedBookRow{
		{Row: 2, Reason: SkipNoName},
		{Row: 6, Reason: SkipDuplicateFolder},
		{Row: 8, Reason: SkipUnknownKind},
	}
	if !reflect.DeepEqual(skipped, wantSkipped) {
		t.Errorf("skipped = %+v\nwant      %+v", skipped, wantSkipped)
	}
	var folders []string
	for _, b := range books {
		folders = append(folders, b.FolderID)
	}
	if want := []string{"folder-b", "folder-c"}; !reflect.DeepEqual(folders, want) {
		t.Errorf("books = %v, want %v in tab order", folders, want)
	}
}

// Two rows naming one folder are ambiguous whichever of them is otherwise
// valid, so a folder an earlier skipped row named is taken too.
func TestAFolderNamedByAnEarlierSkippedRowIsStillADuplicate(t *testing.T) {
	books, skipped := ParseBooks([][]string{
		{"Home Build", "whol", "folder-build"},
		{"Home Build", "whole", "folder-build"},
	}, familyFolder)

	want := []SkippedBookRow{{Row: 2, Reason: SkipUnknownKind}, {Row: 3, Reason: SkipDuplicateFolder}}
	if !reflect.DeepEqual(skipped, want) || len(books) != 0 {
		t.Errorf("books = %+v, skipped = %+v, want no Books and %+v", books, skipped, want)
	}
}

func TestTheFamilyFolderIsReportedAsSuchHoweverOftenItIsNamed(t *testing.T) {
	_, skipped := ParseBooks([][]string{
		{"Family", "monthly", familyFolder},
		{"Family again", "monthly", familyFolder},
	}, familyFolder)

	want := []SkippedBookRow{{Row: 2, Reason: SkipFamilyFolder}, {Row: 3, Reason: SkipFamilyFolder}}
	if !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped = %+v, want %+v", skipped, want)
	}
}

func TestAnEmptyBooksTabIsAHouseholdWithNoOtherBooks(t *testing.T) {
	for _, rows := range [][][]string{nil, {}, {{}, {"", ""}}} {
		books, skipped := ParseBooks(rows, familyFolder)
		if books == nil || skipped == nil || len(books) != 0 || len(skipped) != 0 {
			t.Errorf("ParseBooks(%q) = %#v, %#v, want two empty lists", rows, books, skipped)
		}
	}
}

func TestKindIsReadIgnoringCaseAndSpaces(t *testing.T) {
	cases := map[string]BookKind{
		"monthly": KindMonthly, "Monthly": KindMonthly, " MONTHLY ": KindMonthly, "mon thly": KindMonthly,
		"whole": KindWhole, "Whole": KindWhole, "  wHoLe": KindWhole, "W H O L E": KindWhole,
	}
	for cell, want := range cases {
		books, skipped := ParseBooks([][]string{{"Book", cell, "folder-x"}}, familyFolder)
		if len(books) != 1 || books[0].Kind != want {
			t.Errorf("Kind %q: books = %+v, skipped = %+v, want one %s Book", cell, books, skipped, want)
		}
	}
	for _, cell := range []string{"", "month", "wholes", "whole book", "yearly", "1"} {
		books, skipped := ParseBooks([][]string{{"Book", cell, "folder-x"}}, familyFolder)
		if len(books) != 0 || len(skipped) != 1 || skipped[0].Reason != SkipUnknownKind {
			t.Errorf("Kind %q: books = %+v, skipped = %+v, want it skipped as an unknown kind", cell, books, skipped)
		}
	}
}

// Mocha is the default: brass on Warm White is too faint to read (2.94:1),
// so a Book is brass only when its row asks for it.
func TestAccentIsMochaUnlessItSaysBrass(t *testing.T) {
	cases := map[string]BookAccent{
		"brass": AccentBrass, "Brass": AccentBrass, " BRASS ": AccentBrass,
		"mocha": AccentMocha, "Mocha": AccentMocha, "": AccentMocha, "  ": AccentMocha,
		"olive": AccentMocha, "terracotta": AccentMocha, "sand": AccentMocha, "#6E7250": AccentMocha,
	}
	for cell, want := range cases {
		books, _ := ParseBooks([][]string{{"Book", "whole", "folder-x", cell}}, familyFolder)
		if len(books) != 1 || books[0].Accent != want {
			t.Errorf("Accent_Color %q: books = %+v, want accent %s", cell, books, want)
		}
	}
}

// Visible_To_Roles is read exactly as a Category's is, so each case is checked
// against ParseCategories too.
func TestABooksRolesAreReadAsACategorysAre(t *testing.T) {
	cases := []struct {
		cell string
		want []string
	}{
		{"", []string{"all"}},
		{"   ", []string{"all"}},
		{"all", []string{"all"}},
		{"ALL", []string{"all"}},
		{"admin, parent", []string{"admin", "parent"}},
		{" Admin ,PARENT,, ", []string{"admin", "parent"}},
		{"admin", []string{"admin"}},
		{"parent, all", []string{"all"}},
		{"kid,parent,admin", []string{"kid", "parent", "admin"}},
	}
	for _, c := range cases {
		books, _ := ParseBooks([][]string{{"Book", "whole", "folder-x", "", c.cell}}, familyFolder)
		if len(books) != 1 || !reflect.DeepEqual(books[0].VisibleToRoles, c.want) {
			t.Errorf("Visible_To_Roles %q: books = %+v, want Roles %v", c.cell, books, c.want)
		}
		categories := ParseCategories([][]string{{"Category", "", "", "", c.cell}})
		if !reflect.DeepEqual(books[0].VisibleToRoles, categories[0].VisibleToRoles) {
			t.Errorf("Visible_To_Roles %q: a Book reads %v, a Category reads %v", c.cell, books[0].VisibleToRoles, categories[0].VisibleToRoles)
		}
	}
}

func TestABooksNameAndFolderAreTrimmedAndColumnsPastTheFifthAreIgnored(t *testing.T) {
	books, skipped := ParseBooks([][]string{
		{"  Home Build ", "whole", " folder-build ", "mocha", "admin", "a note the Admin keeps"},
		{"", "", "", "", "", "only a note"},
	}, familyFolder)

	want := []Book{{FolderID: "folder-build", Name: "Home Build", Kind: KindWhole, Accent: AccentMocha, VisibleToRoles: []string{"admin"}}}
	if !reflect.DeepEqual(books, want) || len(skipped) != 0 {
		t.Errorf("books = %+v, skipped = %+v, want %+v and nothing skipped", books, skipped, want)
	}
}

func TestWithNoFamilyFolderKnownNoRowIsTheFamilyFolder(t *testing.T) {
	books, skipped := ParseBooks([][]string{{"Home Build", "whole", "folder-build"}}, "")
	if len(books) != 1 || len(skipped) != 0 {
		t.Errorf("books = %+v, skipped = %+v, want the one Book", books, skipped)
	}
}
