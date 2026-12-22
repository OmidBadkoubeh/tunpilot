//go:build !embed_badvpn

package tunnel

import (
	"fmt"
	"os/exec"
)

func resolveTun2Socks() (string, error) {
	path, err := exec.LookPath("badvpn-tun2socks")
	if err != nil {
		return "", fmt.Errorf("required binary %q not found in PATH", "badvpn-tun2socks")
	}
	return path, nil
}
