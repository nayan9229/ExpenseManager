package googleconnection_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/googleconnection"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

// production starts the function as Vercel runs it, with its seams built
// from the environment.
func production(t *testing.T) *httptest.Server {
	t.Helper()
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

func TestAWrongMethodIsRejectedBeforeTheEnvironmentIsRead(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	googleUnconfigured(t)
	srv := production(t)

	for _, query := range []string{"", "code=4/0Code&state=anything"} {
		a := sendTo(t, srv, http.MethodPut, query)

		if a.status != http.StatusMethodNotAllowed || a.body["code"] != "METHOD_NOT_ALLOWED" || a.header.Get("Allow") != "GET, POST" {
			t.Errorf("PUT ?%s: status = %d Allow = %q body = %s, want 405 METHOD_NOT_ALLOWED even on a server with no configuration", query, a.status, a.header.Get("Allow"), a.raw)
		}
	}
}

func TestTheSessionIsCheckedBeforeTheConfiguration(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	googleUnconfigured(t)
	srv := production(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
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
