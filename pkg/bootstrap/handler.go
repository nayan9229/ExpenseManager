// Package bootstrap implements the `bootstrap` function: making sure the
// Receipt Store and the Ledger exist with their tabs, headers and seed rows
// (GLOSSARY: Bootstrap; spec "Bootstrap"; user stories 67 and 68).
//
// Every step checks before it creates, so the function is safe to run from
// every device on first pairing and from the Admin's Repair button. The
// response says what was found and what was created.
package bootstrap

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/endpoint"
	"github.com/nayan9229/ExpenseManager/pkg/googleerror"
	"github.com/nayan9229/ExpenseManager/pkg/httpjson"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

// ReceiptsFolderName is the top of the Receipt Store tree inside the
// configured Drive folder.
const ReceiptsFolderName = "Receipts"

// Wiring is the function wired to its seams. Production wires the real
// Drive and Sheets (see Handler); tests wire the fakes.
type Wiring struct {
	// Books hands each request the Book it works on (deps.Books.For).
	Books deps.Books
}

// Service is the function at work on one request, in the Book that request
// was handed.
type Service struct {
	Store  receiptstore.Store
	Ledger ledger.Ledger
	// FolderID is the Book's Drive folder.
	FolderID string
	// Layout is the tabs and headers the Book's Ledger must have.
	Layout ledger.Layout
	// Kind picks the Categories a new Ledger is seeded with.
	Kind ledger.BookKind
	// Book is the Book being Bootstrapped: its folder is checked before
	// anything is made in it, and a failure because it cannot be reached
	// names it (deps.Book.CheckFolder, Explain). Family's never is.
	Book deps.Book
}

// Item is one thing Bootstrap ensured.
type Item struct {
	ID      string `json:"id,omitempty"`
	URL     string `json:"url,omitempty"`
	Created bool   `json:"created"`
}

// Report is the response body: what was found and what was created.
type Report struct {
	ReceiptsFolder Item `json:"receiptsFolder"`
	Ledger         Item `json:"ledger"`
	// Tabs maps each tab name to whether this run created it.
	Tabs map[ledger.Tab]Item `json:"tabs"`
	// Seeded maps each tab name to the number of seed rows this run wrote;
	// 0 means the tab already had rows (or has no seeds).
	Seeded map[ledger.Tab]int `json:"seeded"`
	// HeadersWritten lists the found tabs whose empty row 1 this run filled
	// with the headers.
	HeadersWritten []ledger.Tab `json:"headersWritten"`
	// HeadersExtended are the found tabs whose row 1 lacked only trailing
	// headers (a Ledger made before a column was appended) and the headers
	// this run wrote at its end.
	HeadersExtended []HeaderExtension `json:"headersExtended"`
	// HeaderMismatches are the found tabs whose row 1 is not the headers.
	// Bootstrap never overwrites them; the Admin fixes row 1 by hand.
	HeaderMismatches []HeaderMismatch `json:"headerMismatches"`
}

// HeaderExtension is one tab whose row 1 Bootstrap finished.
type HeaderExtension struct {
	Tab   ledger.Tab `json:"tab"`
	Added []string   `json:"added"`
}

// HeaderMismatch is one tab whose row 1 is not what the app reads.
type HeaderMismatch struct {
	Tab      ledger.Tab `json:"tab"`
	Found    []string   `json:"found"`
	Expected []string   `json:"expected"`
	// Message is the sentence the Admin's Repair screen shows.
	Message string `json:"message"`
}

func mismatchOf(layout ledger.Layout, tab ledger.Tab, found []string) HeaderMismatch {
	expected := layout.Headers[tab]
	return HeaderMismatch{
		Tab: tab, Found: found, Expected: expected,
		Message: fmt.Sprintf("Row 1 of the %s tab is not the expected header, so the app may misread it. Repair left it alone; change row 1 to: %s.",
			strings.ReplaceAll(string(tab), "_", " "), strings.Join(expected, ", ")),
	}
}

// Handler is the guarded function: a valid Session first, then the work.
func (h Wiring) Handler() http.HandlerFunc {
	return session.Require(h.serve)
}

// function is the `bootstrap` function's name and methods.
var function = endpoint.Function{Name: "bootstrap", Methods: []string{http.MethodPost}}

// serve checks the method, has the request handed its Book, and serves it
// there.
func (h Wiring) serve(w http.ResponseWriter, r *http.Request) {
	if function.RejectMethod(w, r) {
		return
	}
	book, ok := h.Books.For(w, r)
	if !ok {
		return
	}
	Service{Store: book.Store, Ledger: book.Ledger, FolderID: book.FolderID, Layout: book.Layout(), Kind: book.Kind, Book: book}.serve(w, r)
}

func (s Service) serve(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fail := func(err error) { googleerror.Write(w, s.Book.Explain(ctx, err)) }

	if err := s.Book.CheckFolder(ctx); err != nil {
		googleerror.Write(w, err)
		return
	}
	// The Ledger first: a Ledger set up as the other kind of Book stops
	// Bootstrap before anything, the Receipts folder included, is made.
	ensured, err := s.Ledger.Ensure(ctx, s.Layout)
	if errors.Is(err, ledger.ErrKindMismatch) {
		s.Book.WriteKindMismatch(w)
		return
	}
	if err != nil {
		fail(err)
		return
	}
	folder, err := s.Store.EnsureFolder(ctx, s.FolderID, ReceiptsFolderName)
	if err != nil {
		fail(err)
		return
	}
	report := Report{
		ReceiptsFolder:   Item{ID: folder.ID, Created: folder.Created},
		Ledger:           Item{ID: ensured.SpreadsheetID, URL: ensured.URL, Created: ensured.SpreadsheetCreated},
		Tabs:             map[ledger.Tab]Item{},
		Seeded:           map[ledger.Tab]int{},
		HeadersWritten:   []ledger.Tab{},
		HeadersExtended:  []HeaderExtension{},
		HeaderMismatches: []HeaderMismatch{},
	}
	for _, tab := range s.Layout.Tabs {
		report.Tabs[tab] = Item{Created: ensured.TabCreated[tab]}
		report.Seeded[tab] = 0
		if ensured.HeaderWritten[tab] {
			report.HeadersWritten = append(report.HeadersWritten, tab)
		}
		if added, ok := ensured.HeaderExtended[tab]; ok {
			report.HeadersExtended = append(report.HeadersExtended, HeaderExtension{Tab: tab, Added: added})
		}
		if found, ok := ensured.HeaderMismatch[tab]; ok {
			report.HeaderMismatches = append(report.HeaderMismatches, mismatchOf(s.Layout, tab, found))
		}
	}

	seeded := seededTabs(s.Layout)
	snap, err := s.Ledger.Read(ctx, seeded...)
	if err != nil {
		fail(err)
		return
	}
	for _, tab := range seeded {
		if hasRows(snap.Rows[tab]) {
			continue
		}
		rows := seedRows(tab, s.Kind)
		if err := s.Ledger.Append(ctx, tab, rows); err != nil {
			fail(err)
			return
		}
		report.Seeded[tab] = len(rows)
	}

	httpjson.Write(w, http.StatusOK, report)
}

// seededTabs are the tabs of layout that have seeds: Members (Family's
// alone) and Categories.
func seededTabs(layout ledger.Layout) []ledger.Tab {
	var tabs []ledger.Tab
	for _, tab := range []ledger.Tab{ledger.Members, ledger.Categories} {
		if layout.Has(tab) {
			tabs = append(tabs, tab)
		}
	}
	return tabs
}

// hasRows reports whether a tab holds at least one non-blank row. A tab the
// Admin emptied by hand but left with blank lines still counts as empty.
func hasRows(rows [][]string) bool {
	for _, row := range rows {
		if !ledger.IsBlank(row) {
			return true
		}
	}
	return false
}

// Handler is the production entry point: the Session is checked first, then
// the Household's Books are built from the environment for this one request.
func Handler(w http.ResponseWriter, r *http.Request) {
	function.Production(func(r *http.Request) (http.HandlerFunc, error) {
		d, err := deps.FromEnv(r.Context())
		if err != nil {
			return nil, err
		}
		return Wiring{Books: d.Books}.serve, nil
	})(w, r)
}
