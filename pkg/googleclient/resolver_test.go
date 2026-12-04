package googleclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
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
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	g := &fakeGoogle{token: func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ya29.fresh","token_type":"Bearer","expires_in":3599}`))
	}}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_ = r.ParseForm()
			g.mu.Lock()
			g.refreshTokens = append(g.refreshTokens, r.PostForm.Get("refresh_token"))
			g.mu.Unlock()
			g.token(w, r)
			return
		}
		g.mu.Lock()
		g.bearers = append(g.bearers, r.Header.Get("Authorization"))
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"folder-123","spreadsheetId":"sheet-9"}`))
	}))
	t.Cleanup(g.Close)
	return g
}

// services builds the Google client against g for a deployment whose
// GOOGLE_REFRESH_TOKEN is refreshToken and which has no Connection Store.
func (g *fakeGoogle) services(t *testing.T, refreshToken string) Services {
	t.Helper()
	resolver := NewResolver(Config{
		ClientID:      "id.apps.googleusercontent.com",
		ClientSecret:  "GOCSPX-secret",
		RefreshToken:  refreshToken,
		DriveFolderID: "folder-123",
	}, nil)
	resolver.tokenURL = g.URL + "/token"
	svc, err := NewServices(context.Background(), resolver)
	if err != nil {
		t.Fatal(err)
	}
	svc.Drive.BasePath = g.URL + "/drive/v3/"
	svc.Sheets.BasePath = g.URL + "/"
	return svc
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
	google.refuses(http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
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
