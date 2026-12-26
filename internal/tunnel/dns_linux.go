//go:build linux

package tunnel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	dnsModeResolved   = "resolved"
	dnsModeResolvConf = "resolv.conf"
	resolvConfPath    = "/etc/resolv.conf"
)

func dnsServersForProfile(udpgwPort int) (servers []string, useDoT bool) {
	if udpgwPort > 0 {
		return []string{"1.1.1.1", "8.8.8.8"}, false
	}
	return []string{"1.1.1.1#cloudflare-dns.com", "8.8.8.8#dns.google"}, true
}

func buildResolvectlCommands(tunDev string, servers []string, useDoT bool) [][]string {
	dot := "no"
	if useDoT {
		dot = "yes"
	}
	dnsCmd := append([]string{"dns", tunDev}, servers...)
	return [][]string{
		dnsCmd,
		{"domain", tunDev, "~."},
		{"default-route", tunDev, "yes"},
		{"dnsovertls", tunDev, dot},
		{"flush-caches"},
	}
}

func isSystemdResolvedPath(path string) bool {
	if target, err := os.Readlink(path); err == nil {
		if strings.Contains(strings.ToLower(target), "systemd/resolve") {
			return true
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			if fields[1] == "127.0.0.53" || fields[1] == "127.0.0.54" {
				return true
			}
		}
	}
	return false
}

func formatResolvConf(servers []string) string {
	var b strings.Builder
	b.WriteString("# managed by tunpilot\n")
	for _, s := range servers {
		ip := s
		if idx := strings.IndexByte(s, '#'); idx >= 0 {
			ip = s[:idx]
		}
		ip = strings.TrimSpace(ip)
		if ip != "" {
			b.WriteString("nameserver ")
			b.WriteString(ip)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (m *Manager) writeFilePrivileged(ctx context.Context, path string, data []byte) error {
	if os.Geteuid() == 0 {
		return os.WriteFile(path, data, 0o644)
	}
	tmp, err := os.CreateTemp("", "tunpilot-resolv-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	out, err := m.runPrivileged(ctx, "cp", tmpName, path)
	if err != nil {
		if errors.Is(err, ErrPasswordCancelled) {
			return err
		}
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("cp %s %s failed: %w (%s)", tmpName, path, err, msg)
		}
		return fmt.Errorf("cp %s %s failed: %w", tmpName, path, err)
	}
	return nil
}

func (m *Manager) configureDNS(ctx context.Context, tunDev string, udpgwPort int) error {
	servers, useDoT := dnsServersForProfile(udpgwPort)

	if _, err := exec.LookPath("resolvectl"); err == nil && isSystemdResolvedPath(resolvConfPath) {
		cmds := buildResolvectlCommands(tunDev, servers, useDoT)
		applied := false
		for _, args := range cmds {
			out, err := m.runPrivileged(ctx, "resolvectl", args...)
			if err != nil {
				if errors.Is(err, ErrPasswordCancelled) {
					return err
				}
				if applied {
					_, _ = m.runPrivileged(ctx, "resolvectl", "revert", tunDev)
				}
				msg := strings.TrimSpace(string(out))
				if msg != "" {
					return fmt.Errorf("resolvectl %s failed: %w (%s)", strings.Join(args, " "), err, msg)
				}
				return fmt.Errorf("resolvectl %s failed: %w", strings.Join(args, " "), err)
			}
			applied = true
		}
		m.mu.Lock()
		m.dnsMode = dnsModeResolved
		m.mu.Unlock()
		m.logf("Configured tunnel DNS on %s via systemd-resolved (%s)", tunDev, strings.Join(servers, ", "))
		return nil
	}

	orig, err := os.ReadFile(resolvConfPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", resolvConfPath, err)
	}
	if err := m.writeFilePrivileged(ctx, resolvConfPath, []byte(formatResolvConf(servers))); err != nil {
		return err
	}
	m.mu.Lock()
	m.origResolvConf = orig
	m.dnsMode = dnsModeResolvConf
	m.mu.Unlock()
	m.logf("Configured tunnel DNS via %s (%s)", resolvConfPath, strings.Join(servers, ", "))
	return nil
}

func (m *Manager) restoreDNS(ctx context.Context, tunDev string) {
	m.mu.Lock()
	mode := m.dnsMode
	orig := m.origResolvConf
	m.dnsMode = ""
	m.origResolvConf = nil
	m.mu.Unlock()

	switch mode {
	case dnsModeResolved:
		if tunDev != "" {
			_, _ = m.runPrivileged(ctx, "resolvectl", "revert", tunDev)
		}
		_, _ = m.runPrivileged(ctx, "resolvectl", "flush-caches")
	case dnsModeResolvConf:
		if len(orig) > 0 {
			_ = m.writeFilePrivileged(ctx, resolvConfPath, orig)
		}
	}
}
