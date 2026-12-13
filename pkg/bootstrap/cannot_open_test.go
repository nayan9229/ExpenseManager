package bootstrap_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
)

func wantUnreachable(t *testing.T, status int, body map[string]any, folder, name string) {
	t.Helper()
	if status != http.StatusBadGateway || body["code"] != "BOOK_UNREACHABLE" {
		t.Fatalf("answer = %d %v, want 502 BOOK_UNREACHABLE", status, body)
	}
	message, _ := body["message"].(string)
	if !strings.Contains(message, name) {
		t.Errorf("message = %q, want it to name %q", message, name)
	}
	for _, leak := range []string{folder, "googleapi", "http", "File not found", "drive:"} {
		if strings.Contains(message, leak) {
			t.Errorf("message = %q, which must not contain %q", message, leak)
		}
	}
}

// The Admin's first open of a Book whose folder the Google Connection cannot
// reach says so by name and makes nothing anywhere.
func TestBootstrappingABookWhoseFolderCannotBeReachedSaysSoAndMakesNothing(t *testing.T) {
	for name, setUp := range map[string]func(household){
		"Drive refuses the folder": func(h household) { h.books.CannotReach(homeBuildFolder) },
		// A folder in the trash: Drive would still let a Ledger be made in
		// it, out of sight. Only asking about the folder itself tells.
		"only the folder check tells": func(h household) {
			h.books.FolderAnswers(homeBuildFolder, googleclient.FolderUnreachable(fmt.Errorf("drive: folder %s is in the trash", homeBuildFolder)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHousehold(t)
			setUp(h)
			before, family := h.snapshot(homeBuildFolder), h.snapshot(householdFolder)

			status, body := h.bootstrapBook(t, homeBuildFolder)

			wantUnreachable(t, status, body, homeBuildFolder, "Home Build")
			h.assertUntouched(t, "Home Build", homeBuildFolder, before)
			h.assertUntouched(t, "Family", householdFolder, family)
		})
	}
}

func TestBootstrappingABookWithADeadGoogleConnectionIsStillDisconnected(t *testing.T) {
	h := newHousehold(t)
	h.books.CannotReach(homeBuildFolder)
	dead := fmt.Errorf("drive: get folder %s: %w", homeBuildFolder, googleclient.ErrDisconnected)
	h.books.FolderAnswers(homeBuildFolder, dead)
	h.books.Book(homeBuildFolder).Store.Err = dead

	status, body := h.bootstrapBook(t, homeBuildFolder)

	if status != http.StatusBadGateway || body["code"] != "GOOGLE_DISCONNECTED" {
		t.Errorf("answer = %d %v, want 502 GOOGLE_DISCONNECTED", status, body)
	}
}

// Family's Bootstrap never asks about its folder and answers Google's
// failures as it always has.
func TestFamilysBootstrapIsUntouchedByTheFolderCheck(t *testing.T) {
	h := newHousehold(t)
	h.books.FolderAnswers(householdFolder, deps.NotFoundInDrive(householdFolder))

	status, body := call(t, h.srv, http.MethodPost, pairedCookie(t))

	if status != http.StatusOK {
		t.Fatalf("Family's Bootstrap = %d %v, want 200", status, body)
	}

	h.books.Family().Store.Err = deps.NotFoundInDrive(householdFolder)
	status, body = call(t, h.srv, http.MethodPost, pairedCookie(t))

	if status != http.StatusBadGateway || body["code"] != "GOOGLE_ERROR" || body["message"] != deps.NotFoundInDrive(householdFolder).Error() {
		t.Errorf("Family's Bootstrap = %d %v, want 502 GOOGLE_ERROR with Google's words, as before Books", status, body)
	}
	if errors.Is(deps.NotFoundInDrive(householdFolder), googleclient.ErrDisconnected) {
		t.Error("a folder out of reach reads as a dead Google Connection")
	}
}
