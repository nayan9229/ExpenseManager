// Package googleconsent is the Google consent seam: everything about asking
// Google for a new grant during a Reconnect (GLOSSARY: Google Connection,
// Reconnect; docs/adr/0004). It builds the address of Google's consent
// screen, exchanges the code Google sends back, names the Google account
// that granted access, and answers whether that account owns the
// Household's Drive folder.
//
// Google is the production adapter; Fake is the one handler tests inject.
// Nothing here saves a Google Connection: that is the `google-connection`
// function's decision, taken only after the ownership answer.
package googleconsent

import (
	"context"
	"errors"
)

// Consent is what the `google-connection` function talks to.
type Consent interface {
	// Address returns the address of Google's consent screen for one
	// Reconnect. Google sends the browser back to returnAddress carrying
	// state unchanged, plus either a `code` or an `error`.
	Address(returnAddress, state string) string

	// Exchange trades the code Google sent back to returnAddress for a
	// Grant, and asks Google, as the account that granted it, who that
	// account is and whether it owns folderID.
	//
	// An error means there is nothing to save: Google refused the code,
	// gave no refresh token (ErrNoRefreshToken), gave less than was asked
	// for (ErrPartialGrant), or did not answer one of the two questions. A
	// Grant with OwnsFolder false is not an error; it is the answer "wrong
	// account". No error carries the code, a token or the client secret.
	Exchange(ctx context.Context, returnAddress, code, folderID string) (Grant, error)

	// ConnectedAs names the Google account the Household is connected as
	// today, with one cheap identity call made with the resolved Google
	// Connection. A dead Google Connection is an error that
	// errors.Is(err, googleclient.ErrDisconnected) recognises; any other
	// error means Google could not be asked, not that it is dead.
	ConnectedAs(ctx context.Context) (email string, err error)
}

var _ Consent = (*Google)(nil)

// Grant is what Google gave in exchange for a code, and what the server
// found out about the Google account that gave it.
type Grant struct {
	// RefreshToken is the new Google Connection's secret. Never log it or
	// put it in an error or an answer.
	RefreshToken string
	// Email names the Google account that granted access.
	Email string
	// OwnsFolder is true only when that account owns the folder asked about
	// and the folder sits in its My Drive. An editor of the folder, a folder
	// inside a Shared Drive (which has no owner) and a folder the account
	// cannot see are all false. The zero value refuses.
	OwnsFolder bool
}

var (
	// ErrNoRefreshToken means Google exchanged the code but issued no
	// refresh token, so there is no lasting Google Connection to save.
	ErrNoRefreshToken = errors.New("googleconsent: Google issued no refresh token")
	// ErrPartialGrant means the Google account granted only some of the
	// scopes a Google Connection needs (Google's consent screen lets one be
	// unticked). Saving it would break the Ledger or the Receipt Store.
	ErrPartialGrant = errors.New("googleconsent: Google granted only part of the access asked for")
)
