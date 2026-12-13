package expenses_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// wantUnreachable fails the test unless the answer is a Book whose folder
// the Google Connection cannot reach: 502, the code the device recognises, a
// message naming the Book, and nothing of what Google said.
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

func TestABookWhoseFolderCannotBeReachedSaysSoByName(t *testing.T) {
	f := withTwoBooks(t)
	f.books.CannotReach(homeBuildFolder)

	status, body := readBook(t, f, homeBuildFolder)

	wantUnreachable(t, status, body, homeBuildFolder, "Home Build")
}

// Drive may answer a search inside a folder this account cannot see with
// no files at all, which reads as a Ledger not made yet. The folder itself
// is then asked about, and it is the folder that is out of reach.
func TestABookWhoseFolderDriveDoesNotShowIsUnreachableNotUnbootstrapped(t *testing.T) {
	f := withTwoBooks(t)
	f.ledger.Tab(ledger.Books).Rows = append(f.ledger.Tab(ledger.Books).Rows, []string{"Garden", "monthly", "garden-folder", "", ""})
	f.books.FolderAnswers("garden-folder", deps.NotFoundInDrive("garden-folder"))

	status, body := readBook(t, f, "garden-folder")

	wantUnreachable(t, status, body, "garden-folder", "Garden")
}

func TestADeadGoogleConnectionWinsOverABookThatCannotBeReached(t *testing.T) {
	for name, setUp := range map[string]func(fixture){
		"the Book's Ledger fails as dead": func(f fixture) {
			f.books.CannotReach(homeBuildFolder)
			f.books.Book(homeBuildFolder).Ledger.Err = deadConnection()
		},
		"the folder check fails as dead": func(f fixture) {
			homeBuild := f.books.Book(homeBuildFolder).Ledger
			homeBuild.Exists = false
			f.books.FolderAnswers(homeBuildFolder, deadConnection())
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			setUp(f)

			status, raw := callBook(t, f, homeBuildFolder)

			wantDisconnected(t, status, raw)
		})
	}
}

// callBook GETs the read model naming the Book in folder, as raw text.
func callBook(t *testing.T, f fixture, folder string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, f.srv.URL+"/api/expenses?book="+folder, nil)
	req.AddCookie(pairedCookie(t))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

func TestABookNotBootstrappedInAFolderThatCanBeReachedStillAsksForBootstrap(t *testing.T) {
	f := withTwoBooks(t)
	f.ledger.Tab(ledger.Books).Rows = append(f.ledger.Tab(ledger.Books).Rows, []string{"Garden", "monthly", "garden-folder", "", ""})
	f.books.FolderAnswers("garden-folder", nil)

	status, body := readBook(t, f, "garden-folder")

	if status != http.StatusNotFound || body["code"] != "LEDGER_NOT_FOUND" {
		t.Errorf("answer = %d %v, want 404 LEDGER_NOT_FOUND", status, body)
	}
}

// The row's kind is checked against the Budget column of the Book's own
// Categories tab, which the read already fetches: a Book whose kind was
// changed after setup refuses to open rather than read its Budgets wrongly.
func TestABookWhoseKindNoLongerMatchesItsLedgerDoesNotOpen(t *testing.T) {
	for name, c := range map[string]struct {
		folder, book, header string
	}{
		"a Whole Book set up as Monthly": {homeBuildFolder, "Home Build", "Monthly_Budget_Limit"},
		"a Monthly Book set up as Whole": {shopFolder, "Shop", "Budget_Limit"},
	} {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			f.books.Book(c.folder).Ledger.Tab(ledger.Categories).Header[3] = c.header

			status, body := readBook(t, f, c.folder)

			if status != http.StatusConflict || body["code"] != "BOOK_KIND_MISMATCH" {
				t.Fatalf("answer = %d %v, want 409 BOOK_KIND_MISMATCH", status, body)
			}
			if message, _ := body["message"].(string); !strings.Contains(message, c.book) || !strings.Contains(message, "kind was changed after setup") {
				t.Errorf("message = %q, want it to name %q and say its kind was changed after setup", message, c.book)
			}
			if _, ok := body["categories"]; ok {
				t.Error("the Book's Categories were sent although its kind does not match")
			}
		})
	}
}

// Only a Budget column headed as the other kind's is a mismatch: one the
// Admin retitled says nothing about the kind, and the Book opens as before.
func TestABudgetColumnHeadedAsNeitherKindIsNotAMismatch(t *testing.T) {
	f := withTwoBooks(t)
	f.books.Book(homeBuildFolder).Ledger.Tab(ledger.Categories).Header[3] = "Budget (whole build)"

	status, body := readBook(t, f, homeBuildFolder)

	if status != http.StatusOK {
		t.Errorf("answer = %d %v, want 200", status, body)
	}
}

// A Book that cannot open fails on its own (ADR-0005): Family's read model is
// byte for byte what it is when every Book is fine.
func TestABookThatCannotOpenNeverChangesFamilysReadModel(t *testing.T) {
	fine := withTwoBooks(t)
	_, want := readModel(t, fine)
	broken := withTwoBooks(t)
	broken.books.CannotReach(homeBuildFolder)
	broken.books.Book(shopFolder).Ledger.Tab(ledger.Categories).Header[3] = "Budget_Limit"
	if status, _ := callBook(t, broken, homeBuildFolder); status != http.StatusBadGateway {
		t.Fatalf("Home Build answered %d, want it unreachable", status)
	}
	if status, _ := callBook(t, broken, shopFolder); status != http.StatusConflict {
		t.Fatalf("Shop answered %d, want its kind mismatched", status)
	}

	_, got := readModel(t, broken)

	if got != want {
		t.Errorf("Family's read model with two Books that cannot open =\n%s\nwant\n%s", got, want)
	}
}

// Family's own failures answer as they did before Books: Google's answer
// about the Family folder is GOOGLE_ERROR, a missing Ledger asks for
// Bootstrap, and Family's Budget column is never taken for a kind.
func TestFamilysOwnFailuresAnswerAsBefore(t *testing.T) {
	t.Run("Google cannot reach the Family folder", func(t *testing.T) {
		f := withTwoBooks(t)
		f.ledger.Err = deps.NotFoundInDrive(householdID)

		status, raw := call(t, f.srv, http.MethodGet, pairedCookie(t))

		want := `{"code":"GOOGLE_ERROR","message":` + jsonString(t, deps.NotFoundInDrive(householdID).Error()) + `}`
		if status != http.StatusBadGateway || strings.TrimSpace(raw) != want {
			t.Errorf("answer = %d %s, want 502 %s", status, raw, want)
		}
	})
	t.Run("the Family Ledger is missing", func(t *testing.T) {
		f := withTwoBooks(t)
		f.ledger.Exists = false
		f.books.FolderAnswers(householdID, deps.NotFoundInDrive(householdID))

		status, raw := call(t, f.srv, http.MethodGet, pairedCookie(t))

		if status != http.StatusNotFound || !strings.Contains(raw, `"code":"LEDGER_NOT_FOUND"`) {
			t.Errorf("answer = %d %s, want 404 LEDGER_NOT_FOUND", status, raw)
		}
	})
	t.Run("Family's Budget column is headed as a Whole Book's", func(t *testing.T) {
		f := withTwoBooks(t)
		f.ledger.Tab(ledger.Categories).Header[3] = "Budget_Limit"

		status, raw := call(t, f.srv, http.MethodGet, pairedCookie(t))

		if status != http.StatusOK {
			t.Errorf("answer = %d %s, want 200", status, raw)
		}
	})
}

func jsonString(t *testing.T, s string) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
