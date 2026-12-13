// Package expenses implements the `expenses` function (spec "Expense API
// contract"): GET is the read model every device loads after pairing, POST
// creates an Expense. Members arrive with a `pinHash` and never the PIN
// (ADR-0002): the client verifies a typed PIN against
// SHA-256("<memberId>:<pin>") offline.
//
// PUT edits an Expense in place and DELETE marks it deleted (Soft Delete).
// Whether the acting Member may edit it is the client's call (ADR-0002).
package expenses

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/endpoint"
	"github.com/nayan9229/ExpenseManager/pkg/httpjson"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

// Wiring is the function wired to its seams.
type Wiring struct {
	// Books hands each request the Book it works on (deps.Books.For).
	Books deps.Books
	// Now is the server clock; nil means time.Now. Tests pin it.
	Now func() time.Time
}

// Service is the function at work on one request, in the Book that request
// was handed.
type Service struct {
	Ledger ledger.Ledger
	// Store and FolderID are the Receipt Store a create's Drive_File_ID must
	// point into (FolderID is the Book's Drive folder).
	Store    receiptstore.Store
	FolderID string
	// Book is the Book the request was handed: whether it is Family, its
	// kind, and the Family Ledger its Members and list of Books are read
	// from.
	Book deps.Book
	// Now is the server clock; nil means time.Now. Tests pin it.
	Now func() time.Time
}

func (s Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// Member is a Members row as the client sees it.
type Member struct {
	MemberID             string               `json:"memberId"`
	Name                 string               `json:"name"`
	Role                 ledger.Role          `json:"role"`
	DefaultPaymentMethod ledger.PaymentMethod `json:"defaultPaymentMethod"`
	// PinHash is hex SHA-256 of "<memberId>:<pin>", or null when no PIN is set.
	PinHash     *string `json:"pinHash"`
	AvatarColor string  `json:"avatarColor"`
}

// Category is a Categories row as the client sees it.
type Category struct {
	Name               string   `json:"name"`
	Emoji              string   `json:"emoji"`
	ColorHex           string   `json:"colorHex"`
	MonthlyBudgetLimit float64  `json:"monthlyBudgetLimit"`
	VisibleToRoles     []string `json:"visibleToRoles"`
}

// RecurringRule is a Recurring_Rules row as the client sees it.
type RecurringRule struct {
	RuleID        string  `json:"ruleId"`
	Title         string  `json:"title"`
	Amount        float64 `json:"amount"`
	Category      string  `json:"category"`
	DueDayOfMonth int     `json:"dueDayOfMonth"`
}

// Book is a valid Books row as the client sees it: a Book other than Family.
type Book struct {
	// ID is the Book's Drive folder ID, which a device sends back as `book`.
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Kind   ledger.BookKind   `json:"kind"`
	Accent ledger.BookAccent `json:"accent"`
	Roles  []string          `json:"roles"`
}

// SkippedBookRow is a Books row that is not a Book, for the Admin to fix.
type SkippedBookRow struct {
	// Row is the row number as the sheet shows it (the header is row 1).
	Row    int                   `json:"row"`
	Reason ledger.BookSkipReason `json:"reason"`
}

// ReadModel is the GET response.
type ReadModel struct {
	// Expenses are the active Expenses in the window, newest Expense_Date
	// first (then newest Created_At).
	Expenses       []Expense       `json:"expenses"`
	Members        []Member        `json:"members"`
	Categories     []Category      `json:"categories"`
	RecurringRules []RecurringRule `json:"recurringRules"`
	LedgerURL      string          `json:"ledgerUrl"`
	// ServerTime is RFC 3339 in IST, the Household's clock.
	ServerTime string `json:"serverTime"`
	// Books are the Household's Books other than Family, in Books tab order.
	Books []Book `json:"books"`
	// BooksSkipped are the Books rows that are not Books, in tab order.
	BooksSkipped []SkippedBookRow `json:"booksSkipped"`
}

// Handler is the guarded function: a valid Session first, then the work.
func (h Wiring) Handler() http.HandlerFunc {
	return session.Require(h.serve)
}

// function is the `expenses` function's name and methods.
var function = endpoint.Function{Name: "expenses", Methods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}}

// Handler is the production entry point: the Session and the method are
// checked first, then the Household's Books are built from the environment
// for this one request.
func Handler(w http.ResponseWriter, r *http.Request) {
	function.Production(func(r *http.Request) (http.HandlerFunc, error) {
		d, err := deps.FromEnv(r.Context())
		if err != nil {
			return nil, err
		}
		return Wiring{Books: d.Books}.serve, nil
	})(w, r)
}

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
	Service{Ledger: book.Ledger, Store: book.Store, FolderID: book.FolderID, Book: book, Now: h.Now}.serve(w, r)
}

func (s Service) serve(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.create(w, r)
	case http.MethodPut:
		s.update(w, r)
	case http.MethodDelete:
		s.remove(w, r)
	default:
		s.read(w, r)
	}
}

// read answers the read model. `?reimbursement=pending` swaps the date
// window for every active Expense whose Reimbursement is pending, however
// old (the Reimbursable Queue); `from` and `to` are ignored then.
func (s Service) read(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	q := r.URL.Query()
	pendingOnly := false
	switch q.Get("reimbursement") {
	case "":
	case string(ledger.ReimbursementPending):
		pendingOnly = true
	default:
		httpjson.WriteError(w, http.StatusBadRequest, "BAD_REQUEST", "reimbursement can only be pending")
		return
	}
	from, to, err := window(q.Get("from"), q.Get("to"), now)
	if err != nil && !pendingOnly {
		httpjson.WriteError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	snap, err := s.snapshot(r)
	if err != nil {
		writeLedgerError(w, err)
		return
	}
	if s.Book.KindMismatched(snap) {
		s.Book.WriteKindMismatch(w)
		return
	}
	model := ReadModel{
		Expenses:       []Expense{},
		Members:        []Member{},
		Categories:     []Category{},
		RecurringRules: []RecurringRule{},
		LedgerURL:      snap.URL,
		ServerTime:     now.In(ledger.IST).Format(time.RFC3339),
		Books:          []Book{},
		BooksSkipped:   []SkippedBookRow{},
	}
	all := ledger.ParseExpenses(snap.Rows[ledger.Expenses])
	kept := pendingReimbursements(all)
	if !pendingOnly {
		kept = inWindow(all, from, to)
	}
	for _, e := range kept {
		model.Expenses = append(model.Expenses, viewOf(e))
	}
	for _, m := range ledger.ParseMembers(snap.Rows[ledger.Members]) {
		model.Members = append(model.Members, Member{
			MemberID:             m.MemberID,
			Name:                 m.Name,
			Role:                 m.Role,
			DefaultPaymentMethod: m.DefaultPaymentMethod,
			PinHash:              pinHash(m.MemberID, m.PIN),
			AvatarColor:          m.AvatarColor,
		})
	}
	for _, c := range ledger.ParseCategories(snap.Rows[ledger.Categories]) {
		model.Categories = append(model.Categories, Category(c))
	}
	for _, rule := range ledger.ParseRecurringRules(snap.Rows[ledger.RecurringRules]) {
		model.RecurringRules = append(model.RecurringRules, RecurringRule(rule))
	}
	books, skipped := ledger.ParseBooks(snap.Rows[ledger.Books], s.Book.FamilyFolderID)
	for _, b := range books {
		model.Books = append(model.Books, Book{ID: b.FolderID, Name: b.Name, Kind: b.Kind, Accent: b.Accent, Roles: b.VisibleToRoles})
	}
	for _, row := range skipped {
		model.BooksSkipped = append(model.BooksSkipped, SkippedBookRow(row))
	}
	httpjson.Write(w, http.StatusOK, model)
}

// snapshot reads what the read model is made of. Family's is one read of
// its Ledger, as before Books. Any other Book's money (Expenses,
// Categories, and Recurring Rules for a Monthly Book) comes from its own
// Ledger, with its link; the Household's Members and list of Books come
// from the Family Ledger, in one more read.
func (s Service) snapshot(r *http.Request) (ledger.Snapshot, error) {
	if s.Book.IsFamily() {
		return s.Ledger.Read(r.Context(), ledger.Expenses, ledger.Members, ledger.Categories, ledger.RecurringRules, ledger.Books)
	}
	tabs := []ledger.Tab{ledger.Expenses, ledger.Categories}
	if s.Book.Layout().Has(ledger.RecurringRules) {
		tabs = append(tabs, ledger.RecurringRules)
	}
	snap, err := s.Ledger.Read(r.Context(), tabs...)
	if err != nil {
		return ledger.Snapshot{}, s.Book.Explain(r.Context(), err)
	}
	household, err := s.Book.FamilyLedger.Read(r.Context(), ledger.Members, ledger.Books)
	if err != nil {
		return ledger.Snapshot{}, err
	}
	snap.Rows[ledger.Members] = household.Rows[ledger.Members]
	snap.Rows[ledger.Books] = household.Rows[ledger.Books]
	return snap, nil
}

// writeSnapshot reads what a create or an edit is checked against: the
// Book's Expenses and Categories, and the Household's Members. Family's is
// one read of its Ledger, as before Books. Any other Book's Members come
// from the Family Ledger, in one more read after its own; its Ledger has
// no Members tab.
func (s Service) writeSnapshot(r *http.Request) (ledger.Snapshot, error) {
	if s.Book.IsFamily() {
		return s.Ledger.Read(r.Context(), ledger.Expenses, ledger.Members, ledger.Categories)
	}
	snap, err := s.Ledger.Read(r.Context(), ledger.Expenses, ledger.Categories)
	if err != nil {
		return ledger.Snapshot{}, err
	}
	household, err := s.Book.FamilyLedger.Read(r.Context(), ledger.Members)
	if err != nil {
		return ledger.Snapshot{}, err
	}
	snap.Rows[ledger.Members] = household.Rows[ledger.Members]
	return snap, nil
}

// pinHash is what the client compares a typed PIN against; nil when no PIN
// is set so the client knows not to ask.
func pinHash(memberID, pin string) *string {
	if pin == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(memberID + ":" + pin))
	h := hex.EncodeToString(sum[:])
	return &h
}
