package deps

import (
	"net/http"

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
}

// For is the one composition point: it hands the request the Book it must
// work on. Every function that touches a Ledger or a Receipt Store calls it
// once per request, after the Session and the method, and uses nothing else
// to reach them.
//
// ok is false when the request cannot be handed a Book; For has then
// written the answer and the function must return without writing more.
//
// Today every request is handed the Family Book.
func (b Books) For(w http.ResponseWriter, r *http.Request) (book Book, ok bool) {
	return b.Open(b.FamilyFolderID), true
}
