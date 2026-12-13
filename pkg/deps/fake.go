package deps

import (
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/api/googleapi"

	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

// Fake is the Household's Books in memory, for handler tests: a fake Ledger
// and a fake Receipt Store per Drive folder. A test sets up and asserts on
// the fakes it gets from Family and Book, and wires Books into the function
// under test.
type Fake struct {
	mu             sync.Mutex
	familyFolderID string
	books          map[string]FakeBook
	// folders is what Google answers when asked about a folder itself
	// (Books' folder check); a folder not in it can be reached.
	folders map[string]error
	// listed is this Household's kept list of Books: its own, so nothing a
	// test reads reaches another test.
	listed *bookList
	// now is the Household's clock, moved by Advance.
	now time.Time
}

// FakeBook is the fakes behind one Book.
type FakeBook struct {
	Ledger *ledger.Fake
	Store  *receiptstore.Fake
}

// NewFake returns a Household whose Family Book lives in familyFolderID.
// Every folder starts as an empty Drive: no Ledger, no Receipts.
func NewFake(familyFolderID string) *Fake {
	return &Fake{
		familyFolderID: familyFolderID,
		books:          map[string]FakeBook{},
		folders:        map[string]error{},
		listed:         &bookList{},
		now:            time.Date(2026, 10, 31, 9, 15, 0, 0, ledger.IST),
	}
}

// Advance moves the Household's clock on by d: the kept list of Books ages
// by it.
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func (f *Fake) clock() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Family returns the fakes behind the Family Book.
func (f *Fake) Family() FakeBook { return f.Book(f.familyFolderID) }

// Book returns the fakes behind the Book in folderID: the same ones on
// every call, made empty the first time the folder is asked for.
func (f *Fake) Book(folderID string) FakeBook {
	f.mu.Lock()
	defer f.mu.Unlock()
	book, ok := f.books[folderID]
	if !ok {
		book = FakeBook{Ledger: ledger.NewFake(), Store: receiptstore.NewFake()}
		f.books[folderID] = book
	}
	return book
}

// FolderAnswers makes Google answer err when asked whether folderID can be
// reached (nil: it can). Only the folder check hears it.
func (f *Fake) FolderAnswers(folderID string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.folders[folderID] = err
}

// CannotReach makes folderID a folder the Google Connection cannot reach,
// as Drive answers for a mistyped ID or another account's folder: every
// call of the Book's Ledger and Receipt Store, and the folder check, fail
// with Drive's 404 about the folder, marked as googleclient does.
func (f *Fake) CannotReach(folderID string) {
	err := NotFoundInDrive(folderID)
	book := f.Book(folderID)
	book.Ledger.Err, book.Store.Err = err, err
	f.FolderAnswers(folderID, err)
}

// NotFoundInDrive is the error a Drive call about folderID reaches a
// handler with when Drive does not show the folder to the Google
// Connection: Google's own words and the folder ID inside, marked by
// googleclient as the folder being out of reach.
func NotFoundInDrive(folderID string) error {
	return googleclient.FolderUnreachable(fmt.Errorf("drive: list %q under %s: %w", ledger.SpreadsheetName, folderID,
		&googleapi.Error{Code: 404, Message: "File not found: " + folderID + ".", Errors: []googleapi.ErrorItem{{Reason: "notFound", Message: "File not found: " + folderID + "."}}}))
}

func (f *Fake) folder(_ context.Context, folderID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.folders[folderID]
}

// Books is the composition point over these fakes.
func (f *Fake) Books() Books {
	return Books{
		FamilyFolderID: f.familyFolderID,
		Open: func(folderID string) Book {
			book := f.Book(folderID)
			return Book{Ledger: book.Ledger, Store: book.Store, FolderID: folderID}
		},
		checkFolder: f.folder,
		listed:      f.listed,
		now:         f.clock,
	}
}
