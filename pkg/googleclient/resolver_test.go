package googleclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

// fakeGoogle stands in for Google's token endpoint and for the Drive and
// Sheets APIs behind it, on one test server.
type fakeGoogle struct {
	*httptest.Server
	// token answers POST /token; a test swaps it to make Google refuse.
	token http.HandlerFunc

	mu sync.Mutex
	// refreshTokens are the refresh tokens presented to the token endpoint,
	// in order.
	refreshTokens []string
	// bearers are the Authorization headers the APIs received, in order.
	bearers []string
	// dead are the refresh tokens Google rejects with `invalid_grant`.
	dead []string
	// access is the access token Google issues, and issued every one it has.
	access string
	issued []string
	// refusedAccess are the access tokens the APIs answer `401` to.
	refusedAccess []string
	// expiresIn is the lifetime in seconds of the access tokens Google
	// issues. The OAuth client renews one with under ten seconds left, so a
	// test sets 1 to have every request ask Google again.
	expiresIn int
	// clock is the time the function instance reads, which only passes and
	// takes move: no test waits.
	clock time.Time
	// slowness is how much time passes while Google's token endpoint
	// answers one request.
	slowness time.Duration
}

// now is the function instance's clock.
func (g *fakeGoogle) now() time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.clock
}

// passes lets d go by before the next request arrives.
func (g *fakeGoogle) passes(d time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.clock = g.clock.Add(d)
}

// takes makes Google's token endpoint take d to answer each request from
// now on.
func (g *fakeGoogle) takes(d time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.slowness = d
}

// coldStart makes the next request the first a function instance sees: it
// drops what the instance keeps between requests (the stored Google
// Connection it loaded and its access tokens).
func coldStart() {
	held.Lock()
	held.loaded, held.readAt, held.refreshToken = false, time.Time{}, ""
	held.Unlock()
	tokenSources.Lock()
	tokenSources.byToken = nil
	tokenSources.Unlock()
}

// newFakeGoogle starts a Google for one test, and a function instance that
// has served nothing yet, so no test sees what another left behind.
func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	coldStart()
	t.Cleanup(coldStart)
	g := &fakeGoogle{expiresIn: 3599, access: "ya29.fresh", clock: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)}
	g.token = func(w http.ResponseWriter, _ *http.Request) {
		g.mu.Lock()
		access := g.access
		g.issued = append(g.issued, access)
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":%d}`, access, g.expiresIn)
	}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_ = r.ParseForm()
			g.mu.Lock()
			presented := r.PostForm.Get("refresh_token")
			g.refreshTokens = append(g.refreshTokens, presented)
			g.clock = g.clock.Add(g.slowness)
			dead := slices.Contains(g.dead, presented)
			g.mu.Unlock()
			if dead {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(invalidGrant))
				return
			}
			g.token(w, r)
			return
		}
		g.mu.Lock()
		g.bearers = append(g.bearers, r.Header.Get("Authorization"))
		refused := slices.Contains(g.refusedAccess, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if refused {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(invalidCredentials))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/quota-exceeded") {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Rate limit exceeded"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"folder-123","spreadsheetId":"sheet-9"}`))
	}))
	t.Cleanup(g.Close)
	return g
}

// resolver builds, for a request whose context is ctx, the resolver of a
// deployment whose GOOGLE_REFRESH_TOKEN is refreshToken and which has no
// Connection Store, with g as its Google.
func (g *fakeGoogle) resolver(ctx context.Context, refreshToken string) *Resolver {
	return g.request(ctx, refreshToken, nil)
}

// request builds, for a request whose context is ctx, the resolver of a
// deployment whose GOOGLE_REFRESH_TOKEN is refreshToken and whose Connection
// Store is store (nil for none), with g as its Google. Every call is another
// request reaching the same function instance.
func (g *fakeGoogle) request(ctx context.Context, refreshToken string, store connectionstore.Store) *Resolver {
	resolver := NewResolver(ctx, Config{
		ClientID:      "id.apps.googleusercontent.com",
		ClientSecret:  "GOCSPX-secret",
		RefreshToken:  refreshToken,
		DriveFolderID: "folder-123",
	}, store)
	resolver.tokenURL, resolver.now = g.URL+"/token", g.now
	return resolver
}

// presented returns the refresh tokens Google's token endpoint has been
// shown so far, in order.
func (g *fakeGoogle) presented() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.refreshTokens)
}

// services builds the Google client against g for a deployment whose
// GOOGLE_REFRESH_TOKEN is refreshToken and which has no Connection Store.
func (g *fakeGoogle) services(t *testing.T, refreshToken string) Services {
	t.Helper()
	svc, err := NewServices(context.Background(), g.resolver(context.Background(), refreshToken))
	if err != nil {
		t.Fatal(err)
	}
	svc.Drive.BasePath = g.URL + "/drive/v3/"
	svc.Sheets.BasePath = g.URL + "/"
	return svc
}

// invalidGrant is what Google answers a refresh token that has expired, been
// revoked or outlived a password change.
const invalidGrant = `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`

// rejects makes Google reject each of refreshTokens with `invalid_grant`
// from now on, and go on accepting any other.
func (g *fakeGoogle) rejects(refreshTokens ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dead = append(g.dead, refreshTokens...)
}

// invalidCredentials is what Google's APIs answer, with `401`, to an access
// token they no longer accept.
const invalidCredentials = `{"error":{"code":401,"message":"Request had invalid authentication credentials. Expected OAuth 2 access token, login cookie or other valid authentication credential.","status":"UNAUTHENTICATED"}}`

// revokes is the Admin removing the app's access in their Google account:
// from now on the token endpoint rejects each of refreshTokens with
// `invalid_grant`, and the APIs answer `401` to every access token issued so
// far.
func (g *fakeGoogle) revokes(refreshTokens ...string) {
	g.rejects(refreshTokens...)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refusedAccess = append(g.refusedAccess, g.issued...)
}

// replaces makes Google's APIs answer `401` to every access token issued so
// far, while the token endpoint goes on issuing: the next one is access.
func (g *fakeGoogle) replaces(access string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refusedAccess = append(g.refusedAccess, g.issued...)
	g.access = access
}

// authorizations returns the Authorization headers Google's APIs have
// received so far, in order.
func (g *fakeGoogle) authorizations() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.bearers)
}

// refuses makes Google's token endpoint answer every refresh with status and
// an RFC 6749 error body.
func (g *fakeGoogle) refuses(status int, body string) {
	g.token = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

// The three ways the Ledger and the Receipt Store reach Google: the Drive
// library, the Sheets library, and the raw OAuth client.
func callers(g *fakeGoogle, svc Services) map[string]func() error {
	return map[string]func() error{
		"Drive": func() error {
			_, err := svc.Drive.Files.Get("folder-123").Do()
			return err
		},
		"Sheets": func() error {
			_, err := svc.Sheets.Spreadsheets.Get("sheet-9").Do()
			return err
		},
		"raw HTTP": func() error {
			res, err := svc.HTTP.Get(g.URL + "/upload/drive/v3/files")
			if err == nil {
				res.Body.Close()
			}
			return err
		},
	}
}

func TestADeadGoogleConnectionReachesEveryCallerAsTheDisconnectedError(t *testing.T) {
	google := newFakeGoogle(t)
	google.refuses(http.StatusBadRequest, invalidGrant)
	svc := google.services(t, "1//0revoked")

	for name, call := range callers(google, svc) {
		if err := call(); !errors.Is(err, ErrDisconnected) {
			t.Errorf("%s: err = %v, want ErrDisconnected", name, err)
		}
	}
	if len(google.bearers) != 0 {
		t.Errorf("Google's APIs were called %d times without a token", len(google.bearers))
	}
}

// Only `invalid_grant` means a Reconnect would help. Everything else Google's
// token endpoint can say is some other Google failure and keeps "Try again".
func TestOtherTokenFailuresAreNotTheDisconnectedError(t *testing.T) {
	for name, refusal := range map[string]struct {
		status int
		body   string
	}{
		"an outage at Google":     {http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`},
		"a server error":          {http.StatusInternalServerError, `Internal Server Error`},
		"a wrong OAuth client":    {http.StatusUnauthorized, `{"error":"invalid_client","error_description":"The OAuth client was not found."}`},
		"a rate limit":            {http.StatusTooManyRequests, `{"error":"rate_limit_exceeded"}`},
		"a malformed 200 from it": {http.StatusOK, `{"token_type":"Bearer"}`},
	} {
		t.Run(name, func(t *testing.T) {
			google := newFakeGoogle(t)
			google.refuses(refusal.status, refusal.body)
			svc := google.services(t, "1//0healthy-but-google-is-not")

			for caller, call := range callers(google, svc) {
				err := call()
				if err == nil {
					t.Errorf("%s: err = nil, want the token failure", caller)
				}
				if errors.Is(err, ErrDisconnected) {
					t.Errorf("%s: err = %v, which must not be ErrDisconnected", caller, err)
				}
			}
		})
	}
}

// The access token a request mints is kept for the instance's later
// requests, so minting it must not depend on the request that asked: that
// request's context is cancelled the moment its answer is written.
func TestAnAccessTokenIsStillMintedWhenTheRequestsContextIsOver(t *testing.T) {
	google := newFakeGoogle(t)
	over, cancel := context.WithCancel(context.Background())
	cancel()

	token, err := google.resolver(over, "1//0outlives-the-request").Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
}

func TestAHealthyGoogleConnectionReachesGoogleAsTheEnvironmentVariablesAccount(t *testing.T) {
	google := newFakeGoogle(t)
	svc := google.services(t, "1//0healthy")

	file, err := svc.Drive.Files.Get("folder-123").Do()

	if err != nil || file.Id != "folder-123" {
		t.Fatalf("file = %+v err = %v, want Drive's answer", file, err)
	}
	if len(google.refreshTokens) != 1 || google.refreshTokens[0] != "1//0healthy" {
		t.Errorf("refresh tokens presented to Google = %q, want only GOOGLE_REFRESH_TOKEN", google.refreshTokens)
	}
	if len(google.bearers) != 1 || google.bearers[0] != "Bearer ya29.fresh" {
		t.Errorf("Drive saw Authorization %q, want the access token Google issued", google.bearers)
	}
}
