package expenses_test

import (
	"net/http"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// A Monthly Book (Family included) never shows a Payee to a phone, even when
// the Admin typed one into column R by hand, so no Family screen or cached
// read model ever holds one. The cell itself is the Admin's: an app edit
// leaves it exactly as typed.

// handTypedPayee is a Family Expense whose Payee cell the Admin filled in
// the sheet, with the stray spaces a hand-typed cell can have.
const handTypedPayee = "  Dr. Mehta  Clinic "

func withHandTypedPayee(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	row := storedExpense().Row()
	row[payeeColumn] = handTypedPayee
	f.ledger.Seed(ledger.Expenses, row)
	return f
}

func TestTheFamilyReadModelShowsNoPayeeTypedIntoTheSheet(t *testing.T) {
	f := withHandTypedPayee(t)

	model, raw := readModel(t, f)

	expenses := list(t, model, "expenses")
	if len(expenses) != 1 || expenses[0]["payee"] != "" {
		t.Errorf("expenses = %s, want one Expense with payee \"\"", raw)
	}
}

func TestAFamilyEditAnswersNoPayeeTypedIntoTheSheet(t *testing.T) {
	f := withHandTypedPayee(t)

	status, body, raw := send(t, f, http.MethodPut, "", map[string]any{"id": storedID, "merchantNote": "tablets"})

	if status != http.StatusOK || body["merchantNote"] != "tablets" || body["payee"] != "" {
		t.Errorf("status = %d body = %s, want 200 with the note changed and payee \"\"", status, raw)
	}
}

func TestAFamilyEditLeavesAPayeeTypedIntoTheSheetExactlyAsTyped(t *testing.T) {
	f := withHandTypedPayee(t)

	if status, _, raw := send(t, f, http.MethodPut, "", map[string]any{"id": storedID, "merchantNote": "tablets", "payee": "Someone Else"}); status != http.StatusOK {
		t.Fatalf("status = %d body = %s, want 200", status, raw)
	}

	row := f.ledger.Tab(ledger.Expenses).Rows[0]
	if row[9] != "tablets" {
		t.Errorf("Merchant_Note = %q, want tablets", row[9])
	}
	if row[payeeColumn] != handTypedPayee {
		t.Errorf("Payee cell = %q, want %q exactly as the Admin typed it", row[payeeColumn], handTypedPayee)
	}
}

func TestAFamilyCreateRetriedAnswersNoPayeeTypedIntoTheSheet(t *testing.T) {
	f := withHandTypedPayee(t)
	retry := validCreate()
	retry["id"] = storedID

	status, body, raw := send(t, f, http.MethodPost, "", retry)

	if status != http.StatusOK || body["id"] != storedID || body["payee"] != "" {
		t.Errorf("status = %d body = %s, want 200 with the stored Expense and payee \"\"", status, raw)
	}
}

func TestAFamilyDuplicateReceiptAnswersNoPayeeTypedIntoTheSheet(t *testing.T) {
	f := newFixture(t)
	row := storedExpense().Row()
	row[16] = "INV 4521"
	row[payeeColumn] = handTypedPayee
	f.ledger.Seed(ledger.Expenses, row)
	again := validCreate() // ₹450, as stored
	again["receiptNumber"] = "INV 4521"

	status, body, raw := send(t, f, http.MethodPost, "", again)

	dup, _ := body["expense"].(map[string]any)
	if status != http.StatusConflict || dup["id"] != storedID || dup["payee"] != "" {
		t.Errorf("status = %d body = %s, want 409 naming the stored Expense with payee \"\"", status, raw)
	}
}

func TestAFamilyDeleteAnswersNoPayeeTypedIntoTheSheet(t *testing.T) {
	f := withHandTypedPayee(t)

	status, body, raw := send(t, f, http.MethodDelete, "?id="+storedID, nil)

	if status != http.StatusOK || body["status"] != "deleted" || body["payee"] != "" {
		t.Errorf("status = %d body = %s, want 200 with the Expense deleted and payee \"\"", status, raw)
	}
}
