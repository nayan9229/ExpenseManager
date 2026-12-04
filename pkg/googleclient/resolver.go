package googleclient

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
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
// The stored Google Connection (the one a Reconnect saved to the Connection
// Store) comes first and GOOGLE_REFRESH_TOKEN second, so the Household works
// while either is alive (docs/adr/0004). See Token for the rules.
type Resolver struct {
	// ctx is the request's context, for Connection Store reads only: it
	// carries the credential the store authenticates with
	// (connectionstore.CredentialFrom), which is valid for this request
	// alone. oauth2.TokenSource has no context parameter, so it is held
	// here. Access tokens are never minted with it; see refreshing.
	ctx context.Context
	cfg Config
	// store is the deployment's Connection Store, nil when it has none.
	store connectionstore.Store
	// tokenURL is Google's token endpoint; tests point it at a stand-in.
	tokenURL string
}

// NewResolver returns the resolver for one request: ctx is that request's
// context, cfg the deployment's configuration and store its Connection Store
// (nil for none). It is built for every request and is cheap: the access
// tokens it mints are kept per function instance.
func NewResolver(ctx context.Context, cfg Config, store connectionstore.Store) *Resolver {
	return &Resolver{ctx: ctx, cfg: cfg, store: store, tokenURL: google.Endpoint.TokenURL}
}

// Token implements oauth2.TokenSource. It offers Google the candidates in
// this order and answers with the first access token Google issues:
//
//  1. The stored Google Connection the instance holds. The first request to
//     reach a function instance loads it; later requests do not read the
//     store.
//  2. If Google rejects that one: the stored Google Connection loaded again,
//     fresh. This is how an instance that was already warm picks up a
//     Reconnect another instance handled. A rejected one is then dropped, so
//     the instance does not ask Google or the store about it on every
//     request.
//  3. GOOGLE_REFRESH_TOKEN.
//  4. If Google rejects that too and the store has not been read during this
//     call: the stored Google Connection loaded fresh. Without this, an
//     instance that found the store empty would never see the first
//     Reconnect.
//
// Only a rejection (`invalid_grant`) moves on to the next candidate; any
// other failure is returned as it is, with no fallback and no further read.
// When Google has rejected every candidate the error is ErrDisconnected.
func (r *Resolver) Token() (*oauth2.Token, error) {
	w := walk{resolver: r}
	stored := r.stored()
	if stored != "" && w.settles(stored) {
		return w.token, w.err
	}
	reread := stored != ""
	if reread {
		fresh := r.read(r.store.LoadFresh)
		if fresh != "" && w.settles(fresh) {
			keep(fresh)
			return w.token, w.err
		}
		keep("")
	}
	if w.settles(r.cfg.RefreshToken) {
		return w.token, w.err
	}
	if !reread && r.store != nil {
		if fresh := r.read(r.store.LoadFresh); fresh != "" && w.settles(fresh) {
			keep(fresh)
			return w.token, w.err
		}
	}
	return nil, fmt.Errorf("%w: %w", ErrDisconnected, w.err)
}

// walk is one Token call on its way through the candidate Google
// Connections.
type walk struct {
	resolver *Resolver
	// refused are the refresh tokens Google has rejected during this call.
	refused []string
	// token and err are Google's answer to the last one offered.
	token *oauth2.Token
	err   error
}

// settles offers Google refreshToken and reports whether that ends the walk:
// with an access token, or with a failure that is not a rejection. One that
// Google has already rejected during this call is not offered again.
func (w *walk) settles(refreshToken string) bool {
	if slices.Contains(w.refused, refreshToken) {
		return false
	}
	w.token, w.err = w.resolver.refreshing(refreshToken).Token()
	if rejected(w.err) {
		w.refused = append(w.refused, refreshToken)
		return false
	}
	return true
}

// held is the stored Google Connection as this function instance knows it.
// A resolver is built for every request, so what must be read only once per
// instance is kept here, as the access tokens are (tokenSources).
var held struct {
	sync.Mutex
	// loaded says the Connection Store has been read.
	loaded bool
	// refreshToken is the stored Google Connection's, "" when the instance
	// holds none: nothing was stored, the store could not be read, or Google
	// rejected the one it held.
	refreshToken string
}

// stored returns the refresh token of the stored Google Connection the
// instance holds, "" for none. The first request to reach the instance
// reads the Connection Store; later ones are answered from memory.
func (r *Resolver) stored() string {
	if r.store == nil {
		return ""
	}
	held.Lock()
	defer held.Unlock()
	if !held.loaded {
		held.refreshToken, held.loaded = r.read(r.store.Load), true
	}
	return held.refreshToken
}

// keep makes refreshToken the stored Google Connection the instance holds;
// "" makes it hold none.
func keep(refreshToken string) {
	held.Lock()
	defer held.Unlock()
	held.refreshToken = refreshToken
}

// read asks the Connection Store, through its Load or LoadFresh, for the
// refresh token of the stored Google Connection; "" when there is none. It
// reads with the request's context, which carries the store's credential. A
// store that cannot be read is logged and answers as an empty one would: a
// storage outage or an exceeded quota never fails a request by itself.
func (r *Resolver) read(load func(context.Context) (connectionstore.Connection, bool, error)) string {
	conn, found, err := load(r.ctx)
	if err != nil {
		// The store's own error and nothing else: no refresh token and no
		// credential may reach a log.
		log.Printf("googleclient: the Connection Store could not be read, continuing without it: %v", err)
		return ""
	}
	if !found {
		return ""
	}
	return conn.RefreshToken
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
	// Background context, never r.ctx: the cached source outlives any one
	// request.
	ts := oc.TokenSource(context.Background(), &oauth2.Token{RefreshToken: refreshToken})
	tokenSources.byToken[key] = ts
	return ts
}
