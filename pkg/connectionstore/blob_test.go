package connectionstore_test

import (
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

// Until the Blob adapter exists the chooser answers "none" even where a Blob
// store has been connected, so nothing reads or writes it half-built.
func TestABlobStoreIdentifierChoosesNoStoreUntilTheBlobAdapterExists(t *testing.T) {
	t.Setenv("BLOB_STORE_ID", "store_abc123")

	choice := connectionstore.FromEnv()

	if choice.Kind != connectionstore.None || choice.Store != nil {
		t.Errorf("choice = %+v, want none and no store", choice)
	}
}
