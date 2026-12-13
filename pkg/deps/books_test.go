package deps_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

const (
	familyFolder    = "family-folder"
	homeBuildFolder = "home-build-folder"
)

// The Household here keeps two Books, each with its own fakes, so a request
// handed the wrong one is caught.
func TestARequestIsHandedTheFamilyBook(t *testing.T) {
	fake := deps.NewFake(familyFolder)
	family, homeBuild := fake.Family(), fake.Book(homeBuildFolder)
	rec := httptest.NewRecorder()

	book, ok := fake.Books().For(rec, httptest.NewRequest(http.MethodGet, "/api/expenses", nil))

	if !ok {
		t.Fatalf("For refused the request: %d %s", rec.Code, rec.Body)
	}
	if book.FolderID != familyFolder {
		t.Errorf("FolderID = %q, want the Family folder %q", book.FolderID, familyFolder)
	}
	if book.Ledger != ledger.Ledger(family.Ledger) || book.Store != receiptstore.Store(family.Store) {
		t.Error("the request was not handed Family's own Ledger and Receipt Store")
	}
	if book.Ledger == ledger.Ledger(homeBuild.Ledger) || book.Store == receiptstore.Store(homeBuild.Store) {
		t.Error("the request was handed another Book's Ledger or Receipt Store")
	}
	if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
		t.Errorf("For wrote an answer (%v %s) for a request it handed a Book", rec.Header(), rec.Body)
	}
}

// Every folder is its own Book: the same fakes each time it is asked for,
// and never another folder's.
func TestTheFakeKeepsALedgerAndAReceiptStorePerFolder(t *testing.T) {
	fake := deps.NewFake(familyFolder)

	family, homeBuild := fake.Books().Open(familyFolder), fake.Books().Open(homeBuildFolder)

	if family.FolderID != familyFolder || homeBuild.FolderID != homeBuildFolder {
		t.Errorf("folders = %q and %q, want each Book in the folder it was opened by", family.FolderID, homeBuild.FolderID)
	}
	if family.Ledger != ledger.Ledger(fake.Family().Ledger) || family.Store != receiptstore.Store(fake.Family().Store) {
		t.Error("Family opened with fakes other than the ones the test holds")
	}
	if homeBuild.Ledger != ledger.Ledger(fake.Book(homeBuildFolder).Ledger) || homeBuild.Store != receiptstore.Store(fake.Book(homeBuildFolder).Store) {
		t.Error("the second Book opened with fakes other than the ones the test holds")
	}
	if family.Ledger == homeBuild.Ledger || family.Store == homeBuild.Store {
		t.Error("two folders share a Ledger or a Receipt Store")
	}
}

// households keeps Family in familyFolder and lists Home Build (a Whole
// Book) and Shop (a Monthly Book) in Family's Books tab, with one skipped row.
func household(t *testing.T) *deps.Fake {
	t.Helper()
	fake := deps.NewFake(familyFolder)
	fake.Family().Ledger.Seed(ledger.Books,
		[]string{"Home Build", "whole", homeBuildFolder, "mocha", "admin, parent"},
		[]string{"Shop", "monthly", shopFolder, "", ""},
		[]string{"No kind", "", skippedFolder, "", ""},
	)
	return fake
}

const (
	shopFolder    = "shop-folder"
	skippedFolder = "skipped-folder"
)

func request(book string) *http.Request {
	return httptest.NewRequest(http.MethodGet, "/api/expenses?book="+book, nil)
}

func TestARequestNamingABookIsHandedThatBookAndTheFamilyLedger(t *testing.T) {
	fake := household(t)
	homeBuild := fake.Book(homeBuildFolder)
	rec := httptest.NewRecorder()

	book, ok := fake.Books().For(rec, request(homeBuildFolder))

	if !ok {
		t.Fatalf("For refused the request: %d %s", rec.Code, rec.Body)
	}
	if book.FolderID != homeBuildFolder || book.Name != "Home Build" || book.Kind != ledger.KindWhole {
		t.Errorf("book = %q %q %q, want Home Build, a Whole Book in its folder", book.FolderID, book.Name, book.Kind)
	}
	if book.Ledger != ledger.Ledger(homeBuild.Ledger) || book.Store != receiptstore.Store(homeBuild.Store) {
		t.Error("the request was not handed Home Build's own Ledger and Receipt Store")
	}
	if book.FamilyLedger != ledger.Ledger(fake.Family().Ledger) || book.FamilyFolderID != familyFolder {
		t.Error("the request was not told where the Family Ledger is, for its Members")
	}
	if book.IsFamily() {
		t.Error("Home Build says it is the Family Book")
	}
	if rec.Body.Len() != 0 {
		t.Errorf("For wrote an answer (%s) for a request it handed a Book", rec.Body)
	}
	if fake.Family().Ledger.Writes != 0 {
		t.Errorf("resolving a Book wrote %d times to the Family Ledger", fake.Family().Ledger.Writes)
	}
}

func TestAMonthlyBookIsHandedAsMonthly(t *testing.T) {
	fake := household(t)

	book, ok := fake.Books().For(httptest.NewRecorder(), request(shopFolder))

	if !ok || book.Kind != ledger.KindMonthly || book.Ledger != ledger.Ledger(fake.Book(shopFolder).Ledger) {
		t.Errorf("Shop = %+v (ok %v), want the Monthly Book in its own folder", book, ok)
	}
}

// Family is never read to hand Family its Book: a request with no `book`
// costs nothing more than it did before Books.
func TestARequestNamingNoBookIsFamilyWithoutReadingTheBooksTab(t *testing.T) {
	fake := household(t)
	fake.Family().Ledger.Err = errors.New("the Family Ledger was read")
	rec := httptest.NewRecorder()

	book, ok := fake.Books().For(rec, httptest.NewRequest(http.MethodGet, "/api/expenses?from=2026-10-01", nil))

	if !ok {
		t.Fatalf("For refused the request: %d %s", rec.Code, rec.Body)
	}
	if !book.IsFamily() || book.Kind != ledger.KindMonthly || book.Name != "" {
		t.Errorf("book = %+v, want the Family Book, Monthly", book)
	}
	if book.FamilyLedger != ledger.Ledger(fake.Family().Ledger) || book.Ledger != book.FamilyLedger {
		t.Error("Family's Family Ledger is not its own Ledger")
	}
}

func TestABookThatIsNotAValidRowIsUnknown(t *testing.T) {
	for name, folder := range map[string]string{
		"a folder not in the list": "someone-elses-folder",
		"the Family folder":        familyFolder,
		"a skipped row":            skippedFolder,
		"a blank book":             "",
	} {
		t.Run(name, func(t *testing.T) {
			fake := household(t)
			rec := httptest.NewRecorder()

			_, ok := fake.Books().For(rec, request(folder))

			if ok {
				t.Fatal("For handed a Book for a folder that is not one")
			}
			if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"UNKNOWN_BOOK"`) {
				t.Errorf("answer = %d %s, want 404 UNKNOWN_BOOK", rec.Code, rec.Body)
			}
			if got := len(fake.Book(folder).Ledger.Dump()); got != 0 && folder != familyFolder {
				t.Errorf("the unknown folder's Ledger was touched: %d tabs", got)
			}
		})
	}
}

func TestAFamilyLedgerWithNoBooksTabKnowsNoOtherBook(t *testing.T) {
	fake := deps.NewFake(familyFolder)
	fake.Family().Ledger.Seed(ledger.Members, []string{"admin", "Admin", "admin", "UPI", "", ""})
	rec := httptest.NewRecorder()

	_, ok := fake.Books().For(rec, request(homeBuildFolder))

	if ok || rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"UNKNOWN_BOOK"`) {
		t.Errorf("answer = %v %d %s, want 404 UNKNOWN_BOOK", ok, rec.Code, rec.Body)
	}
}

func TestABookIsNotResolvedWhenTheGoogleConnectionIsDead(t *testing.T) {
	fake := household(t)
	fake.Family().Ledger.Err = googleclient.ErrDisconnected
	rec := httptest.NewRecorder()

	_, ok := fake.Books().For(rec, request(homeBuildFolder))

	if ok || rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), `"GOOGLE_DISCONNECTED"`) {
		t.Errorf("answer = %v %d %s, want 502 GOOGLE_DISCONNECTED", ok, rec.Code, rec.Body)
	}
}

// The list of Books may be kept for 30 seconds: a row the Admin adds or
// deletes takes effect within that time, never later.
func TestTheListOfBooksIsKeptForThirtySecondsAtMost(t *testing.T) {
	fake := household(t)
	books := fake.Books()
	if _, ok := books.For(httptest.NewRecorder(), request(homeBuildFolder)); !ok {
		t.Fatal("Home Build was not handed")
	}
	fake.Family().Ledger.Tab(ledger.Books).Rows = [][]string{{"Garden", "monthly", "garden-folder", "", ""}}

	fake.Advance(29 * time.Second)
	if _, ok := books.For(httptest.NewRecorder(), request(homeBuildFolder)); !ok {
		t.Error("the list read 29 seconds ago was not kept")
	}

	fake.Advance(2 * time.Second)
	rec := httptest.NewRecorder()
	if _, ok := books.For(rec, request(homeBuildFolder)); ok || rec.Code != http.StatusNotFound {
		t.Errorf("a deleted row still opens 31 seconds later: %d %s", rec.Code, rec.Body)
	}
	if book, ok := books.For(httptest.NewRecorder(), request("garden-folder")); !ok || book.Name != "Garden" {
		t.Errorf("a new row is not open 31 seconds later: %+v %v", book, ok)
	}
}

// Each Fake is its own function instance: what one test's Household listed
// never reaches another's.
func TestTheKeptListBelongsToOneHousehold(t *testing.T) {
	first := household(t)
	if _, ok := first.Books().For(httptest.NewRecorder(), request(homeBuildFolder)); !ok {
		t.Fatal("Home Build was not handed")
	}
	second := deps.NewFake(familyFolder)

	_, ok := second.Books().For(httptest.NewRecorder(), request(homeBuildFolder))

	if ok {
		t.Error("a Household with no Books row was handed another Household's Book")
	}
}
