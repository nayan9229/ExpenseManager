package googleclient

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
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
	store.Identities = nil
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

// The identity the Connection Store asks the function for is valid for one
// request only and travels in that request's context, so that is the
// context the store must be read with.
func TestTheConnectionStoreIsReadWithTheRequestsIdentity(t *testing.T) {
	google := newFakeGoogle(t)
	store := holding(t, fromAReconnect)
	ctx := connectionstore.WithIdentity(context.Background(), "eyJ.function.oidc")

	if _, err := google.request(ctx, fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(store.Identities, []string{"eyJ.function.oidc"}) {
		t.Errorf("identities the store was read with = %q, want the request's, once", store.Identities)
	}
}

// One read per cold start keeps a Household well inside the store's monthly
// quota (spec, "Further Notes"). A healthy instance never reads it again,
// however long it lives: there is no re-read on a timer.
func TestAFunctionInstanceLoadsTheStoredGoogleConnectionOnceAndKeepsIt(t *testing.T) {
	google := newFakeGoogle(t)
	store := holding(t, fromAReconnect)

	for range 3 {
		if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
			t.Fatal(err)
		}
		google.passes(20 * time.Minute)
	}

	if store.Loads != 1 {
		t.Errorf("the store was read %d times over three requests, want once", store.Loads)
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
// Connection has died (spec, user story 37). The store is read again first:
// that is the only way to learn of a Reconnect another instance handled.
func TestWhenGoogleRejectsTheStoredOneTheStoreIsReadAgainBeforeTheEnvironmentVariableIsUsed(t *testing.T) {
	google := newFakeGoogle(t)
	google.expiresIn = 1
	store := holding(t, fromAReconnect)
	first := connectionstore.WithIdentity(context.Background(), "eyJ.first-request.oidc")
	if _, err := google.request(first, fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	google.passes(time.Minute)
	google.rejects(fromAReconnect)
	second := connectionstore.WithIdentity(context.Background(), "eyJ.second-request.oidc")

	token, err := google.request(second, fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromAReconnect, fromAReconnect, fromTheEnvironment}) {
		t.Errorf("refresh tokens presented to Google = %q, want the stored one for each request, then GOOGLE_REFRESH_TOKEN", got)
	}
	if store.Loads != 2 {
		t.Errorf("the store was read %d times, want the first read and one more after the rejection", store.Loads)
	}
	if !slices.Equal(store.Identities, []string{"eyJ.first-request.oidc", "eyJ.second-request.oidc"}) {
		t.Errorf("identities the store was read with = %q, want each request's own", store.Identities)
	}
}

// What the store held a moment ago is what it holds now: a rejection that
// comes within ten seconds of the instance's last read (on a cold start, the
// read the same request has just made) does not spend another.
func TestAStoredOneRejectedWithinTenSecondsOfAReadIsNotReadAgain(t *testing.T) {
	google := newFakeGoogle(t)
	google.rejects(fromAReconnect)
	store := holding(t, fromAReconnect)

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromAReconnect, fromTheEnvironment}) {
		t.Errorf("refresh tokens presented to Google = %q, want the stored one, then GOOGLE_REFRESH_TOKEN", got)
	}
	if store.Loads != 1 {
		t.Errorf("the store was read %d times by one request to a cold instance, want once", store.Loads)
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
		google.passes(time.Minute)
	}

	want := []string{fromAReconnect, fromTheEnvironment, fromTheEnvironment, fromTheEnvironment}
	if got := google.presented(); !slices.Equal(got, want) {
		t.Errorf("refresh tokens presented to Google = %q, want the stored one once, then GOOGLE_REFRESH_TOKEN for each request", got)
	}
	if store.Loads != 1 {
		t.Errorf("the store was read %d times over three requests, want once", store.Loads)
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
	google.passes(time.Hour)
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
	google.passes(time.Hour)
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	if got := google.presented(); !slices.Equal(got, []string{replaced, replaced, fromAReconnect, fromAReconnect}) {
		t.Errorf("refresh tokens presented to Google = %q, want the Reconnect's again for the next request", got)
	}
	if store.Loads != 2 {
		t.Errorf("the store was read %d times, want the first read and the one after the rejection", store.Loads)
	}
}

// The instance that handled a Reconnect is the one the Admin's next request
// normally reaches, and it has to answer as the account just connected
// (spec, user story 15). It was told what it saved, so it uses that at once:
// it does not wait for Google to reject what it held, which on a healthy
// Household (a rehearsal Reconnect) would be never.
func TestAnInstanceToldOfAReconnectItSavedUsesItAtOnce(t *testing.T) {
	const replaced = "1//0replaced-by-the-reconnect"
	google := newFakeGoogle(t)
	google.expiresIn = 1
	store := holding(t, replaced)
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	saved := connectionstore.Connection{RefreshToken: fromAReconnect, Email: "admin@example.com", ReconnectedAt: time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)}
	if err := store.Save(context.Background(), saved); err != nil {
		t.Fatal(err)
	}

	google.request(context.Background(), fromTheEnvironment, store).Reconnected(saved)

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()
	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{replaced, fromAReconnect}) {
		t.Errorf("refresh tokens presented to Google = %q, want the replaced one before the Reconnect and the Reconnect's after", got)
	}
	if store.Loads != 1 {
		t.Errorf("the store was read %d times, want only the cold start's read: the instance knows what it saved", store.Loads)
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

// deadStores are the three things a cold instance can find in the store of
// a Household whose Google Connection is dead.
func deadStores(t *testing.T, google *fakeGoogle) map[string]*connectionstore.Memory {
	t.Helper()
	google.rejects(fromAReconnect, fromTheEnvironment)
	unreadable := connectionstore.NewMemory()
	unreadable.LoadErr = errors.New("blob: 503 store unavailable")
	return map[string]*connectionstore.Memory{
		"a stored one Google rejects": holding(t, fromAReconnect),
		"nothing stored":              connectionstore.NewMemory(),
		"a store that cannot be read": unreadable,
	}
}

// The store's plan allows 10,000 reads a month and locks the store for 30
// days beyond that, which would stop a Reconnect from being saved. While the
// Google Connection is dead every request fails and phones keep retrying,
// often against an instance that has just started: each such request may
// spend one read and no more.
func TestAColdInstanceWithADeadGoogleConnectionReadsTheStoreOnceForARequest(t *testing.T) {
	logs(t)
	google := newFakeGoogle(t)
	for name, store := range deadStores(t, google) {
		t.Run(name, func(t *testing.T) {
			coldStart()

			_, err := google.request(context.Background(), fromTheEnvironment, store).Token()

			if !errors.Is(err, ErrDisconnected) {
				t.Fatalf("err = %v, want ErrDisconnected", err)
			}
			if store.Loads != 1 {
				t.Errorf("the store was read %d times by one request to a cold instance, want once", store.Loads)
			}
		})
	}
}

// A warm instance looks again for a Reconnect made elsewhere, but not on
// every request: however many arrive, it reads the store at most once in
// ten seconds, so the burst of calls one Sync makes is one read.
func TestWhileDisconnectedAWarmInstanceReadsTheStoreAtMostOnceInTenSeconds(t *testing.T) {
	logs(t)
	google := newFakeGoogle(t)
	for name, store := range deadStores(t, google) {
		t.Run(name, func(t *testing.T) {
			coldStart()
			burst := func() {
				t.Helper()
				for range 5 {
					if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); !errors.Is(err, ErrDisconnected) {
						t.Fatalf("err = %v, want ErrDisconnected", err)
					}
				}
			}

			burst()
			google.passes(9 * time.Second)
			burst()
			if store.Loads != 1 {
				t.Fatalf("the store was read %d times in the first nine seconds, want only the cold start's read", store.Loads)
			}

			google.passes(time.Second)
			burst()
			google.passes(9 * time.Second)
			burst()
			if store.Loads != 2 {
				t.Fatalf("the store was read %d times in nineteen seconds, want twice", store.Loads)
			}

			google.passes(time.Second)
			burst()
			if store.Loads != 3 {
				t.Errorf("the store was read %d times in twenty seconds, want three times", store.Loads)
			}
		})
	}
}

// One request is one read at most, even when Google is so slow to answer
// that more than ten seconds pass while the request is being served.
func TestOneRequestNeverReadsTheStoreTwiceHoweverLongGoogleTakes(t *testing.T) {
	google := newFakeGoogle(t)
	google.expiresIn = 1
	store := holding(t, fromAReconnect)
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	google.passes(time.Minute)
	google.rejects(fromAReconnect, fromTheEnvironment)
	google.takes(11 * time.Second)

	_, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if !errors.Is(err, ErrDisconnected) {
		t.Fatalf("err = %v, want ErrDisconnected", err)
	}
	if store.Loads != 2 {
		t.Errorf("the store was read %d times, want the cold start's read and one for the second request", store.Loads)
	}
}

// Requests that reach an instance at the same moment share its one read.
func TestRequestsArrivingTogetherShareOneRead(t *testing.T) {
	google := newFakeGoogle(t)
	google.rejects(fromTheEnvironment)
	store := connectionstore.NewMemory()

	var together sync.WaitGroup
	for range 8 {
		together.Go(func() {
			if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); !errors.Is(err, ErrDisconnected) {
				t.Errorf("err = %v, want ErrDisconnected", err)
			}
		})
	}
	together.Wait()

	if store.Loads != 1 {
		t.Errorf("the store was read %d times by eight simultaneous requests, want once", store.Loads)
	}
}

// The outage the spec starts from: nothing stored yet, GOOGLE_REFRESH_TOKEN
// dead, and every instance already warm and knowing the store was empty.
// The Admin's first Reconnect has to reach those instances too, within
// seconds (spec, user story 40): one that is about to say "disconnected"
// reads the store again first, unless it has read it in the last ten
// seconds.
func TestAnInstanceThatFoundNothingStoredPicksUpTheFirstReconnect(t *testing.T) {
	google := newFakeGoogle(t)
	google.rejects(fromTheEnvironment)
	store := connectionstore.NewMemory()
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("before the Reconnect: err = %v, want ErrDisconnected", err)
	}
	google.passes(3 * time.Second)
	reconnect(t, store, fromAReconnect)
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("three seconds after the instance read the store: err = %v, want ErrDisconnected still", err)
	}
	google.passes(7 * time.Second)

	token, err := google.request(context.Background(), fromTheEnvironment, store).Token()

	if err != nil || token.AccessToken != "ya29.fresh" {
		t.Fatalf("ten seconds after the instance read the store: token = %+v err = %v, want the access token Google issued", token, err)
	}
	if got := google.presented(); !slices.Equal(got, []string{fromTheEnvironment, fromTheEnvironment, fromTheEnvironment, fromAReconnect}) {
		t.Errorf("refresh tokens presented to Google = %q, want GOOGLE_REFRESH_TOKEN for each request, then the Reconnect's", got)
	}

	// The instance now holds the Reconnect's: the next request is served
	// without asking the store or offering Google the dead variable.
	google.passes(time.Minute)
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	if got := google.presented(); len(got) != 4 {
		t.Errorf("refresh tokens presented to Google = %q, want nothing more for the next request", got)
	}
	if store.Loads != 2 {
		t.Errorf("the store was read %d times, want the cold start's read and the one that found the Reconnect", store.Loads)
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
			google.expiresIn = 1
			store := holding(t, fromAReconnect)
			if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
				t.Fatal(err)
			}
			google.passes(time.Minute)
			fails(google)

			_, err := google.request(context.Background(), fromTheEnvironment, store).Token()

			if err == nil || errors.Is(err, ErrDisconnected) {
				t.Errorf("err = %v, want Google's failure, which is not ErrDisconnected", err)
			}
			if got := google.presented(); slices.Contains(got, fromTheEnvironment) {
				t.Errorf("refresh tokens presented to Google = %q, want GOOGLE_REFRESH_TOKEN left out of it", got)
			}
			if store.Loads != 1 {
				t.Errorf("the store was read %d times, want only the cold start's read", store.Loads)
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

// The same holds for the read made after a rejection: the store going away
// between the two reads still leaves the environment variable.
func TestAReadAfterARejectionThatFailsIsLoggedAndTheEnvironmentVariableIsUsed(t *testing.T) {
	google := newFakeGoogle(t)
	google.expiresIn = 1
	store := holding(t, fromAReconnect)
	if _, err := google.request(context.Background(), fromTheEnvironment, store).Token(); err != nil {
		t.Fatal(err)
	}
	google.passes(time.Minute)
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
