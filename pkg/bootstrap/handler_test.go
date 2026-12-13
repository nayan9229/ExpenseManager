package bootstrap_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/bootstrap"
	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

const (
	jwtSecret       = "test-secret-at-least-32-characters-long"
	householdFolder = "household-folder"
)

// fixture is the bootstrap function wired to in-memory Google services.
type fixture struct {
	store  *receiptstore.Fake
	ledger *ledger.Fake
	srv    *httptest.Server
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	t.Setenv("JWT_SECRET", jwtSecret)
	books := deps.NewFake(householdFolder)
	f := fixture{store: books.Family().Store, ledger: books.Family().Ledger}
	f.srv = httptest.NewServer(bootstrap.Wiring{Books: books.Books()}.Handler())
	t.Cleanup(f.srv.Close)
	return f
}

func pairedCookie(t *testing.T) *http.Cookie {
	t.Helper()
	now := time.Now()
	token, err := session.Sign([]byte(jwtSecret), session.Claims{DeviceID: "dev-1", IssuedAt: now.Unix(), ExpiresAt: now.Add(session.Lifetime).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: session.CookieName, Value: token}
}

func call(t *testing.T, srv *httptest.Server, method string, cookie *http.Cookie) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+"/api/bootstrap", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return res.StatusCode, body
}

// run posts to bootstrap as a paired device and returns the report.
func run(t *testing.T, f fixture) map[string]any {
	t.Helper()
	status, body := call(t, f.srv, http.MethodPost, pairedCookie(t))
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %v, want 200", status, body)
	}
	return body
}

func created(t *testing.T, body map[string]any, path ...string) bool {
	t.Helper()
	var cur any = body
	for _, key := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("%v is not an object at %q in %v", cur, key, body)
		}
		cur = m[key]
	}
	m, ok := cur.(map[string]any)
	if !ok {
		t.Fatalf("no object at %v in %v", path, body)
	}
	v, ok := m["created"].(bool)
	if !ok {
		t.Fatalf("no boolean created at %v in %v", path, body)
	}
	return v
}

func TestFirstRunCreatesTheReceiptStoreAndTheLedger(t *testing.T) {
	f := newFixture(t)

	report := run(t, f)

	if !created(t, report, "receiptsFolder") {
		t.Errorf("receiptsFolder.created = false, want true on an empty Drive: %v", report)
	}
	if folder := f.store.Find(householdFolder, "Receipts"); folder == nil {
		t.Errorf("no Receipts folder under %q in %+v", householdFolder, f.store.Folders)
	} else if folder.ID != report["receiptsFolder"].(map[string]any)["id"] {
		t.Errorf("report names folder %v, store has %q", report["receiptsFolder"], folder.ID)
	}

	if !created(t, report, "ledger") {
		t.Errorf("ledger.created = false, want true on an empty Drive: %v", report)
	}
	if url, _ := report["ledger"].(map[string]any)["url"].(string); url == "" {
		t.Errorf("ledger.url is blank in %v", report)
	}

	for _, tab := range ledger.Tabs {
		if !created(t, report, "tabs", string(tab)) {
			t.Errorf("tabs.%s.created = false, want true", tab)
		}
		got := f.ledger.Tab(tab)
		if got == nil {
			t.Errorf("tab %s was not created", tab)
			continue
		}
		if !reflect.DeepEqual(got.Header, ledger.Columns[tab]) {
			t.Errorf("tab %s header = %q, want %q", tab, got.Header, ledger.Columns[tab])
		}
		if !got.Frozen {
			t.Errorf("tab %s header row is not frozen", tab)
		}
	}
}

func TestFirstRunSeedsCategoriesAndTheAdmin(t *testing.T) {
	f := newFixture(t)

	report := run(t, f)

	wantCategories := []string{
		"Groceries & Vegetables", "Medical & Pharmacy", "Utilities & Bills", "School & Kids",
		"Household & Help", "Dining & Outings", "Petrol & Transport", "Other",
	}
	var gotCategories []string
	for _, row := range f.ledger.Tab(ledger.Categories).Rows {
		gotCategories = append(gotCategories, row[0])
		if row[1] == "" || row[2] == "" {
			t.Errorf("category %q is missing its emoji or colour: %q", row[0], row)
		}
		if row[3] != "0" || row[4] != "all" {
			t.Errorf("category %q = %q, want Budget 0 visible to all", row[0], row)
		}
	}
	if !reflect.DeepEqual(gotCategories, wantCategories) {
		t.Errorf("Categories = %q, want %q", gotCategories, wantCategories)
	}

	petrol := []string{"Petrol & Transport", "🚗", "#A98545", "0", "all"}
	if rows := f.ledger.Tab(ledger.Categories).Rows; len(rows) < 7 || !reflect.DeepEqual(rows[6], petrol) {
		t.Errorf("seventh Category row = %q, want %q", rows, petrol)
	}

	members := f.ledger.Tab(ledger.Members).Rows
	if len(members) != 1 {
		t.Fatalf("Members rows = %q, want exactly the admin", members)
	}
	admin := members[0]
	if admin[0] != "admin" || admin[1] != "Admin" || admin[2] != "admin" || admin[3] != "UPI" || admin[4] != "" {
		t.Errorf("admin row = %q, want admin / Admin / admin / UPI / blank PIN", admin)
	}
	if admin[5] == "" {
		t.Errorf("admin row has no Avatar_Color: %q", admin)
	}

	if rows := f.ledger.Tab(ledger.RecurringRules).Rows; len(rows) != 0 {
		t.Errorf("Recurring_Rules seeded with %q, want none", rows)
	}
	wantSeeded := map[string]any{"Expenses": 0.0, "Members": 1.0, "Categories": 8.0, "Recurring_Rules": 0.0, "Books": 0.0}
	if !reflect.DeepEqual(report["seeded"], wantSeeded) {
		t.Errorf("seeded = %v, want %v", report["seeded"], wantSeeded)
	}
}

func TestRunningTwiceChangesNothing(t *testing.T) {
	f := newFixture(t)
	run(t, f)
	before := f.ledger.Dump()
	writes := f.ledger.Writes + f.store.Writes

	report := run(t, f)

	if created(t, report, "receiptsFolder") || created(t, report, "ledger") {
		t.Errorf("second run reports creations: %v", report)
	}
	for _, tab := range ledger.Tabs {
		if created(t, report, "tabs", string(tab)) {
			t.Errorf("second run reports tab %s created", tab)
		}
	}
	for tab, n := range report["seeded"].(map[string]any) {
		if n != 0.0 {
			t.Errorf("second run seeded %v rows into %s", n, tab)
		}
	}
	if !reflect.DeepEqual(f.ledger.Dump(), before) {
		t.Errorf("second run changed the Ledger:\nbefore %v\nafter  %v", before, f.ledger.Dump())
	}
	if got := f.ledger.Writes + f.store.Writes; got != writes {
		t.Errorf("second run made %d more writes, want 0", got-writes)
	}
	if len(f.store.Folders) != 1 {
		t.Errorf("folders = %+v, want exactly one Receipts folder", f.store.Folders)
	}
}

func TestSeedsOnlyTheEmptyTabs(t *testing.T) {
	f := newFixture(t)
	ramesh := []string{"ramesh", "Ramesh", "parent", "Cash", "", "#A98545"}
	f.ledger.Seed(ledger.Members, ramesh)

	report := run(t, f)

	if created(t, report, "ledger") || created(t, report, "tabs", "Members") {
		t.Errorf("an existing Ledger and tab were reported as created: %v", report)
	}
	if !created(t, report, "tabs", "Categories") {
		t.Errorf("the missing Categories tab was not reported as created: %v", report)
	}
	if rows := f.ledger.Tab(ledger.Members).Rows; !reflect.DeepEqual(rows, [][]string{ramesh}) {
		t.Errorf("Members = %q, want the one existing row untouched", rows)
	}
	if rows := f.ledger.Tab(ledger.Categories).Rows; len(rows) != 8 {
		t.Errorf("Categories has %d rows, want the 8 seeds", len(rows))
	}
	wantSeeded := map[string]any{"Expenses": 0.0, "Members": 0.0, "Categories": 8.0, "Recurring_Rules": 0.0, "Books": 0.0}
	if !reflect.DeepEqual(report["seeded"], wantSeeded) {
		t.Errorf("seeded = %v, want %v", report["seeded"], wantSeeded)
	}
}

func TestATabOfBlankLinesCountsAsEmpty(t *testing.T) {
	f := newFixture(t)
	f.ledger.Seed(ledger.Categories, []string{"", "", "", "", ""}, []string{})

	run(t, f)

	rows := f.ledger.Tab(ledger.Categories).Rows
	if len(rows) != 10 || rows[2][0] != "Groceries & Vegetables" {
		t.Errorf("Categories = %q, want the 8 seeds appended after the 2 blank lines", rows)
	}
}

func TestBootstrapNeedsASession(t *testing.T) {
	f := newFixture(t)

	status, body := call(t, f.srv, http.MethodPost, nil)

	if status != http.StatusUnauthorized || body["code"] != "NOT_PAIRED" {
		t.Fatalf("status = %d body = %v, want 401 NOT_PAIRED", status, body)
	}
	if f.ledger.Exists || len(f.store.Folders) != 0 {
		t.Fatal("an unpaired request reached Google")
	}
}

func TestOnlyPostIsAccepted(t *testing.T) {
	f := newFixture(t)

	status, body := call(t, f.srv, http.MethodGet, pairedCookie(t))

	if status != http.StatusMethodNotAllowed || body["code"] != "METHOD_NOT_ALLOWED" {
		t.Fatalf("status = %d body = %v, want 405 METHOD_NOT_ALLOWED", status, body)
	}
}

func TestAGoogleFailureIsReportedNotHidden(t *testing.T) {
	f := newFixture(t)
	f.ledger.Err = errors.New("googleapi: Error 403: insufficient permissions")

	status, body := call(t, f.srv, http.MethodPost, pairedCookie(t))

	if status != http.StatusBadGateway || body["code"] != "GOOGLE_ERROR" {
		t.Fatalf("status = %d body = %v, want 502 GOOGLE_ERROR", status, body)
	}
	if msg, _ := body["message"].(string); !strings.Contains(msg, "403") {
		t.Fatalf("message = %q, want the upstream error passed through", msg)
	}
}

// deadConnection is what a Ledger or Receipt Store call fails with when the
// Google Connection is dead, as it reaches the handler in production: the
// Household's folder ID and Google's address wrapped around
// googleclient.ErrDisconnected.
func deadConnection() error {
	return fmt.Errorf(`drive: list "Receipts" under %s: Get "https://www.googleapis.com/drive/v3/files?q=parents": %w: oauth2: "invalid_grant" "Token has been expired or revoked."`, householdFolder, googleclient.ErrDisconnected)
}

func TestADeadGoogleConnectionIsReportedInPlainWordsWithNothingFromGoogle(t *testing.T) {
	for name, fail := range map[string]func(fixture){
		"the Receipt Store fails": func(f fixture) { f.store.Err = deadConnection() },
		"the Ledger fails":        func(f fixture) { f.ledger.Err = deadConnection() },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			fail(f)

			status, body := call(t, f.srv, http.MethodPost, pairedCookie(t))

			if status != http.StatusBadGateway || body["code"] != "GOOGLE_DISCONNECTED" {
				t.Fatalf("status = %d body = %v, want 502 GOOGLE_DISCONNECTED", status, body)
			}
			if want := "The Google Connection is disconnected. Ask the Admin to Reconnect Google."; body["message"] != want {
				t.Errorf("message = %q, want the fixed message %q", body["message"], want)
			}
			for _, leak := range []string{householdFolder, "http", "googleapis", "invalid_grant"} {
				if strings.Contains(fmt.Sprint(body), leak) {
					t.Errorf("body = %v, which must not contain %q", body, leak)
				}
			}
		})
	}
}

func TestMissingGoogleConfigIsReportedNotPanicked(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	for _, name := range []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_REFRESH_TOKEN", "GOOGLE_DRIVE_FOLDER_ID", "GOOGLE_SHEET_ID"} {
		t.Setenv(name, "")
	}
	srv := httptest.NewServer(http.HandlerFunc(bootstrap.Handler))
	t.Cleanup(srv.Close)

	status, body := call(t, srv, http.MethodPost, pairedCookie(t))

	if status != http.StatusInternalServerError || body["code"] != "SERVER_MISCONFIGURED" {
		t.Fatalf("status = %d body = %v, want 500 SERVER_MISCONFIGURED", status, body)
	}
	if msg, _ := body["message"].(string); !strings.Contains(msg, "GOOGLE_REFRESH_TOKEN") {
		t.Fatalf("message = %q, want it to name the missing variables", msg)
	}
}

// googleRefusing stands in for Google on the default transport, which is
// what the production wiring reaches Google through: the token endpoint
// answers `invalid_grant`, any other Google address fails the test, and
// everything else (the test's own server) goes through untouched.
type googleRefusing struct {
	t        *testing.T
	through  http.RoundTripper
	refusals int
}

func (g *googleRefusing) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case req.URL.Host == "oauth2.googleapis.com":
		g.refusals++
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", "application/json")
		rec.WriteHeader(http.StatusBadRequest)
		rec.WriteString(`{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
		res := rec.Result()
		res.Request = req
		return res, nil
	case strings.HasSuffix(req.URL.Host, "googleapis.com"), strings.HasSuffix(req.URL.Host, "google.com"):
		g.t.Errorf("Google was called at %s without a token", req.URL)
		return nil, errors.New("no network in tests")
	}
	return g.through.RoundTrip(req)
}

// The production wiring end to end: the real Receipt Store and Ledger
// adapters over a Google Connection that Google rejects. A dead Google
// Connection is something the Admin fixes with a Reconnect, never a server
// that is set up wrong.
func TestADeadGoogleConnectionInProductionIsNeverAMisconfiguredServer(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	t.Setenv("GOOGLE_CLIENT_ID", "client-id.apps.googleusercontent.com")
	t.Setenv("GOOGLE_CLIENT_SECRET", "client-secret")
	t.Setenv("GOOGLE_REFRESH_TOKEN", "1//0revoked-for-the-bootstrap-suite")
	t.Setenv("GOOGLE_DRIVE_FOLDER_ID", "1HouseholdFolderIdInDrive")
	t.Setenv("GOOGLE_SHEET_ID", "")
	google := &googleRefusing{t: t, through: http.DefaultTransport}
	http.DefaultTransport = google
	t.Cleanup(func() { http.DefaultTransport = google.through })
	srv := httptest.NewServer(http.HandlerFunc(bootstrap.Handler))
	t.Cleanup(srv.Close)

	status, body := call(t, srv, http.MethodPost, pairedCookie(t))

	if status != http.StatusBadGateway || body["code"] != "GOOGLE_DISCONNECTED" {
		t.Fatalf("status = %d body = %v, want 502 GOOGLE_DISCONNECTED", status, body)
	}
	for _, leak := range []string{"1HouseholdFolderIdInDrive", "http", "googleapis", "invalid_grant"} {
		if strings.Contains(fmt.Sprint(body), leak) {
			t.Errorf("body = %v, which must not contain %q", body, leak)
		}
	}
	if google.refusals == 0 {
		t.Error("Google's token endpoint was never asked, so nothing was proven")
	}
}

func TestTheSessionIsCheckedBeforeTheConfiguration(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	t.Setenv("GOOGLE_CLIENT_ID", "")
	srv := httptest.NewServer(http.HandlerFunc(bootstrap.Handler))
	t.Cleanup(srv.Close)

	status, body := call(t, srv, http.MethodPost, nil)

	if status != http.StatusUnauthorized || body["code"] != "NOT_PAIRED" {
		t.Fatalf("status = %d body = %v, want 401 NOT_PAIRED before any configuration check", status, body)
	}
}

func TestAWrongMethodIsRejectedBeforeTheConfigurationIsRead(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtSecret)
	t.Setenv("GOOGLE_CLIENT_ID", "")
	srv := httptest.NewServer(http.HandlerFunc(bootstrap.Handler))
	t.Cleanup(srv.Close)

	status, body := call(t, srv, http.MethodGet, pairedCookie(t))

	if status != http.StatusMethodNotAllowed || body["code"] != "METHOD_NOT_ALLOWED" {
		t.Fatalf("status = %d body = %v, want 405 METHOD_NOT_ALLOWED even on a misconfigured server", status, body)
	}
}
