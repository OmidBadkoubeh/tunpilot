//go:build linux

package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/vishvananda/netlink"
)

func requiredBinaries() []string {
	// On Linux, netlink handles routing and TUN directly when running as root.
	// badvpn-tun2socks is resolved separately via resolveTun2Socks (embedded or PATH).
	return []string{"ssh"}
}

func getDefaultRoute(ctx context.Context) (gw, dev string, err error) {
	routes, err := netlink.RouteList(nil, netlink.FAMILY_V4)
	if err == nil {
		for _, r := range routes {
			if r.Dst == nil && r.Gw != nil {
				link, lerr := netlink.LinkByIndex(r.LinkIndex)
				if lerr == nil {
					return r.Gw.String(), link.Attrs().Name, nil
				}
			}
		}
	}
	// Fallback to ip command if netlink fails.
	out, cmdErr := exec.CommandContext(ctx, "ip", "route", "show", "default").Output()
	if cmdErr != nil {
		return "", "", fmt.Errorf("failed to detect default route: %w", err)
	}
	return ParseDefaultRoute(string(out))
}

func (m *Manager) setupTunDevice(ctx context.Context, tunDev, tunIP string) error {
	if os.Geteuid() == 0 {
		// Remove stale device if present.
		if old, err := netlink.LinkByName(tunDev); err == nil {
			_ = netlink.LinkDel(old)
		}
		tuntap := &netlink.Tuntap{
			LinkAttrs: netlink.LinkAttrs{Name: tunDev},
			Mode:      netlink.TUNTAP_MODE_TUN,
		}
		if err := netlink.LinkAdd(tuntap); err != nil {
			return fmt.Errorf("netlink add tun %s: %w", tunDev, err)
		}
		link, err := netlink.LinkByName(tunDev)
		if err != nil {
			return fmt.Errorf("netlink lookup %s: %w", tunDev, err)
		}
		addr, err := netlink.ParseAddr(tunIP + "/24")
		if err != nil {
			return fmt.Errorf("invalid tun addr %s/24: %w", tunIP, err)
		}
		if err := netlink.AddrAdd(link, addr); err != nil {
			return fmt.Errorf("netlink addr add %s/24: %w", tunIP, err)
		}
		if err := netlink.LinkSetUp(link); err != nil {
			return fmt.Errorf("netlink link up %s: %w", tunDev, err)
		}
		return nil
	}

	// Non-root fallback using sudo + ip (prompts for sudo password if needed).
	if err := m.runSudoIP(ctx, "link", "delete", tunDev); errors.Is(err, ErrPasswordCancelled) {
		return err
	}
	if err := m.runSudoIP(ctx, "tuntap", "add", "dev", tunDev, "mode", "tun", "user", strconv.Itoa(os.Getuid())); err != nil {
		return err
	}
	if err := m.runSudoIP(ctx, "addr", "add", tunIP+"/24", "dev", tunDev); err != nil {
		return err
	}
	return m.runSudoIP(ctx, "link", "set", "dev", tunDev, "up")
}

func (m *Manager) deleteTunDevice(ctx context.Context, tunDev string) {
	if tunDev == "" {
		return
	}
	if os.Geteuid() == 0 {
		if link, err := netlink.LinkByName(tunDev); err == nil {
			_ = netlink.LinkDel(link)
		}
		return
	}
	_ = m.runSudoIP(ctx, "link", "delete", tunDev)
}

func (m *Manager) replaceRoute(ctx context.Context, cidr, gw, dev string) error {
	if os.Geteuid() == 0 {
		_, dst, err := net.ParseCIDR(cidr)
		if err != nil {
			return fmt.Errorf("invalid route CIDR %q: %w", cidr, err)
		}
		gwIP := net.ParseIP(gw)
		if gwIP == nil {
			return fmt.Errorf("invalid gateway IP %q", gw)
		}
		link, err := netlink.LinkByName(dev)
		if err != nil {
			return fmt.Errorf("netlink lookup dev %s: %w", dev, err)
		}
		route := &netlink.Route{
			LinkIndex: link.Attrs().Index,
			Dst:       dst,
			Gw:        gwIP,
		}
		if err := netlink.RouteReplace(route); err != nil {
			return fmt.Errorf("netlink route replace %s via %s dev %s: %w", cidr, gw, dev, err)
		}
		return nil
	}
	return m.runSudoIP(ctx, "route", "replace", cidr, "via", gw, "dev", dev)
}

func (m *Manager) deleteRoute(ctx context.Context, cidr string) {
	if os.Geteuid() == 0 {
		_, dst, err := net.ParseCIDR(cidr)
		if err != nil {
			return
		}
		_ = netlink.RouteDel(&netlink.Route{Dst: dst})
		return
	}
	_ = m.runSudoIP(ctx, "route", "del", cidr)
}

func (m *Manager) runSudoIP(ctx context.Context, args ...string) error {
	out, err := m.runPrivileged(ctx, "ip", args...)
	if err != nil {
		if errors.Is(err, ErrPasswordCancelled) {
			return err
		}
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("ip %s failed: %w (%s)", strings.Join(args, " "), err, msg)
		}
		return fmt.Errorf("ip %s failed: %w", strings.Join(args, " "), err)
	}
	return nil
}
