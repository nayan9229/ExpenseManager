package googleconnection

import (
	"context"
	"net/http"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

// outcome is how a Reconnect ended: the one thing the app is told when
// Google sends the browser back. These five values are the wire contract
// with the app, which shows a sentence of its own for each.
type outcome string

const (
	// reconnected: the new Google Connection is saved.
	reconnected outcome = "reconnected"
	// wrongAccount: the Google account that granted access does not own the
	// Household's folder.
	wrongAccount outcome = "wrong-account"
	// cancelled: the Admin backed out on Google's screen.
	cancelled outcome = "cancelled"
	// expired: the `state` is missing, forged or older than ten minutes;
	// the Admin starts again.
	expired outcome = "expired"
	// failed: anything else. Nothing was saved.
	failed outcome = "failed"
)

// isReturn reports whether r is Google sending the browser back: a GET
// carrying any of the parameters Google's redirect carries. Nothing else is
// let in without a Session, whatever its query says.
func isReturn(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	query := r.URL.Query()
	return query.Has("code") || query.Has("error") || query.Has("state")
}

// serveReturn answers Return: always a redirect to the app's own root carrying
// one outcome marker and nothing else. The address is a constant path plus
// one of five constant words, so nothing Google or the caller sent can steer
// it or leak through it. Why it ended that way is deliberately not said, here
// or in a log: the details would be Google's words about a code and a token.
func serveReturn(build func(*http.Request) (Service, error), w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/?google="+string(finishReconnect(build, r)), http.StatusFound)
}

// finishReconnect does the work of Return (Start began the Reconnect; this
// ends it) and names how it ended. Every way out before the Save leaves the
// stored Google Connection as it was; the previous grant is never revoked at
// Google, so the environment variable fallback keeps working.
func finishReconnect(build func(*http.Request) (Service, error), r *http.Request) outcome {
	query := r.URL.Query()
	secret, err := session.SecretFromEnv()
	if err != nil {
		return failed
	}
	// The signed state is Return's only authentication (the browser Google
	// sends back may not hold the Session cookie), so it is checked before
	// anything Google sent is looked at, let alone exchanged.
	if session.VerifyState(secret, StatePurpose, query.Get("state"), time.Now()) != nil {
		return expired
	}
	// Google reports the Admin pressing cancel as `access_denied`
	// (RFC 6749, section 4.1.2.1). Any other error is not the Admin's doing.
	// An error always wins over a code that came with it.
	if query.Has("error") {
		if query.Get("error") == "access_denied" {
			return cancelled
		}
		return failed
	}
	code := query.Get("code")
	if code == "" {
		return failed
	}
	s, err := build(r)
	if err != nil || !s.canReconnect() {
		return failed
	}
	grant, err := s.Consent.Exchange(r.Context(), returnAddress(r), code, s.FolderID)
	if err != nil {
		return failed
	}
	// The one server-side gate (docs/adr/0004): the granting account must
	// own the Household's folder. Nothing is saved before it.
	if !grant.OwnsFolder {
		return wrongAccount
	}
	if grant.RefreshToken == "" {
		return failed
	}
	granted := connectionstore.Connection{
		RefreshToken:  grant.RefreshToken,
		Email:         grant.Email,
		ReconnectedAt: time.Now().UTC().Truncate(time.Second),
	}
	store := s.Connections.Store
	if err := store.Save(r.Context(), granted); err != nil && !holds(r.Context(), store, granted) {
		return failed
	}
	if s.Reconnected != nil {
		s.Reconnected(granted)
	}
	return reconnected
}

// holds reports whether store holds exactly conn. It is asked once, after a
// Save that reported a failure: a write that timed out may still have been
// stored, and then every device is about to use the new Google Connection,
// so "failed, nothing was changed" would be untrue. A store that cannot be
// read, or that holds anything else, has not stored it.
func holds(ctx context.Context, store connectionstore.Store, conn connectionstore.Connection) bool {
	stored, found, err := store.Load(ctx)
	return err == nil && found &&
		stored.RefreshToken == conn.RefreshToken &&
		stored.Email == conn.Email &&
		stored.ReconnectedAt.Equal(conn.ReconnectedAt)
}
