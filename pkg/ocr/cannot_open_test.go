package ocr_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
)

// wantUnreachable fails the test unless a is a Book whose folder the Google
// Connection cannot reach: 502 BOOK_UNREACHABLE naming the Book, and
// nothing of what Google said.
func wantUnreachable(t *testing.T, a answer, folder, name string) {
	t.Helper()
	if a.status != http.StatusBadGateway || a.body["code"] != "BOOK_UNREACHABLE" {
		t.Fatalf("answer = %d %s, want 502 BOOK_UNREACHABLE", a.status, a.raw)
	}
	message, _ := a.body["message"].(string)
	if !strings.Contains(message, name) {
		t.Errorf("message = %q, want it to name %q", message, name)
	}
	for _, leak := range []string{folder, "googleapi", "http", "File not found", "drive:"} {
		if strings.Contains(a.raw, leak) {
			t.Errorf("body = %s, which must not contain %q", a.raw, leak)
		}
	}
}

func TestOCRInABookWhoseFolderCannotBeReachedSaysSoByName(t *testing.T) {
	h := withBooks(t)
	id := h.fileIn(t, homeBuildFolder, homeBuildFolder, "invoice-1")
	h.books.CannotReach(homeBuildFolder)

	a := h.readIn(t, homeBuildFolder, id)

	wantUnreachable(t, a, homeBuildFolder, "Home Build")
	if len(h.model.Seen) != 0 {
		t.Errorf("the model was asked %d times, want never", len(h.model.Seen))
	}
}

// The Receipt was read but the Book's Ledger was not found, and the folder,
// asked about, is out of reach: the folder's fault, not a missing Bootstrap.
func TestOCRInABookWhoseLedgerDriveDoesNotShowIsUnreachableNotUnbootstrapped(t *testing.T) {
	h := withBooks(t)
	id := h.fileIn(t, homeBuildFolder, homeBuildFolder, "invoice-1")
	h.books.Book(homeBuildFolder).Ledger.Exists = false
	h.books.FolderAnswers(homeBuildFolder, deps.NotFoundInDrive(homeBuildFolder))

	a := h.readIn(t, homeBuildFolder, id)

	wantUnreachable(t, a, homeBuildFolder, "Home Build")
}

func TestOCRInABookWithADeadGoogleConnectionIsDisconnected(t *testing.T) {
	h := withBooks(t)
	id := h.fileIn(t, homeBuildFolder, homeBuildFolder, "invoice-1")
	h.books.CannotReach(homeBuildFolder)
	h.books.Book(homeBuildFolder).Store.Err = fmt.Errorf("drive: get under %s: %w", homeBuildFolder, googleclient.ErrDisconnected)

	a := h.readIn(t, homeBuildFolder, id)

	if a.status != http.StatusBadGateway || a.body["code"] != "GOOGLE_DISCONNECTED" {
		t.Fatalf("answer = %d %s, want 502 GOOGLE_DISCONNECTED", a.status, a.raw)
	}
}
