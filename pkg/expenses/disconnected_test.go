package expenses_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// deadConnection is what a Ledger or Receipt Store call fails with when the
// Google Connection is dead, as it reaches the handler in production: the
// Household's folder ID and Google's address wrapped around
// googleclient.ErrDisconnected.
func deadConnection() error {
	return fmt.Errorf(`drive: list "Receipts" under %s: Get "https://www.googleapis.com/drive/v3/files?q=parents": %w: oauth2: "invalid_grant" "Token has been expired or revoked."`, householdID, googleclient.ErrDisconnected)
}

// wantDisconnected fails the test unless the answer is the dead Google
// Connection's: 502 so the Offline Queue keeps waiting, the code the app
// recognises, and nothing of what Google or the adapters said.
func wantDisconnected(t *testing.T, status int, raw string) {
	t.Helper()
	if status != http.StatusBadGateway || !strings.Contains(raw, `"code":"GOOGLE_DISCONNECTED"`) {
		t.Fatalf("status = %d body = %s, want 502 GOOGLE_DISCONNECTED", status, raw)
	}
	for _, leak := range []string{householdID, "http", "googleapis", "invalid_grant"} {
		if strings.Contains(raw, leak) {
			t.Errorf("body = %s, which must not contain %q", raw, leak)
		}
	}
}

func TestADeadGoogleConnectionWhileAttachingAReceiptIsReportedAndAppendsNothing(t *testing.T) {
	f := newFixture(t)
	fileID := uploaded(t, f, "2026-10-30")
	f.store.Err = deadConnection()

	status, _, raw := post(t, f, withReceipt(fileID))

	wantDisconnected(t, status, raw)
	if rows := f.ledger.Tab(ledger.Expenses).Rows; len(rows) != 0 {
		t.Errorf("appended %q although the Receipt was not attached", rows)
	}
}

func TestADeadGoogleConnectionIsReportedByEveryReadAndWrite(t *testing.T) {
	for name, request := range map[string]func(*testing.T, fixture) (int, string){
		"reading": func(t *testing.T, f fixture) (int, string) {
			return call(t, f.srv, http.MethodGet, pairedCookie(t))
		},
		"creating": func(t *testing.T, f fixture) (int, string) {
			status, _, raw := post(t, f, validCreate())
			return status, raw
		},
		"editing": func(t *testing.T, f fixture) (int, string) {
			status, _, raw := send(t, f, http.MethodPut, "", fullEdit())
			return status, raw
		},
		"deleting": func(t *testing.T, f fixture) (int, string) {
			status, _, raw := send(t, f, http.MethodDelete, "?id="+storedID, nil)
			return status, raw
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.ledger.Seed(ledger.Expenses, storedExpense().Row())
			f.ledger.Err = deadConnection()

			status, raw := request(t, f)

			wantDisconnected(t, status, raw)
		})
	}
}
