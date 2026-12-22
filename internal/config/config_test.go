package config

import (
	"testing"
)

func TestDefaultProfileIsValid(t *testing.T) {
	cfg := Default()
	if len(cfg.Profiles) == 0 {
		t.Fatal("expected at least one default profile")
	}
	if err := cfg.Profiles[0].Validate(); err != nil {
		t.Fatalf("default profile failed validation: %v", err)
	}
}

func TestProfileValidateErrors(t *testing.T) {
	valid := Default().Profiles[0]
	cases := []struct {
		name   string
		mutate func(*Profile)
	}{
		{"empty name", func(p *Profile) { p.Name = "" }},
		{"empty host", func(p *Profile) { p.SSHHost = "  " }},
		{"invalid ssh port", func(p *Profile) { p.SSHPort = 70000 }},
		{"empty user", func(p *Profile) { p.SSHUser = "" }},
		{"invalid socks port", func(p *Profile) { p.SOCKSPort = 0 }},
		{"invalid udpgw port", func(p *Profile) { p.UDPGWPort = -1 }},
		{"empty tun dev", func(p *Profile) { p.TunDev = "" }},
		{"invalid tun ip", func(p *Profile) { p.TunIP = "not-an-ip" }},
		{"invalid tun gw", func(p *Profile) { p.TunGW = "999.0.0.1" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := valid
			tc.mutate(&p)
			if err := p.Validate(); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestConfigCRUD(t *testing.T) {
	cfg := &Config{}
	p := Default().Profiles[0]

	if err := cfg.AddProfile(p); err != nil {
		t.Fatalf("AddProfile failed: %v", err)
	}
	if len(cfg.Profiles) != 1 {
		t.Fatalf("expected 1 profile, got %d", len(cfg.Profiles))
	}

	p.Name = "Updated"
	if err := cfg.UpdateProfile(0, p); err != nil {
		t.Fatalf("UpdateProfile failed: %v", err)
	}
	if cfg.Profiles[0].Name != "Updated" {
		t.Fatalf("expected name Updated, got %s", cfg.Profiles[0].Name)
	}

	if err := cfg.DeleteProfile(0); err != nil {
		t.Fatalf("DeleteProfile failed: %v", err)
	}
	if len(cfg.Profiles) != 0 {
		t.Fatalf("expected 0 profiles, got %d", len(cfg.Profiles))
	}
}
