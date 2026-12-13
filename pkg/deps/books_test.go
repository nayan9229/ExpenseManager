package deps_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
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
