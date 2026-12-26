//go:build linux || darwin

package tunnel

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSudoNeedsPassword(t *testing.T) {
	cases := []struct {
		out  string
		want bool
	}{
		{"sudo: a password is required", true},
		{"sudo: no tty present and no askpass program specified", true},
		{"RTNETLINK answers: File exists", false},
		{"Cannot find device \"tunpilot0\"", false},
	}
	for _, tc := range cases {
		if got := sudoNeedsPassword(tc.out); got != tc.want {
			t.Errorf("sudoNeedsPassword(%q) = %v, want %v", tc.out, got, tc.want)
		}
	}
}

func TestSudoAuthFailed(t *testing.T) {
	cases := []struct {
		out  string
		want bool
	}{
		{"Sorry, try again.", true},
		{"sudo: 1 incorrect password attempt", true},
		{"sudo: authentication failure", true},
		{"RTNETLINK answers: Operation not permitted", false},
	}
	for _, tc := range cases {
		if got := sudoAuthFailed(tc.out); got != tc.want {
			t.Errorf("sudoAuthFailed(%q) = %v, want %v", tc.out, got, tc.want)
		}
	}
}

func TestRequestPasswordRoundTripAndCancel(t *testing.T) {
	m := NewManager()

	go func() {
		select {
		case req := <-m.PasswordRequests():
			if req.Prompt != "sudo password for ip:" {
				t.Errorf("unexpected prompt: %q", req.Prompt)
			}
			req.Resp <- PasswordResponse{Password: "hunter2"}
		case <-time.After(2 * time.Second):
			t.Error("timed out waiting for password request")
		}
	}()

	pw, err := m.requestPassword(context.Background(), "sudo password for ip:")
	if err != nil {
		t.Fatalf("requestPassword: %v", err)
	}
	if pw != "hunter2" {
		t.Fatalf("got %q, want %q", pw, "hunter2")
	}

	// Cancel case
	go func() {
		req := <-m.PasswordRequests()
		req.Resp <- PasswordResponse{Cancelled: true}
	}()

	if _, err := m.requestPassword(context.Background(), "sudo password for ip:"); !errors.Is(err, ErrPasswordCancelled) {
		t.Fatalf("got err %v, want ErrPasswordCancelled", err)
	}

	// Clear cached password
	m.setSudoPassword("hunter2")
	if m.getSudoPassword() != "hunter2" {
		t.Fatal("expected cached sudo password")
	}
	m.clearSudoPassword()
	if m.getSudoPassword() != "" {
		t.Fatal("expected cleared sudo password")
	}
}
