package deps

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/googleerror"
	"github.com/nayan9229/ExpenseManager/pkg/httpjson"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

// Explain tells a failure of the Book's own Ledger or Receipt Store that
// happened because its Drive folder cannot be reached apart from every
// other failure. It returns a *googleerror.BookUnreachable naming the Book
// when Google said the folder is out of reach, or when the Book's Ledger or
// a Receipt was not found and Google, asked about the folder itself, says it
// cannot be reached (Drive may answer a search in a folder it does not show
// this account with nothing at all, and a file in it as not found). Anything
// else comes back as it was. Every handler passes a Book's Google failures
// through it before mapping them, so a Book that cannot be reached answers
// the same on every path.
//
// A dead Google Connection is never explained away: it stays
// GOOGLE_DISCONNECTED. Family's failures are never explained either, so
// Family answers exactly as it did before Books.
func (b Book) Explain(ctx context.Context, err error) error {
	if err == nil || b.IsFamily() || errors.Is(err, googleclient.ErrDisconnected) {
		return err
	}
	if errors.Is(err, googleclient.ErrFolderUnreachable) {
		return &googleerror.BookUnreachable{Book: b.Name, Err: err}
	}
	if errors.Is(err, ledger.ErrNotFound) || errors.Is(err, receiptstore.ErrNotFound) {
		checked := b.CheckFolder(ctx)
		var unreachable *googleerror.BookUnreachable
		if errors.Is(checked, googleclient.ErrDisconnected) || errors.As(checked, &unreachable) {
			return checked
		}
	}
	return err
}

// CheckFolder asks Google whether the Book's folder can be reached, before
// anything is made in it. nil for Family, which is never asked, and for a
// folder that can be; a *googleerror.BookUnreachable naming the Book for one
// that cannot; any other failure as Google gave it.
func (b Book) CheckFolder(ctx context.Context) error {
	if b.IsFamily() || b.checkFolder == nil {
		return nil
	}
	err := b.checkFolder(ctx)
	if errors.Is(err, googleclient.ErrFolderUnreachable) && !errors.Is(err, googleclient.ErrDisconnected) {
		return &googleerror.BookUnreachable{Book: b.Name, Err: err}
	}
	return err
}

// KindMismatched reports whether snap, read from the Book's own Ledger with
// its Categories tab, shows the Ledger was set up as the other kind of Book
// than its Books row now says: the Budget column is headed as the other
// kind's. Such a Book does not open, so its Budgets are never read with the
// wrong meaning. Family is never checked.
func (b Book) KindMismatched(snap ledger.Snapshot) bool {
	if b.IsFamily() {
		return false
	}
	kind, ok := ledger.KindOfCategories(snap.Headers[ledger.Categories])
	return ok && kind != b.Kind
}

// WriteKindMismatch answers 409 BOOK_KIND_MISMATCH naming the Book.
func (b Book) WriteKindMismatch(w http.ResponseWriter) {
	httpjson.WriteError(w, http.StatusConflict, "BOOK_KIND_MISMATCH",
		fmt.Sprintf("%s cannot open: its kind was changed after setup. Ask the Admin to put the Kind back.", b.Name))
}
