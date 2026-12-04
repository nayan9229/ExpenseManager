package googleconsent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"golang.org/x/oauth2"

	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
)

const (
	clientID      = "id.apps.googleusercontent.com"
	clientSecret  = "GOCSPX-client-secret"
	returnAddress = "https://family.example/api/google-connection"
	folderID      = "household-folder"
)

var config = googleclient.Config{ClientID: clientID, ClientSecret: clientSecret, RefreshToken: "1//env-refresh", DriveFolderID: folderID}

const (
	bothScopes    = "https://www.googleapis.com/auth/drive https://www.googleapis.com/auth/spreadsheets"
	theCode       = "4/0AuthorizationCode"
	newAccess     = "ya29.new-access"
	newRefresh    = "1//new-refresh"
	grantedTokens = `{"access_token":"` + newAccess + `","token_type":"Bearer","expires_in":3599,"refresh_token":"` + newRefresh + `","scope":"` + bothScopes + `"}`
	adminAccount  = `{"user":{"emailAddress":"admin@example.com","displayName":"The Admin"}}`
	ownedFolder   = `{"id":"` + folderID + `","mimeType":"application/vnd.google-apps.folder","ownedByMe":true}`
)

// reply is one canned answer from the stand-in Google.
type reply struct {
	status int
	body   string
}

// request is one call the stand-in Google received.
type request struct {
	method, path string
	query, form  url.Values
	bearer       string
}

// fakeGoogle stands in for Google's token endpoint and Drive on one test
// server. A fresh one answers as Google does when the Admin's own account
// grants access: both tokens, the Admin's email, a folder it owns.
type fakeGoogle struct {
	*httptest.Server
	token, about, folder reply

	mu   sync.Mutex
	seen []request
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	g := &fakeGoogle{
		token:  reply{http.StatusOK, grantedTokens},
		about:  reply{http.StatusOK, adminAccount},
		folder: reply{http.StatusOK, ownedFolder},
	}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		g.mu.Lock()
		g.seen = append(g.seen, request{r.Method, r.URL.Path, r.URL.Query(), r.PostForm, r.Header.Get("Authorization")})
		g.mu.Unlock()

		answer := reply{http.StatusNotFound, `{"error":{"code":404,"message":"no such endpoint"}}`}
		switch r.URL.Path {
		case "/token":
			answer = g.token
		case "/drive/v3/about":
			answer = g.about
		case "/drive/v3/files/" + folderID:
			answer = g.folder
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(answer.status)
		_, _ = io.WriteString(w, answer.body)
	}))
	t.Cleanup(g.Close)
	return g
}

// consent is the production adapter with g as its Google and connection as
// the resolved Google Connection.
func (g *fakeGoogle) consent(connection oauth2.TokenSource) *Google {
	c := New(config, oauth2.NewClient(context.Background(), connection))
	c.tokenURL, c.driveEndpoint = g.URL+"/token", g.URL+"/drive/v3/"
	return c
}

// calls returns the requests g received at path.
func (g *fakeGoogle) calls(path string) []request {
	g.mu.Lock()
	defer g.mu.Unlock()
	var at []request
	for _, r := range g.seen {
		if r.path == path {
			at = append(at, r)
		}
	}
	return at
}

func TestExchangingTheCodeYieldsTheGrantItsAccountAndThatItOwnsTheFolder(t *testing.T) {
	g := newFakeGoogle(t)

	grant, err := g.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID)

	if err != nil {
		t.Fatal(err)
	}
	if want := (Grant{RefreshToken: newRefresh, Email: "admin@example.com", OwnsFolder: true}); grant != want {
		t.Errorf("grant = %+v, want %+v", grant, want)
	}
	exchanges := g.calls("/token")
	if len(exchanges) != 1 {
		t.Fatalf("token endpoint called %d times, want once", len(exchanges))
	}
	wantForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {theCode},
		"redirect_uri":  {returnAddress},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
	}
	if got := exchanges[0]; got.method != http.MethodPost || got.form.Encode() != wantForm.Encode() {
		t.Errorf("exchange = %s %v, want POST %v", got.method, got.form, wantForm)
	}
}

// The answers must be about the account that has just granted access, not
// the one the Household was connected as before.
func TestTheAccountAndTheFolderAreAskedAboutAsTheNewlyGrantedAccount(t *testing.T) {
	g := newFakeGoogle(t)
	previous := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "ya29.previous-connection"})

	if _, err := g.consent(previous).Exchange(t.Context(), returnAddress, theCode, folderID); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/drive/v3/about", "/drive/v3/files/" + folderID} {
		calls := g.calls(path)
		if len(calls) != 1 || calls[0].method != http.MethodGet || calls[0].bearer != "Bearer "+newAccess {
			t.Errorf("%s: calls = %+v, want one GET as the newly granted account", path, calls)
		}
	}
	// Without this Drive hides a folder that sits in a Shared Drive, and the
	// refusal would rest on a "not found" instead of on what the folder is.
	if got := g.calls("/drive/v3/files/" + folderID)[0].query.Get("supportsAllDrives"); got != "true" {
		t.Errorf("supportsAllDrives = %q, want true", got)
	}
}

// Out of scope by decision: the grant the Household had before stays valid
// at Google, so the environment variable fallback keeps working.
func TestNothingIsRevokedAtGoogle(t *testing.T) {
	g := newFakeGoogle(t)

	if _, err := g.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID); err != nil {
		t.Fatal(err)
	}

	allowed := map[string]bool{"/token": true, "/drive/v3/about": true, "/drive/v3/files/" + folderID: true}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, r := range g.seen {
		if !allowed[r.path] || (r.path != "/token" && r.method != http.MethodGet) {
			t.Errorf("Google received %s %s, want only the exchange and the two questions", r.method, r.path)
		}
	}
}

// tokens is a resolved Google Connection standing in for the connection
// resolver: it answers with a fixed access token or a fixed error.
type tokens struct {
	access string
	err    error
}

func (t tokens) Token() (*oauth2.Token, error) {
	if t.err != nil {
		return nil, t.err
	}
	return &oauth2.Token{AccessToken: t.access}, nil
}

func TestTheConnectedAccountIsNamedWithTheResolvedGoogleConnection(t *testing.T) {
	g := newFakeGoogle(t)

	email, err := g.consent(tokens{access: "ya29.resolved"}).ConnectedAs(t.Context())

	if err != nil || email != "admin@example.com" {
		t.Fatalf("ConnectedAs = %q, %v; want admin@example.com", email, err)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.seen) != 1 || g.seen[0].method != http.MethodGet || g.seen[0].path != "/drive/v3/about" || g.seen[0].bearer != "Bearer ya29.resolved" {
		t.Errorf("Google received %+v, want one cheap identity call as the resolved Google Connection", g.seen)
	}
}

func TestADeadGoogleConnectionIsRecognisableWhenNamingTheAccount(t *testing.T) {
	g := newFakeGoogle(t)
	dead := tokens{err: fmt.Errorf("%w: oauth2: \"invalid_grant\"", googleclient.ErrDisconnected)}

	email, err := g.consent(dead).ConnectedAs(t.Context())

	if !errors.Is(err, googleclient.ErrDisconnected) || email != "" {
		t.Fatalf("ConnectedAs = %q, %v; want ErrDisconnected", email, err)
	}
}

// A Google that is merely failing is not a dead Google Connection: the
// Admin must not be sent to Reconnect for it.
func TestAnotherGoogleFailureIsNotMistakenForADeadGoogleConnection(t *testing.T) {
	g := newFakeGoogle(t)
	g.about = reply{http.StatusForbidden, `{"error":{"code":403,"message":"Rate limit exceeded","errors":[{"reason":"userRateLimitExceeded"}]}}`}

	email, err := g.consent(tokens{access: "ya29.resolved"}).ConnectedAs(t.Context())

	if err == nil || errors.Is(err, googleclient.ErrDisconnected) || email != "" {
		t.Fatalf("ConnectedAs = %q, %v; want an error that is not ErrDisconnected", email, err)
	}
}

// Google leaves the refresh token out when it thinks the app already holds
// one. That is not a Google Connection worth saving.
func TestAGrantWithoutARefreshTokenIsRefused(t *testing.T) {
	g := newFakeGoogle(t)
	g.token = reply{http.StatusOK, `{"access_token":"` + newAccess + `","token_type":"Bearer","expires_in":3599,"scope":"` + bothScopes + `"}`}

	grant, err := g.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID)

	if !errors.Is(err, ErrNoRefreshToken) {
		t.Fatalf("err = %v, want ErrNoRefreshToken", err)
	}
	if grant != (Grant{}) {
		t.Errorf("grant = %+v, want nothing to save", grant)
	}
}

// Google's consent screen lets the Admin untick a scope. A grant without
// Sheets would pass the ownership check and then break the Ledger.
func TestAGrantOfOnlyPartOfWhatWasAskedIsRefused(t *testing.T) {
	g := newFakeGoogle(t)
	g.token = reply{http.StatusOK, `{"access_token":"` + newAccess + `","token_type":"Bearer","expires_in":3599,"refresh_token":"` + newRefresh + `","scope":"https://www.googleapis.com/auth/drive"}`}

	grant, err := g.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID)

	if !errors.Is(err, ErrPartialGrant) {
		t.Fatalf("err = %v, want ErrPartialGrant", err)
	}
	if grant != (Grant{}) {
		t.Errorf("grant = %+v, want nothing to save", grant)
	}
}

func TestARefusedCodeIsAnErrorThatCarriesNoSecret(t *testing.T) {
	g := newFakeGoogle(t)
	// A Google that echoes everything it was sent, which the real one does not.
	g.token = reply{http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Bad code ` + theCode + ` for secret ` + clientSecret + `"}`}

	grant, err := g.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID)

	if err == nil {
		t.Fatal("err = nil, want the refusal reported")
	}
	if grant != (Grant{}) {
		t.Errorf("grant = %+v, want nothing to save", grant)
	}
	for _, secret := range []string{theCode, clientSecret} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("the error carries %q: %v", secret, err)
		}
	}
	if len(g.calls("/drive/v3/about"))+len(g.calls("/drive/v3/files/"+folderID)) != 0 {
		t.Error("Drive was asked although no access was granted")
	}
}

// written runs fn and returns everything it wrote to the standard log,
// standard output and standard error: what a Vercel function's log keeps.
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

func TestNothingSecretIsWrittenToTheFunctionsLog(t *testing.T) {
	granting, refusing := newFakeGoogle(t), newFakeGoogle(t)
	refusing.token = reply{http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Bad code ` + theCode + `"}`}

	output := written(t, func() {
		_, _ = granting.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID)
		_, _ = refusing.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID)
		_ = granting.consent(nil).Address(returnAddress, "the-signed-state")
	})

	for _, secret := range []string{theCode, clientSecret, newRefresh, newAccess, "the-signed-state"} {
		if strings.Contains(output, secret) {
			t.Errorf("the log carries %q:\n%s", secret, output)
		}
	}
}

// A failure to find out is never an answer: not "owns it", and not "does not
// own it" either, which would send the Admin looking for another account.
func TestAQuestionGoogleDoesNotAnswerIsAnError(t *testing.T) {
	const forbidden = `{"error":{"code":403,"message":"Rate limit exceeded","errors":[{"reason":"userRateLimitExceeded"}]}}`
	cases := []struct {
		name    string
		prepare func(*fakeGoogle)
	}{
		{"Drive refuses to name the account", func(g *fakeGoogle) { g.about = reply{http.StatusForbidden, forbidden} }},
		{"Drive names no account", func(g *fakeGoogle) { g.about = reply{http.StatusOK, `{}`} }},
		{"Drive refuses to describe the folder", func(g *fakeGoogle) { g.folder = reply{http.StatusForbidden, forbidden} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newFakeGoogle(t)
			c.prepare(g)

			grant, err := g.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID)

			if err == nil {
				t.Fatal("err = nil, want the failure reported")
			}
			if grant != (Grant{}) {
				t.Errorf("grant = %+v, want nothing to save", grant)
			}
			if strings.Contains(err.Error(), newRefresh) || strings.Contains(err.Error(), newAccess) {
				t.Errorf("the error carries a token: %v", err)
			}
		})
	}
}

// Ownership is the only server-side gate on a Reconnect (docs/adr/0004):
// the granting account must own the folder, in its own My Drive.
func TestOnlyTheOwnerOfAMyDriveFolderOwnsIt(t *testing.T) {
	const notFound = `{"error":{"code":404,"message":"File not found: household-folder.","errors":[{"reason":"notFound"}]}}`
	cases := []struct {
		name   string
		folder reply
		owns   bool
	}{
		{"the owner", reply{http.StatusOK, ownedFolder}, true},
		{"an editor the folder was shared with", reply{http.StatusOK, `{"id":"` + folderID + `","ownedByMe":false}`}, false},
		{"an answer that does not say who owns it", reply{http.StatusOK, `{"id":"` + folderID + `"}`}, false},
		{"a folder inside a Shared Drive", reply{http.StatusOK, `{"id":"` + folderID + `","ownedByMe":false,"driveId":"0AFshared"}`}, false},
		{"a Shared Drive folder that claims an owner", reply{http.StatusOK, `{"id":"` + folderID + `","ownedByMe":true,"driveId":"0AFshared"}`}, false},
		{"an account that cannot see the folder", reply{http.StatusNotFound, notFound}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newFakeGoogle(t)
			g.folder = c.folder

			grant, err := g.consent(nil).Exchange(t.Context(), returnAddress, theCode, folderID)

			if err != nil {
				t.Fatalf("err = %v, want an answer about ownership", err)
			}
			if grant.OwnsFolder != c.owns {
				t.Errorf("OwnsFolder = %v, want %v", grant.OwnsFolder, c.owns)
			}
			if grant.Email != "admin@example.com" {
				t.Errorf("Email = %q, want the granting account named either way", grant.Email)
			}
		})
	}
}

func TestTheConsentAddressAsksGoogleForALastingGrantOfTheTwoScopes(t *testing.T) {
	address := New(config, http.DefaultClient).Address(returnAddress, "the-signed-state")

	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Scheme + "://" + u.Host + u.Path; got != "https://accounts.google.com/o/oauth2/auth" {
		t.Errorf("consent screen = %q, want Google's own", got)
	}
	want := url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {returnAddress},
		"response_type": {"code"},
		"scope":         {"https://www.googleapis.com/auth/drive https://www.googleapis.com/auth/spreadsheets"},
		"state":         {"the-signed-state"},
		// Offline access with the consent prompt forced is what makes Google
		// issue a refresh token every time, not only on the first grant.
		// The account chooser is forced too: without it a phone signed in to
		// one Google account goes straight to consent as that account, and
		// an Admin who picked the wrong one could never pick another.
		"access_type": {"offline"},
		"prompt":      {"select_account consent"},
	}
	if got := u.Query(); got.Encode() != want.Encode() {
		t.Errorf("parameters =\n  %v\nwant\n  %v", got, want)
	}
	if strings.Contains(address, clientSecret) {
		t.Error("the consent address carries the client secret")
	}
}
