package connectionstore

import (
	"context"
	"sync"
)

// Memory is an in-memory Connection Store for tests. Exported fields are for
// setup and assertions; the methods are the seam under test.
type Memory struct {
	mu     sync.Mutex
	conn   Connection
	stored bool
	// LoadErr, when set, is returned by Load: a store that cannot be read.
	LoadErr error
	// SaveErr, when set, is returned by Save, which then stores nothing.
	SaveErr error
	// SaveErrAfterStoring, when set, is returned by Save after it has
	// stored the Google Connection: a write that landed but whose answer
	// was lost, as when it times out.
	SaveErrAfterStoring error
	// Loads counts the calls to Load, the failed ones included: each is one
	// read of the store.
	Loads int
	// Credentials records what CredentialFrom answered for the context of
	// every call, in order ("" for a call that carried none).
	Credentials []string
}

// NewMemory returns a store nothing has been saved to.
func NewMemory() *Memory { return &Memory{} }

// Load implements Store.
func (m *Memory) Load(ctx context.Context) (Connection, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Loads++
	m.Credentials = append(m.Credentials, CredentialFrom(ctx))
	if m.LoadErr != nil {
		return Connection{}, false, m.LoadErr
	}
	return m.conn, m.stored, nil
}

// Save implements Store.
func (m *Memory) Save(ctx context.Context, conn Connection) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Credentials = append(m.Credentials, CredentialFrom(ctx))
	if m.SaveErr != nil {
		return m.SaveErr
	}
	m.conn, m.stored = conn, true
	return m.SaveErrAfterStoring
}
