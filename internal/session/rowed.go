package session

import "context"

// Rowed says whether a session has a row of its own in the list: Iridium hosts it.
func (m *Manager) Rowed(_ context.Context) (func(id string) bool, error) {
	m.mu.Lock()
	hosted := make([]*Hosted, 0, len(m.hosted))
	for _, h := range m.hosted {
		hosted = append(hosted, h)
	}
	m.mu.Unlock()
	row := map[string]bool{}
	for _, h := range hosted {
		row[h.id], row[h.discoveredAs()] = true, true
	}
	return func(id string) bool { return row[id] }, nil
}
