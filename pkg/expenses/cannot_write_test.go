package expenses_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// writesInHomeBuild are a create, an edit and a delete naming Home Build,
// each of an Expense Home Build holds (home-1) or would take (steelCreate).
func writesInHomeBuild() map[string]func(*testing.T, fixture) (int, map[string]any, string) {
	return map[string]func(*testing.T, fixture) (int, map[string]any, string){
		"creating": func(t *testing.T, f fixture) (int, map[string]any, string) {
			return sendTo(t, f, http.MethodPost, homeBuildFolder, "", steelCreate())
		},
		"editing": func(t *testing.T, f fixture) (int, map[string]any, string) {
			return sendTo(t, f, http.MethodPut, homeBuildFolder, "", map[string]any{"id": "home-1", "merchantNote": "TMT bars, 12 mm"})
		},
		"deleting": func(t *testing.T, f fixture) (int, map[string]any, string) {
			return sendTo(t, f, http.MethodDelete, homeBuildFolder, "&id=home-1", nil)
		},
	}
}

// A write in a Book whose folder cannot be reached says so the way its read
// does, so the Offline Queue keeps the item waiting and nothing of what
// Google answered reaches a screen.
func TestAWriteInABookWhoseFolderCannotBeReachedSaysSoByName(t *testing.T) {
	for name, write := range writesInHomeBuild() {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			f.books.CannotReach(homeBuildFolder)
			untouched(t, f, householdID, shopFolder)

			status, body, _ := write(t, f)

			wantUnreachable(t, status, body, homeBuildFolder, "Home Build")
		})
	}
}

// Drive may answer a search inside a folder it does not show with nothing,
// which reads as a Ledger not made yet: the folder is then asked about, as
// on a read.
func TestAWriteInABookWhoseFolderDriveDoesNotShowIsUnreachableNotUnbootstrapped(t *testing.T) {
	for name, write := range writesInHomeBuild() {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			f.books.Book(homeBuildFolder).Ledger.Exists = false
			f.books.FolderAnswers(homeBuildFolder, deps.NotFoundInDrive(homeBuildFolder))

			status, body, _ := write(t, f)

			wantUnreachable(t, status, body, homeBuildFolder, "Home Build")
		})
	}
}

func TestADeadGoogleConnectionWinsOverABookThatCannotBeWrittenTo(t *testing.T) {
	for name, write := range writesInHomeBuild() {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			f.books.CannotReach(homeBuildFolder)
			f.books.Book(homeBuildFolder).Ledger.Err = deadConnection()

			status, _, raw := write(t, f)

			wantDisconnected(t, status, raw)
		})
	}
}

// Family's writes answer Google's failures as they did before Books: its
// own folder out of reach is GOOGLE_ERROR with Google's words.
func TestAFamilyWriteGoogleCannotServeIsAGoogleErrorAsBefore(t *testing.T) {
	f := withTwoBooks(t)
	f.ledger.Err = deps.NotFoundInDrive(householdID)

	status, body, raw := post(t, f, validCreate())

	if status != http.StatusBadGateway || body["code"] != "GOOGLE_ERROR" || !strings.Contains(raw, "File not found") {
		t.Errorf("answer = %d %s, want 502 GOOGLE_ERROR with Google's words", status, raw)
	}
	if rows := f.ledger.Tab(ledger.Expenses).Rows; len(rows) != 1 {
		t.Errorf("Family's Expenses = %q, want only fam-1", rows)
	}
}

// A Book whose Ledger was set up as the other kind refuses a create or an
// edit with BOOK_KIND_MISMATCH and writes nothing, as its read does: its
// Budgets would be read with the wrong meaning.
func TestAWriteInABookWhoseKindNoLongerMatchesItsLedgerChangesNothing(t *testing.T) {
	for name, write := range map[string]func(*testing.T, fixture) (int, map[string]any, string){
		"creating": func(t *testing.T, f fixture) (int, map[string]any, string) {
			return sendTo(t, f, http.MethodPost, homeBuildFolder, "", steelCreate())
		},
		"editing": func(t *testing.T, f fixture) (int, map[string]any, string) {
			return sendTo(t, f, http.MethodPut, homeBuildFolder, "", map[string]any{"id": "home-1", "merchantNote": "TMT bars, 12 mm"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			f.books.Book(homeBuildFolder).Ledger.Tab(ledger.Categories).Header[3] = "Monthly_Budget_Limit"
			untouched(t, f, householdID, shopFolder, homeBuildFolder)

			status, body, raw := write(t, f)

			if status != http.StatusConflict || body["code"] != "BOOK_KIND_MISMATCH" {
				t.Fatalf("answer = %d %s, want 409 BOOK_KIND_MISMATCH", status, raw)
			}
			if message, _ := body["message"].(string); !strings.Contains(message, "Home Build") {
				t.Errorf("message = %q, want it to name Home Build", message)
			}
		})
	}
}

// Family has no kind to mismatch: a create there goes in whatever its
// Budget column is headed.
func TestAFamilyWriteNeverChecksAKind(t *testing.T) {
	f := withTwoBooks(t)
	f.ledger.Tab(ledger.Categories).Header[3] = "Budget_Limit"

	status, _, raw := post(t, f, validCreate())

	if status != http.StatusCreated {
		t.Errorf("answer = %d %s, want 201", status, raw)
	}
}
