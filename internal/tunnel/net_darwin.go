//go:build darwin

package tunnel

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func requiredBinaries() []string {
	// macOS ships with built-in route and ifconfig.
	// badvpn-tun2socks is resolved separately via resolveTun2Socks (embedded or PATH).
	return []string{"ssh"}
}

func getDefaultRoute(ctx context.Context) (gw, dev string, err error) {
	out, err := exec.CommandContext(ctx, "route", "-n", "get", "default").Output()
	if err != nil {
		return "", "", fmt.Errorf("failed to read default route: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "gateway:") {
			gw = strings.TrimSpace(strings.TrimPrefix(line, "gateway:"))
		} else if strings.HasPrefix(line, "interface:") {
			dev = strings.TrimSpace(strings.TrimPrefix(line, "interface:"))
		}
	}
	if gw == "" || dev == "" {
		return "", "", fmt.Errorf("could not parse default gateway from route -n get default")
	}
	return gw, dev, nil
}

func setupTunDevice(ctx context.Context, tunDev, tunIP string) error {
	out, err := exec.CommandContext(ctx, "ifconfig", tunDev, tunIP, tunIP, "netmask", "255.255.255.0", "up").CombinedOutput()
	if err != nil {
		return fmt.Errorf("ifconfig %s failed: %w (%s)", tunDev, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func deleteTunDevice(_ context.Context, _ string) {
	// macOS utun devices are automatically removed when the owning process exits.
}

func replaceRoute(ctx context.Context, cidr, gw, _ string) error {
	_ = exec.CommandContext(ctx, "route", "-n", "delete", "-net", cidr).Run()
	out, err := exec.CommandContext(ctx, "route", "-n", "add", "-net", cidr, gw).CombinedOutput()
	if err != nil {
		return fmt.Errorf("route add %s via %s failed: %w (%s)", cidr, gw, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func deleteRoute(ctx context.Context, cidr string) {
	_ = exec.CommandContext(ctx, "route", "-n", "delete", "-net", cidr).Run()
}
