package tunnel

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAskPassRoundTrip(t *testing.T) {
	passwordCh := make(chan PasswordRequest, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := newAskPassServer(ctx, passwordCh, cancel)
	if err != nil {
		t.Fatalf("newAskPassServer: %v", err)
	}
	defer func() { _ = srv.Close() }()

	t.Setenv(envAskPass, "1")
	t.Setenv(envAskPassAddr, srv.Addr())
	t.Setenv(envAskPassToken, srv.token)

	if !IsAskPassMode() {
		t.Fatal("expected IsAskPassMode to return true")
	}

	go func() {
		select {
		case req := <-passwordCh:
			if req.Prompt != "alice@vpn.example.com's password:" {
				t.Errorf("unexpected prompt: %q", req.Prompt)
			}
			req.Resp <- PasswordResponse{Password: "s3cr3t!"}
		case <-time.After(2 * time.Second):
			t.Error("timed out waiting for PasswordRequest")
		}
	}()

	var out bytes.Buffer
	if err := RunAskPass([]string{"alice@vpn.example.com's password:"}, &out); err != nil {
		t.Fatalf("RunAskPass: %v", err)
	}
	if got := strings.TrimSuffix(out.String(), "\n"); got != "s3cr3t!" {
		t.Fatalf("got password %q, want %q", got, "s3cr3t!")
	}
}

func TestAskPassCancel(t *testing.T) {
	passwordCh := make(chan PasswordRequest, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := newAskPassServer(ctx, passwordCh, cancel)
	if err != nil {
		t.Fatalf("newAskPassServer: %v", err)
	}
	defer func() { _ = srv.Close() }()

	t.Setenv(envAskPass, "1")
	t.Setenv(envAskPassAddr, srv.Addr())
	t.Setenv(envAskPassToken, srv.token)

	go func() {
		req := <-passwordCh
		req.Resp <- PasswordResponse{Cancelled: true}
	}()

	var out bytes.Buffer
	err = RunAskPass([]string{"Password:"}, &out)
	if !errors.Is(err, ErrPasswordCancelled) {
		t.Fatalf("got err %v, want ErrPasswordCancelled", err)
	}
	if !srv.Cancelled() {
		t.Fatal("expected server Cancelled() to be true")
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty stdout on cancel, got %q", out.String())
	}
}

func TestAskPassRejectsBadToken(t *testing.T) {
	passwordCh := make(chan PasswordRequest, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := newAskPassServer(ctx, passwordCh, cancel)
	if err != nil {
		t.Fatalf("newAskPassServer: %v", err)
	}
	defer func() { _ = srv.Close() }()

	t.Setenv(envAskPass, "1")
	t.Setenv(envAskPassAddr, srv.Addr())
	t.Setenv(envAskPassToken, "wrong-token")

	var out bytes.Buffer
	if err := RunAskPass([]string{"Password:"}, &out); err == nil {
		t.Fatal("expected error for invalid askpass token")
	}
	select {
	case req := <-passwordCh:
		t.Fatalf("unexpected PasswordRequest for bad token: %+v", req)
	default:
	}
}

func TestWaitForTCPPausedWhilePromptActive(t *testing.T) {
	var paused atomic.Bool
	paused.Store(true)
	go func() {
		time.Sleep(150 * time.Millisecond)
		paused.Store(false)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	earlyExit := make(chan error, 1)
	err := waitForTCP(ctx, "127.0.0.1:1", 80*time.Millisecond, earlyExit, paused.Load)
	if err == nil {
		t.Fatal("expected error waiting on unreachable port")
	}
	if !strings.Contains(err.Error(), "timed out") && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}
}
