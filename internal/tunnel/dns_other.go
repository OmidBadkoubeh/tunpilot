//go:build !linux

package tunnel

import "context"

func (m *Manager) configureDNS(_ context.Context, _ string, _ int) error {
	return nil
}

func (m *Manager) restoreDNS(_ context.Context, _ string) {}
