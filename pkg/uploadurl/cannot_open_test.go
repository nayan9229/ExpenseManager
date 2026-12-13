package uploadurl_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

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

func TestAnUploadAddressInABookWhoseFolderCannotBeReachedSaysSoByName(t *testing.T) {
	books, srv := withBooks(t)
	books.CannotReach(homeBuildFolder)

	a := postTo(t, srv, homeBuildFolder, jpegRequest())

	wantUnreachable(t, a, homeBuildFolder, "Home Build")
}

func TestADeadGoogleConnectionWinsOverABookWhoseFolderCannotBeReached(t *testing.T) {
	books, srv := withBooks(t)
	books.CannotReach(homeBuildFolder)
	books.Book(homeBuildFolder).Store.Err = fmt.Errorf("drive: list under %s: %w", homeBuildFolder, googleclient.ErrDisconnected)

	a := postTo(t, srv, homeBuildFolder, jpegRequest())

	if a.status != http.StatusBadGateway || a.body["code"] != "GOOGLE_DISCONNECTED" {
		t.Fatalf("answer = %d %s, want 502 GOOGLE_DISCONNECTED", a.status, a.raw)
	}
}
