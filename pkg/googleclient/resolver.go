package googleclient

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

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
	// carries the function's identity, which the store authenticates
	// (connectionstore.IdentityFrom) and which is valid for this request
	// alone. oauth2.TokenSource has no context parameter, so it is held
	// here. Access tokens are never minted with it; see refreshing.
	ctx context.Context
	cfg Config
	// store is the deployment's Connection Store, nil when it has none.
	store connectionstore.Store
	// tokenURL is Google's token endpoint; tests point it at a stand-in.
	tokenURL string
	// now is the clock; tests move it by hand.
	now func() time.Time
}

// NewResolver returns the resolver for one request: ctx is that request's
// context, cfg the deployment's configuration and store its Connection Store
// (nil for none). It is built for every request and is cheap: the access
// tokens it mints are kept per function instance.
func NewResolver(ctx context.Context, cfg Config, store connectionstore.Store) *Resolver {
	return &Resolver{ctx: ctx, cfg: cfg, store: store, tokenURL: google.Endpoint.TokenURL, now: time.Now}
}

// Token implements oauth2.TokenSource. It offers Google the candidates in
// this order and answers with the first access token Google issues:
//
//  1. The stored Google Connection the instance holds. The first request to
//     reach a function instance reads the Connection Store; later requests
//     are answered from memory.
//  2. If Google rejects that one: the stored Google Connection read again.
//     This is how an instance that was already warm picks up a Reconnect
//     another instance handled. A rejected one is dropped, so the instance
//     does not ask Google about it on every request.
//  3. GOOGLE_REFRESH_TOKEN.
//  4. If Google rejects that too: the stored Google Connection read again.
//     Without this, an instance that found the store empty would never see
//     the first Reconnect.
//
// Every read of the store spends one of its plan's monthly operations, and
// a store that runs out is locked for 30 days, which would also stop a
// Reconnect from being saved. So the reads in 2 and 4 are rationed: one
// call never reads the store twice, and an instance never reads it within
// storeReadInterval of its last read, however many requests arrive. A
// healthy instance reads it once, on its first request.
//
// Only a rejection (`invalid_grant`) moves on to the next candidate; any
// other failure is returned as it is, with no fallback and no further read.
// When Google has rejected every candidate the error is ErrDisconnected.
func (r *Resolver) Token() (*oauth2.Token, error) {
	res := resolution{resolver: r}
	if stored := res.stored(); stored != "" {
		if res.settledBy(stored) {
			return res.token, res.err
		}
		if newer := res.storedNow(); newer != "" && res.settledBy(newer) {
			return res.token, res.err
		}
	}
	if res.settledBy(r.cfg.RefreshToken) {
		return res.token, res.err
	}
	if newer := res.storedNow(); newer != "" && res.settledBy(newer) {
		return res.token, res.err
	}
	return nil, fmt.Errorf("%w: %w", ErrDisconnected, res.err)
}

// storeReadInterval is the least time between two reads of the Connection
// Store by one function instance. It bounds what a dead Google Connection
// costs (every request then fails, and phones keep retrying) and is how
// long a warm instance can take to notice a Reconnect made elsewhere.
const storeReadInterval = 10 * time.Second

// resolution is one Token call working through the candidate Google
// Connections.
type resolution struct {
	resolver *Resolver
	// refused are the refresh tokens Google has rejected during this call.
	refused []string
	// readStore says this call has read the Connection Store.
	readStore bool
	// token and err are Google's answer to the last one offered.
	token *oauth2.Token
	err   error
}

// settledBy offers Google refreshToken and reports whether its answer settles
// the call: an access token, or a failure that is not a rejection. One that
// Google has already rejected during this call is not offered again, and the
// instance stops holding one Google rejects.
func (res *resolution) settledBy(refreshToken string) bool {
	if slices.Contains(res.refused, refreshToken) {
		return false
	}
	res.token, res.err = res.resolver.refreshing(refreshToken).Token()
	if rejected(res.err) {
		res.refused = append(res.refused, refreshToken)
		drop(refreshToken)
		return false
	}
	return true
}

// storedConnection is the stored Google Connection as this function instance
// knows it: its own copy of what the Connection Store held when it last
// read it. A resolver is built for every request, so what must outlive one is
// kept here, as the access tokens are (tokenSources).
var storedConnection struct {
	sync.Mutex
	// loaded says the Connection Store has been read, and readAt when it
	// last was.
	loaded bool
	readAt time.Time
	// refreshToken is the stored Google Connection's, "" when the instance
	// holds none: nothing was stored, the store could not be read, or Google
	// rejected the one it storedConnection.
	refreshToken string
}

// stored returns the refresh token of the stored Google Connection the
// instance holds, "" for none. The first request to reach the instance
// reads the Connection Store; later ones are answered from memory.
func (res *resolution) stored() string {
	if res.resolver.store == nil {
		return ""
	}
	storedConnection.Lock()
	defer storedConnection.Unlock()
	if !storedConnection.loaded {
		res.read()
	}
	return storedConnection.refreshToken
}

// storedNow returns the refresh token of the stored Google Connection after
// Google has rejected what the instance had, "" when there is none left to
// offer. The Connection Store is read again for it, unless this call has
// read it already or the instance has within storeReadInterval; then the
// answer is whatever the instance holds, which another request may have
// just read.
func (res *resolution) storedNow() string {
	r := res.resolver
	if r.store == nil {
		return ""
	}
	storedConnection.Lock()
	defer storedConnection.Unlock()
	if !res.readStore && r.now().Sub(storedConnection.readAt) >= storeReadInterval {
		res.read()
	}
	if slices.Contains(res.refused, storedConnection.refreshToken) {
		// The store still holds the one Google has just rejected.
		storedConnection.refreshToken = ""
	}
	return storedConnection.refreshToken
}

// read reads the Connection Store into storedConnection, whose lock the
// caller holds: the instance then holds the stored Google Connection's
// refresh token, or none. It reads with the request's context, which carries
// the function's identity. A store that cannot be read is logged and counts
// as an empty one: a storage outage or an exceeded quota never fails a
// request by itself.
func (res *resolution) read() {
	r := res.resolver
	res.readStore = true
	storedConnection.loaded, storedConnection.readAt, storedConnection.refreshToken = true, r.now(), ""
	conn, found, err := r.store.Load(r.ctx)
	if err != nil {
		// The store's own error and nothing else: no refresh token and no
		// identity may reach a log.
		log.Printf("googleclient: the Connection Store could not be read, continuing without it: %v", err)
		return
	}
	if found {
		storedConnection.refreshToken = conn.RefreshToken
	}
}

// Reconnected tells the function instance that a Reconnect it has just
// handled saved conn to the Connection Store. The instance holds conn from
// then on, as if it had read the store that moment, so the Admin's next
// request to it is answered as the account just connected. Without this it
// would go on using what it held until Google rejected that, which after a
// Reconnect on a healthy Household is never.
//
// Other function instances are out of reach from here by design: they pick
// the Reconnect up by the rules of Token.
func (r *Resolver) Reconnected(conn connectionstore.Connection) {
	storedConnection.Lock()
	defer storedConnection.Unlock()
	storedConnection.loaded, storedConnection.readAt, storedConnection.refreshToken = true, r.now(), conn.RefreshToken
}

// ColdStart makes the next request the first this function instance has
// seen: it forgets the stored Google Connection the instance holds and its
// access tokens. Nothing in production calls it. It is for tests that drive
// the production wiring from another package, where one test would
// otherwise inherit the instance the last one left behind.
func ColdStart() {
	storedConnection.Lock()
	storedConnection.loaded, storedConnection.readAt, storedConnection.refreshToken = false, time.Time{}, ""
	storedConnection.Unlock()
	tokenSources.Lock()
	tokenSources.byToken = nil
	tokenSources.Unlock()
}

// drop makes the instance stop holding refreshToken as its stored Google
// Connection, if that is the one it holds.
func drop(refreshToken string) {
	storedConnection.Lock()
	defer storedConnection.Unlock()
	if storedConnection.refreshToken == refreshToken {
		storedConnection.refreshToken = ""
	}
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
	byToken map[string]*accessTokens
}

// accessTokens are the instance's access tokens for one refresh token: the
// one it holds is reused until it is about to expire, then Google is asked
// for the next.
type accessTokens struct {
	source oauth2.TokenSource
	// latest is the access token source issued last; tokenSources' lock
	// guards it.
	latest string
}

// Token implements oauth2.TokenSource.
func (a *accessTokens) Token() (*oauth2.Token, error) {
	token, err := a.source.Token()
	if err == nil {
		tokenSources.Lock()
		a.latest = token.AccessToken
		tokenSources.Unlock()
	}
	return token, err
}

// discard makes the instance let go of accessToken, which Google's APIs
// have refused: whichever Google Connection it was issued for asks Google
// for a new one next time.
func discard(accessToken string) {
	tokenSources.Lock()
	defer tokenSources.Unlock()
	for key, tokens := range tokenSources.byToken {
		if tokens.latest == accessToken {
			delete(tokenSources.byToken, key)
		}
	}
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
		tokenSources.byToken = map[string]*accessTokens{}
	}
	oc := &oauth2.Config{
		ClientID:     r.cfg.ClientID,
		ClientSecret: r.cfg.ClientSecret,
		Endpoint:     oauth2.Endpoint{TokenURL: r.tokenURL, AuthStyle: oauth2.AuthStyleInParams},
		Scopes:       scopes,
	}
	// Background context, never r.ctx: the cached source outlives any one
	// request.
	ts := &accessTokens{source: oc.TokenSource(context.Background(), &oauth2.Token{RefreshToken: refreshToken})}
	tokenSources.byToken[key] = ts
	return ts
}
