// Package connectionstore is the Connection Store seam: where the one stored
// Google Connection is saved by a Reconnect and loaded by every function
// (GLOSSARY: Google Connection, Reconnect; docs/adr/0004). It holds nothing
// else: Household data stays in the Ledger and the Receipt Store.
//
// Memory is the adapter tests inject. FromEnv chooses the adapter a
// deployment uses.
package connectionstore

import (
	"context"
	"time"
)

// Store is what the connection resolver and the `google-connection` function
// talk to.
type Store interface {
	// Load returns the stored Google Connection. found is false, with a nil
	// error, when nothing has been stored: that is the normal answer on a
	// Household that has never Reconnected, not a failure. An error means
	// the store could not be read. An adapter may answer from a cache that
	// lags a Save made elsewhere.
	Load(ctx context.Context) (conn Connection, found bool, err error)

	// LoadFresh is Load bypassing any cache, so it sees a Save another
	// function instance has just made. The resolver asks for it when Google
	// rejects the Google Connection it was holding.
	LoadFresh(ctx context.Context) (conn Connection, found bool, err error)

	// Save replaces the stored Google Connection with conn. When it returns
	// an error the previous one is still in place.
	Save(ctx context.Context, conn Connection) error
}

// Connection is the stored Google Connection. Its JSON form is the one
// object every adapter that writes bytes stores, so Production, Preview and
// a local file all read each other's.
type Connection struct {
	// RefreshToken is the secret Google exchanges for access tokens. Never
	// log it or put it in an error.
	RefreshToken string `json:"refreshToken"`
	// Email names the Google account that granted it.
	Email string `json:"email"`
	// ReconnectedAt is when the Reconnect that stored it happened (RFC 3339).
	ReconnectedAt time.Time `json:"reconnectedAt"`
}
