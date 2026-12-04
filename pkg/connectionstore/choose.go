package connectionstore

import (
	"os"
	"strings"
)

// Kind names which Connection Store a deployment has.
type Kind int

const (
	// None means the deployment has nowhere to store a Google Connection:
	// the resolver uses GOOGLE_REFRESH_TOKEN alone and Reconnect is
	// unavailable. It is the zero value.
	None Kind = iota
	// LocalFile is the git-ignored file a developer's machine keeps its own
	// Google Connection in. Never chosen in Production or Preview.
	LocalFile
	// Blob is the private Vercel Blob store Production and Preview share.
	// Never chosen in local development.
	Blob
)

// Choice is the Connection Store the environment selects.
type Choice struct {
	Kind Kind
	// Store is nil when Kind is None.
	Store Store
}

// FromEnv chooses the Connection Store from the environment. Local
// development is asked first, so a developer's machine never reaches the
// Blob store even when its identifier has been pulled into .env.
// BLOB_STORE_ID is optional: a deployment without it has no store.
//
// Each branch lives in its own file: localfile.go and blob.go.
func FromEnv() Choice {
	if store, ok := localFileStore(); ok {
		return Choice{Kind: LocalFile, Store: store}
	}
	if store, ok := blobStore(strings.TrimSpace(os.Getenv("BLOB_STORE_ID"))); ok {
		return Choice{Kind: Blob, Store: store}
	}
	return Choice{}
}
