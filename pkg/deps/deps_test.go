package deps_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/deps"
)

func configured(t *testing.T) {
	t.Helper()
	t.Setenv("GOOGLE_CLIENT_ID", "id.apps.googleusercontent.com")
	t.Setenv("GOOGLE_CLIENT_SECRET", "GOCSPX-secret")
	t.Setenv("GOOGLE_REFRESH_TOKEN", "1//0refresh")
	t.Setenv("GOOGLE_DRIVE_FOLDER_ID", "folder-123")
	t.Setenv("GOOGLE_SHEET_ID", "")
	t.Setenv("BLOB_STORE_ID", "")
}

func TestAFunctionIsHandedTheResolverAndTheChosenConnectionStore(t *testing.T) {
	configured(t)

	d, err := deps.FromEnv(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if d.Resolver == nil {
		t.Error("Resolver = nil, want the connection resolver the Ledger and the Receipt Store use")
	}
	if d.Connections.Kind != connectionstore.None || d.Connections.Store != nil {
		t.Errorf("Connections = %+v, want no Connection Store on a deployment that was given none", d.Connections)
	}
	if d.Ledger == nil || d.Store == nil || d.FolderID != "folder-123" {
		t.Errorf("deps = %+v, want the Ledger, the Receipt Store and the Household's folder as before", d)
	}
}

// A Connection Store never replaces first-time setup: the environment
// variable is still what a new Household starts on and falls back to.
func TestTheRefreshTokenVariableIsStillRequired(t *testing.T) {
	configured(t)
	t.Setenv("GOOGLE_REFRESH_TOKEN", "")
	t.Setenv("BLOB_STORE_ID", "store_abc123")

	_, err := deps.FromEnv(context.Background())

	if err == nil || !strings.Contains(err.Error(), "GOOGLE_REFRESH_TOKEN") {
		t.Fatalf("err = %v, want an error naming GOOGLE_REFRESH_TOKEN", err)
	}
}
