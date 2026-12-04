package connectionstore_test

import (
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

// Production and Preview share the one private Blob store (docs/adr/0004).
// Vercel sets VERCEL_ENV on both and adds BLOB_STORE_ID when the store is
// connected to the project.
func TestProductionAndPreviewWithABlobStoreConnectedChooseIt(t *testing.T) {
	for _, environment := range []string{"production", "preview"} {
		t.Run(environment, func(t *testing.T) {
			t.Setenv("VERCEL_ENV", environment)
			t.Setenv("VERCEL_DEV_PORT_FILE", "")
			t.Setenv("BLOB_STORE_ID", "store_AbC123xYz")

			choice := connectionstore.FromEnv()

			if choice.Kind != connectionstore.Blob || choice.Store == nil {
				t.Errorf("choice = %+v, want the Blob store", choice)
			}
		})
	}
}

// A function `vercel dev` started is on a developer's machine, even when the
// deployed app's variables (VERCEL_ENV=production, the store's identifier)
// have been pulled into its .env.
func TestTheBlobStoreIsNeverChosenUnderVercelDev(t *testing.T) {
	for _, environment := range []string{"production", "preview"} {
		t.Run(environment, func(t *testing.T) {
			t.Setenv("VERCEL_ENV", environment)
			t.Setenv("VERCEL_DEV_PORT_FILE", "/tmp/vercel-dev-port-5e6f")
			t.Setenv("BLOB_STORE_ID", "store_AbC123xYz")

			choice := connectionstore.FromEnv()

			if choice.Kind == connectionstore.Blob {
				t.Errorf("choice = %+v, want anything but the Blob store", choice)
			}
		})
	}
}

// Local development never reads or writes the Household's Blob store, even
// when `vercel env pull` has put its identifier in the developer's .env.
// Anywhere that is not known to be Production or Preview (`go test`, an
// unknown host) is treated the same way.
func TestTheBlobStoreIsNeverChosenOutsideProductionAndPreview(t *testing.T) {
	for name, environment := range map[string]string{
		"vercel dev":        "development",
		"not on Vercel":     "",
		"an unknown answer": "staging",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("VERCEL_ENV", environment)
			t.Setenv("BLOB_STORE_ID", "store_AbC123xYz")

			choice := connectionstore.FromEnv()

			if choice.Kind == connectionstore.Blob {
				t.Errorf("choice = %+v, want anything but the Blob store", choice)
			}
		})
	}
}

// A deployment that was never given a Blob store keeps running on the
// environment variable alone (spec, user story 34).
func TestProductionWithoutABlobStoreConnectedHasNoStore(t *testing.T) {
	for name, storeID := range map[string]string{"unset": "", "blank": "   "} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("VERCEL_ENV", "production")
			t.Setenv("BLOB_STORE_ID", storeID)

			choice := connectionstore.FromEnv()

			if choice.Kind != connectionstore.None || choice.Store != nil {
				t.Errorf("choice = %+v, want none and no store", choice)
			}
		})
	}
}
