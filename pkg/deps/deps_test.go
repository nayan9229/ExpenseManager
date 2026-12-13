package deps_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

func configured(t *testing.T) {
	t.Helper()
	t.Setenv("GOOGLE_CLIENT_ID", "id.apps.googleusercontent.com")
	t.Setenv("GOOGLE_CLIENT_SECRET", "GOCSPX-secret")
	t.Setenv("GOOGLE_REFRESH_TOKEN", "1//0refresh")
	t.Setenv("GOOGLE_DRIVE_FOLDER_ID", "folder-123")
	t.Setenv("GOOGLE_SHEET_ID", "")
	t.Setenv("BLOB_STORE_ID", "")
}

func TestAFunctionIsHandedTheResolverAndTheChosenConnectionStore(t *testing.T) {
	configured(t)

	d, err := deps.FromEnv(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if d.Resolver == nil {
		t.Error("Resolver = nil, want the connection resolver the Ledger and the Receipt Store use")
	}
	if d.Connections.Kind != connectionstore.None || d.Connections.Store != nil {
		t.Errorf("Connections = %+v, want no Connection Store on a deployment that was given none", d.Connections)
	}
	if d.FolderID != "folder-123" {
		t.Errorf("FolderID = %q, want the Household's folder as before", d.FolderID)
	}
}

// The folder the environment names is the Family Book: a request is handed
// its Ledger and Receipt Store there.
func TestTheEnvironmentsFolderIsTheFamilyBook(t *testing.T) {
	configured(t)
	d, err := deps.FromEnv(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()

	book, ok := d.Books.For(rec, httptest.NewRequest(http.MethodGet, "/api/expenses", nil))

	if !ok || book.Ledger == nil || book.Store == nil || book.FolderID != "folder-123" {
		t.Errorf("For = %+v (ok=%v), want the Ledger and the Receipt Store in the environment's folder", book, ok)
	}
}

// google stands in for Google on the default transport, which is what the
// production wiring reaches Google through. The token endpoint grants an
// access token; Sheets and Drive answer as an empty spreadsheet and an empty
// folder, and every call to them is recorded.
type google struct {
	t       *testing.T
	through http.RoundTripper
	mu      sync.Mutex
	calls   []string
}

func standInForGoogle(t *testing.T) *google {
	t.Helper()
	g := &google{t: t, through: http.DefaultTransport}
	http.DefaultTransport = g
	t.Cleanup(func() { http.DefaultTransport = g.through })
	return g
}

func (g *google) RoundTrip(req *http.Request) (*http.Response, error) {
	answer := func(body string) (*http.Response, error) {
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", "application/json")
		rec.WriteString(body)
		res := rec.Result()
		res.Request = req
		return res, nil
	}
	switch req.URL.Host {
	case "oauth2.googleapis.com":
		return answer(`{"access_token":"ya29.deps-suite","token_type":"Bearer","expires_in":3600}`)
	case "sheets.googleapis.com", "www.googleapis.com":
		query, _ := url.QueryUnescape(req.URL.RawQuery)
		g.mu.Lock()
		g.calls = append(g.calls, req.URL.Host+req.URL.Path+"?"+query)
		g.mu.Unlock()
		return answer(`{"valueRanges":[],"files":[]}`)
	}
	g.t.Errorf("unexpected call to %s", req.URL)
	return nil, errors.New("no network in tests")
}

// taken returns the calls recorded so far and forgets them.
func (g *google) taken() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	calls := g.calls
	g.calls = nil
	return calls
}

// GOOGLE_SHEET_ID names the Family Ledger. Any other Book's Ledger is found
// by name inside the Book's own folder, as Family's is when the override is
// unset, so the override can never send another Book's money into Family's.
func TestTheSheetOverrideAppliesToTheFamilyBookOnly(t *testing.T) {
	configured(t)
	t.Setenv("GOOGLE_REFRESH_TOKEN", "1//0refresh-for-the-override-test")
	t.Setenv("GOOGLE_SHEET_ID", "family-sheet-override")
	g := standInForGoogle(t)
	d, err := deps.FromEnv(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	family, homeBuild := d.Books.Open("folder-123"), d.Books.Open("home-build-folder")

	if _, err := family.Ledger.Read(context.Background(), ledger.Categories); err != nil {
		t.Fatalf("reading the Family Ledger: %v", err)
	}
	calls := g.taken()
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "sheets.googleapis.com/v4/spreadsheets/family-sheet-override/") {
		t.Errorf("reading the Family Ledger called %q, want only the spreadsheet GOOGLE_SHEET_ID names", calls)
	}

	_, err = homeBuild.Ledger.Read(context.Background(), ledger.Categories)
	calls = g.taken()
	if !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("reading a Ledger that is not in the Book's folder: err = %v, want ledger.ErrNotFound", err)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "www.googleapis.com/drive/v3/files?") ||
		!strings.Contains(calls[0], "'home-build-folder' in parents") || !strings.Contains(calls[0], "name = 'Expenses_Database'") {
		t.Errorf("reading another Book's Ledger called %q, want only a search for Expenses_Database in the Book's own folder", calls)
	}
	if homeBuild.FolderID != "home-build-folder" || family.FolderID != "folder-123" || homeBuild.Store == nil || family.Store == nil {
		t.Errorf("Books = %+v and %+v, want each with a Receipt Store and its own folder", family, homeBuild)
	}
}

// A Connection Store never replaces first-time setup: the environment
// variable is still what a new Household starts on and falls back to.
func TestTheRefreshTokenVariableIsStillRequired(t *testing.T) {
	configured(t)
	t.Setenv("GOOGLE_REFRESH_TOKEN", "")
	t.Setenv("BLOB_STORE_ID", "store_abc123")

	_, err := deps.FromEnv(context.Background())

	if err == nil || !strings.Contains(err.Error(), "GOOGLE_REFRESH_TOKEN") {
		t.Fatalf("err = %v, want an error naming GOOGLE_REFRESH_TOKEN", err)
	}
}
