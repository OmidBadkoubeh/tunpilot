<p align="center">
  <img src="assets/icon.svg" alt="TunPilot icon" width="96" height="96" />
</p>

# 👨‍✈️ TunPilot

A lightweight Go TUI for managing SSH-Direct + `badvpn-tun2socks` full-network VPN tunnels across Linux, macOS, and Windows.

## Features
- Saved connection profiles at `~/.config/tunpilot/config.json` (add, edit, delete inside the TUI)
- One-key connect/disconnect with live status badge and uptime
- Automatic `tunpilot0` creation, SSH server `/32` bypass route, and `0.0.0.0/1` + `128.0.0.0/1` split default routes
- Live streaming log view for `ssh` and `badvpn-tun2socks`
- Automatic route and interface cleanup on disconnect, quit, or `SIGINT`/`SIGTERM`

## Install

### Using [mise](https://mise.jdx.dev)
```bash
mise use -g github:OmidBadkoubeh/tunpilot@latest
```

Or add it to your `mise.toml`:
```toml
[tools]
"github:OmidBadkoubeh/tunpilot" = "latest"
```

> **Note:** `mise`'s default `minimum_release_age` (`24h`) may hide a brand-new release when resolving `@latest`. Pin a specific version (e.g. `github:OmidBadkoubeh/tunpilot@0.1.7`) or run with `MISE_MINIMUM_RELEASE_AGE=0` to install it immediately.

### Supported Platforms
Prebuilt release binaries are published on [GitHub Releases](https://github.com/OmidBadkoubeh/tunpilot/releases) for:

| OS | Architecture | Asset | `badvpn-tun2socks` |
|---|---|---|---|
| Linux | `amd64`, `arm64` | `tunpilot-linux-<arch>` | Embedded |
| Windows | `amd64` | `tunpilot-windows-amd64.exe` | Embedded |
| macOS | `arm64`, `amd64` | `tunpilot-darwin-<arch>` | Requires `badvpn-tun2socks` on `PATH` |

Because `tunpilot` is written in pure Go (`CGO_ENABLED=0`), you can also install or compile it on other OSes/architectures from source:
```bash
go install github.com/OmidBadkoubeh/tunpilot@latest
```

### Download Directly
Grab the binary for your OS/architecture from [GitHub Releases](https://github.com/OmidBadkoubeh/tunpilot/releases), verify it against `SHA256SUMS.txt` if desired, and make it executable (on Linux/macOS):
```bash
chmod +x tunpilot-*
./tunpilot-*
```

### Prerequisites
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
