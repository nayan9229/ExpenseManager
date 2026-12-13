package uploadurl_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
	"github.com/nayan9229/ExpenseManager/pkg/uploadurl"
)

const (
	homeBuildFolder = "home-build-folder"
	shopFolder      = "shop-folder"
)

// withBooks serves upload-url for a Household that keeps Home Build and
// Shop beside Family.
func withBooks(t *testing.T) (*deps.Fake, *httptest.Server) {
	t.Helper()
	t.Setenv("JWT_SECRET", jwtSecret)
	books := deps.NewFake(householdID)
	books.Family().Ledger.Seed(ledger.Books,
		[]string{"Home Build", "whole", homeBuildFolder, "brass", "admin, parent"},
		[]string{"Shop", "monthly", shopFolder, "", ""},
	)
	srv := httptest.NewServer(uploadurl.Wiring{Books: books.Books()}.Handler())
	t.Cleanup(srv.Close)
	return books, srv
}

func postTo(t *testing.T, srv *httptest.Server, folder string, body any) answer {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/upload-url?book="+folder, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", appOrigin)
	req.AddCookie(pairedCookie(t))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	a := answer{status: res.StatusCode, raw: string(out), header: res.Header}
	_ = json.Unmarshal(out, &a.body)
	return a
}

type storeState struct {
	Folders []receiptstore.FakeFolder
	Uploads []receiptstore.FakeUpload
	Writes  int
}

func stateOf(s *receiptstore.Fake) storeState {
	return storeState{Folders: append([]receiptstore.FakeFolder(nil), s.Folders...), Uploads: append([]receiptstore.FakeUpload(nil), s.Uploads...), Writes: s.Writes}
}

func TestAnUploadInABookOpensInItsOwnReceiptStoreAlone(t *testing.T) {
	books, srv := withBooks(t)
	family, shop := stateOf(books.Family().Store), stateOf(books.Book(shopFolder).Store)

	a := postTo(t, srv, homeBuildFolder, jpegRequest())

	if a.status != http.StatusOK {
		t.Fatalf("status = %d body = %s, want 200", a.status, a.raw)
	}
	store := books.Book(homeBuildFolder).Store
	receipts := store.Find(homeBuildFolder, "Receipts")
	if receipts == nil {
		t.Fatalf("no Receipts folder in Home Build's folder: %+v", store.Folders)
	}
	month := store.Find(store.Find(receipts.ID, "2026").ID, "10-October")
	if len(store.Uploads) != 1 || month == nil || store.Uploads[0].FolderID != month.ID {
		t.Fatalf("uploads = %+v, want one session in Home Build's Receipts/2026/10-October", store.Uploads)
	}
	if a.body["uploadUrl"] != store.Uploads[0].SessionURI || a.body["folderPath"] != "Receipts/2026/10-October" {
		t.Errorf("body = %s, want Home Build's session", a.raw)
	}
	if got := stateOf(books.Family().Store); !reflect.DeepEqual(got, family) {
		t.Errorf("Family's Receipt Store changed: %+v", got)
	}
	if got := stateOf(books.Book(shopFolder).Store); !reflect.DeepEqual(got, shop) {
		t.Errorf("Shop's Receipt Store changed: %+v", got)
	}
	if books.Family().Ledger.Writes != 0 {
		t.Error("the Family Ledger was written to")
	}
}

func TestAnUploadNamingAFolderThatIsNotABookOpensNothing(t *testing.T) {
	books, srv := withBooks(t)

	a := postTo(t, srv, "stranger-folder", jpegRequest())

	if a.status != http.StatusNotFound || a.body["code"] != "UNKNOWN_BOOK" {
		t.Fatalf("status = %d body = %s, want 404 UNKNOWN_BOOK", a.status, a.raw)
	}
	for _, folder := range []string{householdID, homeBuildFolder, shopFolder, "stranger-folder"} {
		if s := books.Book(folder).Store; len(s.Folders) != 0 || len(s.Uploads) != 0 {
			t.Errorf("the Receipt Store of %s changed: %+v", folder, stateOf(s))
		}
	}
}
