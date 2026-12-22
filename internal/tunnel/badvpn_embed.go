//go:build embed_badvpn

package tunnel

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed assets/badvpn-tun2socks*
var embeddedBadVPN embed.FS

func resolveTun2Socks() (string, error) {
	assetName := "assets/badvpn-tun2socks"
	outName := "badvpn-tun2socks"
	if runtime.GOOS == "windows" {
		assetName += ".exe"
		outName += ".exe"
	}

	data, err := embeddedBadVPN.ReadFile(assetName)
	if err != nil {
		return "", fmt.Errorf("embedded %s missing: %w", assetName, err)
	}

	sum := sha256.Sum256(data)
	shortHash := hex.EncodeToString(sum[:4])

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	binDir := filepath.Join(cacheDir, "tunpilot", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create cache dir %s: %w", binDir, err)
	}

	ext := ""
	base := outName
	if runtime.GOOS == "windows" {
		ext = ".exe"
		base = "badvpn-tun2socks"
	}
	target := filepath.Join(binDir, fmt.Sprintf("%s-%s%s", base, shortHash, ext))

	if info, err := os.Stat(target); err == nil && info.Size() == int64(len(data)) {
		return target, nil
	}

	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return "", fmt.Errorf("failed to extract embedded %s: %w", outName, err)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("failed to install embedded %s: %w", outName, err)
	}
	return target, nil
}
