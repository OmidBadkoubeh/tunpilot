//go:build windows

package tunnel

func (m *Manager) clearSudoPassword() {
	m.mu.Lock()
	m.sudoPassword = ""
	m.mu.Unlock()
}
