package connectionstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The values the request-shape tests send. The store identifier has the
// form Vercel gives BLOB_STORE_ID: a `store_` prefix and mixed case.
const (
	testStoreID    = "store_AbC123xYz"
	testStoreHost  = "abc123xyz.private.blob.vercel-storage.com"
	testCredential = "eyJ.function.oidc-not-real"
)

// sent is one request as Vercel would have received it.
type sent struct {
	method, host, path, query string
	header                    http.Header
	body                      string
}

// fakeVercel stands in for the two hosts the Blob adapter talks to and
// answers as ticket 01 saw the real ones answer: the store's own host for
// reads, vercel.com for the write.
type fakeVercel struct {
	mu       sync.Mutex
	requests []sent
	objects  map[string]string
	// refusal, when set, is the status every request is answered with.
	refusal int
	// delay is how long the fake takes to answer.
	delay time.Duration
}

// answerAfter makes the fake take delay to answer every request.
func (f *fakeVercel) answerAfter(delay time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delay = delay
}

// refuseAll makes the fake answer every request with status, and with a
// body that repeats what it was sent: the worst an upstream error body
// could do to an adapter that copied it into its own error.
func (f *fakeVercel) refuseAll(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refusal = status
}

func (f *fakeVercel) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	delay := f.delay
	f.mu.Unlock()
	select {
	case <-time.After(delay):
	case <-r.Context().Done():
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, sent{r.Method, r.Host, r.URL.Path, r.URL.RawQuery, r.Header.Clone(), string(raw)})

	switch {
	case f.refusal != 0:
		refuse(w, f.refusal, "refused", "refused "+r.Header.Get("Authorization")+" sending "+strings.ReplaceAll(string(raw), `"`, `'`))
	case r.Method == http.MethodGet && strings.HasSuffix(r.Host, ".private.blob.vercel-storage.com"):
		object, stored := f.objects[strings.TrimPrefix(r.URL.Path, "/")]
		if !stored {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "Blob not found\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, object)
	case r.Method == http.MethodPut && r.Host == "vercel.com" && r.URL.Path == "/api/blob/":
		pathname := r.URL.Query().Get("pathname")
		_, exists := f.objects[pathname]
		switch {
		case r.Header.Get("Authorization") == "":
			refuse(w, http.StatusForbidden, "forbidden", "Cannot get token from authorization header or cookie")
		case r.Header.Get("x-api-version") == "":
			refuse(w, http.StatusBadRequest, "bad_request", "Invalid pathname")
		case r.Header.Get("x-vercel-blob-access") != "private":
			refuse(w, http.StatusBadRequest, "bad_request", "Cannot use public access on a private store.")
		case r.Header.Get("x-vercel-blob-store-id") == "":
			refuse(w, http.StatusForbidden, "forbidden", "Cannot get store id from token or header")
		case exists && r.Header.Get("x-allow-overwrite") != "1":
			refuse(w, http.StatusBadRequest, "bad_request", "This blob already exists, use `allowOverwrite: true`")
		default:
			f.objects[pathname] = string(raw)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"url":"https://`+testStoreHost+`/`+pathname+`","pathname":"`+pathname+`","contentType":"application/json","etag":"\"abc\""}`)
		}
	default:
		http.Error(w, "the fake does not serve "+r.Method+" "+r.Host+r.URL.Path, http.StatusTeapot)
	}
}

// refuse answers with the error envelope vercel.com uses.
func refuse(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"error":{"code":"`+code+`","message":"`+message+`"}}`)
}

// only returns the single request the fake received.
func (f *fakeVercel) only(t *testing.T) sent {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) != 1 {
		t.Fatalf("the store received %d requests, want 1: %+v", len(f.requests), f.requests)
	}
	return f.requests[0]
}

// toFake sends every request to the fake server whatever host it names, so
// the adapter builds the real addresses and the fake sees them. It refuses
// anything that is not https: the credential must never travel in the clear.
type toFake struct {
	t      *testing.T
	server *httptest.Server
}

func (f toFake) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" {
		f.t.Errorf("%s %s is not sent over https", r.Method, r.URL)
	}
	redirected := r.Clone(r.Context())
	redirected.Host = r.URL.Host
	redirected.URL.Scheme, redirected.URL.Host = "http", f.server.Listener.Addr().String()
	return http.DefaultTransport.RoundTrip(redirected)
}

// blobOnFake is the Blob adapter for testStoreID with its requests sent to
// a fake Vercel.
func blobOnFake(t *testing.T) (*blob, *fakeVercel) {
	t.Helper()
	fake := &fakeVercel{objects: map[string]string{}}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	store := newBlob(testStoreID)
	store.http = &http.Client{Transport: toFake{t, server}}
	return store, fake
}

// withCredential is a request's context carrying the function's credential.
func withCredential(t *testing.T) context.Context {
	t.Helper()
	return WithCredential(t.Context(), testCredential)
}

// storedObject is the stored Google Connection as the bytes in the store,
// and storedConnection is what it reads as.
const storedObject = `{"refreshToken":"1//0stored-not-real","email":"admin@example.com","reconnectedAt":"2026-12-04T09:30:00Z"}`

func storedConnection() Connection {
	return Connection{
		RefreshToken:  "1//0stored-not-real",
		Email:         "admin@example.com",
		ReconnectedAt: time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC),
	}
}

// Without `cache=0` Vercel serves the object from its CDN, which ticket 01
// saw hand back a replaced Google Connection for over a minute. The object
// is read once per cold start, so every read asks for the fresh form: Load
// as well as LoadFresh.
func TestEveryReadOfTheBlobStoreBypassesTheCache(t *testing.T) {
	reads := map[string]func(*blob, context.Context) (Connection, bool, error){
		"Load":      (*blob).Load,
		"LoadFresh": (*blob).LoadFresh,
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			store, fake := blobOnFake(t)
			fake.objects["google-connection.json"] = storedObject

			conn, found, err := read(store, withCredential(t))

			if err != nil || !found || conn != storedConnection() {
				t.Errorf("%s = %+v, %v, %v, want %+v", name, conn, found, err, storedConnection())
			}
			got := fake.only(t)
			if got.method != http.MethodGet || got.host != testStoreHost || got.path != "/google-connection.json" || got.query != "cache=0" {
				t.Errorf("read = %s %s%s?%s, want GET %s/google-connection.json?cache=0", got.method, got.host, got.path, got.query, testStoreHost)
			}
			if auth := got.header.Get("Authorization"); auth != "Bearer "+testCredential {
				t.Errorf("Authorization = %q, want the request's credential as a bearer", auth)
			}
		})
	}
}

// A Household that has never Reconnected has nothing in the store. Vercel
// answers 404 for a pathname never written (ticket 01), which is the normal
// "absent" answer, not a failure.
func TestReadingABlobStoreNothingWasSavedToAnswersAbsent(t *testing.T) {
	store, fake := blobOnFake(t)

	conn, found, err := store.Load(withCredential(t))
	freshConn, freshFound, freshErr := store.LoadFresh(withCredential(t))

	if err != nil || found || conn != (Connection{}) {
		t.Errorf("Load = %+v, %v, %v, want absent and no error", conn, found, err)
	}
	if freshErr != nil || freshFound || freshConn != (Connection{}) {
		t.Errorf("LoadFresh = %+v, %v, %v, want absent and no error", freshConn, freshFound, freshErr)
	}
	if len(fake.requests) != 2 {
		t.Errorf("the store received %d requests, want one for each read", len(fake.requests))
	}
}

// The write is the call ticket 01 proved on a Preview deployment; it is not
// a documented API, so its shape is pinned whole. Leaving out any of the
// first four `x-` headers is a refusal at Vercel.
func TestSavingSendsTheWriteVercelAccepts(t *testing.T) {
	store, fake := blobOnFake(t)

	err := store.Save(withCredential(t), storedConnection())

	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := fake.only(t)
	if got.method != http.MethodPut || got.host != "vercel.com" || got.path != "/api/blob/" || got.query != "pathname=google-connection.json" {
		t.Errorf("write = %s %s%s?%s, want PUT vercel.com/api/blob/?pathname=google-connection.json", got.method, got.host, got.path, got.query)
	}
	for name, want := range map[string]string{
		"Authorization":           "Bearer " + testCredential,
		"x-api-version":           "13",
		"x-vercel-blob-store-id":  "AbC123xYz",
		"x-vercel-blob-access":    "private",
		"x-allow-overwrite":       "1",
		"x-content-type":          "application/json",
		"x-cache-control-max-age": "60",
	} {
		if value := got.header.Get(name); value != want {
			t.Errorf("%s = %q, want %q", name, value, want)
		}
	}
	if got.body != storedObject {
		t.Errorf("body = %s, want %s", got.body, storedObject)
	}
}

// A second Reconnect replaces the first. Vercel refuses to write over an
// existing object unless the write says it may (ticket 01).
func TestSavingAgainReplacesTheStoredGoogleConnection(t *testing.T) {
	store, _ := blobOnFake(t)
	first, second := storedConnection(), storedConnection()
	second.RefreshToken, second.ReconnectedAt = "1//0second-not-real", second.ReconnectedAt.Add(time.Hour)

	if err := store.Save(withCredential(t), first); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	if err := store.Save(withCredential(t), second); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	conn, found, err := store.LoadFresh(withCredential(t))
	if err != nil || !found || conn != second {
		t.Errorf("LoadFresh = %+v, %v, %v, want the second one saved, %+v", conn, found, err, second)
	}
}

// Only 404 means absent. A store that refuses the read (403 for a
// credential it does not accept) or is down has not said the Household
// never Reconnected, so the resolver must hear "cannot be read".
func TestAReadTheBlobStoreRefusesIsAnErrorNotAbsent(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			store, fake := blobOnFake(t)
			fake.objects["google-connection.json"] = storedObject
			fake.refuseAll(status)

			conn, found, err := store.LoadFresh(withCredential(t))

			if err == nil || found || conn != (Connection{}) {
				t.Fatalf("LoadFresh = %+v, %v, %v, want an error and nothing else", conn, found, err)
			}
			if !strings.Contains(err.Error(), strconv.Itoa(status)) {
				t.Errorf("error = %q, want it to carry the status %d", err, status)
			}
			assertNoSecrets(t, err)
		})
	}
}

// A failed save must be reported as a failure (spec, user story 25): the
// Admin is never told a Reconnect worked when it was not stored.
func TestAWriteTheBlobStoreRefusesIsAnError(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusForbidden, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			store, fake := blobOnFake(t)
			fake.refuseAll(status)

			err := store.Save(withCredential(t), storedConnection())

			if err == nil {
				t.Fatal("Save reported success for a write the store refused")
			}
			if !strings.Contains(err.Error(), strconv.Itoa(status)) {
				t.Errorf("error = %q, want it to carry the status %d", err, status)
			}
			assertNoSecrets(t, err)
		})
	}
}

// The credential is the request's own (ticket 01: it arrives on a request
// header and nowhere else in the Go runtime). A call that carries none has
// nothing Vercel would accept, so it fails here, without spending one of
// the plan's Blob operations on a certain 403.
func TestWithoutACredentialNothingIsSentToTheBlobStore(t *testing.T) {
	t.Setenv("VERCEL_OIDC_TOKEN", "")
	store, fake := blobOnFake(t)
	fake.objects["google-connection.json"] = storedObject

	_, found, loadErr := store.Load(t.Context())
	_, foundFresh, freshErr := store.LoadFresh(t.Context())
	saveErr := store.Save(t.Context(), storedConnection())

	if loadErr == nil || freshErr == nil || saveErr == nil || found || foundFresh {
		t.Errorf("Load = %v, %v; LoadFresh = %v, %v; Save = %v; want three errors and nothing found", found, loadErr, foundFresh, freshErr, saveErr)
	}
	if len(fake.requests) != 0 {
		t.Errorf("the store received %d requests, want none: %+v", len(fake.requests), fake.requests)
	}
}

// Vercel documents VERCEL_OIDC_TOKEN as the other place a function finds
// its identity. Ticket 01 found it empty in the Go runtime, and says to
// keep it as the fallback for the day that changes.
func TestTheEnvironmentsCredentialIsUsedOnlyWhenTheRequestCarriedNone(t *testing.T) {
	t.Setenv("VERCEL_OIDC_TOKEN", "eyJ.environment.oidc-not-real")

	t.Run("no credential on the request", func(t *testing.T) {
		store, fake := blobOnFake(t)

		if _, _, err := store.Load(t.Context()); err != nil {
			t.Fatalf("Load: %v", err)
		}

		if auth := fake.only(t).header.Get("Authorization"); auth != "Bearer eyJ.environment.oidc-not-real" {
			t.Errorf("Authorization = %q, want the environment's credential", auth)
		}
	})
	t.Run("a credential on the request", func(t *testing.T) {
		store, fake := blobOnFake(t)

		if err := store.Save(withCredential(t), storedConnection()); err != nil {
			t.Fatalf("Save: %v", err)
		}

		if auth := fake.only(t).header.Get("Authorization"); auth != "Bearer "+testCredential {
			t.Errorf("Authorization = %q, want the request's credential", auth)
		}
	})
}

// The store is private but not ours alone: the Admin can put anything at
// the pathname from Vercel's dashboard. Something there that is not a
// Google Connection is "cannot be read", so the resolver falls back to the
// environment variable; it is never handed to Google as a refresh token.
func TestAnObjectThatIsNotAGoogleConnectionIsAnError(t *testing.T) {
	objects := map[string]string{
		"not JSON":              `1//0stored-not-real`,
		"cut short":             `{"refreshToken":"1//0stored-not-real","email":"admin@exa`,
		"a time that is not":    `{"refreshToken":"1//0stored-not-real","email":"admin@example.com","reconnectedAt":"1//0stored-not-real"}`,
		"no refresh token":      `{"email":"admin@example.com","reconnectedAt":"2026-12-04T09:30:00Z"}`,
		"a blank refresh token": `{"refreshToken":"  ","email":"admin@example.com","reconnectedAt":"2026-12-04T09:30:00Z"}`,
		"empty":                 ``,
	}
	for name, object := range objects {
		t.Run(name, func(t *testing.T) {
			store, fake := blobOnFake(t)
			fake.objects["google-connection.json"] = object

			conn, found, err := store.Load(withCredential(t))

			if err == nil || found || conn != (Connection{}) {
				t.Fatalf("Load = %+v, %v, %v, want an error and nothing else", conn, found, err)
			}
			assertNoSecrets(t, err)
		})
	}
}

// A function must not hang on a store that does not answer: a read that
// gives up is "cannot be read" and the resolver moves on to the environment
// variable; a save that gives up is a failed Reconnect.
func TestAStoreThatDoesNotAnswerInTimeIsAnError(t *testing.T) {
	store, fake := blobOnFake(t)
	store.readTimeout, store.writeTimeout = 20*time.Millisecond, 20*time.Millisecond
	fake.answerAfter(time.Minute)

	_, found, loadErr := store.Load(withCredential(t))
	saveErr := store.Save(withCredential(t), storedConnection())

	if !errors.Is(loadErr, context.DeadlineExceeded) || found {
		t.Errorf("Load = %v, %v, want it to give up at its deadline", found, loadErr)
	}
	if !errors.Is(saveErr, context.DeadlineExceeded) {
		t.Errorf("Save = %v, want it to give up at its deadline", saveErr)
	}
	assertNoSecrets(t, loadErr)
	assertNoSecrets(t, saveErr)
}

// The write is served from the United States whatever the store's region
// and took about a second from Mumbai in ticket 01, against 30 ms for a
// read. It has its own, longer allowance: an answer too slow for a read is
// still a successful save.
func TestAWriteIsAllowedLongerThanARead(t *testing.T) {
	store, fake := blobOnFake(t)
	store.readTimeout, store.writeTimeout = 20*time.Millisecond, 5*time.Second
	fake.answerAfter(150 * time.Millisecond)

	saveErr := store.Save(withCredential(t), storedConnection())
	_, _, loadErr := store.Load(withCredential(t))

	if saveErr != nil {
		t.Errorf("Save = %v, want the slow write to be waited for", saveErr)
	}
	if !errors.Is(loadErr, context.DeadlineExceeded) {
		t.Errorf("Load = %v, want the read to have given up", loadErr)
	}
}

// As deployed, a read gives up within a few seconds and a write is given
// several (ticket 01), both far inside the function's 60 second limit.
func TestTheDeployedAllowancesAreSecondsNotMinutes(t *testing.T) {
	store := newBlob(testStoreID)

	if store.readTimeout < time.Second || store.readTimeout > 5*time.Second {
		t.Errorf("read allowance = %v, want 1 to 5 seconds", store.readTimeout)
	}
	if store.writeTimeout < 5*time.Second || store.writeTimeout > 20*time.Second {
		t.Errorf("write allowance = %v, want 5 to 20 seconds", store.writeTimeout)
	}
}

// The store a deployment is given is the one its environment names: the
// identifier Vercel put in BLOB_STORE_ID becomes the host that is read.
func TestTheChosenBlobStoreIsTheOneTheEnvironmentNames(t *testing.T) {
	t.Setenv("VERCEL_ENV", "production")
	t.Setenv("BLOB_STORE_ID", " store_QrS789tUv ")
	fake := &fakeVercel{objects: map[string]string{"google-connection.json": storedObject}}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)

	choice := FromEnv()
	chosen, isBlob := choice.Store.(*blob)
	if !isBlob {
		t.Fatalf("choice = %+v, want the Blob store", choice)
	}
	chosen.http = &http.Client{Transport: toFake{t, server}}
	conn, found, err := choice.Store.Load(withCredential(t))

	if err != nil || !found || conn != storedConnection() {
		t.Errorf("Load = %+v, %v, %v, want %+v", conn, found, err, storedConnection())
	}
	if host := fake.only(t).host; host != "qrs789tuv.private.blob.vercel-storage.com" {
		t.Errorf("read host = %q, want the store BLOB_STORE_ID names", host)
	}
}

// assertNoSecrets fails when err shows the function's credential or the
// refresh token: errors end up in logs and in 5xx messages.
func assertNoSecrets(t *testing.T, err error) {
	t.Helper()
	for _, secret := range []string{testCredential, storedConnection().RefreshToken} {
		if strings.Contains(err.Error(), secret) || strings.Contains(fmt.Sprintf("%+v %#v", err, err), secret) {
			t.Errorf("error %q shows the secret %q", err, secret)
		}
	}
}
