package tunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/example/tunpilot/internal/config"
)

// Status represents the lifecycle state of a tunnel connection.
type Status string

const (
	StatusDisconnected  Status = "disconnected"
	StatusConnecting    Status = "connecting"
	StatusConnected     Status = "connected"
	StatusDisconnecting Status = "disconnecting"
	StatusError         Status = "error"
)

// Manager handles SSH tunnel, tunpilot0 interface, routes, and badvpn-tun2socks.
type Manager struct {
	mu           sync.Mutex
	profile      config.Profile
	status       Status
	lastErr      error
	connectedAt  time.Time
	sshCmd       *exec.Cmd
	tun2Cmd      *exec.Cmd
	defaultGW    string
	defaultDev   string
	sshIP        string
	tunCreated     bool
	routesAdded    []string
	dnsMode        string
	origResolvConf []byte
	logCh          chan string
	passwordCh   chan PasswordRequest
	sudoPassword string
	cancelWatch  context.CancelFunc
	disconnectCh chan struct{}
}

func NewManager() *Manager {
	return &Manager{
		status:     StatusDisconnected,
		logCh:      make(chan string, 256),
		passwordCh: make(chan PasswordRequest, 1),
	}
}

func (m *Manager) Logs() <-chan string {
	return m.logCh
}

// PasswordRequests returns the channel on which SSH password/passphrase prompts arrive.
func (m *Manager) PasswordRequests() <-chan PasswordRequest {
	return m.passwordCh
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) LastError() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastErr
}

func (m *Manager) ActiveProfile() config.Profile {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.profile
}

func (m *Manager) ConnectedAt() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.connectedAt
}

func (m *Manager) logf(format string, args ...any) {
	msg := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
	select {
	case m.logCh <- msg:
	default:
		// Drop oldest to avoid blocking tunnel lifecycle.
		select {
		case <-m.logCh:
		default:
		}
		select {
		case m.logCh <- msg:
		default:
		}
	}
}

func (m *Manager) setStatus(s Status, err error) {
	m.mu.Lock()
	m.status = s
	m.lastErr = err
	if s == StatusConnected {
		m.connectedAt = time.Now()
	} else if s == StatusDisconnected || s == StatusError {
		m.connectedAt = time.Time{}
	}
	m.mu.Unlock()
}

// ParseDefaultRoute extracts the gateway IP and interface name from `ip route show default`.
func ParseDefaultRoute(output string) (gw, dev string, err error) {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 3 || fields[0] != "default" {
			continue
		}
		for i := 1; i < len(fields)-1; i++ {
			switch fields[i] {
			case "via":
				if gw == "" {
					gw = fields[i+1]
				}
			case "dev":
				if dev == "" {
					dev = fields[i+1]
				}
			}
		}
		if gw != "" && dev != "" {
			return gw, dev, nil
		}
	}
	return "", "", fmt.Errorf("could not parse default gateway from ip route output: %q", strings.TrimSpace(output))
}

// BuildSSHArgs constructs the OpenSSH command arguments for SOCKS5 + UDPGW forwarding.
func BuildSSHArgs(p config.Profile) []string {
	args := []string{
		"-N",
		"-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-D", fmt.Sprintf("127.0.0.1:%d", p.SOCKSPort),
	}
	if p.UDPGWPort > 0 {
		args = append(args, "-L", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", p.UDPGWPort, p.UDPGWPort))
	}
	if strings.TrimSpace(p.IdentityFile) != "" {
		args = append(args, "-i", p.IdentityFile)
	}
	args = append(args, "-p", strconv.Itoa(p.SSHPort), fmt.Sprintf("%s@%s", p.SSHUser, p.SSHHost))
	return args
}

// BuildTun2SocksArgs constructs the badvpn-tun2socks arguments.
func BuildTun2SocksArgs(p config.Profile) []string {
	args := []string{
		"--tundev", p.TunDev,
		"--netif-ipaddr", p.TunGW,
		"--netif-netmask", "255.255.255.0",
		"--socks-server-addr", fmt.Sprintf("127.0.0.1:%d", p.SOCKSPort),
	}
	if p.UDPGWPort > 0 {
		args = append(args, "--udpgw-remote-server-addr", fmt.Sprintf("127.0.0.1:%d", p.UDPGWPort))
		if p.UDPGWTransparentDNS {
			args = append(args, "--udpgw-transparent-dns")
		}
	}
	return args
}

func (m *Manager) streamOutput(prefix string, r io.Reader) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			m.logf("%s: %s", prefix, line)
		}
	}
}

func resolveIPv4(ctx context.Context, host string) (string, error) {
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			return ip4.String(), nil
		}
		return ip.String(), nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return "", err
	}
	for _, a := range addrs {
		if ip4 := a.IP.To4(); ip4 != nil {
			return ip4.String(), nil
		}
	}
	if len(addrs) > 0 {
		return addrs[0].IP.String(), nil
	}
	return "", fmt.Errorf("no IP addresses found for %s", host)
}

func waitForTCP(ctx context.Context, addr string, timeout time.Duration, earlyExit <-chan error, pauseTimeout func() bool) error {
	deadline := time.Now().Add(timeout)
	for {
		if pauseTimeout != nil && pauseTimeout() {
			deadline = time.Now().Add(timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-earlyExit:
			if err != nil {
				return fmt.Errorf("ssh exited before SOCKS5 was ready: %w", err)
			}
			return errors.New("ssh exited unexpectedly before SOCKS5 was ready")
		default:
		}
		conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for SOCKS5 proxy on %s", addr)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// Connect starts SSH, configures tunpilot0 and routes, and launches badvpn-tun2socks.
func (m *Manager) Connect(ctx context.Context, p config.Profile) error {
	if err := p.Validate(); err != nil {
		m.setStatus(StatusError, err)
		return err
	}

	m.mu.Lock()
	if m.status == StatusConnecting || m.status == StatusConnected {
		m.mu.Unlock()
		return errors.New("tunnel is already active")
	}
	m.profile = p
	m.status = StatusConnecting
	m.lastErr = nil
	m.routesAdded = nil
	m.tunCreated = false
	m.dnsMode = ""
	m.origResolvConf = nil
	m.disconnectCh = make(chan struct{})
	m.mu.Unlock()

	fail := func(err error) error {
		m.logf("ERROR: %v", err)
		_ = m.cleanup()
		m.setStatus(StatusError, err)
		return err
	}

	// Verify required binaries and resolve badvpn-tun2socks (embedded or PATH).
	for _, bin := range requiredBinaries() {
		if _, err := exec.LookPath(bin); err != nil {
			return fail(fmt.Errorf("required binary %q not found in PATH", bin))
		}
	}
	tun2Path, err := resolveTun2Socks()
	if err != nil {
		return fail(err)
	}

	// 1. Detect default gateway.
	gw, dev, err := getDefaultRoute(ctx)
	if err != nil {
		return fail(err)
	}
	m.mu.Lock()
	m.defaultGW = gw
	m.defaultDev = dev
	m.mu.Unlock()
	m.logf("Default gateway: %s dev %s", gw, dev)

	// 2. Resolve SSH server IP.
	sshIP, err := resolveIPv4(ctx, p.SSHHost)
	if err != nil {
		return fail(fmt.Errorf("failed to resolve %s: %w", p.SSHHost, err))
	}
	m.mu.Lock()
	m.sshIP = sshIP
	m.mu.Unlock()
	m.logf("Resolved %s -> %s", p.SSHHost, sshIP)

	// 3. Start SSH tunnel with self-executable SSH_ASKPASS IPC.
	exePath, err := os.Executable()
	if err != nil {
		return fail(fmt.Errorf("resolve executable path: %w", err))
	}
	askCtx, cancelAsk := context.WithCancel(ctx)
	defer cancelAsk()

	askSrv, err := newAskPassServer(askCtx, m.passwordCh, cancelAsk)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = askSrv.Close() }()

	sshArgs := BuildSSHArgs(p)
	m.logf("Starting ssh -p %d %s@%s (SOCKS:%d UDPGW:%d)", p.SSHPort, p.SSHUser, p.SSHHost, p.SOCKSPort, p.UDPGWPort)
	sshCmd := exec.Command("ssh", sshArgs...)
	sshCmd.Env = append(os.Environ(), askSrv.Env(exePath)...)
	sshStdout, _ := sshCmd.StdoutPipe()
	sshStderr, _ := sshCmd.StderrPipe()
	if err := sshCmd.Start(); err != nil {
		return fail(fmt.Errorf("failed to start ssh: %w", err))
	}
	m.mu.Lock()
	m.sshCmd = sshCmd
	m.mu.Unlock()

	if sshStdout != nil {
		go m.streamOutput("ssh", sshStdout)
	}
	if sshStderr != nil {
		go m.streamOutput("ssh", sshStderr)
	}

	sshExit := make(chan error, 1)
	go func() {
		sshExit <- sshCmd.Wait()
	}()

	// 4. Wait for SOCKS5 port.
	socksAddr := fmt.Sprintf("127.0.0.1:%d", p.SOCKSPort)
	m.logf("Waiting for SOCKS5 on %s...", socksAddr)
	if err := waitForTCP(askCtx, socksAddr, 20*time.Second, sshExit, askSrv.PromptActive); err != nil {
		if askSrv.Cancelled() {
			return fail(ErrPasswordCancelled)
		}
		return fail(err)
	}
	m.logf("SOCKS5 proxy ready on %s", socksAddr)

	// 5. Setup tun device and routes.
	m.logf("Configuring TUN device %s (%s/24)...", p.TunDev, p.TunIP)
	if err := m.setupTunDevice(ctx, p.TunDev, p.TunIP); err != nil {
		return fail(err)
	}
	m.mu.Lock()
	m.tunCreated = true
	m.mu.Unlock()

	// Exclude SSH server IP via original default gateway first.
	bypassRoute := fmt.Sprintf("%s/32", sshIP)
	if err := m.replaceRoute(ctx, bypassRoute, gw, dev); err != nil {
		return fail(err)
	}
	m.mu.Lock()
	m.routesAdded = append(m.routesAdded, bypassRoute)
	m.mu.Unlock()
	m.logf("Added bypass route: %s via %s dev %s", bypassRoute, gw, dev)

	for _, cidr := range []string{"0.0.0.0/1", "128.0.0.0/1"} {
		if err := m.replaceRoute(ctx, cidr, p.TunGW, p.TunDev); err != nil {
			return fail(err)
		}
		m.mu.Lock()
		m.routesAdded = append(m.routesAdded, cidr)
		m.mu.Unlock()
	}
	m.logf("Added split default routes via %s dev %s", p.TunGW, p.TunDev)

	// 6. Start badvpn-tun2socks.
	tun2Args := BuildTun2SocksArgs(p)
	m.logf("Starting badvpn-tun2socks (%s)...", tun2Path)
	tun2Cmd := exec.Command(tun2Path, tun2Args...)
	setProcessGroup(tun2Cmd)
	tun2Stdout, _ := tun2Cmd.StdoutPipe()
	tun2Stderr, _ := tun2Cmd.StderrPipe()
	if err := tun2Cmd.Start(); err != nil {
		return fail(fmt.Errorf("failed to start badvpn-tun2socks: %w", err))
	}
	m.mu.Lock()
	m.tun2Cmd = tun2Cmd
	m.mu.Unlock()

	if tun2Stdout != nil {
		go m.streamOutput("tun2socks", tun2Stdout)
	}
	if tun2Stderr != nil {
		go m.streamOutput("tun2socks", tun2Stderr)
	}

	tun2Exit := make(chan error, 1)
	go func() {
		tun2Exit <- tun2Cmd.Wait()
	}()

	// 7. Configure tunnel DNS to prevent local-router DNS leaks/poisoning.
	if err := m.configureDNS(ctx, p.TunDev, p.UDPGWPort); err != nil {
		if errors.Is(err, ErrPasswordCancelled) {
			return fail(err)
		}
		m.logf("WARNING: failed to configure tunnel DNS: %v (DNS may leak to local network)", err)
	}

	watchCtx, cancelWatch := context.WithCancel(context.Background())
	m.mu.Lock()
	m.cancelWatch = cancelWatch
	m.mu.Unlock()

	m.setStatus(StatusConnected, nil)
	m.logf("CONNECTED to %s (%s@%s:%d)", p.Name, p.SSHUser, p.SSHHost, p.SSHPort)

	go func() {
		select {
		case <-watchCtx.Done():
			return
		case err := <-sshExit:
			m.logf("ssh exited unexpectedly: %v", err)
			_ = m.cleanup()
			m.setStatus(StatusError, fmt.Errorf("ssh exited: %v", err))
		case err := <-tun2Exit:
			m.logf("badvpn-tun2socks exited unexpectedly: %v", err)
			_ = m.cleanup()
			m.setStatus(StatusError, fmt.Errorf("badvpn-tun2socks exited: %v", err))
		}
	}()

	return nil
}

func (m *Manager) cleanup() error {
	m.mu.Lock()
	cancel := m.cancelWatch
	m.cancelWatch = nil
	tun2 := m.tun2Cmd
	m.tun2Cmd = nil
	ssh := m.sshCmd
	m.sshCmd = nil
	routes := append([]string(nil), m.routesAdded...)
	m.routesAdded = nil
	tunCreated := m.tunCreated
	m.tunCreated = false
	tunDev := m.profile.TunDev
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	stopProcess(tun2)
	stopProcess(ssh)

	ctx, cancelCtx := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelCtx()

	// Remove routes in reverse order.
	for i := len(routes) - 1; i >= 0; i-- {
		m.deleteRoute(ctx, routes[i])
	}
	m.restoreDNS(ctx, tunDev)
	if tunCreated && tunDev != "" {
		m.deleteTunDevice(ctx, tunDev)
	}
	m.clearSudoPassword()
	return nil
}

// Disconnect stops badvpn-tun2socks and ssh, then removes routes and tunpilot0.
func (m *Manager) Disconnect() error {
	m.mu.Lock()
	if m.status == StatusDisconnected && m.sshCmd == nil && m.tun2Cmd == nil && !m.tunCreated && len(m.routesAdded) == 0 {
		m.mu.Unlock()
		return nil
	}
	m.status = StatusDisconnecting
	m.mu.Unlock()

	m.logf("Disconnecting and cleaning up routes...")
	err := m.cleanup()
	m.setStatus(StatusDisconnected, nil)
	m.logf("Disconnected.")
	return err
}
