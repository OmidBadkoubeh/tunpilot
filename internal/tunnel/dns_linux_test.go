//go:build linux

package tunnel

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDNSServersForProfile(t *testing.T) {
	servers, useDoT := dnsServersForProfile(7300)
	if useDoT {
		t.Fatal("expected useDoT=false when udpgwPort > 0")
	}
	wantUDP := []string{"1.1.1.1", "8.8.8.8"}
	if !slices.Equal(servers, wantUDP) {
		t.Fatalf("got %v, want %v", servers, wantUDP)
	}

	servers, useDoT = dnsServersForProfile(0)
	if !useDoT {
		t.Fatal("expected useDoT=true when udpgwPort == 0")
	}
	wantDoT := []string{"1.1.1.1#cloudflare-dns.com", "8.8.8.8#dns.google"}
	if !slices.Equal(servers, wantDoT) {
		t.Fatalf("got %v, want %v", servers, wantDoT)
	}
}

func TestBuildResolvectlCommands(t *testing.T) {
	gotUDP := buildResolvectlCommands("tunpilot0", []string{"1.1.1.1", "8.8.8.8"}, false)
	wantUDP := [][]string{
		{"dns", "tunpilot0", "1.1.1.1", "8.8.8.8"},
		{"domain", "tunpilot0", "~."},
		{"default-route", "tunpilot0", "yes"},
		{"dnsovertls", "tunpilot0", "no"},
		{"flush-caches"},
	}
	if len(gotUDP) != len(wantUDP) {
		t.Fatalf("got %d commands, want %d", len(gotUDP), len(wantUDP))
	}
	for i := range wantUDP {
		if !slices.Equal(gotUDP[i], wantUDP[i]) {
			t.Fatalf("cmd[%d] = %v, want %v", i, gotUDP[i], wantUDP[i])
		}
	}

	gotDoT := buildResolvectlCommands("tunpilot0", []string{"1.1.1.1#cloudflare-dns.com"}, true)
	if !slices.Equal(gotDoT[3], []string{"dnsovertls", "tunpilot0", "yes"}) {
		t.Fatalf("DoT cmd[3] = %v, want dnsovertls tunpilot0 yes", gotDoT[3])
	}
}

func TestIsSystemdResolvedPath(t *testing.T) {
	dir := t.TempDir()

	// (a) Symlink pointing to systemd/resolve stub-resolv.conf.
	linkPath := filepath.Join(dir, "resolv-link")
	if err := os.Symlink("../run/systemd/resolve/stub-resolv.conf", linkPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if !isSystemdResolvedPath(linkPath) {
		t.Fatal("expected true for symlink to systemd/resolve")
	}

	// (b) Regular file with nameserver 127.0.0.53.
	stubFile := filepath.Join(dir, "resolv-stub")
	if err := os.WriteFile(stubFile, []byte("nameserver 127.0.0.53\noptions edns0\n"), 0o644); err != nil {
		t.Fatalf("write stub: %v", err)
	}
	if !isSystemdResolvedPath(stubFile) {
		t.Fatal("expected true for file containing nameserver 127.0.0.53")
	}

	// (c) Regular file with commented 127.0.0.53 and active router DNS.
	plainFile := filepath.Join(dir, "resolv-plain")
	if err := os.WriteFile(plainFile, []byte("# nameserver 127.0.0.53\nnameserver 192.168.0.1\n"), 0o644); err != nil {
		t.Fatalf("write plain: %v", err)
	}
	if isSystemdResolvedPath(plainFile) {
		t.Fatal("expected false for file with only commented 127.0.0.53")
	}
}

func TestFormatResolvConf(t *testing.T) {
	got := formatResolvConf([]string{"1.1.1.1", "8.8.8.8#dns.google"})
	want := "# managed by tunpilot\nnameserver 1.1.1.1\nnameserver 8.8.8.8\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
