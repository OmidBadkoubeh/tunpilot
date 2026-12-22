package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// Profile represents a single SSH + badvpn-tun2socks tunnel configuration.
type Profile struct {
	Name                string `json:"name"`
	SSHHost             string `json:"ssh_host"`
	SSHPort             int    `json:"ssh_port"`
	SSHUser             string `json:"ssh_user"`
	IdentityFile        string `json:"identity_file,omitempty"`
	SOCKSPort           int    `json:"socks_port"`
	UDPGWPort           int    `json:"udpgw_port"`
	UDPGWTransparentDNS bool   `json:"udpgw_transparent_dns"`
	TunDev              string `json:"tun_dev"`
	TunIP               string `json:"tun_ip"`
	TunGW               string `json:"tun_gw"`
}

// Validate checks that a Profile has valid required fields.
func (p Profile) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("profile name is required")
	}
	if strings.TrimSpace(p.SSHHost) == "" {
		return errors.New("SSH host is required")
	}
	if p.SSHPort < 1 || p.SSHPort > 65535 {
		return fmt.Errorf("SSH port must be between 1 and 65535 (got %d)", p.SSHPort)
	}
	if strings.TrimSpace(p.SSHUser) == "" {
		return errors.New("SSH user is required")
	}
	if p.SOCKSPort < 1 || p.SOCKSPort > 65535 {
		return fmt.Errorf("SOCKS port must be between 1 and 65535 (got %d)", p.SOCKSPort)
	}
	if p.UDPGWPort < 0 || p.UDPGWPort > 65535 {
		return fmt.Errorf("UDPGW port must be between 0 and 65535 (got %d)", p.UDPGWPort)
	}
	if strings.TrimSpace(p.TunDev) == "" {
		return errors.New("TUN device name is required")
	}
	if net.ParseIP(p.TunIP) == nil {
		return fmt.Errorf("invalid TUN IP: %q", p.TunIP)
	}
	if net.ParseIP(p.TunGW) == nil {
		return fmt.Errorf("invalid TUN gateway: %q", p.TunGW)
	}
	return nil
}

// Config holds saved profiles and application preferences.
type Config struct {
	Profiles []Profile `json:"profiles"`
}

func (c *Config) AddProfile(p Profile) error {
	if err := p.Validate(); err != nil {
		return err
	}
	c.Profiles = append(c.Profiles, p)
	return nil
}

func (c *Config) UpdateProfile(index int, p Profile) error {
	if index < 0 || index >= len(c.Profiles) {
		return fmt.Errorf("profile index %d out of range", index)
	}
	if err := p.Validate(); err != nil {
		return err
	}
	c.Profiles[index] = p
	return nil
}

func (c *Config) DeleteProfile(index int) error {
	if index < 0 || index >= len(c.Profiles) {
		return fmt.Errorf("profile index %d out of range", index)
	}
	c.Profiles = append(c.Profiles[:index], c.Profiles[index+1:]...)
	return nil
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tunpilot", "config.json"), nil
}

func Default() *Config {
	return &Config{
		Profiles: []Profile{
			{
				Name:                "Example VPN",
				SSHHost:             "vpn.example.com",
				SSHPort:             22,
				SSHUser:             "your-user",
				SOCKSPort:           1080,
				UDPGWPort:           7300,
				UDPGWTransparentDNS: true,
				TunDev:              "tunpilot0",
				TunIP:               "10.0.0.1",
				TunGW:               "10.0.0.2",
			},
		},
	}
}

func Load() (*Config, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func Save(cfg *Config) error {
	path, err := DefaultPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
