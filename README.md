# tunpilot

A lightweight Go TUI for managing SSH-Direct + `badvpn-tun2socks` full-network VPN tunnels on Linux.

## Features
- Saved connection profiles at `~/.config/tunpilot/config.json` (add, edit, delete inside the TUI)
- One-key connect/disconnect with live status badge and uptime
- Automatic `tunpilot0` creation, SSH server `/32` bypass route, and `0.0.0.0/1` + `128.0.0.0/1` split default routes
- Live streaming log view for `ssh` and `badvpn-tun2socks`
- Automatic route and interface cleanup on disconnect, quit, or `SIGINT`/`SIGTERM`

## Prerequisites
- `go` (`sudo pacman -S go`)
- `badvpn-tun2socks` (`yay -S badvpn-git`)
- OpenSSH (`ssh`) and `iproute2` (`ip`)

## Build & Run
```bash
go build -o tunpilot .
./tunpilot
```

Creating `tunpilot0` and updating routes requires privileges. Either run with `sudo ./tunpilot` or configure passwordless `sudo` for `/usr/bin/ip`.

## Keybindings
| Key | Action |
|---|---|
| `↑` / `↓` or `k` / `j` | Move selection |
| `enter` | Connect / Disconnect selected profile |
| `a` | Add a new profile |
| `e` | Edit selected profile |
| `d` | Delete selected profile |
| `c` | Clear log panel |
| `q` / `ctrl+c` | Disconnect (if active) and quit |

### Form Keybindings
- `tab` / `shift+tab` / `↑` / `↓`: Move between fields
- `ctrl+u`: Clear current field
- `enter`: Save profile
- `esc`: Cancel

## Development
```bash
go vet ./...
go test -v ./...
```

## License
MIT
