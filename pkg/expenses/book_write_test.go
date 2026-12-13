package expenses_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

// The tests in this file log, edit and delete in Home Build (a Whole Book)
// while the Household also keeps Family and Shop (a Monthly Book). Each one
// asserts that Home Build's fakes changed and that Family's and Shop's are
// exactly as they were.

// steelCreate is what Scan or Quick Expense sends in Home Build: ₹45,000 of
// steel bars, logged by a parent. Members are the Household's, so ramesh
// comes from the Family Ledger; Steel is Home Build's own Category.
func steelCreate() map[string]any {
	return map[string]any{
		"id":            newID,
		"expenseDate":   "2026-10-30",
		"loggedBy":      "ramesh",
		"amount":        45000,
		"category":      "Steel",
		"merchantNote":  "TMT bars",
		"paymentMethod": "Bank Transfer",
	}
}

// sendTo makes a paired request to the expenses function naming the Book in
// folder; query is anything else the address carries (e.g. "&id=...").
func sendTo(t *testing.T, f fixture, method, folder, query string, body any) (int, map[string]any, string) {
	t.Helper()
	return send(t, f, method, "?book="+folder+query, body)
}

// bookState is everything a request could change in one Book.
type bookState struct {
	Tabs        map[ledger.Tab]ledger.FakeTab
	LedgerWrite int
	Files       []receiptstore.FakeFile
	Folders     []receiptstore.FakeFolder
	Uploads     int
	StoreWrites int
}

func stateOf(b deps.FakeBook) bookState {
	return bookState{
		Tabs: b.Ledger.Dump(), LedgerWrite: b.Ledger.Writes,
		Files: append([]receiptstore.FakeFile(nil), b.Store.Files...), Folders: append([]receiptstore.FakeFolder(nil), b.Store.Folders...),
		Uploads: len(b.Store.Uploads), StoreWrites: b.Store.Writes,
	}
}

// untouched remembers the state of the Books in folders and, at the end of
// the test, fails it if any of them changed.
func untouched(t *testing.T, f fixture, folders ...string) {
	t.Helper()
	before := map[string]bookState{}
	for _, folder := range folders {
		before[folder] = stateOf(f.books.Book(folder))
	}
	t.Cleanup(func() {
		for _, folder := range folders {
			if after := stateOf(f.books.Book(folder)); !reflect.DeepEqual(before[folder], after) {
				t.Errorf("the Book in %s changed:\nbefore %+v\nafter  %+v", folder, before[folder], after)
			}
		}
	})
}

// uploadedIn plays `upload-url` and the browser PUT into the Receipt Store
// of the Book in folder, through that Book's Store. It returns the file ID.
func uploadedIn(t *testing.T, f fixture, folder, date string) string {
	t.Helper()
	store := f.books.Book(folder).Store
	d, _ := time.Parse(ledger.DateLayout, date)
	month, err := receiptstore.EnsureMonthFolder(context.Background(), store, folder, d)
	if err != nil {
		t.Fatal(err)
	}
	uri, err := store.OpenUpload(context.Background(), receiptstore.Upload{FolderID: month.ID, Name: newID + ".jpg", MIMEType: "image/jpeg", Size: 245_000})
	if err != nil {
		t.Fatal(err)
	}
	return store.Complete(uri).ID
}

func homeBuildRows(f fixture) [][]string {
	return f.books.Book(homeBuildFolder).Ledger.Tab(ledger.Expenses).Rows
}

func TestAnExpenseLoggedInABookLandsInItsLedgerAlone(t *testing.T) {
	f := withTwoBooks(t)
	untouched(t, f, householdID, shopFolder)

	status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", steelCreate())

	if status != http.StatusCreated {
		t.Fatalf("status = %d body = %s, want 201", status, raw)
	}
	wantRow := []string{
		newID, "2026-10-31T09:15:00+05:30", "2026-10-31T09:15:00+05:30", "2026-10-30", "ramesh", "ramesh",
		"45000", "INR", "Steel", "TMT bars", "Bank Transfer", "", "", "", "none", "active", "", "",
	}
	if rows := homeBuildRows(f); len(rows) != 2 || !reflect.DeepEqual(rows[1], wantRow) {
		t.Errorf("Home Build's Expenses tab = %q\nwant home-1 then %q", rows, wantRow)
	}
	if body["id"] != newID || body["category"] != "Steel" || body["loggedBy"] != "ramesh" {
		t.Errorf("body = %s, want the new Expense", raw)
	}
}

func TestPaidByAndReimbursementWorkInABookAsInFamily(t *testing.T) {
	f := withTwoBooks(t)
	untouched(t, f, householdID, shopFolder)
	req := steelCreate()
	req["paidBy"] = "admin"
	req["reimbursementStatus"] = "pending"

	status, _, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

	if status != http.StatusCreated {
		t.Fatalf("status = %d body = %s, want 201", status, raw)
	}
	row := homeBuildRows(f)[1]
	if row[4] != "ramesh" || row[5] != "admin" || row[14] != "pending" {
		t.Errorf("Logged_By, Paid_By, Reimbursement = %q %q %q, want ramesh admin pending", row[4], row[5], row[14])
	}

	edit := map[string]any{"id": newID, "reimbursementStatus": "done"}
	status, _, raw = sendTo(t, f, http.MethodPut, homeBuildFolder, "", edit)

	if status != http.StatusOK {
		t.Fatalf("mark done: status = %d body = %s, want 200", status, raw)
	}
	if got := homeBuildRows(f)[1][14]; got != "done" {
		t.Errorf("Reimbursement = %q, want done", got)
	}
}

func TestAMemberWhoIsNotInTheHouseholdCannotLogInABook(t *testing.T) {
	f := withTwoBooks(t)
	untouched(t, f, householdID, shopFolder)
	req := steelCreate()
	req["loggedBy"] = "stranger"

	status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

	if status != http.StatusUnprocessableEntity || body["code"] != "UNKNOWN_MEMBER" {
		t.Fatalf("status = %d body = %s, want 422 UNKNOWN_MEMBER", status, raw)
	}
	if rows := homeBuildRows(f); len(rows) != 1 {
		t.Errorf("appended %q", rows)
	}
}

func TestACategoryOfAnotherBookIsNotOneOfThisBooks(t *testing.T) {
	f := withTwoBooks(t)
	untouched(t, f, householdID, shopFolder, homeBuildFolder)
	req := steelCreate()
	req["category"] = "Groceries & Vegetables" // Family's

	status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

	if status != http.StatusUnprocessableEntity || body["code"] != "UNKNOWN_CATEGORY" {
		t.Fatalf("status = %d body = %s, want 422 UNKNOWN_CATEGORY", status, raw)
	}
}

func TestAReceiptScannedInABookIsFiledInItsReceiptStoreAlone(t *testing.T) {
	f := withTwoBooks(t)
	fileID := uploadedIn(t, f, homeBuildFolder, "2026-10-30")
	untouched(t, f, householdID, shopFolder)
	req := steelCreate()
	req["driveFileId"] = fileID
	req["fileHash"] = receiptHash

	status, _, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

	if status != http.StatusCreated {
		t.Fatalf("status = %d body = %s, want 201", status, raw)
	}
	store := f.books.Book(homeBuildFolder).Store
	file := store.FileByID(fileID)
	if file.Name != "2026-10-30_Steel_TMT-bars_45000.jpg" {
		t.Errorf("file name = %q, want date_category_merchant_amount.jpg", file.Name)
	}
	month := store.Find(store.Find(store.Find(homeBuildFolder, "Receipts").ID, "2026").ID, "10-October")
	if month == nil || file.ParentID != month.ID {
		t.Errorf("the Receipt sits in %s, want Home Build's Receipts/2026/10-October", file.ParentID)
	}
	if row := homeBuildRows(f)[1]; row[11] != fileID || row[13] != receiptHash {
		t.Errorf("Drive_File_ID, File_Hash = %q %q, want the Receipt", row[11], row[13])
	}
}

// Production has one Drive behind every Book, so a Book's Receipt Store
// can see another Book's files: what refuses them is that they do not sit
// under this Book's own Receipts tree. The test puts Family's tree, with a
// Receipt in it, where Home Build's Store can see it.
func TestAReceiptFromAnotherBookCannotBeAttached(t *testing.T) {
	for name, root := range map[string]string{"Family's": householdID, "Shop's": shopFolder} {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			store := f.books.Book(homeBuildFolder).Store
			month, _ := receiptstore.EnsureMonthFolder(context.Background(), store, root, time.Date(2026, 10, 1, 0, 0, 0, 0, ledger.IST))
			store.AddFile(receiptstore.FakeFile{ID: "other-books-receipt", ParentID: month.ID, Name: newID + ".jpg", MIMEType: "image/jpeg"})
			untouched(t, f, householdID, shopFolder, homeBuildFolder)
			req := steelCreate()
			req["driveFileId"] = "other-books-receipt"
			req["fileHash"] = receiptHash

			status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

			if status != http.StatusUnprocessableEntity || body["code"] != "RECEIPT_NOT_IN_STORE" {
				t.Fatalf("status = %d body = %s, want 422 RECEIPT_NOT_IN_STORE", status, raw)
			}
		})
	}
}

// The same Receipt logged in Family and then in Home Build is two
// Expenses in two Books, not a duplicate.
func TestTheSameReceiptInTwoBooksIsNotADuplicate(t *testing.T) {
	familyCopy := petrolReceipt(ledger.StatusActive)
	familyCopy.FileHash = receiptHash
	familyCopy.Amount = 45000
	cases := map[string]func(req map[string]any){
		"same file": func(map[string]any) {},
		"same Receipt Number and Amount": func(req map[string]any) {
			req["fileHash"] = "2222222222222222222222222222222222222222222222222222222222222222"
			req["receiptNumber"] = "INV 4521"
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			f.ledger.Seed(ledger.Expenses, familyCopy.Row())
			f.books.Book(shopFolder).Ledger.Seed(ledger.Expenses, familyCopy.Row())
			untouched(t, f, householdID, shopFolder)
			req := steelCreate()
			req["driveFileId"] = uploadedIn(t, f, homeBuildFolder, "2026-10-30")
			req["fileHash"] = receiptHash
			change(req)

			status, _, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

			if status != http.StatusCreated {
				t.Fatalf("status = %d body = %s, want 201: the copy is in other Books", status, raw)
			}
			if rows := homeBuildRows(f); len(rows) != 2 {
				t.Errorf("Home Build's Expenses = %q, want home-1 and the new one", rows)
			}
		})
	}
}

func TestTheSameReceiptTwiceInOneBookIsADuplicate(t *testing.T) {
	cases := map[string]func(stored *ledger.Expense, req map[string]any){
		"same file": func(stored *ledger.Expense, _ map[string]any) { stored.FileHash = receiptHash },
		"same Receipt Number and Amount": func(stored *ledger.Expense, req map[string]any) {
			stored.ReceiptNumber, stored.Amount = "INV 4521", 45000
			req["receiptNumber"] = "inv4521"
		},
	}
	for name, setUp := range cases {
		t.Run(name, func(t *testing.T) {
			f := withTwoBooks(t)
			stored := petrolReceipt(ledger.StatusActive)
			stored.Category = "Steel"
			req := steelCreate()
			setUp(&stored, req)
			homeBuild := f.books.Book(homeBuildFolder).Ledger
			homeBuild.Tab(ledger.Expenses).Rows = append(homeBuild.Tab(ledger.Expenses).Rows, stored.Row())
			req["driveFileId"] = uploadedIn(t, f, homeBuildFolder, "2026-10-30")
			if _, ok := req["fileHash"]; !ok {
				req["fileHash"] = receiptHash
			}
			untouched(t, f, householdID, shopFolder, homeBuildFolder)

			status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", req)

			if status != http.StatusConflict || body["code"] != "DUPLICATE_RECEIPT" {
				t.Fatalf("status = %d body = %s, want 409 DUPLICATE_RECEIPT", status, raw)
			}
			if dup, _ := body["expense"].(map[string]any); dup["id"] != stored.ID {
				t.Errorf("expense = %v, want Home Build's own copy", body["expense"])
			}
		})
	}
}

// A retried create is answered from the Book it names. An Expense with the
// same ID in another Book is not a replay of it.
func TestAReplayIsLookedForInTheNamedBookOnly(t *testing.T) {
	f := withTwoBooks(t)
	familyRow := petrolReceipt(ledger.StatusActive)
	familyRow.ID = newID
	f.ledger.Seed(ledger.Expenses, familyRow.Row())
	untouched(t, f, householdID, shopFolder)

	status, body, raw := sendTo(t, f, http.MethodPost, homeBuildFolder, "", steelCreate())

	if status != http.StatusCreated || body["category"] != "Steel" {
		t.Fatalf("status = %d body = %s, want 201 with the new Steel Expense, not Family's row", status, raw)
	}

	writes := f.books.Book(homeBuildFolder).Ledger.Writes
	retry := steelCreate()
	retry["amount"] = 1 // whatever the retry sends, the stored row answers
	status, body, raw = sendTo(t, f, http.MethodPost, homeBuildFolder, "", retry)

	if status != http.StatusOK || body["amount"] != 45000.0 {
		t.Fatalf("replay: status = %d body = %s, want 200 with Home Build's stored row", status, raw)
	}
	if got := f.books.Book(homeBuildFolder).Ledger.Writes; got != writes || len(homeBuildRows(f)) != 2 {
		t.Errorf("the replay wrote to Home Build (%d writes, rows %q)", got-writes, homeBuildRows(f))
	}
}

func TestAnEditInABookRewritesItsRowAlone(t *testing.T) {
	f := withTwoBooks(t)
	// Family holds an Expense with the same ID: the edit must not reach it.
	f.ledger.Seed(ledger.Expenses, expenseRow("home-1", "2026-10-29", "Groceries & Vegetables", "45000"))
	untouched(t, f, householdID, shopFolder)
	edit := map[string]any{"id": "home-1", "amount": 47500, "paidBy": "ramesh", "merchantNote": "TMT bars, 12 mm", "category": "steel"}

	status, body, raw := sendTo(t, f, http.MethodPut, homeBuildFolder, "", edit)

	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s, want 200", status, raw)
	}
	row := homeBuildRows(f)[0]
	if row[2] != "2026-10-31T09:15:00+05:30" || row[5] != "ramesh" || row[6] != "47500" || row[8] != "Steel" || row[9] != "TMT bars, 12 mm" {
		t.Errorf("Home Build's row = %q, want the edit applied", row)
	}
	if body["amount"] != 47500.0 {
		t.Errorf("body = %s, want the edited Expense", raw)
	}
}

func TestAnEditOrDeleteOfAnotherBooksExpenseIsNotFound(t *testing.T) {
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			f := withTwoBooks(t)
			untouched(t, f, householdID, shopFolder, homeBuildFolder)
			query, body := "&id=fam-1", any(nil)
			if method == http.MethodPut {
				query, body = "", map[string]any{"id": "fam-1", "merchantNote": "moved"}
			}

			status, decoded, raw := sendTo(t, f, method, homeBuildFolder, query, body)

			if status != http.StatusNotFound || decoded["code"] != "EXPENSE_NOT_FOUND" {
				t.Fatalf("status = %d body = %s, want 404 EXPENSE_NOT_FOUND: fam-1 is Family's", status, raw)
			}
		})
	}
}

func TestADeleteInABookSoftDeletesItsRowAlone(t *testing.T) {
	f := withTwoBooks(t)
	f.ledger.Seed(ledger.Expenses, expenseRow("home-1", "2026-10-29", "Groceries & Vegetables", "45000"))
	untouched(t, f, householdID, shopFolder)

	status, body, raw := sendTo(t, f, http.MethodDelete, homeBuildFolder, "&id=home-1", nil)

	if status != http.StatusOK || body["status"] != "deleted" {
		t.Fatalf("status = %d body = %s, want 200 deleted", status, raw)
	}
	if row := homeBuildRows(f)[0]; row[15] != "deleted" || row[2] != "2026-10-31T09:15:00+05:30" {
		t.Errorf("Home Build's row = %q, want deleted and stamped", row)
	}
}

// With no `book`, every write is Family's and no other Book is so much as
// read.
func TestEditsAndDeletesNamingNoBookAreFamilysAlone(t *testing.T) {
	f := withTwoBooks(t)
	f.books.Book(homeBuildFolder).Ledger.Err = errors.New("Home Build's Ledger was reached")
	f.books.Book(shopFolder).Ledger.Err = errors.New("Shop's Ledger was reached")

	status, _, raw := send(t, f, http.MethodPut, "", map[string]any{"id": "fam-1", "merchantNote": "onions"})
	if status != http.StatusOK {
		t.Fatalf("edit: status = %d body = %s, want 200", status, raw)
	}
	status, _, raw = send(t, f, http.MethodDelete, "?id=fam-1", nil)
	if status != http.StatusOK {
		t.Fatalf("delete: status = %d body = %s, want 200", status, raw)
	}
	if row := f.ledger.Tab(ledger.Expenses).Rows[0]; row[9] != "onions" || row[15] != "deleted" {
		t.Errorf("Family's row = %q, want edited then deleted", row)
	}
}

func TestWritesNamingAFolderThatIsNotABookChangeNothing(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			f := withTwoBooks(t)
			untouched(t, f, householdID, shopFolder, homeBuildFolder, "stranger-folder")

			status, body, raw := sendTo(t, f, method, "stranger-folder", "&id=home-1", steelCreate())

			if status != http.StatusNotFound || body["code"] != "UNKNOWN_BOOK" {
				t.Fatalf("status = %d body = %s, want 404 UNKNOWN_BOOK", status, raw)
			}
		})
	}
}
