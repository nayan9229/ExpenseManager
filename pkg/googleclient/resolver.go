package googleclient

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

// ErrDisconnected means the Google Connection is dead: Google's token
// endpoint rejected every candidate the resolver had with `invalid_grant`,
// so only a Reconnect (or a new GOOGLE_REFRESH_TOKEN) brings the Household
// back. Recognise it with errors.Is; it survives the wrapping the Drive and
// Sheets libraries, the Ledger and the Receipt Store add. A network failure,
// a quota error or a 5xx from Google is never this error.
var ErrDisconnected = errors.New("googleclient: the Google Connection is disconnected")

// Resolver is the connection resolver: it decides which Google Connection
// the Google client acts with and turns it into access tokens. It is the
// oauth2.TokenSource behind every Drive and Sheets request, so nothing above
// this package handles a refresh token.
//
// Today it answers with GOOGLE_REFRESH_TOKEN only; the Connection Store it
// is given is not consulted yet.
type Resolver struct {
	cfg Config
	// store is the deployment's Connection Store, nil when it has none.
	store connectionstore.Store
	// tokenURL is Google's token endpoint; tests point it at a stand-in.
	tokenURL string
}

// NewResolver returns the resolver for a deployment configured by cfg whose
// Connection Store is store (nil for none). It is cheap enough to build for
// every request: the access tokens it mints are kept per function instance.
func NewResolver(cfg Config, store connectionstore.Store) *Resolver {
	return &Resolver{cfg: cfg, store: store, tokenURL: google.Endpoint.TokenURL}
}

// Token implements oauth2.TokenSource.
func (r *Resolver) Token() (*oauth2.Token, error) {
	token, err := r.refreshing(r.cfg.RefreshToken).Token()
	if rejected(err) {
		// The environment variable is the only candidate, so its rejection
		// is the whole Google Connection's.
		return nil, fmt.Errorf("%w: %w", ErrDisconnected, err)
	}
	return token, err
}

// rejected reports whether err is Google's token endpoint refusing a refresh
// token with `invalid_grant` (expired, revoked, or the account's password
// changed). Nothing else counts: retrying with another Google Connection
// would not help a network failure or a 5xx.
func rejected(err error) bool {
	var refusal *oauth2.RetrieveError
	return errors.As(err, &refusal) && refusal.ErrorCode == "invalid_grant"
}

// tokenSources caches one refreshing token source per refresh token, so a
// warm function reuses its access token instead of refreshing on every call.
var tokenSources struct {
	sync.Mutex
	byToken map[string]oauth2.TokenSource
}

// refreshing returns the instance's token source for refreshToken.
func (r *Resolver) refreshing(refreshToken string) oauth2.TokenSource {
	tokenSources.Lock()
	defer tokenSources.Unlock()
	key := r.tokenURL + "\x00" + r.cfg.ClientID + "\x00" + refreshToken
	if ts, ok := tokenSources.byToken[key]; ok {
		return ts
	}
	if tokenSources.byToken == nil {
		tokenSources.byToken = map[string]oauth2.TokenSource{}
	}
	oc := &oauth2.Config{
		ClientID:     r.cfg.ClientID,
		ClientSecret: r.cfg.ClientSecret,
		Endpoint:     oauth2.Endpoint{TokenURL: r.tokenURL, AuthStyle: oauth2.AuthStyleInParams},
		Scopes:       scopes,
	}
	// Background context: the cached source outlives any one request.
	ts := oc.TokenSource(context.Background(), &oauth2.Token{RefreshToken: refreshToken})
	tokenSources.byToken[key] = ts
	return ts
}
