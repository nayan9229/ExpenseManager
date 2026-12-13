package bootstrap_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/bootstrap"
	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

const (
	homeBuildFolder = "home-build-folder" // a Whole Book
	shopFolder      = "shop-folder"       // a Monthly Book
)

// household is a Family Ledger in use whose Books tab lists Home Build and
// Shop, served by the bootstrap function.
type household struct {
	books *deps.Fake
	srv   *httptest.Server
}

func newHousehold(t *testing.T) household {
	t.Helper()
	t.Setenv("JWT_SECRET", jwtSecret)
	books := deps.NewFake(householdFolder)
	family := books.Family().Ledger
	family.Seed(ledger.Expenses, []string{"e1", "", "", "2026-10-30", "admin", "admin", "450"})
	family.Seed(ledger.Members, []string{"admin", "Admin", "admin", "UPI", "", "#6E7250"})
	family.Seed(ledger.Categories, []string{"Groceries", "🥦", "#6E7250", "5000", "all"})
	family.Seed(ledger.RecurringRules, []string{"rent", "Rent", "25000", "Household & Help", "1"})
	family.Seed(ledger.Books,
		[]string{"Home Build", "whole", homeBuildFolder, "brass", "admin, parent"},
		[]string{"Shop", "monthly", shopFolder, "", ""},
	)
	books.Family().Store.EnsureFolder(t.Context(), householdFolder, "Receipts")
	h := household{books: books}
	h.srv = httptest.NewServer(bootstrap.Wiring{Books: books.Books()}.Handler())
	t.Cleanup(h.srv.Close)
	return h
}

// bootstrapBook posts to bootstrap naming the Book in folder.
func (h household) bootstrapBook(t *testing.T, folder string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, h.srv.URL+"/api/bootstrap?book="+folder, nil)
	req.AddCookie(pairedCookie(t))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return res.StatusCode, body
}

// untouched snapshots a Book's fakes, to prove later that nothing wrote to
// them.
type untouched struct {
	dump   map[ledger.Tab]ledger.FakeTab
	writes int
}

func (h household) snapshot(folder string) untouched {
	b := h.books.Book(folder)
	return untouched{dump: b.Ledger.Dump(), writes: b.Ledger.Writes + b.Store.Writes}
}

func (h household) assertUntouched(t *testing.T, name, folder string, before untouched) {
	t.Helper()
	b := h.books.Book(folder)
	if got := b.Ledger.Writes + b.Store.Writes; got != before.writes {
		t.Errorf("%s was written to %d times", name, got-before.writes)
	}
	if !reflect.DeepEqual(b.Ledger.Dump(), before.dump) {
		t.Errorf("%s's Ledger changed:\nbefore %v\nafter  %v", name, before.dump, b.Ledger.Dump())
	}
}

func tabNames(dump map[ledger.Tab]ledger.FakeTab) map[ledger.Tab]bool {
	out := map[ledger.Tab]bool{}
	for tab := range dump {
		out[tab] = true
	}
	return out
}

var wholeCategories = []string{
	"Cement & Concrete", "Steel", "Bricks & Blocks", "Sand & Aggregate", "Labour", "Plumbing", "Electrical",
	"Tiles & Flooring", "Wood & Carpentry", "Paint", "Fixtures & Fittings", "Architect & Engineer", "Approvals & Fees", "Other",
}

func TestAWholeBookIsBootstrappedInsideItsOwnFolder(t *testing.T) {
	h := newHousehold(t)
	family, shop := h.snapshot(householdFolder), h.snapshot(shopFolder)

	status, report := h.bootstrapBook(t, homeBuildFolder)

	if status != http.StatusOK {
		t.Fatalf("status = %d %v, want 200", status, report)
	}
	homeBuild := h.books.Book(homeBuildFolder)
	if folder := homeBuild.Store.Find(homeBuildFolder, "Receipts"); folder == nil || !created(t, report, "receiptsFolder") {
		t.Errorf("no Receipts folder made in Home Build's folder: %+v %v", homeBuild.Store.Folders, report)
	}
	if !homeBuild.Ledger.Exists || !created(t, report, "ledger") {
		t.Errorf("no Ledger made in Home Build's folder: %v", report)
	}
	if got, want := tabNames(homeBuild.Ledger.Dump()), map[ledger.Tab]bool{ledger.Expenses: true, ledger.Categories: true}; !reflect.DeepEqual(got, want) {
		t.Errorf("tabs = %v, want Expenses and Categories only", got)
	}
	if got := homeBuild.Ledger.Tab(ledger.Expenses).Header; !reflect.DeepEqual(got, ledger.Columns[ledger.Expenses]) {
		t.Errorf("Expenses header = %q, want every Ledger's", got)
	}
	wantHeader := []string{"Category_Name", "Icon_Emoji", "Color_Hex", "Budget_Limit", "Visible_To_Roles"}
	if got := homeBuild.Ledger.Tab(ledger.Categories); !reflect.DeepEqual(got.Header, wantHeader) || !got.Frozen {
		t.Errorf("Categories header = %q (frozen %v), want %q", got.Header, got.Frozen, wantHeader)
	}
	var names []string
	for _, row := range homeBuild.Ledger.Tab(ledger.Categories).Rows {
		names = append(names, row[0])
		if row[1] == "" || row[2] == "" || row[3] != "0" || row[4] != "all" {
			t.Errorf("Category %q = %q, want an emoji, a colour, Budget 0, visible to all", row[0], row)
		}
	}
	if !reflect.DeepEqual(names, wholeCategories) {
		t.Errorf("Categories = %q\nwant         %q", names, wholeCategories)
	}
	wantTabs := map[string]any{"Expenses": map[string]any{"created": true}, "Categories": map[string]any{"created": true}}
	if !reflect.DeepEqual(report["tabs"], wantTabs) {
		t.Errorf("tabs = %v, want %v", report["tabs"], wantTabs)
	}
	if want := map[string]any{"Expenses": 0.0, "Categories": 14.0}; !reflect.DeepEqual(report["seeded"], want) {
		t.Errorf("seeded = %v, want %v", report["seeded"], want)
	}
	h.assertUntouched(t, "Family", householdFolder, family)
	h.assertUntouched(t, "Shop", shopFolder, shop)
}

func TestAMonthlyBookIsBootstrappedWithFamilysCategoriesAndRecurringRules(t *testing.T) {
	h := newHousehold(t)
	family, homeBuild := h.snapshot(householdFolder), h.snapshot(homeBuildFolder)

	status, report := h.bootstrapBook(t, shopFolder)

	if status != http.StatusOK {
		t.Fatalf("status = %d %v, want 200", status, report)
	}
	shop := h.books.Book(shopFolder)
	if shop.Store.Find(shopFolder, "Receipts") == nil {
		t.Errorf("no Receipts folder made in Shop's folder: %+v", shop.Store.Folders)
	}
	want := map[ledger.Tab]bool{ledger.Expenses: true, ledger.Categories: true, ledger.RecurringRules: true}
	if got := tabNames(shop.Ledger.Dump()); !reflect.DeepEqual(got, want) {
		t.Errorf("tabs = %v, want Expenses, Categories and Recurring_Rules only", got)
	}
	for _, tab := range []ledger.Tab{ledger.Expenses, ledger.Categories, ledger.RecurringRules} {
		if got := shop.Ledger.Tab(tab).Header; !reflect.DeepEqual(got, ledger.Columns[tab]) {
			t.Errorf("%s header = %q, want Family's %q", tab, got, ledger.Columns[tab])
		}
	}
	var names []string
	for _, row := range shop.Ledger.Tab(ledger.Categories).Rows {
		names = append(names, row[0])
	}
	wantNames := []string{
		"Groceries & Vegetables", "Medical & Pharmacy", "Utilities & Bills", "School & Kids",
		"Household & Help", "Dining & Outings", "Petrol & Transport", "Other",
	}
	if !reflect.DeepEqual(names, wantNames) {
		t.Errorf("Categories = %q, want Family's defaults %q", names, wantNames)
	}
	if want := map[string]any{"Expenses": 0.0, "Categories": 8.0, "Recurring_Rules": 0.0}; !reflect.DeepEqual(report["seeded"], want) {
		t.Errorf("seeded = %v, want %v", report["seeded"], want)
	}
	h.assertUntouched(t, "Family", householdFolder, family)
	h.assertUntouched(t, "Home Build", homeBuildFolder, homeBuild)
}

func TestASecondBootstrapOfABookChangesNothing(t *testing.T) {
	for _, folder := range []string{homeBuildFolder, shopFolder} {
		t.Run(folder, func(t *testing.T) {
			h := newHousehold(t)
			h.bootstrapBook(t, folder)
			before := h.snapshot(folder)

			status, report := h.bootstrapBook(t, folder)

			if status != http.StatusOK {
				t.Fatalf("status = %d %v, want 200", status, report)
			}
			h.assertUntouched(t, folder, folder, before)
			if created(t, report, "receiptsFolder") || created(t, report, "ledger") {
				t.Errorf("second run reports creations: %v", report)
			}
			for tab, n := range report["seeded"].(map[string]any) {
				if n != 0.0 {
					t.Errorf("second run seeded %v rows into %s", n, tab)
				}
			}
			if got := list(t, report, "headerMismatches"); len(got) != 0 {
				t.Errorf("second run finds its own headers wrong: %v", got)
			}
		})
	}
}

func TestAWholeBooksCategoriesInUseAreNeverSeeded(t *testing.T) {
	h := newHousehold(t)
	homeBuild := h.books.Book(homeBuildFolder).Ledger
	homeBuild.Seed(ledger.Expenses)
	homeBuild.Seed(ledger.Categories, []string{"Steel", "🔩", "#4A3728", "900000", "admin"})
	homeBuild.Tab(ledger.Categories).Header = []string{"Category_Name", "Icon_Emoji", "Color_Hex", "Budget_Limit", "Visible_To_Roles"}
	before := h.snapshot(homeBuildFolder)

	status, report := h.bootstrapBook(t, homeBuildFolder)

	if status != http.StatusOK {
		t.Fatalf("status = %d %v, want 200", status, report)
	}
	if h.books.Book(homeBuildFolder).Ledger.Writes != before.writes {
		t.Errorf("Bootstrap wrote to a Ledger it had nothing to add to")
	}
	if !reflect.DeepEqual(h.books.Book(homeBuildFolder).Ledger.Dump(), before.dump) {
		t.Errorf("Bootstrap changed Home Build's Ledger: %v", h.books.Book(homeBuildFolder).Ledger.Dump())
	}
}

// A Book's kind is fixed by its first Bootstrap (spec): a Ledger whose
// Categories Budget column is headed as the other kind's was set up as the
// other kind, so Bootstrap refuses with BOOK_KIND_MISMATCH and writes
// nothing, not even a tab the row's kind would add.
func TestBootstrappingABookWhoseLedgerWasSetUpAsTheOtherKindChangesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		folder, book, header string
	}{
		"a Whole Book set up as Monthly": {homeBuildFolder, "Home Build", "Monthly_Budget_Limit"},
		// Shop's row says Monthly, which would add Recurring_Rules.
		"a Monthly Book set up as Whole": {shopFolder, "Shop", " budget_limit "},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHousehold(t)
			book := h.books.Book(c.folder)
			book.Store.EnsureFolder(t.Context(), c.folder, "Receipts")
			book.Ledger.Seed(ledger.Expenses)
			book.Ledger.Seed(ledger.Categories, []string{"Steel", "🔩", "#4A3728", "900000", "admin"})
			book.Ledger.Tab(ledger.Categories).Header[3] = c.header
			before, family := h.snapshot(c.folder), h.snapshot(householdFolder)

			status, body := h.bootstrapBook(t, c.folder)

			if status != http.StatusConflict || body["code"] != "BOOK_KIND_MISMATCH" {
				t.Fatalf("answer = %d %v, want 409 BOOK_KIND_MISMATCH", status, body)
			}
			if message, _ := body["message"].(string); !strings.Contains(message, c.book) {
				t.Errorf("message = %q, want it to name %q", message, c.book)
			}
			h.assertUntouched(t, c.book, c.folder, before)
			h.assertUntouched(t, "Family", householdFolder, family)
		})
	}
}

// Family has no kind to mismatch: its Budget column headed as a Whole
// Book's is reported for the Admin to fix, as any odd header always was.
func TestFamilysBootstrapNeverChecksAKind(t *testing.T) {
	h := newHousehold(t)
	h.books.Family().Ledger.Tab(ledger.Categories).Header[3] = "Budget_Limit"

	status, body := call(t, h.srv, http.MethodPost, pairedCookie(t))

	if status != http.StatusOK {
		t.Fatalf("Family's Bootstrap = %d %v, want 200", status, body)
	}
	if mismatches := list(t, body, "headerMismatches"); len(mismatches) != 1 || mismatches[0].(map[string]any)["tab"] != "Categories" {
		t.Errorf("headerMismatches = %v, want the Categories tab reported", mismatches)
	}
}

func TestBootstrapNamingNoBookIsFamilysAndOnlyFamilys(t *testing.T) {
	h := newHousehold(t)
	homeBuild, shop := h.snapshot(homeBuildFolder), h.snapshot(shopFolder)

	status, _ := call(t, h.srv, http.MethodPost, pairedCookie(t))

	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	h.assertUntouched(t, "Home Build", homeBuildFolder, homeBuild)
	h.assertUntouched(t, "Shop", shopFolder, shop)
	if h.books.Book(homeBuildFolder).Ledger.Exists || h.books.Book(shopFolder).Ledger.Exists {
		t.Error("a Family Bootstrap made another Book's Ledger")
	}
}

func TestBootstrapOfAFolderThatIsNotABookTouchesNothing(t *testing.T) {
	for name, folder := range map[string]string{"not in the list": "stranger-folder", "the Family folder": householdFolder} {
		t.Run(name, func(t *testing.T) {
			h := newHousehold(t)
			family, stranger := h.snapshot(householdFolder), h.snapshot(folder)

			status, body := h.bootstrapBook(t, folder)

			if status != http.StatusNotFound || body["code"] != "UNKNOWN_BOOK" {
				t.Errorf("answer = %d %v, want 404 UNKNOWN_BOOK", status, body)
			}
			h.assertUntouched(t, "Family", householdFolder, family)
			h.assertUntouched(t, "the folder", folder, stranger)
		})
	}
}
