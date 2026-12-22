package tunnel

import (
	"slices"
	"testing"

	"github.com/example/tunpilot/internal/config"
)

func TestParseDefaultRoute(t *testing.T) {
	out := "default via 192.168.1.1 dev wlan0 proto dhcp src 192.168.1.42 metric 600\n"
	gw, dev, err := ParseDefaultRoute(out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gw != "192.168.1.1" || dev != "wlan0" {
		t.Fatalf("got gw=%q dev=%q, want gw=192.168.1.1 dev=wlan0", gw, dev)
	}
}

func TestParseDefaultRouteError(t *testing.T) {
	if _, _, err := ParseDefaultRoute("10.0.0.0/24 dev tun0\n"); err == nil {
		t.Fatal("expected error for missing default route")
	}
}

func TestBuildSSHArgs(t *testing.T) {
	p := config.Profile{
		Name:         "Test",
		SSHHost:      "vpn.example.com",
		SSHPort:      2222,
		SSHUser:      "alice",
		IdentityFile: "/home/alice/.ssh/id_ed25519",
		SOCKSPort:    1080,
		UDPGWPort:    7300,
	}
	args := BuildSSHArgs(p)
	for _, want := range []string{"-N", "-D", "127.0.0.1:1080", "-L", "127.0.0.1:7300:127.0.0.1:7300", "-i", "/home/alice/.ssh/id_ed25519", "-p", "2222", "alice@vpn.example.com"} {
		if !slices.Contains(args, want) {
			t.Fatalf("expected SSH arg %q in %v", want, args)
		}
	}
}

func TestBuildTun2SocksArgs(t *testing.T) {
	p := config.Profile{
		TunDev:              "tunpilot0",
		TunGW:               "10.0.0.2",
		SOCKSPort:           1080,
		UDPGWPort:           7300,
		UDPGWTransparentDNS: true,
	}
	args := BuildTun2SocksArgs(p)
	for _, want := range []string{"--tundev", "tunpilot0", "--netif-ipaddr", "10.0.0.2", "--socks-server-addr", "127.0.0.1:1080", "--udpgw-remote-server-addr", "127.0.0.1:7300", "--udpgw-transparent-dns"} {
		if !slices.Contains(args, want) {
			t.Fatalf("expected tun2socks arg %q in %v", want, args)
		}
	}
}

func TestDisconnectIdempotent(t *testing.T) {
	m := NewManager()
	if err := m.Disconnect(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Status() != StatusDisconnected {
		t.Fatalf("expected disconnected status, got %s", m.Status())
	}
}
