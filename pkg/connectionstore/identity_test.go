package connectionstore_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

func TestAnIdentityPutInAContextIsReadBackFromIt(t *testing.T) {
	ctx := connectionstore.WithIdentity(context.Background(), "eyJ.function.oidc")

	if got := connectionstore.IdentityFrom(ctx); got != "eyJ.function.oidc" {
		t.Errorf("identity = %q, want the one put in", got)
	}
}

// Local development and tests have no identity; an adapter that needs one
// finds out from the empty answer, not from a panic.
func TestAContextNobodyGaveAnIdentityReadsAsEmpty(t *testing.T) {
	if got := connectionstore.IdentityFrom(context.Background()); got != "" {
		t.Errorf("identity = %q, want empty", got)
	}
}

// A context is the kind of thing that ends up in a log line or an error.
func TestPrintingTheContextDoesNotPrintTheIdentity(t *testing.T) {
	ctx := connectionstore.WithIdentity(context.Background(), "eyJ.function.oidc")

	for _, printed := range []string{fmt.Sprint(ctx), fmt.Sprintf("%+v", ctx), fmt.Sprintf("%#v", ctx)} {
		if strings.Contains(printed, "eyJ.function.oidc") {
			t.Errorf("the context prints as %q, which shows the identity", printed)
		}
	}
}
