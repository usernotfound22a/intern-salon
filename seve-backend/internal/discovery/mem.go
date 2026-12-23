package discovery

import (
	"context"
	"sync"
)

// MemStore is a handwritten catalog snapshot store for discovery tests.
type MemStore struct {
	mu   sync.Mutex
	rows []Snapshot
	byID map[string]Snapshot
}

// NewMemStore returns an empty store.
func NewMemStore(rows ...Snapshot) *MemStore {
	store := &MemStore{byID: map[string]Snapshot{}}
	for _, row := range rows {
		store.rows = append(store.rows, row)
		store.byID[row.Location.ID] = row
	}
	return store
}

var _ SearchStore = (*MemStore)(nil)

// All returns every snapshot.
func (m *MemStore) All(context.Context) ([]Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Snapshot, len(m.rows))
	copy(out, m.rows)
	return out, nil
}

// One returns one location snapshot.
func (m *MemStore) One(_ context.Context, locationID string) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[locationID]
	if !ok {
		return Snapshot{}, ErrNotFound
	}
	return row, nil
}
