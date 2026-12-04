package connectionstore_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

func TestACredentialPutInAContextIsReadBackFromIt(t *testing.T) {
	ctx := connectionstore.WithCredential(context.Background(), "eyJ.function.oidc")

	if got := connectionstore.CredentialFrom(ctx); got != "eyJ.function.oidc" {
		t.Errorf("credential = %q, want the one put in", got)
	}
}

// Local development and tests have no credential; an adapter that needs one
// finds out from the empty answer, not from a panic.
func TestAContextNobodyGaveACredentialReadsAsEmpty(t *testing.T) {
	if got := connectionstore.CredentialFrom(context.Background()); got != "" {
		t.Errorf("credential = %q, want empty", got)
	}
}

// A context is the kind of thing that ends up in a log line or an error.
func TestPrintingTheContextDoesNotPrintTheCredential(t *testing.T) {
	ctx := connectionstore.WithCredential(context.Background(), "eyJ.function.oidc")

	for _, printed := range []string{fmt.Sprint(ctx), fmt.Sprintf("%+v", ctx), fmt.Sprintf("%#v", ctx)} {
		if strings.Contains(printed, "eyJ.function.oidc") {
			t.Errorf("the context prints as %q, which shows the credential", printed)
		}
	}
}
