package deps

import (
	"sync"
	"time"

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

// Books is the composition point over these fakes.
func (f *Fake) Books() Books {
	return Books{
		FamilyFolderID: f.familyFolderID,
		Open: func(folderID string) Book {
			book := f.Book(folderID)
			return Book{Ledger: book.Ledger, Store: book.Store, FolderID: folderID}
		},
		listed: f.listed,
		now:    f.clock,
	}
}
