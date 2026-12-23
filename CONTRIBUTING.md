# Contributing to TunPilot

Thanks for your interest in contributing to TunPilot!

## Prerequisites
- **Go 1.23+**
- **OpenSSH (`ssh`)**
- **`badvpn-tun2socks`** (for manual end-to-end testing; Linux and Windows release builds embed it automatically with `-tags embed_badvpn`)
- **Platform notes:**
  - **Linux:** `iproute2` (not required at runtime thanks to native netlink networking, useful for debugging routes)
  - **macOS:** `badvpn-tun2socks` must be installed separately on `PATH` (upstream `ambrop72/badvpn` does not build cleanly on macOS)
  - **Windows:** Wintun driver is required when running a TUN tunnel

## Local Development

Clone the repository and run the checks:

```bash
git clone https://github.com/OmidBadkoubeh/tunpilot.git
cd tunpilot
go vet ./...
go test -v ./...
go build -o tunpilot .
```

To verify cross-platform compilation:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build .
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build .
```

## Project Layout
- `main.go` — Entry point, config loading, signal-safe cleanup, and Bubble Tea startup
- `internal/config/` — JSON profile storage (`~/.config/tunpilot/config.json`) and validation
- `internal/tunnel/` — Tunnel lifecycle management:
  - `tunnel.go` — SSH (`-D` SOCKS5 + `-L` UDPGW), `tunpilot0`, split routes (`0.0.0.0/1`, `128.0.0.0/1`), `/32` server bypass, log streaming
  - `net_linux.go`, `net_darwin.go`, `net_windows.go` — OS-specific interface and route operations
  - `proc_unix.go`, `proc_windows.go` — OS-specific process management
  - `badvpn_default.go`, `badvpn_embed.go` — `badvpn-tun2socks` lookup (`PATH` vs. `-tags embed_badvpn`)
- `internal/tui/` — Bubble Tea model, keybindings, forms, and Lip Gloss styles
- `.github/workflows/release.yml` — Automated tests, builds, and GitHub Releases on `main`

## Key Domain Notes
- **`badvpn-tun2socks` is required** for SSH-Direct + `badvpn-udpgw` (`--udpgw-transparent-dns`); `xjasonlyu/tun2socks` does not support `badvpn-udpgw`.
- SSH must forward both `-D 127.0.0.1:<socks_port>` and `-L 127.0.0.1:<udpgw_port>:127.0.0.1:<udpgw_port>`.
- Always install the SSH server `/32` bypass route via the original default gateway before adding `0.0.0.0/1` and `128.0.0.0/1` split routes, and always clean up routes and `tunpilot0` on disconnect or exit signals.

## Commit & Pull Request Guidelines
- Use **Conventional Commits** (`feat:`, `fix:`, `refactor:`, `ci:`, `docs:`, `test:`).
- Keep changes focused and small; avoid unrelated refactors in the same PR.
- Add or update unit tests in `*_test.go` for behavior changes.
- Make sure `go vet ./...` and `go test -v ./...` pass before opening a pull request.
- When changing `.github/workflows/release.yml`, note that pushes to `main` automatically publish a new GitHub Release.
