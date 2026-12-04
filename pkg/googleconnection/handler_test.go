package googleconnection_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/googleconnection"
	"github.com/nayan9229/ExpenseManager/pkg/googleconsent"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

const (
	jwtSecret       = "test-secret-at-least-32-characters-long"
	householdFolder = "household-folder"
	appHost         = "family.example"
)

// fixture is the google-connection function wired to an in-memory
// Connection Store and a fake Google consent, on a Production deployment.
type fixture struct {
	consent *googleconsent.Fake
	store   *connectionstore.Memory
	srv     *httptest.Server
	// reconnections are the Google Connections the function said it had
	// just saved, in order.
	reconnections []connectionstore.Connection
}

// newFixture starts the function. Each configure may change the Service
// before it starts serving (a Preview deployment, one with no store).
func newFixture(t *testing.T, configure ...func(*googleconnection.Service)) *fixture {
	t.Helper()
	t.Setenv("JWT_SECRET", jwtSecret)
	f := &fixture{consent: googleconsent.NewFake(), store: connectionstore.NewMemory()}
	svc := googleconnection.Service{
		Consent:     f.consent,
		Connections: connectionstore.Choice{Kind: connectionstore.Blob, Store: f.store},
		FolderID:    householdFolder,
		Reconnected: func(conn connectionstore.Connection) { f.reconnections = append(f.reconnections, conn) },
	}
	for _, change := range configure {
		change(&svc)
	}
	f.srv = httptest.NewServer(svc.Handler())
	t.Cleanup(f.srv.Close)
	return f
}

// answer is one response from the function. body is the decoded JSON
// object, nil when the response was not one.
type answer struct {
	status int
	header http.Header
	raw    string
	body   map[string]any
}

// paired gives a request the Session cookie of a paired device.
func paired(t *testing.T) func(*http.Request) {
	t.Helper()
	now := time.Now()
	token, err := session.Sign([]byte(jwtSecret), session.Claims{DeviceID: "dev-1", IssuedAt: now.Unix(), ExpiresAt: now.Add(session.Lifetime).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: session.CookieName, Value: token}) }
}

// send makes one request to the function as a browser that reached the app
// at https://family.example, without following a redirect. query is the raw
// query string; each prepare may add a cookie or headers.
func (f *fixture) send(t *testing.T, method, query string, prepare ...func(*http.Request)) answer {
	t.Helper()
	return sendTo(t, f.srv, method, query, prepare...)
}

func sendTo(t *testing.T, srv *httptest.Server, method, query string, prepare ...func(*http.Request)) answer {
	t.Helper()
	target := srv.URL + "/api/google-connection"
	if query != "" {
		target += "?" + query
	}
	req, err := http.NewRequest(method, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = appHost
	for _, change := range prepare {
		change(req)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	a := answer{status: res.StatusCode, header: res.Header, raw: string(raw)}
	_ = json.Unmarshal(raw, &a.body)
	return a
}

func TestStatusNamesTheGoogleAccountTheHouseholdIsConnectedAs(t *testing.T) {
	f := newFixture(t)
	f.consent.Email = "admin@example.com"

	a := f.send(t, http.MethodGet, "", paired(t))

	want := map[string]any{"connected": true, "email": "admin@example.com", "canReconnect": true}
	if a.status != http.StatusOK || !reflect.DeepEqual(a.body, want) {
		t.Fatalf("status = %d body = %s, want 200 %v", a.status, a.raw, want)
	}
}

// A dead Google Connection is an answer here, not a failure: the app asks
// this function precisely to find out.
func TestStatusSaysDisconnectedWhenTheGoogleConnectionIsDead(t *testing.T) {
	f := newFixture(t)
	f.consent.Err = fmt.Errorf("drive: about: %w: oauth2: \"invalid_grant\"", googleclient.ErrDisconnected)

	a := f.send(t, http.MethodGet, "", paired(t))

	want := map[string]any{"connected": false, "email": nil, "canReconnect": true}
	if a.status != http.StatusOK || !reflect.DeepEqual(a.body, want) {
		t.Fatalf("status = %d body = %s, want 200 %v", a.status, a.raw, want)
	}
}

// A Google that cannot be asked is not a disconnected one: the Admin must
// not be told to Reconnect for an outage.
func TestStatusReportsAnotherGoogleFailureAsAFailure(t *testing.T) {
	f := newFixture(t)
	f.consent.Err = errors.New("googleapi: Error 403: Rate limit exceeded")

	a := f.send(t, http.MethodGet, "", paired(t))

	if a.status != http.StatusBadGateway || a.body["code"] != "GOOGLE_ERROR" {
		t.Fatalf("status = %d body = %s, want 502 GOOGLE_ERROR", a.status, a.raw)
	}
	if _, answered := a.body["connected"]; answered {
		t.Errorf("body = %s, want no claim about the Google Connection", a.raw)
	}
}

// preview and noStore are the two deployments a Reconnect cannot be made on.
func preview(s *googleconnection.Service) { s.Preview = true }
func noStore(s *googleconnection.Service) { s.Connections = connectionstore.Choice{} }

func TestStatusOffersReconnectOnlyWhereItCanComplete(t *testing.T) {
	cases := []struct {
		name         string
		configure    []func(*googleconnection.Service)
		canReconnect bool
	}{
		{"Production with a Connection Store", nil, true},
		{"local development with its file", []func(*googleconnection.Service){func(s *googleconnection.Service) { s.Connections.Kind = connectionstore.LocalFile }}, true},
		{"a Preview deployment", []func(*googleconnection.Service){preview}, false},
		{"a deployment with no Connection Store", []func(*googleconnection.Service){noStore}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, c.configure...)
			f.consent.Email = "admin@example.com"

			a := f.send(t, http.MethodGet, "", paired(t))

			want := map[string]any{"connected": true, "email": "admin@example.com", "canReconnect": c.canReconnect}
			if a.status != http.StatusOK || !reflect.DeepEqual(a.body, want) {
				t.Fatalf("status = %d body = %s, want 200 %v", a.status, a.raw, want)
			}
		})
		// The app shows its Reconnect Google button on the disconnected
		// message only when this says it can, so it must be as truthful then.
		t.Run(c.name+", disconnected", func(t *testing.T) {
			f := newFixture(t, c.configure...)
			f.consent.Err = googleclient.ErrDisconnected

			a := f.send(t, http.MethodGet, "", paired(t))

			want := map[string]any{"connected": false, "email": nil, "canReconnect": c.canReconnect}
			if a.status != http.StatusOK || !reflect.DeepEqual(a.body, want) {
				t.Fatalf("status = %d body = %s, want 200 %v", a.status, a.raw, want)
			}
		})
	}
}

// start begins a Reconnect as a paired device and returns the consent
// address it was given, parsed.
func (f *fixture) start(t *testing.T, prepare ...func(*http.Request)) *url.URL {
	t.Helper()
	a := f.send(t, http.MethodPost, "", append(prepare, paired(t))...)
	if a.status != http.StatusOK {
		t.Fatalf("start: status = %d body = %s, want 200", a.status, a.raw)
	}
	address, _ := a.body["url"].(string)
	u, err := url.Parse(address)
	if err != nil || address == "" {
		t.Fatalf("start: url = %q (%v), want an address", address, err)
	}
	return u
}

func TestStartAnswersWithGooglesConsentAddressLeadingBackToThisFunction(t *testing.T) {
	f := newFixture(t)

	a := f.send(t, http.MethodPost, "", paired(t))

	if a.status != http.StatusOK || len(a.body) != 1 {
		t.Fatalf("status = %d body = %s, want 200 with only `url`", a.status, a.raw)
	}
	address, _ := a.body["url"].(string)
	if !strings.HasPrefix(address, googleconsent.FakeConsentScreen+"?") {
		t.Fatalf("url = %q, want the consent screen's address", address)
	}
	// The app navigates the whole window here, and refuses anything that is
	// not an absolute web address.
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		t.Fatalf("url = %q (%v), want an absolute https address", address, err)
	}
	if got := u.Query().Get("redirect_uri"); got != "https://family.example/api/google-connection" {
		t.Errorf("return address = %q, want this function on the app's own origin", got)
	}
	if cc := a.header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
}

func TestTheStateIsSignedForReconnectAndLivesTenMinutes(t *testing.T) {
	f := newFixture(t)
	before := time.Now()

	state := f.start(t).Query().Get("state")

	secret := []byte(jwtSecret)
	if err := session.VerifyState(secret, googleconnection.StatePurpose, state, before.Add(10*time.Minute-2*time.Second)); err != nil {
		t.Errorf("just under ten minutes after Start: %v, want the state still good", err)
	}
	if err := session.VerifyState(secret, googleconnection.StatePurpose, state, time.Now().Add(10*time.Minute+time.Second)); !errors.Is(err, session.ErrExpired) {
		t.Errorf("just over ten minutes after Start: err = %v, want ErrExpired", err)
	}
}

// The return address is built the way the pairing link is: from the scheme
// and host the browser used, as the proxy in front of the function reports
// them.
func TestTheReturnAddressFollowsTheForwardedOrigin(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(*http.Request)
		want    string
	}{
		{"vercel dev on localhost", func(r *http.Request) {
			r.Host = "localhost:3000"
			r.Header.Set("X-Forwarded-Proto", "http")
		}, "http://localhost:3000/api/google-connection"},
		{"a proxy naming the host the browser asked for", func(r *http.Request) {
			r.Host = "internal.vercel.invalid"
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("X-Forwarded-Host", "family.example")
		}, "https://family.example/api/google-connection"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)

			got := f.start(t, c.prepare).Query().Get("redirect_uri")

			if got != c.want {
				t.Errorf("return address = %q, want %q", got, c.want)
			}
		})
	}
}

func TestStartIsRefusedWhereAReconnectCannotComplete(t *testing.T) {
	cases := map[string]func(*googleconnection.Service){
		"a Preview deployment":                  preview,
		"a deployment with no Connection Store": noStore,
	}
	for name, configure := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, configure)

			a := f.send(t, http.MethodPost, "", paired(t))

			if a.status != http.StatusConflict || a.body["code"] != "RECONNECT_UNAVAILABLE" {
				t.Fatalf("status = %d body = %s, want 409 RECONNECT_UNAVAILABLE", a.status, a.raw)
			}
			if strings.Contains(a.raw, googleconsent.FakeConsentScreen) {
				t.Errorf("body = %s, want no consent address", a.raw)
			}
		})
	}
}

// The `state` travels through Google and the address bar, so it must never
// open the app the way a paired device's Session does.
func TestAStateIsNeverAcceptedAsASession(t *testing.T) {
	f := newFixture(t)
	f.consent.Email = "admin@example.com"
	state := f.start(t).Query().Get("state")
	asSession := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: session.CookieName, Value: state}) }

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		a := f.send(t, method, "", asSession)

		if a.status != http.StatusUnauthorized || a.body["code"] != "NOT_PAIRED" {
			t.Errorf("%s with the state as the Session cookie: status = %d body = %s, want 401 NOT_PAIRED", method, a.status, a.raw)
		}
	}
	if _, err := session.Verify([]byte(jwtSecret), state, time.Now()); !errors.Is(err, session.ErrInvalid) {
		t.Errorf("session.Verify(state): err = %v, want ErrInvalid", err)
	}
}

func TestOnlyGetAndPostAreServed(t *testing.T) {
	f := newFixture(t)
	f.consent.Grant = googleconsent.Grant{RefreshToken: "1//new", Email: "admin@example.com", OwnsFolder: true}
	state := f.start(t).Query().Get("state")

	for _, method := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodHead} {
		for _, query := range []string{"", "code=4/0Code&state=" + state} {
			a := f.send(t, method, query, paired(t))

			if a.status != http.StatusMethodNotAllowed || a.header.Get("Allow") != "GET, POST" {
				t.Errorf("%s ?%s: status = %d Allow = %q, want 405 with Allow: GET, POST", method, query, a.status, a.header.Get("Allow"))
			}
			if method != http.MethodHead && a.body["code"] != "METHOD_NOT_ALLOWED" {
				t.Errorf("%s ?%s: body = %s, want METHOD_NOT_ALLOWED", method, query, a.raw)
			}
		}
	}
	if len(f.consent.Exchanges) != 0 {
		t.Errorf("exchanges = %+v, want none for a method that is not served", f.consent.Exchanges)
	}
}

// Like every guarded function, this one looks at the Session before the
// method: a device that is not paired learns nothing about what is served
// here, not even which methods. Only Google's return (a GET carrying its
// query) gets in without a Session.
func TestAnUnpairedDeviceIsRefusedBeforeItsMethodIsLookedAt(t *testing.T) {
	f := newFixture(t)
	f.consent.Grant = googleconsent.Grant{RefreshToken: "1//new", Email: "admin@example.com", OwnsFolder: true}
	state := f.start(t).Query().Get("state")

	for _, method := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodPost} {
		for _, query := range []string{"", "code=4/0Code&state=" + state, "error=access_denied&state=" + state} {
			a := f.send(t, method, query)

			if a.status != http.StatusUnauthorized || a.body["code"] != "NOT_PAIRED" {
				t.Errorf("%s ?%s: status = %d body = %s, want 401 NOT_PAIRED", method, query, a.status, a.raw)
			}
			if allow := a.header.Get("Allow"); allow != "" {
				t.Errorf("%s ?%s: Allow = %q, want an unpaired device not told which methods are served", method, query, allow)
			}
		}
	}
	if len(f.consent.Exchanges) != 0 {
		t.Errorf("exchanges = %+v, want none: only a GET is Google's return", f.consent.Exchanges)
	}
}

func TestAnUnpairedDeviceIsToldNothing(t *testing.T) {
	f := newFixture(t)
	f.consent.Email = "admin@example.com"

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		a := f.send(t, method, "")

		if a.status != http.StatusUnauthorized || a.body["code"] != "NOT_PAIRED" {
			t.Errorf("%s: status = %d body = %s, want 401 NOT_PAIRED", method, a.status, a.raw)
		}
		if strings.Contains(a.raw, "admin@example.com") || strings.Contains(a.raw, googleconsent.FakeConsentScreen) {
			t.Errorf("%s: body = %s, want neither the account nor a consent address", method, a.raw)
		}
	}
}
