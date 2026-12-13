package receipt_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receipt"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

const (
	homeBuildFolder = "home-build-folder"
	shopFolder      = "shop-folder"
)

// withBooks serves the receipt function for a Household that keeps Home
// Build and Shop beside Family.
func withBooks(t *testing.T) (*deps.Fake, fixture) {
	t.Helper()
	t.Setenv("JWT_SECRET", jwtSecret)
	books := deps.NewFake(householdID)
	books.Family().Ledger.Seed(ledger.Books,
		[]string{"Home Build", "whole", homeBuildFolder, "brass", "admin, parent"},
		[]string{"Shop", "monthly", shopFolder, "", ""},
	)
	f := fixture{store: books.Family().Store}
	f.srv = httptest.NewServer(receipt.Wiring{Books: books.Books()}.Handler())
	t.Cleanup(f.srv.Close)
	return books, f
}

// fileIn files a Receipt in the Receipts/2026/10-October tree under root,
// as seen through the Receipt Store of the Book in folder. Production has
// one Drive behind every Book, so a Book's Store sees other Books' trees.
func fileIn(t *testing.T, books *deps.Fake, folder, root string, file receiptstore.FakeFile) string {
	t.Helper()
	store := books.Book(folder).Store
	month, err := receiptstore.EnsureMonthFolder(context.Background(), store, root, time.Date(2026, 10, 30, 0, 0, 0, 0, ledger.IST))
	if err != nil {
		t.Fatal(err)
	}
	file.ParentID = month.ID
	store.AddFile(file)
	return file.ID
}

func invoice(id string) receiptstore.FakeFile {
	return receiptstore.FakeFile{ID: id, Name: "2026-10-30_Steel_45000.jpg", MIMEType: "image/jpeg", Content: photo,
		Thumbnail: []byte("thumb of " + id), ThumbnailType: "image/jpeg"}
}

func TestAReceiptInABookIsFetchedFromItsReceiptStoreAlone(t *testing.T) {
	books, f := withBooks(t)
	id := fileIn(t, books, homeBuildFolder, homeBuildFolder, invoice("invoice-1"))

	full := get(t, f, http.MethodGet, "?id="+id+"&book="+homeBuildFolder, pairedCookie(t))
	thumb := get(t, f, http.MethodGet, "?id="+id+"&thumb=1&book="+homeBuildFolder, pairedCookie(t))

	if full.status != http.StatusOK || !bytes.Equal(full.raw, photo) {
		t.Fatalf("Receipt: status = %d, %d bytes, want 200 with the invoice", full.status, len(full.raw))
	}
	if thumb.status != http.StatusOK || string(thumb.raw) != "thumb of "+id {
		t.Fatalf("thumbnail: status = %d body = %s, want 200 with the invoice's thumbnail", thumb.status, thumb.raw)
	}
	store := books.Book(homeBuildFolder).Store
	if !reflect.DeepEqual(store.Downloads, []string{id}) || !reflect.DeepEqual(store.Thumbnails, []string{id}) {
		t.Errorf("Home Build's downloads %v, thumbnails %v, want the invoice once each", store.Downloads, store.Thumbnails)
	}
	for _, folder := range []string{householdID, shopFolder} {
		if s := books.Book(folder).Store; len(s.Downloads) != 0 || len(s.Thumbnails) != 0 {
			t.Errorf("the Receipt Store of %s was read: %v %v", folder, s.Downloads, s.Thumbnails)
		}
	}
}

func TestAReceiptOfAnotherBookCannotBeFetchedThroughThisOne(t *testing.T) {
	for name, root := range map[string]string{"Family's": householdID, "Shop's": shopFolder} {
		t.Run(name, func(t *testing.T) {
			books, f := withBooks(t)
			id := fileIn(t, books, homeBuildFolder, root, invoice("other-books-receipt"))

			for _, query := range []string{"?id=" + id + "&book=" + homeBuildFolder, "?id=" + id + "&thumb=1&book=" + homeBuildFolder} {
				a := get(t, f, http.MethodGet, query, pairedCookie(t))

				if a.status != http.StatusNotFound || a.body["code"] != "RECEIPT_NOT_FOUND" {
					t.Errorf("%s: got %d %s, want 404 RECEIPT_NOT_FOUND", query, a.status, a.raw)
				}
			}
			if s := books.Book(homeBuildFolder).Store; len(s.Downloads) != 0 || len(s.Thumbnails) != 0 {
				t.Errorf("the other Book's Receipt was read: %v %v", s.Downloads, s.Thumbnails)
			}
		})
	}
}

func TestAReceiptAddressNamingNoBookIsFamilysAlone(t *testing.T) {
	books, f := withBooks(t)
	familyID := fileIn(t, books, householdID, householdID, invoice("bill-1"))
	buildID := fileIn(t, books, householdID, homeBuildFolder, invoice("invoice-1"))

	if a := get(t, f, http.MethodGet, "?id="+familyID, pairedCookie(t)); a.status != http.StatusOK {
		t.Errorf("Family's Receipt: status = %d, want 200", a.status)
	}
	if a := get(t, f, http.MethodGet, "?id="+buildID, pairedCookie(t)); a.status != http.StatusNotFound {
		t.Errorf("Home Build's Receipt with no book: status = %d %s, want 404", a.status, a.raw)
	}
}

func TestAReceiptAddressNamingAFolderThatIsNotABookReadsNothing(t *testing.T) {
	books, f := withBooks(t)
	id := fileIn(t, books, "stranger-folder", "stranger-folder", invoice("x-1"))

	a := get(t, f, http.MethodGet, "?id="+id+"&book=stranger-folder", pairedCookie(t))

	if a.status != http.StatusNotFound || a.body["code"] != "UNKNOWN_BOOK" {
		t.Fatalf("got %d %s, want 404 UNKNOWN_BOOK", a.status, a.raw)
	}
	if s := books.Book("stranger-folder").Store; len(s.Downloads) != 0 {
		t.Error("a folder that is not a Book was read")
	}
}
