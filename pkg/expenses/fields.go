package expenses

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// One checker per editable field, shared by ValidateCreate and
// ValidateUpdate so a create and an edit refuse the same values with the
// same code and message.

func checkAmount(amount float64) (float64, *ValidationError) {
	if amount <= 0 || amount > MaxAmount || math.IsNaN(amount) {
		return 0, invalid("INVALID_AMOUNT", "The amount must be more than ₹0 and at most ₹1,00,00,000")
	}
	if paise := amount * 100; math.Abs(paise-math.Round(paise)) > 1e-6 {
		return 0, invalid("INVALID_AMOUNT", "The amount can have at most two decimals")
	}
	return amount, nil
}

// checkCategory returns the Ledger's spelling of the Category.
func checkCategory(categories []ledger.Category, name string) (string, *ValidationError) {
	category, ok := ledger.FindCategory(ledger.CategoryNames(categories), name)
	if !ok {
		return "", invalid("UNKNOWN_CATEGORY", "%q is not a Category in the Ledger", name)
	}
	return category, nil
}

func checkPaymentMethod(s string) (ledger.PaymentMethod, *ValidationError) {
	method, ok := ledger.ParsePaymentMethod(s)
	if !ok {
		return "", invalid("INVALID_PAYMENT_METHOD", "The Payment Method must be UPI, Cash, Card or Bank Transfer")
	}
	return method, nil
}

// checkDate reads `YYYY-MM-DD` and allows at most one day ahead of now (IST).
func checkDate(s string, now time.Time) (string, *ValidationError) {
	date, err := time.ParseInLocation(ledger.DateLayout, strings.TrimSpace(s), ledger.IST)
	if err != nil {
		return "", invalid("INVALID_DATE", "The date must be YYYY-MM-DD")
	}
	today := now.In(ledger.IST)
	if date.After(time.Date(today.Year(), today.Month(), today.Day()+1, 0, 0, 0, 0, ledger.IST)) {
		return "", invalid("INVALID_DATE", "The date can be at most one day ahead")
	}
	return date.Format(ledger.DateLayout), nil
}

// checkMember finds a Member by ID; label ("Logged By", "Paid By") names
// the field in the message.
func checkMember(members []ledger.Member, id, label string) (string, *ValidationError) {
	member, ok := findMember(members, id)
	if !ok {
		return "", invalid("UNKNOWN_MEMBER", "%s %q is not a Member in the Ledger", label, id)
	}
	return member, nil
}

func checkReimbursement(s string) (ledger.Reimbursement, *ValidationError) {
	r, ok := ledger.ParseReimbursement(strings.TrimSpace(s))
	if !ok {
		return "", invalid("INVALID_REIMBURSEMENT", "Reimbursement must be none, pending or done")
	}
	return r, nil
}

func checkNote(s string) (string, *ValidationError) {
	note := strings.TrimSpace(s)
	if utf8.RuneCountInString(note) > MaxNoteLength {
		return "", invalid("INVALID_NOTE", "The note can be at most %d characters", MaxNoteLength)
	}
	return note, nil
}

// checkReceiptNumber trims a Receipt Number; blank means none. It is text
// whatever it looks like (the Ledger adapter keeps `004521` and `4521/A`).
func checkReceiptNumber(s string) (string, *ValidationError) {
	number := strings.TrimSpace(s)
	if utf8.RuneCountInString(number) > ledger.MaxReceiptNumberLength {
		return "", invalid("INVALID_RECEIPT_NUMBER", "The Receipt Number can be at most %d characters", ledger.MaxReceiptNumberLength)
	}
	return number, nil
}

// checkPayee trims a Payee and collapses the spaces inside it; blank means
// none.
func checkPayee(s string) (string, *ValidationError) {
	payee := strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(payee) > ledger.MaxPayeeLength {
		return "", invalid("INVALID_PAYEE", "The Payee can be at most %d characters", ledger.MaxPayeeLength)
	}
	return payee, nil
}

// keepsPayee reports whether the request's Book records a Payee: a Whole
// Book does; a Monthly Book (Family included) ignores whatever Payee the
// device sent, without checking it, so it stores none.
func (s Service) keepsPayee() bool {
	return s.Book.Kind == ledger.KindWhole
}

func findMember(members []ledger.Member, id string) (string, bool) {
	id = strings.TrimSpace(id)
	for _, m := range members {
		if id != "" && m.MemberID == id {
			return m.MemberID, true
		}
	}
	return "", false
}
