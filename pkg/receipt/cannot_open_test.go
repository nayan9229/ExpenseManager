package receipt_test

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
		if strings.Contains(string(a.raw), leak) {
			t.Errorf("body = %s, which must not contain %q", a.raw, leak)
		}
	}
}

func TestAReceiptInABookWhoseFolderCannotBeReachedSaysSoByName(t *testing.T) {
	for name, query := range map[string]string{"the Receipt": "", "its thumbnail": "&thumb=1"} {
		t.Run(name, func(t *testing.T) {
			books, f := withBooks(t)
			id := fileIn(t, books, homeBuildFolder, homeBuildFolder, invoice("invoice-1"))
			books.CannotReach(homeBuildFolder)

			a := get(t, f, http.MethodGet, "?id="+id+query+"&book="+homeBuildFolder, pairedCookie(t))

			wantUnreachable(t, a, homeBuildFolder, "Home Build")
		})
	}
}

// Drive answers a file it does not show this account as not found: when
// that file was asked for in a Book whose folder cannot be reached, it is
// the folder that is out of reach, not the Receipt that is missing.
func TestAReceiptNotFoundInAFolderThatCannotBeReachedIsTheFoldersFault(t *testing.T) {
	books, f := withBooks(t)
	books.FolderAnswers(homeBuildFolder, deps.NotFoundInDrive(homeBuildFolder))

	a := get(t, f, http.MethodGet, "?id=invoice-1&book="+homeBuildFolder, pairedCookie(t))

	wantUnreachable(t, a, homeBuildFolder, "Home Build")
}

func TestAReceiptNotFoundInAFolderThatCanBeReachedIsStillNotFound(t *testing.T) {
	books, f := withBooks(t)
	books.FolderAnswers(homeBuildFolder, nil)

	a := get(t, f, http.MethodGet, "?id=invoice-1&book="+homeBuildFolder, pairedCookie(t))

	if a.status != http.StatusNotFound || a.body["code"] != "RECEIPT_NOT_FOUND" {
		t.Fatalf("answer = %d %s, want 404 RECEIPT_NOT_FOUND", a.status, a.raw)
	}
}

func TestADeadGoogleConnectionWinsOverAReceiptInABookThatCannotBeReached(t *testing.T) {
	books, f := withBooks(t)
	books.CannotReach(homeBuildFolder)
	books.Book(homeBuildFolder).Store.Err = fmt.Errorf("drive: get under %s: %w", homeBuildFolder, googleclient.ErrDisconnected)

	a := get(t, f, http.MethodGet, "?id=invoice-1&book="+homeBuildFolder, pairedCookie(t))

	if a.status != http.StatusBadGateway || a.body["code"] != "GOOGLE_DISCONNECTED" {
		t.Fatalf("answer = %d %s, want 502 GOOGLE_DISCONNECTED", a.status, a.raw)
	}
}
