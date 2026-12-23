# AGENTS.md — tunpilot

## Project Overview
`tunpilot` is a lightweight Go TUI application (using Bubble Tea + Lip Gloss) that automates SSH-Direct + `badvpn-tun2socks` full-network VPN connections across Linux, macOS, and Windows.

It replaces manual shell scripts with:
- Saved connection profiles at `~/.config/tunpilot/config.json` (add/edit/delete inside the TUI)
- One-key connect/disconnect with live status badge, uptime, and log streaming
- Automatic `tunpilot0` creation, SSH server `/32` bypass route, and `0.0.0.0/1` + `128.0.0.0/1` split default routes
- Graceful route, interface, and process cleanup on disconnect, quit, or `SIGINT`/`SIGTERM`
- Optional embedded `badvpn-tun2socks` binary via the `embed_badvpn` build tag (Linux & Windows release builds)

## Target Environment
- Primary OS: Arch Linux (Omarchy); also builds for Linux (`amd64`/`arm64`), macOS (`arm64`/`amd64`), and Windows (`amd64`)
- Runtime dependencies:
  - `ssh` (OpenSSH)
  - `badvpn-tun2socks` (embedded in Linux/Windows release builds; required on `PATH` for macOS or non-embedded builds)
  - Linux uses native netlink networking (no `ip` binary required at runtime)
- Toolchain: Go 1.23+ (`CGO_ENABLED=0`)

## Architecture
- `main.go` — Entry point, config loading, signal-safe cleanup, and Bubble Tea program startup
- `internal/config/config.go` — JSON profile storage at `~/.config/tunpilot/config.json`, validation, and CRUD (`config_test.go`)
- `internal/tunnel/` — Cross-platform tunnel lifecycle (`tunnel_test.go`):
  - `tunnel.go` — Manages SSH tunnel (`-D` SOCKS5 + `-L` UDPGW forward), `tunpilot0`, split routes, `/32` server bypass, log streaming, and unexpected-exit handling
  - `net_linux.go`, `net_darwin.go`, `net_windows.go` — OS-native interface and route management
  - `proc_unix.go`, `proc_windows.go` — OS-specific process lifecycle management
  - `badvpn_default.go`, `badvpn_embed.go` — `badvpn-tun2socks` resolution (`PATH` lookup vs. `-tags embed_badvpn` extraction to user cache dir)
- `internal/tui/model.go` — Bubble Tea TUI model, profile add/edit/delete forms, live log panel, key handling, and Lip Gloss styling
- `.github/workflows/release.yml` — Automated tests, multi-platform builds, checksums, and GitHub Releases on pushes to `main`
- `assets/icon.svg` — Project icon displayed in `README.md`
- `CONTRIBUTING.md` — Contributor setup, layout, and PR guidelines

## Key Domain & CI Notes
- `xjasonlyu/tun2socks` does **not** support `badvpn-udpgw` (`7300`) or `--udpgw-transparent-dns`. Always use `badvpn-tun2socks` for SSH-Direct + UDPGW setups.
- SSH must forward both:
  - Dynamic SOCKS5: `-D 127.0.0.1:<socks_port>`
  - Local UDPGW port forward: `-L 127.0.0.1:<udpgw_port>:127.0.0.1:<udpgw_port>`
- Always exclude the resolved SSH server IP (`/32`) via the original default gateway before adding `0.0.0.0/1` and `128.0.0.0/1` routes, and always clean up routes + `tunpilot0` on disconnect or signal.
- **CI / macOS notes:**
  - `macos-13` GitHub Actions runner was retired on December 4, 2025; do not re-introduce it.
  - Upstream `ambrop72/badvpn` does not build cleanly on macOS (`BUnixSignal.h`, `BReactor_badvpn.h`, `IPV6_PKTINFO`). CI therefore builds macOS (`darwin/arm64`, `darwin/amd64`) by cross-compiling on `ubuntu-latest` **without** `-tags embed_badvpn`, while Linux and Windows build and embed `badvpn-tun2socks` natively (passing `-DCMAKE_POLICY_VERSION_MINIMUM=3.5` for CMake 4+).
  - Every push to `main` publishes a new `v0.1.<run_number>` GitHub Release with `SHA256SUMS.txt`.
- **Distribution:** Users can install via `mise use -g github:OmidBadkoubeh/tunpilot@latest` (or pin a version to bypass `mise`'s 24h `minimum_release_age`), direct GitHub Release downloads, or `go install github.com/OmidBadkoubeh/tunpilot@latest`.

## Next Steps
1. Add SSH password prompt / `SSH_ASKPASS` handling (alongside existing `IdentityFile` / key-based auth).
2. Decide on a macOS `tun2socks` embedding strategy (e.g., patched `badvpn` fork vs. macOS-native alternative such as `tun2proxy`).
3. Consider gating automated GitHub Releases on version tags (`v*`) instead of every push to `main` if release cadence gets noisy.
