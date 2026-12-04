package googleclient

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

// The two Google Connections a deployment can hold: the one first-time setup
// put in GOOGLE_REFRESH_TOKEN and the one a Reconnect stored.
const (
	fromTheEnvironment = "1//0from-the-environment"
	fromAReconnect     = "1//0from-a-reconnect"
)

// holding returns a Connection Store a Reconnect has saved refreshToken to.
func holding(t *testing.T, refreshToken string) *connectionstore.Memory {
	t.Helper()
	store := connectionstore.NewMemory()
	reconnect(t, store, refreshToken)
	store.Credentials = nil
	return store
}

// reconnect saves refreshToken to store, as a Reconnect handled by another
// function instance would.
func reconnect(t *testing.T, store *connectionstore.Memory, refreshToken string) {
	t.Helper()
	err := store.Save(context.Background(), connectionstore.Connection{
		RefreshToken:  refreshToken,
		Email:         "admin@example.com",
		ReconnectedAt: time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTheStoredGoogleConnectionIsUsedBeforeTheEnvironmentVariable(t *testing.T) {
	google := newFakeGoogle(t)
	store := holding(t, fromAReconnect)

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromAReconnect}) {
		t.Errorf("refresh tokens presented to Google = %q, want only the stored one", got)
	}
}

// The Connection Store's credential is valid for one request only and
// travels in that request's context, so that is the context the store must
// be read with.
func TestTheConnectionStoreIsReadWithTheRequestsCredential(t *testing.T) {
	google := newFakeGoogle(t)
	store := holding(t, fromAReconnect)
	ctx := connectionstore.WithCredential(context.Background(), "eyJ.function.oidc")

	if _, err := google.request(ctx, fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(store.Credentials, []string{"eyJ.function.oidc"}) {
		t.Errorf("credentials the store was read with = %q, want the request's, once", store.Credentials)
	}
}

// One read per cold start keeps a Household well inside the store's monthly
// quota (spec, "Further Notes").
func TestAFunctionInstanceLoadsTheStoredGoogleConnectionOnceAndKeepsIt(t *testing.T) {
	google := newFakeGoogle(t)
	store := holding(t, fromAReconnect)

	for range 3 {
		if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
			t.Fatal(err)
		}
	}

	if store.Loads != 1 || store.FreshLoads != 0 {
		t.Errorf("Loads = %d FreshLoads = %d over three requests, want one load and no fresh one", store.Loads, store.FreshLoads)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromAReconnect}) {
		t.Errorf("refresh tokens presented to Google = %q, want the stored one, once", got)
	}
}

// First-time setup is unchanged: a Household that has never Reconnected runs
// on the environment variable (spec, user story 36).
func TestWithNothingStoredTheEnvironmentVariableIsUsed(t *testing.T) {
	google := newFakeGoogle(t)
	store := connectionstore.NewMemory()

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromTheEnvironment}) {
		t.Errorf("refresh tokens presented to Google = %q, want only GOOGLE_REFRESH_TOKEN", got)
	}
}

// Re-running the setup wizard still rescues a Household whose stored Google
// Connection has died (spec, user story 37). The fresh read comes first: it
// is the only way to learn of a Reconnect another instance handled.
func TestWhenGoogleRejectsTheStoredOneItIsLoadedAgainFreshBeforeTheEnvironmentVariableIsUsed(t *testing.T) {
	google := newFakeGoogle(t)
	google.rejects(fromAReconnect)
	store := holding(t, fromAReconnect)
	ctx := connectionstore.WithCredential(context.Background(), "eyJ.function.oidc")

	token, err := google.request(ctx, fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromAReconnect, fromTheEnvironment}) {
		t.Errorf("refresh tokens presented to Google = %q, want the stored one, then GOOGLE_REFRESH_TOKEN", got)
	}
	if store.Loads != 1 || store.FreshLoads != 1 {
		t.Errorf("Loads = %d FreshLoads = %d, want the first load and one fresh one", store.Loads, store.FreshLoads)
	}
	if !slices.Equal(store.Credentials, []string{"eyJ.function.oidc", "eyJ.function.oidc"}) {
		t.Errorf("credentials the store was read with = %q, want the request's both times", store.Credentials)
	}
}

// A Household rescued by re-running the wizard may run on the environment
// variable for months with a dead Google Connection still in the store.
// Asking Google about it, and reading the store, on every request would
// slow each one down and spend the store's monthly quota.
func TestAnInstanceStopsOfferingGoogleAStoredOneGoogleHasRejected(t *testing.T) {
	google := newFakeGoogle(t)
	google.expiresIn = 1
	google.rejects(fromAReconnect)
	store := holding(t, fromAReconnect)

	for range 3 {
		if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{fromAReconnect, fromTheEnvironment, fromTheEnvironment, fromTheEnvironment}
	if got := google.presented(); !slices.Equal(got, want) {
		t.Errorf("refresh tokens presented to Google = %q, want the stored one once, then GOOGLE_REFRESH_TOKEN for each request", got)
	}
	if store.Loads != 1 || store.FreshLoads != 1 {
		t.Errorf("Loads = %d FreshLoads = %d over three requests, want the first load and one fresh one", store.Loads, store.FreshLoads)
	}
}

// A Reconnect is handled by one function instance; the others were already
// warm and holding the Google Connection it replaced. They learn of the new
// one the moment Google rejects theirs, with no deploy (spec, user stories
// 17 and 40).
func TestAWarmInstancePicksUpAReconnectMadeElsewhere(t *testing.T) {
	const replaced = "1//0replaced-by-the-reconnect"
	google := newFakeGoogle(t)
	google.expiresIn = 1
	store := holding(t, replaced)
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	google.rejects(replaced)
	reconnect(t, store, fromAReconnect)

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{replaced, replaced, fromAReconnect}) {
		t.Errorf("refresh tokens presented to Google = %q, want the replaced one twice, then the Reconnect's", got)
	}

	// From then on the instance holds the new one: the next request neither
	// offers Google the replaced one nor reads the store.
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	if got := google.presented(); !slices.Equal(got, []string{replaced, replaced, fromAReconnect, fromAReconnect}) {
		t.Errorf("refresh tokens presented to Google = %q, want the Reconnect's again for the next request", got)
	}
	if store.Loads != 1 || store.FreshLoads != 1 {
		t.Errorf("Loads = %d FreshLoads = %d, want the first load and the one fresh one", store.Loads, store.FreshLoads)
	}
}

func TestWhenGoogleRejectsEveryCandidateTheGoogleConnectionIsDisconnected(t *testing.T) {
	google := newFakeGoogle(t)
	google.rejects(fromAReconnect, fromTheEnvironment)
	store := holding(t, fromAReconnect)

	_, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if !errors.Is(err, ErrDisconnected) {
		t.Fatalf("err = %v, want ErrDisconnected", err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromAReconnect, fromTheEnvironment}) {
		t.Errorf("refresh tokens presented to Google = %q, want the stored one, then GOOGLE_REFRESH_TOKEN", got)
	}
}

// The outage the spec starts from: nothing stored yet, GOOGLE_REFRESH_TOKEN
// dead, and every instance already warm and knowing the store was empty.
// The Admin's first Reconnect has to reach those instances too, so one that
// is about to say "disconnected" reads the store fresh before it does.
func TestAnInstanceThatFoundNothingStoredPicksUpTheFirstReconnect(t *testing.T) {
	google := newFakeGoogle(t)
	google.rejects(fromTheEnvironment)
	store := connectionstore.NewMemory()
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("before the Reconnect: err = %v, want ErrDisconnected", err)
	}
	reconnect(t, store, fromAReconnect)

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromTheEnvironment, fromTheEnvironment, fromAReconnect}) {
		t.Errorf("refresh tokens presented to Google = %q, want GOOGLE_REFRESH_TOKEN for each request, then the Reconnect's", got)
	}

	// The instance now holds the Reconnect's: the next request is served
	// without asking the store or offering Google the dead variable.
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	if got := google.presented(); len(got) != 3 {
		t.Errorf("refresh tokens presented to Google = %q, want nothing more for the next request", got)
	}
	if store.Loads != 1 || store.FreshLoads != 2 {
		t.Errorf("Loads = %d FreshLoads = %d, want the first load and one fresh one per disconnected answer", store.Loads, store.FreshLoads)
	}
}

// Only `invalid_grant` says a Google Connection is dead. When Google is the
// one in trouble, offering it another Google Connection would not help and
// reading the store again would spend its quota for nothing.
func TestAnotherFailureFromGoogleNeitherFallsBackNorReadsTheStoreAgain(t *testing.T) {
	for name, fails := range map[string]func(*fakeGoogle){
		"an outage at Google": func(g *fakeGoogle) {
			g.refuses(http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`)
		},
		"a server error": func(g *fakeGoogle) { g.refuses(http.StatusInternalServerError, `Internal Server Error`) },
		"a rate limit":   func(g *fakeGoogle) { g.refuses(http.StatusTooManyRequests, `{"error":"rate_limit_exceeded"}`) },
		"no network":     func(g *fakeGoogle) { g.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			google := newFakeGoogle(t)
			store := holding(t, fromAReconnect)
			fails(google)

			_, err := google.request(context.Background(), fromTheEnvironment, store).Token()

			if err == nil || errors.Is(err, ErrDisconnected) {
				t.Errorf("err = %v, want Google's failure, which is not ErrDisconnected", err)
			}
			if got := google.presented(); slices.Contains(got, fromTheEnvironment) {
				t.Errorf("refresh tokens presented to Google = %q, want GOOGLE_REFRESH_TOKEN left out of it", got)
			}
			if store.FreshLoads != 0 {
				t.Errorf("FreshLoads = %d, want the store left alone", store.FreshLoads)
			}
		})
	}
}

// logs captures what is logged for the rest of the test.
func logs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var captured bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&captured)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &captured
}

// A storage outage or an exceeded quota must not take the Household down
// (spec, user story 38), and must leave a trace for whoever looks into it.
func TestAStoreThatCannotBeReadIsLoggedAndTheEnvironmentVariableIsUsed(t *testing.T) {
	google := newFakeGoogle(t)
	store := holding(t, fromAReconnect)
	store.LoadErr = errors.New("blob: 503 store unavailable")
	logged := logs(t)

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromTheEnvironment}) {
		t.Errorf("refresh tokens presented to Google = %q, want only GOOGLE_REFRESH_TOKEN", got)
	}
	line := logged.String()
	if !strings.Contains(line, "Connection Store") || !strings.Contains(line, "blob: 503 store unavailable") {
		t.Errorf("logged %q, want a line saying the Connection Store could not be read and why", line)
	}
	if strings.Count(line, "\n") != 1 || strings.Contains(line, fromTheEnvironment) || strings.Contains(line, fromAReconnect) {
		t.Errorf("logged %q, want one line and no refresh token in it", line)
	}
}

// The same holds for the fresh read made after a rejection: the store going
// away between the two reads still leaves the environment variable.
func TestAFreshReadThatFailsIsLoggedAndTheEnvironmentVariableIsUsed(t *testing.T) {
	google := newFakeGoogle(t)
	google.expiresIn = 1
	store := holding(t, fromAReconnect)
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	google.rejects(fromAReconnect)
	store.LoadErr = errors.New("blob: 403 store locked")
	logged := logs(t)

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromAReconnect, fromAReconnect, fromTheEnvironment}) {
		t.Errorf("refresh tokens presented to Google = %q, want the stored one twice, then GOOGLE_REFRESH_TOKEN", got)
	}
	line := logged.String()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, "blob: 403 store locked") {
		t.Errorf("logged %q, want one line saying why the Connection Store could not be read", line)
	}
}

// A developer may leave a hand-edited local file with no refresh token in
// it. That is nothing stored, not a Google Connection to offer Google.
func TestAStoredGoogleConnectionWithoutARefreshTokenCountsAsNothingStored(t *testing.T) {
	google := newFakeGoogle(t)
	store := holding(t, "")

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromTheEnvironment}) {
		t.Errorf("refresh tokens presented to Google = %q, want only GOOGLE_REFRESH_TOKEN", got)
	}
}
