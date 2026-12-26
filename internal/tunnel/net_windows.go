//go:build windows

package tunnel

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
)

func requiredBinaries() []string {
	// Windows ships with built-in route.exe and netsh.exe.
	// badvpn-tun2socks is resolved separately via resolveTun2Socks (embedded or PATH).
	return []string{"ssh"}
}

func getDefaultRoute(ctx context.Context) (gw, dev string, err error) {
	out, err := exec.CommandContext(ctx, "route", "print", "0.0.0.0").Output()
	if err != nil {
		return "", "", fmt.Errorf("failed to read default route: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		// Format: 0.0.0.0 0.0.0.0 <gateway> <interface> <metric>
		if len(fields) >= 4 && fields[0] == "0.0.0.0" && fields[1] == "0.0.0.0" {
			return fields[2], fields[3], nil
		}
	}
	return "", "", fmt.Errorf("could not parse default gateway from route print output")
}

func (m *Manager) setupTunDevice(ctx context.Context, tunDev, tunIP string) error {
	// On Windows, configure the existing TAP/TUN adapter address via built-in netsh.
	cmd := exec.CommandContext(ctx, "netsh", "interface", "ip", "set", "address",
		fmt.Sprintf("name=%s", tunDev), "static", tunIP, "255.255.255.0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(strings.ToLower(msg), "requires elevation") {
			return fmt.Errorf("netsh requires Administrator privileges: run tunpilot as Administrator (%s)", msg)
		}
		return fmt.Errorf("netsh set address on %s failed: %w (%s)", tunDev, err, msg)
	}
	return nil
}

func (m *Manager) deleteTunDevice(_ context.Context, _ string) {
	// Windows TAP/TUN adapters are managed by their driver and should not be deleted here.
}

func (m *Manager) replaceRoute(ctx context.Context, cidr, gw, _ string) error {
	_, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return fmt.Errorf("invalid route CIDR %q: %w", cidr, err)
	}
	mask := net.IP(ipNet.Mask).String()
	_ = exec.CommandContext(ctx, "route", "delete", ipNet.IP.String(), "mask", mask).Run()
	out, err := exec.CommandContext(ctx, "route", "add", ipNet.IP.String(), "mask", mask, gw).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(strings.ToLower(msg), "requires elevation") {
			return fmt.Errorf("route requires Administrator privileges: run tunpilot as Administrator (%s)", msg)
		}
		return fmt.Errorf("route add %s via %s failed: %w (%s)", cidr, gw, err, msg)
	}
	return nil
}

func (m *Manager) deleteRoute(ctx context.Context, cidr string) {
	_, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return
	}
	mask := net.IP(ipNet.Mask).String()
	_ = exec.CommandContext(ctx, "route", "delete", ipNet.IP.String(), "mask", mask).Run()
}
