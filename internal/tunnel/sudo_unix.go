//go:build linux || darwin

package tunnel

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func (m *Manager) getSudoPassword() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sudoPassword
}

func (m *Manager) setSudoPassword(pw string) {
	m.mu.Lock()
	m.sudoPassword = pw
	m.mu.Unlock()
}

func (m *Manager) clearSudoPassword() {
	m.mu.Lock()
	m.sudoPassword = ""
	m.mu.Unlock()
}

func (m *Manager) requestPassword(ctx context.Context, prompt string) (string, error) {
	respCh := make(chan PasswordResponse, 1)
	select {
	case m.passwordCh <- PasswordRequest{Prompt: prompt, Resp: respCh}:
	case <-ctx.Done():
		return "", ctx.Err()
	}

	select {
	case resp := <-respCh:
		if resp.Cancelled {
			return "", ErrPasswordCancelled
		}
		return resp.Password, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func sudoNeedsPassword(output string) bool {
	lower := strings.ToLower(output)
	return strings.Contains(lower, "password is required") ||
		strings.Contains(lower, "no tty present") ||
		strings.Contains(lower, "askpass")
}

func sudoAuthFailed(output string) bool {
	lower := strings.ToLower(output)
	return strings.Contains(lower, "incorrect password") ||
		strings.Contains(lower, "sorry, try again") ||
		strings.Contains(lower, "authentication failure") ||
		strings.Contains(lower, "incorrect password attempt")
}

// runPrivileged executes name with args directly when root, or via sudo otherwise.
// It tries non-interactive `sudo -n` first; if sudo requires a password it prompts
// once through the TUI password popup and caches the password in memory until cleanup.
func (m *Manager) runPrivileged(ctx context.Context, name string, args ...string) ([]byte, error) {
	if os.Geteuid() == 0 {
		return exec.CommandContext(ctx, name, args...).CombinedOutput()
	}

	if _, err := exec.LookPath("sudo"); err != nil {
		return nil, fmt.Errorf("privileged operation requires root or sudo: %w", err)
	}

	// Fast path: try passwordless / cached sudo if we haven't prompted yet.
	pw := m.getSudoPassword()
	if pw == "" {
		cmd := exec.CommandContext(ctx, "sudo", append([]string{"-n", name}, args...)...)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return out, nil
		}
		if !sudoNeedsPassword(string(out)) {
			return out, err
		}

		pw, err = m.requestPassword(ctx, fmt.Sprintf("sudo password for %s:", name))
		if err != nil {
			return nil, err
		}
		m.setSudoPassword(pw)
	}

	// Pipe password via stdin so this works across distros even with tty_tickets or timestamp_timeout=0.
	cmd := exec.CommandContext(ctx, "sudo", append([]string{"-S", "-p", "", name}, args...)...)
	cmd.Stdin = strings.NewReader(pw + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil && sudoAuthFailed(string(out)) {
		m.clearSudoPassword()
		return out, fmt.Errorf("sudo authentication failed: %w", err)
	}
	return out, err
}
