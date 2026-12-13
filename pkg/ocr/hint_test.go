package ocr_test

import (
	"net/http"
	"testing"
)

// familyHint is the family-spending hint (spec "OCR"): it belongs to
// Monthly Books only.
const familyHint = "Petrol, diesel, CNG, parking, tolls, autos, cabs and taxis are transport. "

// monthlyPrompt is the prompt every Receipt was read with before Books.
const monthlyPrompt = "This is a receipt, bill or invoice from India. Read it and fill every field of the schema. " +
	"Use null for anything the receipt does not show; do not guess. totalAmount is the final amount paid. " +
	"Pick the closest category from its list; when none fits, use Other if the list has it, otherwise null. " +
	familyHint +
	"receiptNumber is the bill, invoice or receipt number the merchant printed, not a GSTIN, phone number or payment reference. " +
	"paymentMethod is UPI for UPI, GPay, PhonePe, Paytm or a VPA; Card for credit or debit cards; Cash; or Bank Transfer for NEFT, IMPS or RTGS."

// wholePrompt is the same prompt without the family-spending hint.
const wholePrompt = "This is a receipt, bill or invoice from India. Read it and fill every field of the schema. " +
	"Use null for anything the receipt does not show; do not guess. totalAmount is the final amount paid. " +
	"Pick the closest category from its list; when none fits, use Other if the list has it, otherwise null. " +
	"receiptNumber is the bill, invoice or receipt number the merchant printed, not a GSTIN, phone number or payment reference. " +
	"paymentMethod is UPI for UPI, GPay, PhonePe, Paytm or a VPA; Card for credit or debit cards; Cash; or Bank Transfer for NEFT, IMPS or RTGS."

func TestOCRInAWholeBookIsNotToldTheFamilySpendingHint(t *testing.T) {
	h := withBooks(t)
	id := h.fileIn(t, homeBuildFolder, homeBuildFolder, "invoice-1")

	a := h.readIn(t, homeBuildFolder, id)

	if a.status != http.StatusOK || a.body["category"] != "Steel" {
		t.Fatalf("status = %d body = %s, want 200 with Steel", a.status, a.raw)
	}
	if got := h.model.Seen[0].Prompt; got != wholePrompt {
		t.Errorf("prompt = %q\nwant %q (no family-spending hint in a Whole Book)", got, wholePrompt)
	}
}

func TestOCRInAMonthlyBookIsToldTheFamilySpendingHint(t *testing.T) {
	h := withBooks(t)
	h.model.Answer.Text = `{"merchant": null, "expenseDate": null, "totalAmount": 120, "taxAmount": null, "currency": "INR", "category": "Stock", "paymentMethod": null, "receiptNumber": null, "confidence": {"merchant": 0, "expenseDate": 0, "totalAmount": 0.9, "category": 0.8, "paymentMethod": 0, "receiptNumber": 0}, "lineItemSummary": "stock"}`
	id := h.fileIn(t, shopFolder, shopFolder, "bill-1")

	a := h.readIn(t, shopFolder, id)

	if a.status != http.StatusOK || a.body["category"] != "Stock" {
		t.Fatalf("status = %d body = %s, want 200 with Stock", a.status, a.raw)
	}
	if got := h.model.Seen[0].Prompt; got != monthlyPrompt {
		t.Errorf("prompt = %q\nwant %q", got, monthlyPrompt)
	}
}

func TestOCRInFamilyIsToldTheFamilySpendingHint(t *testing.T) {
	h := withBooks(t)
	h.model.Answer.Text = pharmacyBill
	id := h.fileIn(t, householdID, householdID, "bill-1")

	a := send(t, h.srv.URL, http.MethodPost, map[string]any{"fileId": id}, pairedCookie(t))

	if a.status != http.StatusOK {
		t.Fatalf("status = %d body = %s, want 200", a.status, a.raw)
	}
	if got := h.model.Seen[0].Prompt; got != monthlyPrompt {
		t.Errorf("prompt = %q\nwant %q", got, monthlyPrompt)
	}
}
