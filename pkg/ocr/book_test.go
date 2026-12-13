package ocr_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/ocr"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

const (
	homeBuildFolder = "home-build-folder"
	shopFolder      = "shop-folder"
)

// steelInvoice is what the model answers for a supplier's invoice in Home
// Build.
var steelInvoice = strings.Replace(pharmacyBill, `"Medical & Pharmacy"`, `"Steel"`, 1)

// bookHousehold is a Household keeping Home Build (its own Categories) and
// Shop beside Family, with the ocr function served over it.
type bookHousehold struct {
	books *deps.Fake
	model *ocr.Fake
	srv   *httptest.Server
}

func withBooks(t *testing.T) bookHousehold {
	t.Helper()
	t.Setenv("JWT_SECRET", jwtSecret)
	h := bookHousehold{books: deps.NewFake(householdID), model: ocr.NewFake()}
	family := h.books.Family().Ledger
	family.Seed(ledger.Categories, categoryRows(householdCategories...)...)
	family.Seed(ledger.Books,
		[]string{"Home Build", "whole", homeBuildFolder, "brass", "admin, parent"},
		[]string{"Shop", "monthly", shopFolder, "", ""},
	)
	h.books.Book(homeBuildFolder).Ledger.Seed(ledger.Categories, categoryRows("Cement & Concrete", "Steel", "Labour", "Other")...)
	h.books.Book(shopFolder).Ledger.Seed(ledger.Categories, categoryRows("Stock")...)
	h.model.Answer = ocr.Answer{FinishReason: "STOP", Text: steelInvoice, ModelVersion: "gemini-3.5-flash-lite"}
	h.srv = httptest.NewServer(ocr.Wiring{Books: h.books.Books(), OCR: h.model}.Handler())
	t.Cleanup(h.srv.Close)
	return h
}

// fileIn puts a JPEG in the Receipts/2026/10-October tree under root, as
// seen through the Receipt Store of the Book in folder. Production has one
// Drive behind every Book, so a Book's Store sees other Books' trees too.
func (h bookHousehold) fileIn(t *testing.T, folder, root, id string) string {
	t.Helper()
	store := h.books.Book(folder).Store
	month, err := receiptstore.EnsureMonthFolder(t.Context(), store, root, time.Date(2026, 10, 30, 0, 0, 0, 0, ledger.IST))
	if err != nil {
		t.Fatal(err)
	}
	store.AddFile(receiptstore.FakeFile{ID: id, ParentID: month.ID, Name: id + ".jpg", MIMEType: "image/jpeg", Content: photo})
	return id
}

func (h bookHousehold) readIn(t *testing.T, folder, fileID string) answer {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"fileId": fileID})
	req, _ := http.NewRequest(http.MethodPost, h.srv.URL+"/api/ocr?book="+folder, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(pairedCookie(t))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	a := answer{status: res.StatusCode, raw: string(out)}
	_ = json.Unmarshal(out, &a.body)
	return a
}

// errTouched fails any call to a Ledger that must not be reached.
var errTouched = errors.New("a Ledger that must not be reached was reached")

func TestOCRInABookReadsItsReceiptAndOffersItsCategories(t *testing.T) {
	h := withBooks(t)
	id := h.fileIn(t, homeBuildFolder, homeBuildFolder, "invoice-1")

	a := h.readIn(t, homeBuildFolder, id)

	if a.status != http.StatusOK || a.body["category"] != "Steel" {
		t.Fatalf("status = %d body = %s, want 200 with Steel", a.status, a.raw)
	}
	if len(h.model.Seen) != 1 {
		t.Fatalf("model saw %d receipts, want 1", len(h.model.Seen))
	}
	if got, want := h.model.Seen[0].Categories, []string{"Cement & Concrete", "Steel", "Labour", "Other"}; !reflect.DeepEqual(got, want) {
		t.Errorf("model was offered %q, want Home Build's own %q", got, want)
	}
	if got := h.books.Book(homeBuildFolder).Store.Downloads; !reflect.DeepEqual(got, []string{id}) {
		t.Errorf("Home Build's downloads = %v, want the invoice", got)
	}
	for _, folder := range []string{householdID, shopFolder} {
		if b := h.books.Book(folder); len(b.Store.Downloads) != 0 || b.Store.Writes != 0 || b.Ledger.Writes != 0 {
			t.Errorf("the Book in %s was reached: downloads %v", folder, b.Store.Downloads)
		}
	}
}

// A Family Category is not one of Home Build's, so the model may not file a
// build invoice under it.
func TestOCRInABookDropsACategoryOfAnotherBook(t *testing.T) {
	h := withBooks(t)
	h.model.Answer.Text = pharmacyBill // answers Medical & Pharmacy, a Family Category
	id := h.fileIn(t, homeBuildFolder, homeBuildFolder, "invoice-1")

	a := h.readIn(t, homeBuildFolder, id)

	if a.status != http.StatusOK || a.body["category"] != nil {
		t.Errorf("status = %d body = %s, want 200 with no Category: Medical & Pharmacy is Family's", a.status, a.raw)
	}
}

func TestOCROfAReceiptFromAnotherBookIsRefused(t *testing.T) {
	for name, root := range map[string]string{"Family's": householdID, "Shop's": shopFolder} {
		t.Run(name, func(t *testing.T) {
			h := withBooks(t)
			id := h.fileIn(t, homeBuildFolder, root, "other-books-receipt")

			a := h.readIn(t, homeBuildFolder, id)

			if a.status != http.StatusUnprocessableEntity || a.body["code"] != "RECEIPT_NOT_IN_STORE" {
				t.Fatalf("status = %d body = %s, want 422 RECEIPT_NOT_IN_STORE", a.status, a.raw)
			}
			if len(h.model.Seen) != 0 || len(h.books.Book(homeBuildFolder).Store.Downloads) != 0 {
				t.Error("the other Book's Receipt was downloaded or sent to the model")
			}
		})
	}
}

func TestOCRNamingNoBookIsFamilysAlone(t *testing.T) {
	h := withBooks(t)
	h.model.Answer.Text = pharmacyBill
	id := h.fileIn(t, householdID, householdID, "bill-1")
	h.books.Book(homeBuildFolder).Ledger.Err = errTouched
	h.books.Book(shopFolder).Ledger.Err = errTouched

	a := send(t, h.srv.URL, http.MethodPost, map[string]any{"fileId": id}, pairedCookie(t))

	if a.status != http.StatusOK || a.body["category"] != "Medical & Pharmacy" {
		t.Fatalf("status = %d body = %s, want 200 from Family", a.status, a.raw)
	}
	if got := h.model.Seen[0].Categories; !reflect.DeepEqual(got, householdCategories) {
		t.Errorf("model was offered %q, want Family's", got)
	}
}

func TestOCRNamingAFolderThatIsNotABookReadsNothing(t *testing.T) {
	h := withBooks(t)
	id := h.fileIn(t, "stranger-folder", "stranger-folder", "x-1")

	a := h.readIn(t, "stranger-folder", id)

	if a.status != http.StatusNotFound || a.body["code"] != "UNKNOWN_BOOK" {
		t.Fatalf("status = %d body = %s, want 404 UNKNOWN_BOOK", a.status, a.raw)
	}
	if len(h.model.Seen) != 0 || len(h.books.Book("stranger-folder").Store.Downloads) != 0 {
		t.Error("a folder that is not a Book was read")
	}
}
