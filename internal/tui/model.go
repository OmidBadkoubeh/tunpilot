package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/example/tunpilot/internal/config"
	"github.com/example/tunpilot/internal/tunnel"
)

type viewMode int

const (
	modeList viewMode = iota
	modeForm
	modeConfirmDelete
	modePassword
)

const maxLogs = 200

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)

	selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Bold(true)
	panelStyle    = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("238")).
			Padding(0, 1)
	panelTitleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("111"))

	badgeDisconnected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("245"))
	badgeConnecting   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	badgeConnected    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	badgeError        = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))

	activeFieldStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Bold(true)
	labelStyle       = lipgloss.NewStyle().Width(18).Foreground(lipgloss.Color("250"))
)

type logMsg string
type passwordReqMsg tunnel.PasswordRequest
type tickMsg time.Time
type connectDoneMsg struct{ err error }
type disconnectDoneMsg struct{ err error }

var formLabels = []string{
	"Name",
	"SSH Host",
	"SSH Port",
	"SSH User",
	"Identity File",
	"SOCKS Port",
	"UDPGW Port",
	"Transparent DNS",
	"TUN Device",
	"TUN IP",
	"TUN Gateway",
}

type Model struct {
	cfg       *config.Config
	mgr       *tunnel.Manager
	cursor    int
	mode      viewMode
	logs      []string
	statusMsg string
	width     int
	height    int

	// Form state
	formEditing bool
	formIndex   int
	formField   int
	formValues  []string
	formErr     string

	// Password prompt state
	passwordReq   *tunnel.PasswordRequest
	passwordInput string
}

func NewModel(cfg *config.Config, mgr *tunnel.Manager) Model {
	return Model{
		cfg:    cfg,
		mgr:    mgr,
		width:  80,
		height: 24,
	}
}

func waitForLog(ch <-chan string) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return logMsg(msg)
	}
}

func waitForPassword(ch <-chan tunnel.PasswordRequest) tea.Cmd {
	return func() tea.Msg {
		req, ok := <-ch
		if !ok {
			return nil
		}
		return passwordReqMsg(req)
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(waitForLog(m.mgr.Logs()), waitForPassword(m.mgr.PasswordRequests()), tickCmd())
}

func (m *Model) appendLog(line string) {
	m.logs = append(m.logs, line)
	if len(m.logs) > maxLogs {
		m.logs = m.logs[len(m.logs)-maxLogs:]
	}
}

func (m *Model) openForm(editing bool, index int) {
	m.mode = modeForm
	m.formEditing = editing
	m.formIndex = index
	m.formField = 0
	m.formErr = ""

	if editing && index >= 0 && index < len(m.cfg.Profiles) {
		p := m.cfg.Profiles[index]
		m.formValues = []string{
			p.Name,
			p.SSHHost,
			strconv.Itoa(p.SSHPort),
			p.SSHUser,
			p.IdentityFile,
			strconv.Itoa(p.SOCKSPort),
			strconv.Itoa(p.UDPGWPort),
			strconv.FormatBool(p.UDPGWTransparentDNS),
			p.TunDev,
			p.TunIP,
			p.TunGW,
		}
	} else {
		m.formValues = []string{
			"",
			"",
			"22",
			"",
			"",
			"1080",
			"7300",
			"true",
			"tunpilot0",
			"10.0.0.1",
			"10.0.0.2",
		}
	}
}

func (m *Model) parseForm() (config.Profile, error) {
	sshPort, err := strconv.Atoi(strings.TrimSpace(m.formValues[2]))
	if err != nil {
		return config.Profile{}, fmt.Errorf("SSH Port must be a number")
	}
	socksPort, err := strconv.Atoi(strings.TrimSpace(m.formValues[5]))
	if err != nil {
		return config.Profile{}, fmt.Errorf("SOCKS Port must be a number")
	}
	udpgwPort, err := strconv.Atoi(strings.TrimSpace(m.formValues[6]))
	if err != nil {
		return config.Profile{}, fmt.Errorf("UDPGW Port must be a number")
	}
	transDNS, err := strconv.ParseBool(strings.TrimSpace(m.formValues[7]))
	if err != nil {
		return config.Profile{}, fmt.Errorf("Transparent DNS must be true or false")
	}

	p := config.Profile{
		Name:                strings.TrimSpace(m.formValues[0]),
		SSHHost:             strings.TrimSpace(m.formValues[1]),
		SSHPort:             sshPort,
		SSHUser:             strings.TrimSpace(m.formValues[3]),
		IdentityFile:        strings.TrimSpace(m.formValues[4]),
		SOCKSPort:           socksPort,
		UDPGWPort:           udpgwPort,
		UDPGWTransparentDNS: transDNS,
		TunDev:              strings.TrimSpace(m.formValues[8]),
		TunIP:               strings.TrimSpace(m.formValues[9]),
		TunGW:               strings.TrimSpace(m.formValues[10]),
	}
	if err := p.Validate(); err != nil {
		return config.Profile{}, err
	}
	return p, nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case logMsg:
		m.appendLog(string(msg))
		return m, waitForLog(m.mgr.Logs())

	case passwordReqMsg:
		req := tunnel.PasswordRequest(msg)
		m.passwordReq = &req
		m.passwordInput = ""
		m.mode = modePassword
		return m, nil

	case tickMsg:
		return m, tickCmd()

	case connectDoneMsg:
		var cmd tea.Cmd
		if m.mode == modePassword {
			m.passwordReq = nil
			m.passwordInput = ""
			m.mode = modeList
			cmd = waitForPassword(m.mgr.PasswordRequests())
		}
		if msg.err != nil {
			m.statusMsg = msg.err.Error()
		} else {
			m.statusMsg = ""
		}
		return m, cmd

	case disconnectDoneMsg:
		if msg.err != nil {
			m.statusMsg = msg.err.Error()
		} else {
			m.statusMsg = ""
		}
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.cancelPasswordPrompt()
			_ = m.mgr.Disconnect()
			return m, tea.Quit
		}
		switch m.mode {
		case modeForm:
			return m.updateForm(msg)
		case modeConfirmDelete:
			return m.updateConfirmDelete(msg)
		case modePassword:
			return m.updatePassword(msg)
		default:
			return m.updateList(msg)
		}
	}
	return m, nil
}

func (m Model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		if m.mgr.Status() != tunnel.StatusDisconnected {
			_ = m.mgr.Disconnect()
		}
		return m, tea.Quit

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}

	case "down", "j":
		if m.cursor < len(m.cfg.Profiles)-1 {
			m.cursor++
		}

	case "enter":
		status := m.mgr.Status()
		if status == tunnel.StatusConnected || status == tunnel.StatusConnecting {
			m.statusMsg = "Disconnecting..."
			return m, func() tea.Msg {
				return disconnectDoneMsg{err: m.mgr.Disconnect()}
			}
		}
		if len(m.cfg.Profiles) > 0 {
			p := m.cfg.Profiles[m.cursor]
			m.statusMsg = fmt.Sprintf("Connecting to %s...", p.Name)
			return m, func() tea.Msg {
				return connectDoneMsg{err: m.mgr.Connect(context.Background(), p)}
			}
		}

	case "a":
		m.openForm(false, -1)

	case "e":
		if len(m.cfg.Profiles) > 0 {
			m.openForm(true, m.cursor)
		}

	case "d":
		if len(m.cfg.Profiles) > 0 {
			m.mode = modeConfirmDelete
		}

	case "c":
		m.logs = nil
	}
	return m, nil
}

func (m Model) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		m.formErr = ""
		return m, nil

	case "tab", "down":
		m.formField = (m.formField + 1) % len(formLabels)
		return m, nil

	case "shift+tab", "up":
		m.formField = (m.formField - 1 + len(formLabels)) % len(formLabels)
		return m, nil

	case "enter":
		p, err := m.parseForm()
		if err != nil {
			m.formErr = err.Error()
			return m, nil
		}
		if m.formEditing {
			if err := m.cfg.UpdateProfile(m.formIndex, p); err != nil {
				m.formErr = err.Error()
				return m, nil
			}
		} else {
			if err := m.cfg.AddProfile(p); err != nil {
				m.formErr = err.Error()
				return m, nil
			}
			m.cursor = len(m.cfg.Profiles) - 1
		}
		if err := config.Save(m.cfg); err != nil {
			m.formErr = fmt.Sprintf("failed to save config: %v", err)
			return m, nil
		}
		m.mode = modeList
		m.statusMsg = fmt.Sprintf("Saved profile %q", p.Name)
		return m, nil

	case "backspace":
		v := m.formValues[m.formField]
		if len(v) > 0 {
			r := []rune(v)
			m.formValues[m.formField] = string(r[:len(r)-1])
		}
		return m, nil

	case "ctrl+u":
		m.formValues[m.formField] = ""
		return m, nil

	default:
		if msg.Type == tea.KeyRunes {
			m.formValues[m.formField] += string(msg.Runes)
		} else if msg.Type == tea.KeySpace {
			m.formValues[m.formField] += " "
		}
	}
	return m, nil
}

func (m Model) updateConfirmDelete(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		name := m.cfg.Profiles[m.cursor].Name
		if err := m.cfg.DeleteProfile(m.cursor); err != nil {
			m.statusMsg = err.Error()
		} else if err := config.Save(m.cfg); err != nil {
			m.statusMsg = fmt.Sprintf("failed to save config: %v", err)
		} else {
			if m.cursor >= len(m.cfg.Profiles) && m.cursor > 0 {
				m.cursor--
			}
			m.statusMsg = fmt.Sprintf("Deleted profile %q", name)
		}
		m.mode = modeList
	case "n", "N", "esc":
		m.mode = modeList
	}
	return m, nil
}

func (m *Model) cancelPasswordPrompt() {
	if m.passwordReq != nil {
		select {
		case m.passwordReq.Resp <- tunnel.PasswordResponse{Cancelled: true}:
		default:
		}
		m.passwordReq = nil
	}
	m.passwordInput = ""
}

func (m Model) updatePassword(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.cancelPasswordPrompt()
		m.mode = modeList
		m.statusMsg = "Connection cancelled"
		return m, waitForPassword(m.mgr.PasswordRequests())

	case "enter":
		if m.passwordReq != nil {
			select {
			case m.passwordReq.Resp <- tunnel.PasswordResponse{Password: m.passwordInput}:
			default:
			}
			m.passwordReq = nil
		}
		m.passwordInput = ""
		m.mode = modeList
		return m, waitForPassword(m.mgr.PasswordRequests())

	case "backspace":
		if len(m.passwordInput) > 0 {
			r := []rune(m.passwordInput)
			m.passwordInput = string(r[:len(r)-1])
		}
		return m, nil

	case "ctrl+u":
		m.passwordInput = ""
		return m, nil

	default:
		if msg.Type == tea.KeyRunes {
			m.passwordInput += string(msg.Runes)
		} else if msg.Type == tea.KeySpace {
			m.passwordInput += " "
		}
	}
	return m, nil
}

func (m Model) renderStatusBadge() string {
	status := m.mgr.Status()
	switch status {
	case tunnel.StatusConnected:
		elapsed := time.Since(m.mgr.ConnectedAt()).Truncate(time.Second)
		return badgeConnected.Render(fmt.Sprintf("● CONNECTED (%s)", elapsed))
	case tunnel.StatusConnecting:
		return badgeConnecting.Render("◐ CONNECTING...")
	case tunnel.StatusDisconnecting:
		return badgeConnecting.Render("◐ DISCONNECTING...")
	case tunnel.StatusError:
		return badgeError.Render("● ERROR")
	default:
		return badgeDisconnected.Render("○ DISCONNECTED")
	}
}

func (m Model) View() string {
	contentWidth := m.width - 4
	if contentWidth < 40 {
		contentWidth = 40
	}

	var b strings.Builder
	b.WriteString(titleStyle.Render("tunpilot") + dimStyle.Render(" — SSH + badvpn-tun2socks VPN") + "   " + m.renderStatusBadge() + "\n\n")

	if m.mode == modeForm {
		b.WriteString(m.viewForm(contentWidth))
		return b.String()
	}

	if m.mode == modePassword {
		b.WriteString(m.viewPassword(contentWidth))
		return b.String()
	}

	if m.mode == modeConfirmDelete {
		name := ""
		if m.cursor >= 0 && m.cursor < len(m.cfg.Profiles) {
			name = m.cfg.Profiles[m.cursor].Name
		}
		box := panelStyle.Width(contentWidth).Render(
			panelTitleStyle.Render("Confirm Delete") + "\n\n" +
				fmt.Sprintf("Delete profile %q?\n\n", name) +
				dimStyle.Render("y confirm • n/esc cancel"),
		)
		b.WriteString(box + "\n")
		return b.String()
	}

	// Profiles panel
	var profBuf strings.Builder
	profBuf.WriteString(panelTitleStyle.Render("Profiles") + "\n")
	if len(m.cfg.Profiles) == 0 {
		profBuf.WriteString(dimStyle.Render("  No profiles saved. Press 'a' to add one.\n"))
	} else {
		active := m.mgr.ActiveProfile()
		isActive := m.mgr.Status() == tunnel.StatusConnected || m.mgr.Status() == tunnel.StatusConnecting
		for i, p := range m.cfg.Profiles {
			cursor := "  "
			mark := " "
			if isActive && active.Name == p.Name && active.SSHHost == p.SSHHost && active.SSHPort == p.SSHPort {
				mark = "*"
			}
			line := fmt.Sprintf("%s %s  (%s@%s:%d | socks:%d udpgw:%d | %s)",
				mark, p.Name, p.SSHUser, p.SSHHost, p.SSHPort, p.SOCKSPort, p.UDPGWPort, p.TunDev)
			if i == m.cursor {
				cursor = "> "
				line = selectedStyle.Render(line)
			}
			profBuf.WriteString(cursor + line + "\n")
		}
	}
	b.WriteString(panelStyle.Width(contentWidth).Render(strings.TrimRight(profBuf.String(), "\n")) + "\n")

	if m.statusMsg != "" {
		b.WriteString(errStyle.Render(m.statusMsg) + "\n")
	} else if err := m.mgr.LastError(); err != nil && m.mgr.Status() == tunnel.StatusError {
		b.WriteString(errStyle.Render("Error: "+err.Error()) + "\n")
	}

	// Logs panel
	logHeight := m.height - len(m.cfg.Profiles) - 10
	if logHeight < 5 {
		logHeight = 5
	}
	if logHeight > 14 {
		logHeight = 14
	}
	var logBuf strings.Builder
	logBuf.WriteString(panelTitleStyle.Render("Logs") + "\n")
	start := 0
	if len(m.logs) > logHeight {
		start = len(m.logs) - logHeight
	}
	if len(m.logs) == 0 {
		logBuf.WriteString(dimStyle.Render("  Ready. Select a profile and press Enter to connect."))
	} else {
		logBuf.WriteString(strings.Join(m.logs[start:], "\n"))
	}
	b.WriteString(panelStyle.Width(contentWidth).Render(logBuf.String()) + "\n")

	b.WriteString(dimStyle.Render("↑/↓ move • enter connect/disconnect • a add • e edit • d delete • c clear logs • q quit\n"))
	return b.String()
}

func (m Model) viewForm(width int) string {
	heading := "Add Profile"
	if m.formEditing {
		heading = "Edit Profile"
	}
	var buf strings.Builder
	buf.WriteString(panelTitleStyle.Render(heading) + "\n\n")
	for i, label := range formLabels {
		val := m.formValues[i]
		lbl := labelStyle.Render(label + ":")
		if i == m.formField {
			buf.WriteString(activeFieldStyle.Render("> ") + lbl + " " + activeFieldStyle.Render(val+"█") + "\n")
		} else {
			buf.WriteString("  " + lbl + " " + val + "\n")
		}
	}
	if m.formErr != "" {
		buf.WriteString("\n" + errStyle.Render("Error: "+m.formErr) + "\n")
	}
	buf.WriteString("\n" + dimStyle.Render("tab/↑/↓ move • enter save • ctrl+u clear field • esc cancel"))
	return panelStyle.Width(width).Render(buf.String()) + "\n"
}

func (m Model) viewPassword(width int) string {
	prompt := "Password:"
	if m.passwordReq != nil && strings.TrimSpace(m.passwordReq.Prompt) != "" {
		prompt = m.passwordReq.Prompt
	}
	masked := strings.Repeat("*", utf8.RuneCountInString(m.passwordInput))
	var buf strings.Builder
	buf.WriteString(panelTitleStyle.Render("Password Required") + "\n\n")
	buf.WriteString(prompt + "\n")
	buf.WriteString(activeFieldStyle.Render("> "+masked+"█") + "\n\n")
	buf.WriteString(dimStyle.Render("enter submit • ctrl+u clear • esc cancel"))
	return panelStyle.Width(width).Render(buf.String()) + "\n"
}
