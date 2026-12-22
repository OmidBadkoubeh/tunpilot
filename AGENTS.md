# AGENTS.md — tunpilot

## Project Overview
`tunpilot` is a lightweight Go TUI application (using Bubble Tea + Lip Gloss) that automates SSH-Direct + `badvpn-tun2socks` VPN connections on Linux (Arch Linux / Omarchy).

It replaces manual shell scripts with:
- Saved connection profiles (add/edit/delete)
- One-key connect/disconnect
- Live status and log streaming
- Automatic `tunpilot0` creation, routing setup, and cleanup on exit/signal

## Target Environment
- OS: Arch Linux (Omarchy)
- Dependencies: `ssh` (OpenSSH), `ip` (iproute2), `ss`, `badvpn-tun2socks` (from AUR `badvpn-git`)
- Toolchain: Go 1.23+ (install with `sudo pacman -S go` if not yet installed)

## Architecture
- `main.go` — Entry point, loads config, starts Bubble Tea program
- `internal/config/config.go` — JSON profile storage at `~/.config/tunpilot/config.json` (defaults include an example profile)
- `internal/tunnel/tunnel.go` — Manages SSH tunnel (`-D` SOCKS5 + `-L` UDPGW forward), `tunpilot0` device, routes (`0.0.0.0/1`, `128.0.0.0/1`, SSH server `/32` bypass), and `badvpn-tun2socks` process lifecycle
- `internal/tui/model.go` — Bubble Tea TUI model, key handling, and Lip Gloss styling

## Key Domain Notes
- `xjasonlyu/tun2socks` does **not** support `badvpn-udpgw` (`7300`) or `--udpgw-transparent-dns`. Always use `badvpn-tun2socks` for SSH-Direct + UDPGW setups.
- SSH must forward both:
  - Dynamic SOCKS5: `-D 127.0.0.1:<socks_port>`
  - Local UDPGW port forward: `-L 127.0.0.1:<udpgw_port>:127.0.0.1:<udpgw_port>`
- Always exclude the resolved SSH server IP (`/32`) via the original default gateway before adding `0.0.0.0/1` and `128.0.0.0/1` routes, and always clean up routes + `tunpilot0` on disconnect or signal.

## Next Steps
1. Install Go (`sudo pacman -S go`) and run `go mod tidy`.
2. Implement `internal/tunnel/tunnel.go` (`Connect` / `Disconnect` / log channel / clean route teardown).
3. Wire `tunnel.Manager` into `internal/tui/model.go` with live log view and status badge.
4. Add profile add/edit/delete forms in the TUI.
5. Add SSH password prompt / `SSH_ASKPASS` or key-based auth handling.
