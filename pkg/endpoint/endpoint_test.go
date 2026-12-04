package endpoint_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/endpoint"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

const secret = "an-endpoint-test-secret-of-32-bytes!"

type answer struct {
	status int
	allow  string
	body   map[string]string
}

func do(t *testing.T, h http.HandlerFunc, method string, paired bool) answer {
	t.Helper()
	return send(t, h, request(t, method, paired))
}

// request is a call to a function, from a paired device when paired is set.
func request(t *testing.T, method string, paired bool) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, "/api/thing", nil)
	if paired {
		now := time.Now()
		token, err := session.Sign([]byte(secret), session.Claims{DeviceID: "dev-1", IssuedAt: now.Unix(), ExpiresAt: now.Add(session.Lifetime).Unix()})
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: session.CookieName, Value: token})
	}
	return req
}

func send(t *testing.T, h http.HandlerFunc, req *http.Request) answer {
	t.Helper()
	t.Setenv("JWT_SECRET", secret)
	rec := httptest.NewRecorder()
	h(rec, req)
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return answer{rec.Code, rec.Header().Get("Allow"), body}
}

var expenses = endpoint.Function{Name: "expenses", Methods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}}

func TestAnUnpairedDeviceIsRefusedBeforeAnythingElse(t *testing.T) {
	built := false
	h := expenses.Production(func(*http.Request) (http.HandlerFunc, error) { built = true; return nil, errors.New("unused") })

	a := do(t, h, http.MethodPatch, false)

	if a.status != http.StatusUnauthorized || a.body["code"] != "NOT_PAIRED" || built {
		t.Fatalf("got %d %v (built=%v), want 401 NOT_PAIRED without building", a.status, a.body, built)
	}
}

func TestAWrongMethodIs405WithAllowBeforeTheEnvironmentIsRead(t *testing.T) {
	cases := []struct {
		f       endpoint.Function
		allow   string
		message string
	}{
		{expenses, "GET, POST, PUT, DELETE", "expenses accepts GET, POST, PUT and DELETE"},
		{endpoint.Function{Name: "ocr", Methods: []string{http.MethodPost}}, "POST", "ocr accepts POST only"},
		{endpoint.Function{Name: "pair-token", Methods: []string{http.MethodGet}}, "GET", "pair-token accepts GET only"},
	}
	for _, c := range cases {
		built := false
		h := c.f.Production(func(*http.Request) (http.HandlerFunc, error) {
			built = true
			return nil, errors.New("GOOGLE_* missing")
		})

		a := do(t, h, http.MethodPatch, true)

		if a.status != http.StatusMethodNotAllowed || a.allow != c.allow || a.body["code"] != "METHOD_NOT_ALLOWED" || a.body["message"] != c.message || built {
			t.Errorf("%s: got %d Allow=%q %v (built=%v), want 405 Allow=%q %q", c.f.Name, a.status, a.allow, a.body, built, c.allow, c.message)
		}
	}
}

func TestAMissingVariableIs500ServerMisconfigured(t *testing.T) {
	h := expenses.Production(func(*http.Request) (http.HandlerFunc, error) {
		return nil, errors.New("GOOGLE_DRIVE_FOLDER_ID is not set")
	})

	a := do(t, h, http.MethodGet, true)

	if a.status != http.StatusInternalServerError || a.body["code"] != "SERVER_MISCONFIGURED" || a.body["message"] != "GOOGLE_DRIVE_FOLDER_ID is not set" {
		t.Fatalf("got %d %v, want 500 SERVER_MISCONFIGURED with the error", a.status, a.body)
	}
}

// A function that reads a variable after its seams are built (the signing
// secret, when `google-connection` starts a Reconnect) says so with the same
// answer.
func TestAFunctionCanGiveTheMisconfiguredAnswerItself(t *testing.T) {
	rec := httptest.NewRecorder()

	endpoint.Misconfigured(rec, errors.New("JWT_SECRET is not set"))

	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusInternalServerError || body["code"] != "SERVER_MISCONFIGURED" || body["message"] != "JWT_SECRET is not set" {
		t.Fatalf("got %d %v, want 500 SERVER_MISCONFIGURED with the error", rec.Code, body)
	}
}

func TestAPairedDeviceWithTheRightMethodReachesTheBuiltHandler(t *testing.T) {
	h := expenses.Production(func(*http.Request) (http.HandlerFunc, error) {
		return func(w http.ResponseWriter, r *http.Request) {
			if _, ok := session.FromContext(r.Context()); !ok {
				t.Error("no Session in the context")
			}
			w.WriteHeader(http.StatusTeapot)
		}, nil
	})

	if a := do(t, h, http.MethodPut, true); a.status != http.StatusTeapot {
		t.Fatalf("status = %d, want the built handler's 418", a.status)
	}
}

// Vercel hands a function its own short-lived identity on a request header,
// and nowhere else. A function that cannot use Production whole (it has a
// route without a Session) carries it into the context with this alone.
func TestTheFunctionsOwnCredentialTravelsFromTheRequestIntoItsContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/thing", nil)
	req.Header.Set("x-vercel-oidc-token", "eyJ.function.oidc")

	carried := endpoint.WithStoreCredential(req)

	if got := connectionstore.CredentialFrom(carried.Context()); got != "eyJ.function.oidc" {
		t.Errorf("credential in the context = %q, want the header's value", got)
	}
}

// Every existing function builds its seams with deps.FromEnv(r.Context())
// inside Production, so that context is where the credential must already be.
func TestProductionCarriesTheCredentialToTheSeamsAndTheHandler(t *testing.T) {
	var atBuild, atServe string
	h := expenses.Production(func(r *http.Request) (http.HandlerFunc, error) {
		atBuild = connectionstore.CredentialFrom(r.Context())
		return func(w http.ResponseWriter, r *http.Request) {
			atServe = connectionstore.CredentialFrom(r.Context())
			if _, ok := session.FromContext(r.Context()); !ok {
				t.Error("no Session in the context")
			}
			w.WriteHeader(http.StatusTeapot)
		}, nil
	})
	req := request(t, http.MethodGet, true)
	req.Header.Set("x-vercel-oidc-token", "eyJ.function.oidc")

	a := send(t, h, req)

	if a.status != http.StatusTeapot || atBuild != "eyJ.function.oidc" || atServe != "eyJ.function.oidc" {
		t.Errorf("status = %d, credential at build = %q, at serve = %q; want 418 and the header's value at both", a.status, atBuild, atServe)
	}
}

func TestARequestWithoutTheHeaderCarriesNoCredential(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/thing", nil)

	carried := endpoint.WithStoreCredential(req)

	if got := connectionstore.CredentialFrom(carried.Context()); got != "" {
		t.Errorf("credential in the context = %q, want none", got)
	}
}
