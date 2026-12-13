// Package googleerror is the one place a Drive or Sheets failure becomes a
// response (spec "Reconnect the Google Connection from Admin Mode", "Error
// contract"). Every Google-backed function calls Write once its own answers
// (a missing Ledger, a Receipt that is not in the Receipt Store) are ruled
// out, so a dead Google Connection reads the same from all of them
// (GLOSSARY: Google Connection, Reconnect).
//
// It imports only the Google client's error and the JSON envelope, so any
// handler package can use it.
package googleerror

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/httpjson"
)

// disconnectedMessage is all the app is told about a dead Google Connection.
// It is fixed on purpose: what Google answered names the Household's Drive
// folder and Google's own addresses, and none of that may reach a screen.
//
// A few screens print it as it is (the Offline Queue's last error, a failed
// repair), to any Member and on deployments where Reconnect is not offered,
// so it promises no button and no Admin Mode: it says who to ask.
const disconnectedMessage = "The Google Connection is disconnected. Ask the Admin to Reconnect Google."

// BookUnreachable is a failure in a Book other than Family because the
// Google Connection, which works, cannot reach the Book's Drive folder
// (deps.Book.Explain makes it). Book is the Book's name; Err is what Google
// answered, kept for the server's eyes only. It deliberately unwraps to
// nothing, so no other mapping (a missing Ledger) can take it for its own.
type BookUnreachable struct {
	Book string
	Err  error
}

func (e *BookUnreachable) Error() string { return "book " + e.Book + " unreachable: " + e.Err.Error() }

// unreachableMessage names the Book and says what to check, and nothing
// else: no Google text, folder ID or address.
func unreachableMessage(book string) string {
	return fmt.Sprintf("%s cannot open: the app cannot reach the Book's folder. Ask the Admin to check its folder ID.", book)
}

// Write answers a request whose Drive or Sheets call failed with err.
//
// A dead Google Connection (googleclient.ErrDisconnected) is
// `502 GOOGLE_DISCONNECTED` with a fixed message and nothing from Google in
// it, whatever else failed. A Book whose folder cannot be reached
// (*BookUnreachable) is `502 BOOK_UNREACHABLE` with a message naming the
// Book. Every other failure is `502 GOOGLE_ERROR` with the upstream message
// passed through: this is a family app and the Admin is the one debugging.
//
// Both are 502 on purpose: the Offline Queue treats a 5xx as transient and
// keeps retrying, so waiting Expenses and Receipts Sync by themselves after
// a Reconnect.
func Write(w http.ResponseWriter, err error) {
	if errors.Is(err, googleclient.ErrDisconnected) {
		httpjson.WriteError(w, http.StatusBadGateway, "GOOGLE_DISCONNECTED", disconnectedMessage)
		return
	}
	var unreachable *BookUnreachable
	if errors.As(err, &unreachable) {
		httpjson.WriteError(w, http.StatusBadGateway, "BOOK_UNREACHABLE", unreachableMessage(unreachable.Book))
		return
	}
	httpjson.WriteError(w, http.StatusBadGateway, "GOOGLE_ERROR", err.Error())
}
