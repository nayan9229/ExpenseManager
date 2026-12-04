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
	// LoadErr, when set, is returned by Load and LoadFresh: a store that
	// cannot be read.
	LoadErr error
	// SaveErr, when set, is returned by Save, which then stores nothing.
	SaveErr error
	// Loads and FreshLoads count the calls to Load and to LoadFresh.
	Loads, FreshLoads int
}

// NewMemory returns a store nothing has been saved to.
func NewMemory() *Memory { return &Memory{} }

// Load implements Store.
func (m *Memory) Load(context.Context) (Connection, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Loads++
	return m.load()
}

// LoadFresh implements Store. Memory has no cache, so it answers as Load does.
func (m *Memory) LoadFresh(context.Context) (Connection, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.FreshLoads++
	return m.load()
}

func (m *Memory) load() (Connection, bool, error) {
	if m.LoadErr != nil {
		return Connection{}, false, m.LoadErr
	}
	return m.conn, m.stored, nil
}

// Save implements Store.
func (m *Memory) Save(_ context.Context, conn Connection) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.SaveErr != nil {
		return m.SaveErr
	}
	m.conn, m.stored = conn, true
	return nil
}
