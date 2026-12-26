package tunnel

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

const (
	envAskPass      = "TUNPILOT_ASKPASS"
	envAskPassAddr  = "TUNPILOT_ASKPASS_ADDR"
	envAskPassToken = "TUNPILOT_ASKPASS_TOKEN"

	askPassReadTimeout = 5 * time.Second
	maxAskPassLineLen  = 4096
)

// ErrPasswordCancelled is returned when the user cancels an SSH password prompt.
var ErrPasswordCancelled = errors.New("password prompt cancelled")

// PasswordRequest represents a credential prompt issued by OpenSSH.
type PasswordRequest struct {
	Prompt string
	Resp   chan<- PasswordResponse
}

// PasswordResponse carries the user's password input or cancellation back to SSH.
type PasswordResponse struct {
	Password  string
	Cancelled bool
}

// IsAskPassMode reports whether the current process was invoked as an SSH_ASKPASS helper.
func IsAskPassMode() bool {
	return os.Getenv(envAskPass) == "1"
}

// RunAskPass connects to the parent tunpilot IPC listener, forwards the SSH prompt,
// and writes the entered password to stdout.
func RunAskPass(args []string, stdout io.Writer) error {
	addr := os.Getenv(envAskPassAddr)
	token := os.Getenv(envAskPassToken)
	if addr == "" || token == "" {
		return errors.New("missing askpass IPC environment variables")
	}

	prompt := "Password:"
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		prompt = strings.TrimSpace(args[0])
	}
	// Strip embedded newlines to preserve the line-based IPC framing.
	prompt = strings.ReplaceAll(strings.ReplaceAll(prompt, "\r", " "), "\n", " ")

	conn, err := net.DialTimeout("tcp", addr, askPassReadTimeout)
	if err != nil {
		return fmt.Errorf("connect askpass server: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := fmt.Fprintf(conn, "%s\n%s\n", token, prompt); err != nil {
		return fmt.Errorf("send askpass request: %w", err)
	}

	reader := bufio.NewReader(io.LimitReader(conn, maxAskPassLineLen))
	status, err := readTrimmedLine(reader)
	if err != nil {
		return fmt.Errorf("read askpass status: %w", err)
	}
	if status != "OK" {
		return ErrPasswordCancelled
	}

	password, err := readRawLine(reader)
	if err != nil {
		return fmt.Errorf("read askpass response: %w", err)
	}
	if _, err := fmt.Fprintf(stdout, "%s\n", password); err != nil {
		return fmt.Errorf("write password to stdout: %w", err)
	}
	return nil
}

type askPassServer struct {
	listener     net.Listener
	token        string
	active       atomic.Bool
	cancelled    atomic.Bool
	passwordCh   chan<- PasswordRequest
	onCancelFunc context.CancelFunc
}

func newAskPassServer(ctx context.Context, passwordCh chan<- PasswordRequest, onCancel context.CancelFunc) (*askPassServer, error) {
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("generate askpass token: %w", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen askpass IPC: %w", err)
	}

	s := &askPassServer{
		listener:     ln,
		token:        hex.EncodeToString(tokenBytes),
		passwordCh:   passwordCh,
		onCancelFunc: onCancel,
	}

	go s.serve(ctx)
	return s, nil
}

func (s *askPassServer) Close() error {
	return s.listener.Close()
}

func (s *askPassServer) Addr() string {
	return s.listener.Addr().String()
}

func (s *askPassServer) PromptActive() bool {
	return s.active.Load()
}

func (s *askPassServer) Cancelled() bool {
	return s.cancelled.Load()
}

func (s *askPassServer) Env(exePath string) []string {
	return []string{
		"SSH_ASKPASS=" + exePath,
		"SSH_ASKPASS_REQUIRE=force",
		"DISPLAY=tunpilot:0",
		envAskPass + "=1",
		envAskPassAddr + "=" + s.Addr(),
		envAskPassToken + "=" + s.token,
	}
}

func (s *askPassServer) serve(ctx context.Context) {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handleConn(ctx, conn)
	}
}

func (s *askPassServer) handleConn(ctx context.Context, conn net.Conn) {
	defer func() { _ = conn.Close() }()

	if err := conn.SetReadDeadline(time.Now().Add(askPassReadTimeout)); err != nil {
		return
	}

	reader := bufio.NewReader(io.LimitReader(conn, maxAskPassLineLen))
	token, err := readTrimmedLine(reader)
	if err != nil {
		return
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 {
		return
	}

	prompt, err := readTrimmedLine(reader)
	if err != nil {
		return
	}
	if prompt == "" {
		prompt = "Password:"
	}

	// Clear read deadline while waiting for interactive user input.
	_ = conn.SetReadDeadline(time.Time{})

	respCh := make(chan PasswordResponse, 1)
	s.active.Store(true)
	defer s.active.Store(false)

	select {
	case s.passwordCh <- PasswordRequest{Prompt: prompt, Resp: respCh}:
	case <-ctx.Done():
		_, _ = io.WriteString(conn, "CANCEL\n")
		return
	}

	select {
	case resp := <-respCh:
		if resp.Cancelled {
			s.cancelled.Store(true)
			if s.onCancelFunc != nil {
				s.onCancelFunc()
			}
			_, _ = io.WriteString(conn, "CANCEL\n")
			return
		}
		_, _ = fmt.Fprintf(conn, "OK\n%s\n", resp.Password)
	case <-ctx.Done():
		_, _ = io.WriteString(conn, "CANCEL\n")
	}
}

func readTrimmedLine(r *bufio.Reader) (string, error) {
	line, err := readRawLine(r)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func readRawLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
