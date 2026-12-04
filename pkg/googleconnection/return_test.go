package googleconnection_test

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/googleconnection"
	"github.com/nayan9229/ExpenseManager/pkg/googleconsent"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

const (
	theCode    = "4/0AuthorizationCode"
	newRefresh = "1//new-refresh-token"
)

// previous is the Google Connection the Household had before the Reconnect
// under test. Every refusal must leave exactly this in the Connection Store.
var previous = connectionstore.Connection{
	RefreshToken:  "1//previous-refresh-token",
	Email:         "admin@example.com",
	ReconnectedAt: time.Date(2026, 6, 1, 8, 30, 0, 0, time.UTC),
}

// adminGrant is what Google gives when the Admin's own account, the owner of
// the Household's folder, grants access.
var adminGrant = googleconsent.Grant{RefreshToken: newRefresh, Email: "admin@example.com", OwnsFolder: true}

// connected is a fixture whose Connection Store already holds previous.
func connected(t *testing.T, configure ...func(*googleconnection.Service)) *fixture {
	t.Helper()
	f := newFixture(t, configure...)
	if err := f.store.Save(t.Context(), previous); err != nil {
		t.Fatal(err)
	}
	return f
}

// stored is what the Connection Store holds now.
func (f *fixture) stored(t *testing.T) (connectionstore.Connection, bool) {
	t.Helper()
	conn, found, err := f.store.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return conn, found
}

// comeBack is Google sending the browser back with query. The browser holds
// no Session cookie unless a prepare adds one. It returns where the function
// redirected to.
func (f *fixture) comeBack(t *testing.T, query url.Values, prepare ...func(*http.Request)) string {
	t.Helper()
	a := f.send(t, http.MethodGet, query.Encode(), prepare...)
	if a.status != http.StatusFound {
		t.Fatalf("status = %d body = %s, want 302", a.status, a.raw)
	}
	return a.header.Get("Location")
}

// unchanged asserts the Connection Store still holds previous, exactly, and
// that the function did not say it had saved anything.
func (f *fixture) unchanged(t *testing.T) {
	t.Helper()
	if conn, found := f.stored(t); !found || conn != previous {
		t.Errorf("stored = %+v (found %v), want the previous Google Connection untouched", conn, found)
	}
	if len(f.reconnections) != 0 {
		t.Errorf("the function reported %d saved Google Connections, want none for a Reconnect that did not happen", len(f.reconnections))
	}
}

// reported asserts the function said, once, that it had just saved what the
// Connection Store now holds: that is what lets the instance that saved it
// use it at once.
func (f *fixture) reported(t *testing.T) {
	t.Helper()
	conn, found := f.stored(t)
	if !found || len(f.reconnections) != 1 || f.reconnections[0] != conn {
		t.Errorf("the function reported %+v as saved, want the stored Google Connection, once: %+v", f.reconnections, conn)
	}
}

// returning is the query Google sends the browser back with after the
// Admin approves, for a Reconnect this fixture started.
func (f *fixture) returning(t *testing.T) url.Values {
	t.Helper()
	return url.Values{"code": {theCode}, "state": {f.start(t).Query().Get("state")}}
}

// This is the gate that keeps a parent's or a kid's Google account, or an
// editor's, from becoming the account that holds the Household's data. The
// consent module answers "does not own it" the same way for an editor, a
// folder inside a Shared Drive and a folder the account cannot see.
func TestAGrantFromAnAccountThatDoesNotOwnTheFolderChangesNothing(t *testing.T) {
	f := connected(t)
	f.consent.Grant = googleconsent.Grant{RefreshToken: newRefresh, Email: "parent@example.com", OwnsFolder: false}

	location := f.comeBack(t, f.returning(t))

	if location != "/?google=wrong-account" {
		t.Errorf("redirected to %q, want /?google=wrong-account", location)
	}
	f.unchanged(t)
}

// Return has no Session to lean on, so the signed `state` is all that says
// this server started the Reconnect. Without a good one nothing reaches
// Google: no code is exchanged.
func TestWithoutAGoodStateNothingIsExchangedAndNothingChanges(t *testing.T) {
	secret := []byte(jwtSecret)
	soon := time.Now().Add(5 * time.Minute)
	deviceSession, err := session.Sign(secret, session.Claims{DeviceID: "dev-1", IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(session.Lifetime).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	good := session.SignState(secret, googleconnection.StatePurpose, soon)
	body, signature, _ := strings.Cut(good, ".")
	flipped := "A"
	if strings.HasPrefix(signature, "A") {
		flipped = "B"
	}

	cases := map[string]url.Values{
		"no state":                           {"code": {theCode}},
		"an empty state":                     {"code": {theCode}, "state": {""}},
		"a state that expired a second ago":  {"code": {theCode}, "state": {session.SignState(secret, googleconnection.StatePurpose, time.Now().Add(-time.Second))}},
		"a state signed with another secret": {"code": {theCode}, "state": {session.SignState([]byte("some-other-secret-of-32-characters!"), googleconnection.StatePurpose, soon)}},
		"a state with a forged signature":    {"code": {theCode}, "state": {body + "." + flipped + signature[1:]}},
		"a state minted for something else":  {"code": {theCode}, "state": {session.SignState(secret, "something-else", soon)}},
		"a paired device's Session as state": {"code": {theCode}, "state": {deviceSession}},
		"Google's error without a state":     {"error": {"access_denied"}},
	}
	for name, query := range cases {
		t.Run(name, func(t *testing.T) {
			f := connected(t)
			f.consent.Grant = adminGrant

			// Holding a Session does not make up for the state.
			location := f.comeBack(t, query, paired(t))

			if location != "/?google=expired" {
				t.Errorf("redirected to %q, want /?google=expired", location)
			}
			if len(f.consent.Exchanges) != 0 {
				t.Errorf("exchanges = %+v, want no code exchanged", f.consent.Exchanges)
			}
			f.unchanged(t)
		})
	}
}

// The Blob Connection Store authenticates with the function's own identity,
// which Vercel hands over on a request header and nowhere else. Return has
// no Session and still has to carry it to the save.
func TestTheSaveCarriesTheFunctionsCredentialToTheConnectionStore(t *testing.T) {
	f := connected(t)
	f.consent.Grant = adminGrant
	query := f.returning(t)

	location := f.comeBack(t, query, func(r *http.Request) { r.Header.Set("x-vercel-oidc-token", "this-requests-oidc-token") })

	if location != "/?google=reconnected" {
		t.Fatalf("redirected to %q, want /?google=reconnected", location)
	}
	if got := f.store.Credentials[len(f.store.Credentials)-1]; got != "this-requests-oidc-token" {
		t.Errorf("the save carried credential %q, want the one this request arrived with", got)
	}
}

// written runs fn and returns everything written meanwhile to the standard
// log, standard output and standard error: what a Vercel function's log
// keeps.
func written(t *testing.T, fn func()) string {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr, logged := os.Stdout, os.Stderr, log.Writer()
	os.Stdout, os.Stderr = file, file
	log.SetOutput(file)
	defer func() {
		os.Stdout, os.Stderr = stdout, stderr
		log.SetOutput(logged)
	}()

	fn()

	output, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}

// However a Return ends, the browser is sent to the app's own root with one
// marker, and neither the answer nor the function's log says anything else:
// no code, no state, no token, no account, none of Google's or the store's
// words.
func TestAReturnSaysNothingButItsOutcome(t *testing.T) {
	const googleSaid = "invalid_grant: Bad code " + theCode + " for client secret GOCSPX-client-secret"
	const storeSaid = "blob: 403 for token " + newRefresh
	cases := []struct {
		name    string
		prepare func(*fixture)
		query   url.Values // state is added unless the case sets one
		want    string
	}{
		{"reconnected", func(f *fixture) { f.consent.Grant = adminGrant }, url.Values{"code": {theCode}}, "reconnected"},
		{"wrong account", func(f *fixture) {
			f.consent.Grant = googleconsent.Grant{RefreshToken: newRefresh, Email: "parent@example.com"}
		}, url.Values{"code": {theCode}}, "wrong-account"},
		{"cancelled", func(*fixture) {}, url.Values{"error": {"access_denied"}, "error_description": {"The user said no"}}, "cancelled"},
		{"a forged state", func(*fixture) {}, url.Values{"code": {theCode}, "state": {"forged.state-value"}}, "expired"},
		{"Google refusing the code", func(f *fixture) { f.consent.ExchangeErr = errors.New(googleSaid) }, url.Values{"code": {theCode}}, "failed"},
		{"the save failing", func(f *fixture) {
			f.consent.Grant = adminGrant
			f.store.SaveErr = errors.New(storeSaid)
		}, url.Values{"code": {theCode}}, "failed"},
		{"an error that looks like an address", func(*fixture) {}, url.Values{"error": {"//evil.example/"}, "error_uri": {"https://evil.example/"}}, "failed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := connected(t)
			c.prepare(f)
			if !c.query.Has("state") {
				c.query.Set("state", f.start(t).Query().Get("state"))
			}

			var a answer
			output := written(t, func() { a = f.send(t, http.MethodGet, c.query.Encode()) })

			if a.status != http.StatusFound || a.header.Get("Location") != "/?google="+c.want {
				t.Fatalf("status = %d Location = %q, want 302 to /?google=%s", a.status, a.header.Get("Location"), c.want)
			}
			if cc := a.header.Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", cc)
			}
			var said strings.Builder
			_ = a.header.Write(&said)
			said.WriteString(a.raw)
			said.WriteString(output)
			secrets := []string{
				theCode, c.query.Get("state"), newRefresh, previous.RefreshToken,
				"admin@example.com", "parent@example.com", "GOCSPX-client-secret",
				"invalid_grant", "blob:", "evil.example", "The user said no", jwtSecret,
			}
			for _, secret := range secrets {
				if strings.Contains(said.String(), secret) {
					t.Errorf("the answer or the log carries %q:\n%s", secret, said.String())
				}
			}
		})
	}
}

// Backing out on Google's screen is always safe.
func TestCancellingOnGooglesScreenChangesNothing(t *testing.T) {
	cases := map[string]url.Values{
		"Google's access_denied":      {"error": {"access_denied"}},
		"access_denied beside a code": {"error": {"access_denied"}, "code": {theCode}},
	}
	for name, query := range cases {
		t.Run(name, func(t *testing.T) {
			f := connected(t)
			f.consent.Grant = adminGrant
			query.Set("state", f.start(t).Query().Get("state"))

			location := f.comeBack(t, query)

			if location != "/?google=cancelled" {
				t.Errorf("redirected to %q, want /?google=cancelled", location)
			}
			if len(f.consent.Exchanges) != 0 {
				t.Errorf("exchanges = %+v, want no code exchanged", f.consent.Exchanges)
			}
			f.unchanged(t)
		})
	}
}

// Only the Admin pressing cancel is "cancelled". Anything else Google
// reports, or a return carrying nothing to exchange, is a failure: the Admin
// did not choose it.
func TestAReturnWithNothingToExchangeIsAFailure(t *testing.T) {
	cases := map[string]url.Values{
		"another error from Google":          {"error": {"server_error"}},
		"another error beside a code":        {"error": {"invalid_scope"}, "code": {theCode}},
		"neither a code nor an error":        {},
		"an empty code":                      {"code": {""}},
		"an empty error and no code":         {"error": {""}},
		"an error naming somewhere to go to": {"error": {"https://evil.example/?google=reconnected"}},
	}
	for name, query := range cases {
		t.Run(name, func(t *testing.T) {
			f := connected(t)
			f.consent.Grant = adminGrant
			query.Set("state", f.start(t).Query().Get("state"))

			location := f.comeBack(t, query)

			if location != "/?google=failed" {
				t.Errorf("redirected to %q, want /?google=failed", location)
			}
			if len(f.consent.Exchanges) != 0 {
				t.Errorf("exchanges = %+v, want no code exchanged", f.consent.Exchanges)
			}
			f.unchanged(t)
		})
	}
}

// A Preview deployment shares the Production secret, so a state minted in
// Production verifies there. It must still not exchange or save anything.
func TestAReturnIsAFailureWhereAReconnectCannotComplete(t *testing.T) {
	state := func() string {
		return session.SignState([]byte(jwtSecret), googleconnection.StatePurpose, time.Now().Add(5*time.Minute))
	}

	t.Run("a Preview deployment", func(t *testing.T) {
		f := connected(t, preview)
		f.consent.Grant = adminGrant

		location := f.comeBack(t, url.Values{"code": {theCode}, "state": {state()}})

		if location != "/?google=failed" {
			t.Errorf("redirected to %q, want /?google=failed", location)
		}
		if len(f.consent.Exchanges) != 0 {
			t.Errorf("exchanges = %+v, want no code exchanged", f.consent.Exchanges)
		}
		f.unchanged(t)
	})

	t.Run("a deployment with no Connection Store", func(t *testing.T) {
		f := newFixture(t, noStore)
		f.consent.Grant = adminGrant

		location := f.comeBack(t, url.Values{"code": {theCode}, "state": {state()}})

		if location != "/?google=failed" {
			t.Errorf("redirected to %q, want /?google=failed", location)
		}
		if len(f.consent.Exchanges) != 0 {
			t.Errorf("exchanges = %+v, want no code exchanged", f.consent.Exchanges)
		}
	})
}

func TestAGrantThatCouldNotBeObtainedOrExaminedIsAFailureThatChangesNothing(t *testing.T) {
	cases := map[string]func(*googleconsent.Fake){
		"Google issued no refresh token": func(c *googleconsent.Fake) { c.ExchangeErr = googleconsent.ErrNoRefreshToken },
		"Google granted only one scope":  func(c *googleconsent.Fake) { c.ExchangeErr = googleconsent.ErrPartialGrant },
		"Google refused the code": func(c *googleconsent.Fake) {
			c.ExchangeErr = errors.New("googleconsent: Google refused the code (HTTP 400)")
		},
		// A consent module that broke its promise and returned a Grant that
		// owns the folder but has nothing to connect with.
		"a grant with no refresh token in it": func(c *googleconsent.Fake) {
			c.Grant = googleconsent.Grant{Email: "admin@example.com", OwnsFolder: true}
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			f := connected(t)
			prepare(f.consent)

			location := f.comeBack(t, f.returning(t))

			if location != "/?google=failed" {
				t.Errorf("redirected to %q, want /?google=failed", location)
			}
			f.unchanged(t)
		})
	}
}

// The Admin is never told it worked when it did not.
func TestASaveThatFailsIsAFailureAndThePreviousGoogleConnectionStays(t *testing.T) {
	f := connected(t)
	f.consent.Grant = adminGrant
	f.store.SaveErr = errors.New("blob: 503 store unavailable")

	location := f.comeBack(t, f.returning(t))

	if location != "/?google=failed" {
		t.Errorf("redirected to %q, want /?google=failed", location)
	}
	if f.store.Loads != 1 {
		t.Errorf("the store was read %d times after the failed save, want once", f.store.Loads)
	}
	f.unchanged(t)
}

// A save can fail to answer and still have been stored: the write to the
// Blob store takes about a second, and one that times out may have landed.
// Telling the Admin "nothing was changed" would then be untrue, and every
// device would go on to use the new Google Connection regardless. So after a
// save that reports a failure the store is read once, and what it holds
// decides.
func TestASaveThatReportsAFailureButLandedIsAReconnect(t *testing.T) {
	f := connected(t)
	f.consent.Grant = adminGrant
	f.store.SaveErrAfterStoring = context.DeadlineExceeded

	location := f.comeBack(t, f.returning(t))

	if location != "/?google=reconnected" {
		t.Errorf("redirected to %q, want /?google=reconnected", location)
	}
	if f.store.Loads != 1 {
		t.Errorf("the store was read %d times after the save, want once", f.store.Loads)
	}
	if conn, found := f.stored(t); !found || conn.RefreshToken != newRefresh || conn.Email != "admin@example.com" {
		t.Errorf("stored = %+v (found %v), want the new Google Connection", conn, found)
	}
	f.reported(t)
}

// Only the store holding exactly what was sent makes a failed save a
// success. A store that cannot be asked, or that holds anything else, is a
// failure.
func TestASaveThatReportsAFailureIsAFailureUnlessTheStoreHoldsWhatWasSent(t *testing.T) {
	cases := map[string]func(*testing.T) *fixture{
		"the store cannot be read either": func(t *testing.T) *fixture {
			f := connected(t)
			f.store.LoadErr = errors.New("blob: 503 store unavailable")
			return f
		},
		"nothing is stored": func(t *testing.T) *fixture { return newFixture(t) },
		"the store holds the same grant saved at another time": func(t *testing.T) *fixture {
			f := newFixture(t)
			earlier := connectionstore.Connection{
				RefreshToken:  newRefresh,
				Email:         "admin@example.com",
				ReconnectedAt: time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC),
			}
			if err := f.store.Save(t.Context(), earlier); err != nil {
				t.Fatal(err)
			}
			return f
		},
	}
	for name, fixtureFor := range cases {
		t.Run(name, func(t *testing.T) {
			f := fixtureFor(t)
			f.consent.Grant = adminGrant
			f.store.SaveErr = context.DeadlineExceeded

			location := f.comeBack(t, f.returning(t))

			if location != "/?google=failed" {
				t.Errorf("redirected to %q, want /?google=failed", location)
			}
		})
	}
}

func TestAReconnectByTheFoldersOwnerSavesTheNewGoogleConnection(t *testing.T) {
	f := connected(t)
	f.consent.Grant = adminGrant
	state := f.start(t).Query().Get("state")
	before := time.Now().Add(-time.Second)

	location := f.comeBack(t, url.Values{"code": {theCode}, "state": {state}, "scope": {"https://www.googleapis.com/auth/drive"}})

	if location != "/?google=reconnected" {
		t.Fatalf("redirected to %q, want /?google=reconnected", location)
	}
	conn, found := f.stored(t)
	if !found || conn.RefreshToken != newRefresh || conn.Email != "admin@example.com" {
		t.Fatalf("stored = %+v (found %v), want the new Google Connection", conn, found)
	}
	if conn.ReconnectedAt.Before(before) || conn.ReconnectedAt.After(time.Now().Add(time.Second)) {
		t.Errorf("reconnectedAt = %v, want now", conn.ReconnectedAt)
	}
	want := []googleconsent.Exchange{{ReturnAddress: "https://family.example/api/google-connection", Code: theCode, FolderID: householdFolder}}
	if len(f.consent.Exchanges) != 1 || f.consent.Exchanges[0] != want[0] {
		t.Errorf("exchanges = %+v, want %+v", f.consent.Exchanges, want)
	}
	f.reported(t)
}
