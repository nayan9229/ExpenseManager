package expenses_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// Payee (GLOSSARY: Payee; spec "Payee (release 2)"): who was paid, recorded
// on an Expense in a Whole Book (Home Build) and stored blank in a Monthly
// Book (Family, Shop) whatever the device sent.

// payeeColumn is where Payee sits in an Expenses row: last, after
// Receipt_Number.
const payeeColumn = 17

func TestAPayeeLoggedInAWholeBookIsStoredAndAnswered(t *testing.T) {
	f := withTwoBooks(t)
	untouched(t, f, householdID, shopFolder)
	req := steelCreate()
	req["payee"] = "Sharma Steel Traders"

	status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

	if status != http.StatusCreated {
		t.Fatalf("status = %d body = %s, want 201", status, raw)
	}
	if body["payee"] != "Sharma Steel Traders" {
		t.Errorf("payee = %v, want Sharma Steel Traders (body %s)", body["payee"], raw)
	}
	if row := homeBuildRows(f)[1]; len(row) != 18 || row[payeeColumn] != "Sharma Steel Traders" {
		t.Errorf("Home Build's row = %q, want Payee as its 18th cell", row)
	}
}

func TestAPayeeIsTrimmedWithItsInnerSpacesCollapsed(t *testing.T) {
	f := withTwoBooks(t)
	req := steelCreate()
	req["payee"] = "  Sharma \t Steel   Traders "

	status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

	if status != http.StatusCreated || body["payee"] != "Sharma Steel Traders" {
		t.Fatalf("status = %d body = %s, want 201 with payee Sharma Steel Traders", status, raw)
	}
	if got := homeBuildRows(f)[1][payeeColumn]; got != "Sharma Steel Traders" {
		t.Errorf("Payee cell = %q, want Sharma Steel Traders", got)
	}
}

func TestAPayeeOfEightyCharactersIsTakenAndEightyOneIsRefused(t *testing.T) {
	f := withTwoBooks(t)
	eighty := strings.Repeat("ई", 80) // characters, not bytes
	req := steelCreate()
	req["payee"] = " " + eighty + " "

	status, _, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

	if status != http.StatusCreated {
		t.Fatalf("80 characters: status = %d body = %s, want 201", status, raw)
	}

	untouched(t, f, householdID, shopFolder, homeBuildFolder)
	req = steelCreate()
	req["id"] = "7a2d3b63-9b1f-4e8c-8e66-1c0f2d4e8b21"
	req["payee"] = eighty + "x"

	status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

	if status != http.StatusUnprocessableEntity || body["code"] != "INVALID_PAYEE" || body["message"] != "The Payee can be at most 80 characters" {
		t.Errorf("81 characters: status = %d body = %s, want 422 INVALID_PAYEE \"The Payee can be at most 80 characters\"", status, raw)
	}
}

func TestAMonthlyBookStoresNoPayeeWhateverTheDeviceSent(t *testing.T) {
	tooLong := strings.Repeat("x", 81)
	for _, c := range []struct{ name, folder, category string }{
		{"Family", "", "Medical & Pharmacy"},
		{"Shop", shopFolder, "Stock"},
	} {
		for _, payee := range []string{"Sharma Steel Traders", tooLong} {
			t.Run(c.name, func(t *testing.T) {
				f := withTwoBooks(t)
				untouched(t, f, homeBuildFolder)
				req := validCreate()
				req["category"] = c.category
				req["payee"] = payee
				query := ""
				if c.folder != "" {
					query = "?book=" + c.folder
				}

				status, body, raw := send(t, f, http.MethodPost, query, req)

				if status != http.StatusCreated {
					t.Fatalf("status = %d body = %s, want 201 (a Monthly Book never refuses a Payee)", status, raw)
				}
				if body["payee"] != "" {
					t.Errorf("payee = %v, want blank", body["payee"])
				}
				book := f.ledger
				if c.folder != "" {
					book = f.books.Book(c.folder).Ledger
				}
				rows := book.Tab(ledger.Expenses).Rows
				if got := rows[len(rows)-1][payeeColumn]; got != "" {
					t.Errorf("Payee cell = %q, want blank", got)
				}
			})
		}
	}
}

// loggedWithPayee creates the steel Expense in Home Build with payee.
func loggedWithPayee(t *testing.T, f fixture, payee string) {
	t.Helper()
	req := steelCreate()
	req["payee"] = payee
	if status, _, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req); status != http.StatusCreated {
		t.Fatalf("create: status = %d body = %s", status, raw)
	}
}

func TestAPayeeCanBeChangedOrClearedOnEditAndAnEditWithoutItKeepsIt(t *testing.T) {
	f := withTwoBooks(t)
	loggedWithPayee(t, f, "Sharma Steel")

	edits := []struct {
		name string
		edit map[string]any
		want string
	}{
		{"an edit that leaves Payee out keeps it", map[string]any{"id": newID, "merchantNote": "TMT bars, 12 mm"}, "Sharma Steel"},
		{"a changed Payee is stored normalised", map[string]any{"id": newID, "payee": " Sharma  Steel Traders "}, "Sharma Steel Traders"},
		{"a blank Payee clears it", map[string]any{"id": newID, "payee": ""}, ""},
		{"a Payee can be set on an Expense that had none", map[string]any{"id": newID, "payee": "Gupta Hardware"}, "Gupta Hardware"},
	}
	for _, e := range edits {
		status, body, raw := sendTo(t, f, http.MethodPut, homeBuildFolder, "", e.edit)

		if status != http.StatusOK || body["payee"] != e.want {
			t.Fatalf("%s: status = %d body = %s, want 200 with payee %q", e.name, status, raw, e.want)
		}
		if got := homeBuildRows(f)[1][payeeColumn]; got != e.want {
			t.Errorf("%s: Payee cell = %q, want %q", e.name, got, e.want)
		}
	}
}

func TestAnEditWithAPayeeTooLongIsRefusedAndChangesNothing(t *testing.T) {
	f := withTwoBooks(t)
	loggedWithPayee(t, f, "Sharma Steel")
	untouched(t, f, householdID, shopFolder, homeBuildFolder)

	status, body, raw := sendTo(t, f, http.MethodPut, homeBuildFolder, "", map[string]any{"id": newID, "payee": strings.Repeat("x", 81)})

	if status != http.StatusUnprocessableEntity || body["code"] != "INVALID_PAYEE" {
		t.Errorf("status = %d body = %s, want 422 INVALID_PAYEE", status, raw)
	}
}

func TestAnEditInAMonthlyBookIgnoresThePayeeTheDeviceSent(t *testing.T) {
	f := newFixture(t)
	f.ledger.Seed(ledger.Expenses, storedExpense().Row())

	status, body, raw := send(t, f, http.MethodPut, "", map[string]any{"id": storedID, "payee": strings.Repeat("x", 81), "merchantNote": "tablets"})

	if status != http.StatusOK || body["payee"] != "" || body["merchantNote"] != "tablets" {
		t.Fatalf("status = %d body = %s, want 200 with the note changed and no payee", status, raw)
	}
	if got := f.ledger.Tab(ledger.Expenses).Rows[0][payeeColumn]; got != "" {
		t.Errorf("Payee cell = %q, want blank", got)
	}
}

func TestAPayeeComesBackWhenTheBookIsRead(t *testing.T) {
	f := withTwoBooks(t)
	loggedWithPayee(t, f, "Sharma Steel")

	status, body := readBook(t, f, homeBuildFolder)

	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	payees := map[any]any{}
	for _, e := range list(t, body, "expenses") {
		payees[e["id"]] = e["payee"]
	}
	// home-1 was written before the Payee column existed (17 cells).
	if want := map[any]any{newID: "Sharma Steel", "home-1": ""}; !reflect.DeepEqual(payees, want) {
		t.Errorf("payees = %v, want %v", payees, want)
	}
}

// A phone still on v1.3.0 knows nothing of Payee: its creates and edits
// carry no `payee`, in every Book, and must go on working.
func TestAPhoneFromBeforePayeeStillCreatesAndEditsInEveryBook(t *testing.T) {
	for _, c := range []struct{ name, folder, category string }{
		{"Family", "", "Medical & Pharmacy"},
		{"Shop", shopFolder, "Stock"},
		{"Home Build", homeBuildFolder, "Steel"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := withTwoBooks(t)
			query := ""
			if c.folder != "" {
				query = "?book=" + c.folder
			}
			create := validCreate() // no payee, as v1.3.0 sends it
			create["category"] = c.category

			status, body, raw := send(t, f, http.MethodPost, query, create)

			if status != http.StatusCreated || body["payee"] != "" {
				t.Fatalf("create: status = %d body = %s, want 201 with a blank payee", status, raw)
			}

			edit := map[string]any{"id": newID, "amount": 500, "merchantNote": "tablets", "paymentMethod": "UPI", "reimbursementStatus": "pending"}
			status, body, raw = send(t, f, http.MethodPut, query, edit)

			if status != http.StatusOK || body["amount"] != 500.0 || body["payee"] != "" {
				t.Fatalf("edit: status = %d body = %s, want 200 with the amount changed", status, raw)
			}
		})
	}
}

func TestAPhoneFromBeforePayeeKeepsAPayeeWhenItEditsAWholeBookExpense(t *testing.T) {
	f := withTwoBooks(t)
	loggedWithPayee(t, f, "Sharma Steel")
	edit := map[string]any{
		"id": newID, "expenseDate": "2026-10-30", "paidBy": "ramesh", "amount": 46000, "category": "Steel",
		"merchantNote": "TMT bars", "paymentMethod": "Bank Transfer", "reimbursementStatus": "none", "receiptNumber": "",
	}

	status, body, raw := sendTo(t, f, http.MethodPut, homeBuildFolder, "", edit)

	if status != http.StatusOK || body["payee"] != "Sharma Steel" {
		t.Fatalf("status = %d body = %s, want 200 keeping payee Sharma Steel", status, raw)
	}
	if got := homeBuildRows(f)[1][payeeColumn]; got != "Sharma Steel" {
		t.Errorf("Payee cell = %q, want Sharma Steel", got)
	}
}
