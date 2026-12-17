package ocr

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/endpoint"
	"github.com/nayan9229/ExpenseManager/pkg/googleerror"
	"github.com/nayan9229/ExpenseManager/pkg/httpjson"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

// MaxSize is the largest Receipt sent inline (research answer 3: 20 MB is
// the safe bound for an inline request). The phone already refuses bigger
// files, and upload-url does too; this guards a file put in Drive by hand.
const MaxSize = 20 << 20

// Wiring is the `ocr` function wired to its seams.
type Wiring struct {
	// Books hands each request the Book it works on (deps.Books.For).
	Books deps.Books
	OCR   OCR
}

// Service is the `ocr` function at work on one request, in the Book that
// request was handed.
type Service struct {
	Store receiptstore.Store
	// Ledger supplies the Book's Categories, the model's Category enum.
	Ledger ledger.Ledger
	OCR    OCR
	// FolderID is the Book's Drive folder.
	FolderID string
	// Kind is the Book's kind, which decides the prompt (PromptFor).
	Kind ledger.BookKind
	// Book is the Book the request was handed; its Google failures are
	// explained by it (deps.Book.Explain).
	Book deps.Book
}

// Request is the POST body: the Drive file ID the upload returned.
type Request struct {
	FileID string `json:"fileId"`
}

// Handler is the guarded function: a valid Session first, then the work.
func (h Wiring) Handler() http.HandlerFunc {
	return session.Require(h.serve)
}

// Handler is the production entry point: Session, method, then the Gemini
// configuration and the Household's Books from the environment.
func Handler(w http.ResponseWriter, r *http.Request) {
	function.Production(func(r *http.Request) (http.HandlerFunc, error) {
		cfg, err := ConfigFromEnv()
		if err != nil {
			return nil, err
		}
		d, err := deps.FromEnv(r.Context())
		if err != nil {
			return nil, err
		}
		return Wiring{Books: d.Books, OCR: NewGemini(cfg)}.serve, nil
	})(w, r)
}

// function is the `ocr` function's name and methods.
var function = endpoint.Function{Name: "ocr", Methods: []string{http.MethodPost}}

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
	Service{Store: book.Store, Ledger: book.Ledger, OCR: h.OCR, FolderID: book.FolderID, Kind: book.Kind, Book: book}.serve(w, r)
}

func (s Service) serve(w http.ResponseWriter, r *http.Request) {
	var req Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.FileID == "" {
		httpjson.WriteError(w, http.StatusBadRequest, "BAD_REQUEST", "The body must be JSON with fileId")
		return
	}

	ctx := r.Context()
	file, err := receiptstore.Locate(ctx, s.Store, s.FolderID, req.FileID)
	err = s.Book.Explain(ctx, err)
	if errors.Is(err, receiptstore.ErrNotFound) || errors.Is(err, receiptstore.ErrNotAReceipt) {
		httpjson.WriteError(w, http.StatusUnprocessableEntity, "RECEIPT_NOT_IN_STORE", "The Receipt is not in the Receipt Store; scan it again")
		return
	}
	if err != nil {
		googleerror.Write(w, err)
		return
	}
	if file.Size > MaxSize {
		tooLarge(w)
		return
	}
	if _, ok := receiptstore.ExtensionFor(file.MIMEType); !ok {
		httpjson.WriteError(w, http.StatusUnprocessableEntity, "UNSUPPORTED_TYPE", "Only photos and PDFs can be read")
		return
	}

	content, err := s.Store.Download(ctx, file.ID, MaxSize)
	err = s.Book.Explain(ctx, err)
	// Drive's size can be missing; the bytes are the truth.
	if errors.Is(err, receiptstore.ErrTooLarge) {
		tooLarge(w)
		return
	}
	if err != nil {
		googleerror.Write(w, err)
		return
	}

	snap, err := s.Ledger.Read(ctx, ledger.Categories)
	err = s.Book.Explain(ctx, err)
	if errors.Is(err, ledger.ErrNotFound) {
		httpjson.WriteError(w, http.StatusNotFound, "LEDGER_NOT_FOUND", "The Ledger is missing; run Bootstrap")
		return
	}
	if err != nil {
		googleerror.Write(w, err)
		return
	}
	categories := ledger.CategoryNames(ledger.ParseCategories(snap.Rows[ledger.Categories]))

	answer, err := s.OCR.Read(ctx, Receipt{Bytes: content, MIMEType: file.MIMEType, Categories: categories, Prompt: PromptFor(s.Kind)})
	if errors.Is(err, ErrBusy) {
		// Google's own words go to the log, never to the family's screen.
		log.Printf("ocr: %v", err)
		httpjson.WriteError(w, http.StatusServiceUnavailable, "OCR_BUSY", "Receipt reading is busy right now; try again in a moment")
		return
	}
	if err != nil {
		log.Printf("ocr: %v", err)
		httpjson.WriteError(w, http.StatusBadGateway, "GEMINI_ERROR", err.Error())
		return
	}
	result, err := Validate(answer, categories)
	var rejected *Rejected
	if errors.As(err, &rejected) {
		httpjson.WriteError(w, http.StatusUnprocessableEntity, rejected.Code, rejected.Message)
		return
	}
	if err != nil {
		httpjson.WriteError(w, http.StatusBadGateway, "GEMINI_ERROR", err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Write(w, http.StatusOK, result)
}

func tooLarge(w http.ResponseWriter) {
	httpjson.WriteError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "The Receipt is over 20 MB, too big to read")
}
