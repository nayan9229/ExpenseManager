package connectionstore_test

import (
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

// A deployment that has been given nowhere to keep a Google Connection runs
// on the environment variable alone (spec, user story 34).
func TestADeploymentGivenNowhereToStoreAGoogleConnectionHasNoStore(t *testing.T) {
	t.Setenv("BLOB_STORE_ID", "")

	choice := connectionstore.FromEnv()

	if choice.Kind != connectionstore.None || choice.Store != nil {
		t.Errorf("choice = %+v, want none and no store", choice)
	}
}
