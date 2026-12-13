package deps

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/googleerror"
	"github.com/nayan9229/ExpenseManager/pkg/httpjson"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

// Book is what a function works on for one request: one Book's Ledger and
// Receipt Store, and the Drive folder both live in (GLOSSARY: Book).
type Book struct {
	Ledger ledger.Ledger
	Store  receiptstore.Store
	// FolderID is the Book's Drive folder: the Ledger is found in it and
	// the Receipt Store's `Receipts` tree hangs under it.
	FolderID string
	// Name is the Book's name as its Books row gives it; blank for Family,
	// whose name the device knows.
	Name string
	// Kind says what period the Book's Budgets cover. Family is Monthly.
	Kind ledger.BookKind
	// FamilyLedger is the Family Book's Ledger, where the Household's
	// Members and its list of Books live (ADR-0005). For Family it is
	// Ledger itself. Read Members from it, never money.
	FamilyLedger ledger.Ledger
	// FamilyFolderID is the Family Book's Drive folder, which no Books row
	// may name (ledger.ParseBooks).
	FamilyFolderID string
	// checkFolder asks Google whether the Book's folder can be reached;
	// nil means it is never asked (Family, and fakes that say nothing).
	checkFolder func(ctx context.Context) error
}

// IsFamily reports whether the Book is the Family Book: the request named
// no Book.
func (b Book) IsFamily() bool { return b.FolderID == b.FamilyFolderID }

// Layout is the tabs and headers the Book's Ledger has: Family's own, or
// the one its kind gives every other Book.
func (b Book) Layout() ledger.Layout {
	if b.IsFamily() {
		return ledger.FamilyLayout
	}
	return ledger.LayoutOf(b.Kind)
}

// Books is the Household's Books as the functions reach them. Production
// builds it over Google (FromEnv); handler tests build it over fakes (Fake).
type Books struct {
	// FamilyFolderID is the Family Book's Drive folder: the one the
	// deployment's environment names (GOOGLE_DRIVE_FOLDER_ID).
	FamilyFolderID string
	// Open returns the Ledger and Receipt Store of the Book in folderID. It
	// only builds them: it calls nothing, and does not check that the
	// folder is one of the Household's Books. That is For's job, so a
	// function never calls Open itself.
	Open func(folderID string) Book
	// checkFolder asks Google whether folderID is a folder the Google
	// Connection can reach (googleclient.CheckFolder); nil means every
	// folder can be.
	checkFolder func(ctx context.Context, folderID string) error
	// listed keeps the Household's list of Books for up to listFor; one per
	// function instance in production, one per Fake in tests.
	listed *bookList
	// now is the clock the kept list is aged by; nil means time.Now.
	now func() time.Time
}

// listFor is how long a function instance may answer from the list of Books
// it read last: a row the Admin adds or deletes reaches every request
// within this time (spec "Server").
const listFor = 30 * time.Second

// For is the one composition point: it hands the request the Book it must
// work on. Every function that touches a Ledger or a Receipt Store calls it
// once per request, after the Session and the method, and uses nothing else
// to reach them.
//
// A request with no `book` query parameter is Family's, and costs nothing:
// the Family Ledger is not read. A `book` must be the Drive folder ID of a
// valid row of the Books tab in the Family Ledger; anything else, the
// Family folder's own ID and a skipped row included, is 404 UNKNOWN_BOOK.
// The server never works in a folder a device made up.
//
// ok is false when the request cannot be handed a Book; For has then
// written the answer and the function must return without writing more.
func (b Books) For(w http.ResponseWriter, r *http.Request) (book Book, ok bool) {
	family := b.open(b.FamilyFolderID, "", ledger.KindMonthly, nil)
	q := r.URL.Query()
	if !q.Has("book") {
		return family, true
	}
	listed, err := b.list(r.Context(), family.Ledger)
	if err != nil {
		googleerror.Write(w, err)
		return Book{}, false
	}
	id := q.Get("book")
	for _, row := range listed {
		if row.FolderID == id {
			return b.open(row.FolderID, row.Name, row.Kind, family.Ledger), true
		}
	}
	httpjson.WriteError(w, http.StatusNotFound, "UNKNOWN_BOOK", "This Book is no longer in the list.")
	return Book{}, false
}

// open builds the Book in folderID and tells it who it is. familyLedger nil
// means the Book is Family, whose Family Ledger is its own.
func (b Books) open(folderID, name string, kind ledger.BookKind, familyLedger ledger.Ledger) Book {
	book := b.Open(folderID)
	book.FolderID, book.Name, book.Kind, book.FamilyFolderID = folderID, name, kind, b.FamilyFolderID
	book.FamilyLedger = familyLedger
	if familyLedger == nil {
		book.FamilyLedger = book.Ledger
		return book
	}
	if check := b.checkFolder; check != nil {
		book.checkFolder = func(ctx context.Context) error { return check(ctx, folderID) }
	}
	return book
}

// list returns the valid rows of the Books tab, from the kept list while it
// is younger than listFor, else read again from the Family Ledger. A
// Family Ledger that does not exist lists no Books; a failed read is
// passed on and nothing is kept.
func (b Books) list(ctx context.Context, family ledger.Ledger) ([]ledger.Book, error) {
	now := time.Now
	if b.now != nil {
		now = b.now
	}
	if b.listed != nil {
		if books, ok := b.listed.get(b.FamilyFolderID, now()); ok {
			return books, nil
		}
	}
	snap, err := family.Read(ctx, ledger.Books)
	if errors.Is(err, ledger.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	books, _ := ledger.ParseBooks(snap.Rows[ledger.Books], b.FamilyFolderID)
	if b.listed != nil {
		b.listed.put(b.FamilyFolderID, books, now())
	}
	return books, nil
}

// bookList is the list of Books a function instance read last, and when.
type bookList struct {
	mu       sync.Mutex
	familyID string
	books    []ledger.Book
	readAt   time.Time
}

func (l *bookList) get(familyID string, now time.Time) ([]ledger.Book, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.familyID != familyID || l.readAt.IsZero() || now.Sub(l.readAt) >= listFor || now.Before(l.readAt) {
		return nil, false
	}
	return l.books, true
}

func (l *bookList) put(familyID string, books []ledger.Book, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.familyID, l.books, l.readAt = familyID, books, now
}

// instanceList is the kept list of this function instance: production
// Books share it across requests (FromEnv builds Books per request).
var instanceList = &bookList{}
