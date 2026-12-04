package googleconnection_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/googleconnection"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

// production starts the function as Vercel runs it, with its seams built
// from the environment.
func production(t *testing.T) *httptest.Server {
	t.Helper()
	// A function instance that has served nothing yet, so no test inherits
	// the Google Connection or the access tokens another left in it.
	googleclient.ColdStart()
	t.Cleanup(googleclient.ColdStart)
	srv := httptest.NewServer(http.HandlerFunc(googleconnection.Handler))
	t.Cleanup(srv.Close)
	return srv
}

// googleUnconfigured blanks every GOOGLE_* variable.
func googleUnconfigured(t *testing.T) {
	t.Helper()
	for _, name := range []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_REFRESH_TOKEN", "GOOGLE_DRIVE_FOLDER_ID", "GOOGLE_SHEET_ID"} {
		t.Setenv(name, "")
	}
}

const (
	productionClientSecret = "GOCSPX-production-wiring-secret"
	productionFolder       = "1HouseholdFolderForTheWiringTests"
	grantedRefresh         = "1//refresh-granted-in-the-wiring-test"
)

// googleConfigured sets the GOOGLE_* variables of a working deployment.
func googleConfigured(t *testing.T, refreshToken string) {
	t.Helper()
	t.Setenv("JWT_SECRET", jwtSecret)
	t.Setenv("GOOGLE_CLIENT_ID", "wiring.apps.googleusercontent.com")
	t.Setenv("GOOGLE_CLIENT_SECRET", productionClientSecret)
	t.Setenv("GOOGLE_REFRESH_TOKEN", refreshToken)
	t.Setenv("GOOGLE_DRIVE_FOLDER_ID", productionFolder)
	t.Setenv("GOOGLE_SHEET_ID", "")
}

// googleStandIn stands in for Google on the default transport, which is what
// the production wiring reaches Google through. The token endpoint exchanges
// any code for a full grant and refreshes any refresh token; Drive names the
// Admin (or, for a refresh token a test has given another account, that
// account) and says the Admin owns whatever folder is asked about. Requests
// to the test's own server pass through; anything else (the Blob store) is
// answered 404, which is how an empty store answers.
type googleStandIn struct {
	through http.RoundTripper

	mu sync.Mutex
	// accounts names the Google account behind a refresh token, for the
	// ones that are not the Admin's.
	accounts    map[string]string
	exchanges   []url.Values
	foldersSeen []string
	// revoked is the Admin having removed the app's access at Google: no
	// refresh token is accepted any more and no access token either.
	revoked bool
	// others are the hosts, Google's apart, that requests were sent to.
	others []string
}

// otherHosts returns the hosts beyond Google that requests were sent to: a
// Blob store's, if the wiring reached for one.
func (g *googleStandIn) otherHosts() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.others...)
}

// grantedBy makes refreshToken a grant from the Google account email.
func (g *googleStandIn) grantedBy(refreshToken, email string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.accounts == nil {
		g.accounts = map[string]string{}
	}
	g.accounts[refreshToken] = email
}

// revoke removes the app's access, as the Admin can in their Google account.
func (g *googleStandIn) revoke() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.revoked = true
}

func standInForGoogle(t *testing.T) *googleStandIn {
	t.Helper()
	g := &googleStandIn{through: http.DefaultTransport}
	http.DefaultTransport = g
	t.Cleanup(func() { http.DefaultTransport = g.through })
	return g
}

func (g *googleStandIn) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasPrefix(req.URL.Host, "127.0.0.1:") {
		return g.through.RoundTrip(req)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	status, body := http.StatusNotFound, `{}`
	switch {
	case req.URL.Host == "oauth2.googleapis.com" && req.URL.Path == "/token":
		_ = req.ParseForm()
		// The access token says which refresh token it was issued for, so
		// Drive below can name the account behind it.
		status, body = http.StatusOK, `{"access_token":"ya29.for:`+req.PostForm.Get("refresh_token")+`","token_type":"Bearer","expires_in":3599}`
		if g.revoked {
			status, body = http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`
		}
		if req.PostForm.Get("grant_type") == "authorization_code" {
			g.exchanges = append(g.exchanges, req.PostForm)
			body = `{"access_token":"ya29.granted","token_type":"Bearer","expires_in":3599,"refresh_token":"` + grantedRefresh + `","scope":"https://www.googleapis.com/auth/drive https://www.googleapis.com/auth/spreadsheets"}`
		}
	case g.revoked && req.URL.Host == "www.googleapis.com":
		status, body = http.StatusUnauthorized, `{"error":{"code":401,"message":"Request had invalid authentication credentials.","status":"UNAUTHENTICATED"}}`
	case req.URL.Host == "www.googleapis.com" && req.URL.Path == "/drive/v3/about":
		email := "admin@example.com"
		if other, ok := g.accounts[strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ya29.for:")]; ok {
			email = other
		}
		status, body = http.StatusOK, `{"user":{"emailAddress":"`+email+`"}}`
	case req.URL.Host == "www.googleapis.com" && strings.HasPrefix(req.URL.Path, "/drive/v3/files/"):
		g.foldersSeen = append(g.foldersSeen, strings.TrimPrefix(req.URL.Path, "/drive/v3/files/"))
		status, body = http.StatusOK, `{"ownedByMe":true}`
	default:
		g.others = append(g.others, req.URL.Host)
	}
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "application/json")
	rec.WriteHeader(status)
	_, _ = rec.WriteString(body)
	res := rec.Result()
	res.Request = req
	return res, nil
}

// underVercelDev makes this a function `vercel dev` started, and returns the
// checkout it runs in: the Go dev server's own variable is set, and the
// working directory is somewhere under a checkout, which is found by its
// vercel.json. vercelEnv and blobStoreID are what the developer's .env holds
// ("" for a line that is not there).
func underVercelDev(t *testing.T, vercelEnv, blobStoreID string) (checkout string) {
	t.Helper()
	t.Setenv("VERCEL_ENV", vercelEnv)
	t.Setenv("BLOB_STORE_ID", blobStoreID)
	t.Setenv("VERCEL_DEV_PORT_FILE", "/dev/null")
	checkout = t.TempDir()
	if err := os.WriteFile(filepath.Join(checkout, "vercel.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(checkout)
	return checkout
}

// A developer who has pulled the deployed app's variables into .env runs
// every local function with the Household's BLOB_STORE_ID and
// VERCEL_ENV=production or preview. Localhost stays localhost: the local
// file, never the Blob store, and Reconnect on offer.
func TestOnLocalhostThePulledVariablesOfADeploymentChangeNothing(t *testing.T) {
	for _, pulled := range []string{"production", "preview"} {
		t.Run(pulled, func(t *testing.T) {
			googleConfigured(t, "1//env-refresh-for-the-pulled-"+pulled+"-wiring-test")
			checkout := underVercelDev(t, pulled, "store_TheHouseholdsOwn")
			google := standInForGoogle(t)
			srv := production(t)
			pulledIdentity := func(r *http.Request) { r.Header.Set("x-vercel-oidc-token", "an-identity-from-vercel-env-pull") }

			status := sendTo(t, srv, http.MethodGet, "", pulledIdentity, paired(t))
			started := sendTo(t, srv, http.MethodPost, "", pulledIdentity, paired(t))
			consent, _ := url.Parse(fmt.Sprint(started.body["url"]))
			back := url.Values{"code": {"4/0CodeFromTheWiringTest"}, "state": {consent.Query().Get("state")}}
			location := sendTo(t, srv, http.MethodGet, back.Encode(), pulledIdentity).header.Get("Location")

			want := map[string]any{"connected": true, "email": "admin@example.com", "canReconnect": true}
			if status.status != http.StatusOK || !reflect.DeepEqual(status.body, want) {
				t.Errorf("status = %d body = %s, want 200 %v", status.status, status.raw, want)
			}
			if started.status != http.StatusOK || location != "/?google=reconnected" {
				t.Errorf("start: status = %d; redirected to %q; want 200 and /?google=reconnected", started.status, location)
			}
			if _, err := os.Stat(filepath.Join(checkout, ".google-connection.local.json")); err != nil {
				t.Errorf("the local Connection Store: %v, want the Reconnect saved to the local file", err)
			}
			if hosts := google.otherHosts(); len(hosts) != 0 {
				t.Errorf("requests were sent to %v, want none beyond Google: the Blob store must stay out of reach", hosts)
			}
		})
	}
}

// The production wiring end to end, as `vercel dev` runs it on localhost:
// the real consent adapter, the real connection resolver and the local-file
// Connection Store, with only Google replaced.
func TestTheProductionWiringReconnectsOnLocalhost(t *testing.T) {
	const envRefresh = "1//env-refresh-for-the-localhost-wiring-test"
	googleConfigured(t, envRefresh)
	checkout := underVercelDev(t, "", "")
	google := standInForGoogle(t)
	srv := production(t)
	localhost := func(r *http.Request) {
		r.Host = "localhost:3000"
		r.Header.Set("X-Forwarded-Proto", "http")
	}

	// The function is warm before the Reconnect: it has looked in the store,
	// found nothing, and is running on the environment variable, which here
	// is a grant from another Google account so the two can be told apart.
	google.grantedBy(envRefresh, "before@example.com")
	before := sendTo(t, srv, http.MethodGet, "", localhost, paired(t))

	var started, status answer
	var location string
	output := written(t, func() {
		started = sendTo(t, srv, http.MethodPost, "", localhost, paired(t))
		consent, _ := url.Parse(fmt.Sprint(started.body["url"]))
		back := url.Values{"code": {"4/0CodeFromTheWiringTest"}, "state": {consent.Query().Get("state")}}
		location = sendTo(t, srv, http.MethodGet, back.Encode(), localhost).header.Get("Location")
		status = sendTo(t, srv, http.MethodGet, "", localhost, paired(t))
	})

	if want := (map[string]any{"connected": true, "email": "before@example.com", "canReconnect": true}); before.status != http.StatusOK || !reflect.DeepEqual(before.body, want) {
		t.Fatalf("before the Reconnect: status = %d body = %s, want 200 %v", before.status, before.raw, want)
	}
	consent, err := url.Parse(fmt.Sprint(started.body["url"]))
	if err != nil || started.status != http.StatusOK || consent.Host != "accounts.google.com" || consent.Query().Get("redirect_uri") != "http://localhost:3000/api/google-connection" {
		t.Fatalf("start: status = %d body = %s, want Google's consent screen returning to localhost", started.status, started.raw)
	}
	if location != "/?google=reconnected" {
		t.Fatalf("redirected to %q, want /?google=reconnected", location)
	}
	raw, err := os.ReadFile(filepath.Join(checkout, ".google-connection.local.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved connectionstore.Connection
	if err := json.Unmarshal(raw, &saved); err != nil || saved.RefreshToken != grantedRefresh || saved.Email != "admin@example.com" || saved.ReconnectedAt.IsZero() {
		t.Errorf("the local Connection Store holds %s (%v), want the Google Connection just granted", raw, err)
	}
	if len(google.exchanges) != 1 || google.exchanges[0].Get("code") != "4/0CodeFromTheWiringTest" ||
		google.exchanges[0].Get("redirect_uri") != "http://localhost:3000/api/google-connection" ||
		google.exchanges[0].Get("client_secret") != productionClientSecret {
		t.Errorf("exchanges = %v, want the code exchanged once with the deployment's OAuth client and the same return address", google.exchanges)
	}
	if len(google.foldersSeen) != 1 || google.foldersSeen[0] != productionFolder {
		t.Errorf("ownership asked about %v, want the Household's folder", google.foldersSeen)
	}
	// The Status that follows the Return lands on the instance that saved,
	// and must name the account just connected, not the one it held before
	// (spec, user story 15).
	want := map[string]any{"connected": true, "email": "admin@example.com", "canReconnect": true}
	if status.status != http.StatusOK || !reflect.DeepEqual(status.body, want) {
		t.Errorf("after the Reconnect: status = %d body = %s, want 200 %v", status.status, status.raw, want)
	}
	for _, secret := range []string{"4/0CodeFromTheWiringTest", grantedRefresh, productionClientSecret, consent.Query().Get("state"), "ya29."} {
		if strings.Contains(output, secret) {
			t.Errorf("the function's log carries %q:\n%s", secret, output)
		}
	}
}

// Production and Preview share the Blob store and the signing secret; what
// keeps a Reconnect off a Preview deployment is VERCEL_ENV alone.
func TestTheProductionWiringOffersReconnectInProductionAndNotOnAPreview(t *testing.T) {
	cases := []struct {
		vercelEnv    string
		canReconnect bool
		startStatus  int
	}{
		{"production", true, http.StatusOK},
		{"preview", false, http.StatusConflict},
	}
	for _, c := range cases {
		t.Run(c.vercelEnv, func(t *testing.T) {
			googleConfigured(t, "1//env-refresh-for-the-"+c.vercelEnv+"-wiring-test")
			t.Setenv("VERCEL_ENV", c.vercelEnv)
			t.Setenv("VERCEL_DEV_PORT_FILE", "")
			t.Setenv("BLOB_STORE_ID", "store_WiringTestOnly")
			standInForGoogle(t)
			srv := production(t)
			oidc := func(r *http.Request) { r.Header.Set("x-vercel-oidc-token", "this-requests-oidc-token") }

			status := sendTo(t, srv, http.MethodGet, "", oidc, paired(t))
			started := sendTo(t, srv, http.MethodPost, "", oidc, paired(t))

			want := map[string]any{"connected": true, "email": "admin@example.com", "canReconnect": c.canReconnect}
			if status.status != http.StatusOK || !reflect.DeepEqual(status.body, want) {
				t.Errorf("status = %d body = %s, want 200 %v", status.status, status.raw, want)
			}
			if started.status != c.startStatus {
				t.Errorf("start: status = %d body = %s, want %d", started.status, started.raw, c.startStatus)
			}
		})
	}
}

// The Admin removes the app's access in their Google account while the
// function is warm and still holds an access token. The row in Admin Mode
// must then say "Disconnected" and offer what it can, not fail with a raw
// Google error until the access token expires an hour later.
func TestTheProductionWiringSaysDisconnectedOnceTheGrantIsRevokedAtGoogle(t *testing.T) {
	googleConfigured(t, "1//env-refresh-for-the-revoked-wiring-test")
	t.Setenv("VERCEL_ENV", "")
	t.Setenv("VERCEL_DEV_PORT_FILE", "")
	t.Setenv("BLOB_STORE_ID", "")
	google := standInForGoogle(t)
	srv := production(t)
	before := sendTo(t, srv, http.MethodGet, "", paired(t))
	google.revoke()

	after := sendTo(t, srv, http.MethodGet, "", paired(t))

	connected := map[string]any{"connected": true, "email": "admin@example.com", "canReconnect": false}
	if before.status != http.StatusOK || !reflect.DeepEqual(before.body, connected) {
		t.Fatalf("before the grant is revoked: status = %d body = %s, want 200 %v", before.status, before.raw, connected)
	}
	disconnected := map[string]any{"connected": false, "email": nil, "canReconnect": false}
	if after.status != http.StatusOK || !reflect.DeepEqual(after.body, disconnected) {
		t.Errorf("after the grant is revoked: status = %d body = %s, want 200 %v", after.status, after.raw, disconnected)
	}
}

// A wrong method is never mistaken for a misconfigured server: once the
// device is known to be paired, the method is judged before the GOOGLE_*
// variables are read.
func TestAWrongMethodIsRejectedBeforeTheEnvironmentIsRead(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	googleUnconfigured(t)
	srv := production(t)

	for _, query := range []string{"", "code=4/0Code&state=anything"} {
		a := sendTo(t, srv, http.MethodPut, query, paired(t))

		if a.status != http.StatusMethodNotAllowed || a.body["code"] != "METHOD_NOT_ALLOWED" || a.header.Get("Allow") != "GET, POST" {
			t.Errorf("PUT ?%s: status = %d Allow = %q body = %s, want 405 METHOD_NOT_ALLOWED even on a server with no Google configuration", query, a.status, a.header.Get("Allow"), a.raw)
		}
	}
}

func TestTheSessionIsCheckedBeforeTheMethodAndTheConfiguration(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	googleUnconfigured(t)
	srv := production(t)

	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		a := sendTo(t, srv, method, "")

		if a.status != http.StatusUnauthorized || a.body["code"] != "NOT_PAIRED" {
			t.Errorf("%s: status = %d body = %s, want 401 NOT_PAIRED before any configuration check", method, a.status, a.raw)
		}
	}
}

func TestMissingGoogleConfigIsReportedNotPanicked(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	googleUnconfigured(t)
	srv := production(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		a := sendTo(t, srv, method, "", paired(t))

		if a.status != http.StatusInternalServerError || a.body["code"] != "SERVER_MISCONFIGURED" {
			t.Fatalf("%s: status = %d body = %s, want 500 SERVER_MISCONFIGURED", method, a.status, a.raw)
		}
		if msg, _ := a.body["message"].(string); !strings.Contains(msg, "GOOGLE_CLIENT_ID") {
			t.Errorf("%s: message = %q, want it to name the missing variables", method, msg)
		}
	}
}

// Return never answers with anything but its redirect, and the state is
// judged before the configuration is read.
func TestAReturnOnAMisconfiguredServerStillOnlyRedirects(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	googleUnconfigured(t)
	srv := production(t)
	state := session.SignState([]byte(jwtSecret), googleconnection.StatePurpose, time.Now().Add(5*time.Minute))

	cases := map[string]struct {
		query url.Values
		want  string
	}{
		"a good state and a code": {url.Values{"code": {"4/0Code"}, "state": {state}}, "/?google=failed"},
		"a bad state":             {url.Values{"code": {"4/0Code"}, "state": {"forged.state"}}, "/?google=expired"},
		"a cancel":                {url.Values{"error": {"access_denied"}, "state": {state}}, "/?google=cancelled"},
	}
	for name, c := range cases {
		a := sendTo(t, srv, http.MethodGet, c.query.Encode())

		if a.status != http.StatusFound || a.header.Get("Location") != c.want {
			t.Errorf("%s: status = %d Location = %q, want 302 to %s", name, a.status, a.header.Get("Location"), c.want)
		}
	}
}

func TestAReturnWithoutASigningSecretIsAFailure(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	srv := production(t)

	a := sendTo(t, srv, http.MethodGet, "code=4/0Code&state=anything")

	if a.status != http.StatusFound || a.header.Get("Location") != "/?google=failed" {
		t.Errorf("status = %d Location = %q, want 302 to /?google=failed", a.status, a.header.Get("Location"))
	}
}
