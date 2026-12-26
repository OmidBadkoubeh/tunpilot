package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/example/tunpilot/internal/config"
	"github.com/example/tunpilot/internal/tunnel"
)

func TestPasswordPromptMasksInputWithAsterisks(t *testing.T) {
	m := NewModel(config.Default(), tunnel.NewManager())
	respCh := make(chan tunnel.PasswordResponse, 1)

	updated, _ := m.Update(passwordReqMsg(tunnel.PasswordRequest{
		Prompt: "alice@vpn.example.com's password:",
		Resp:   respCh,
	}))
	m = updated.(Model)

	if m.mode != modePassword {
		t.Fatalf("expected modePassword, got %v", m.mode)
	}

	// Type "secret" (including multi-byte rune test with "é")
	for _, r := range "páss" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}

	view := m.View()
	if strings.Contains(view, "páss") {
		t.Fatalf("password leaked in view: %q", view)
	}
	if !strings.Contains(view, "****█") {
		t.Fatalf("expected 4 asterisks and cursor in view, got:\n%s", view)
	}
	if !strings.Contains(view, "alice@vpn.example.com's password:") {
		t.Fatalf("expected SSH prompt in view, got:\n%s", view)
	}

	// Backspace removes one rune
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated.(Model)
	view = m.View()
	if !strings.Contains(view, "***█") || strings.Contains(view, "****█") {
		t.Fatalf("expected 3 asterisks after backspace, got:\n%s", view)
	}

	// Submit sends actual password and clears state
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeList {
		t.Fatalf("expected return to modeList after submit, got %v", m.mode)
	}
	if m.passwordInput != "" {
		t.Fatalf("expected passwordInput to be cleared, got %q", m.passwordInput)
	}

	select {
	case resp := <-respCh:
		if resp.Cancelled {
			t.Fatal("expected non-cancelled response")
		}
		if resp.Password != "pás" {
			t.Fatalf("got password %q, want %q", resp.Password, "pás")
		}
	default:
		t.Fatal("expected PasswordResponse on submit")
	}
}

func TestPasswordPromptClearAndCancel(t *testing.T) {
	m := NewModel(config.Default(), tunnel.NewManager())
	respCh := make(chan tunnel.PasswordResponse, 1)

	updated, _ := m.Update(passwordReqMsg(tunnel.PasswordRequest{
		Prompt: "Password:",
		Resp:   respCh,
	}))
	m = updated.(Model)

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("abc")})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	m = updated.(Model)
	if m.passwordInput != "" {
		t.Fatalf("expected empty passwordInput after ctrl+u, got %q", m.passwordInput)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != modeList {
		t.Fatalf("expected modeList after esc, got %v", m.mode)
	}

	select {
	case resp := <-respCh:
		if !resp.Cancelled {
			t.Fatal("expected Cancelled=true on esc")
		}
	default:
		t.Fatal("expected PasswordResponse on cancel")
	}
}
