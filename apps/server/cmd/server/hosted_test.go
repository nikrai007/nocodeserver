package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func hostedTestConfig(t *testing.T) {
	t.Helper()
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(knownHosts, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NCS_SSH_KNOWN_HOSTS", knownHosts)
	for name, value := range map[string]string{
		"NCS_SSH_ALLOW_CIDRS": "203.0.113.0/24", "NCS_SSH_DENY_CIDRS": "10.0.0.0/8", "NCS_SSH_ALLOWED_PORTS": "22",
		"NCS_PUBLIC_ORIGIN": "https://ncs.example", "NCS_OIDC_ISSUER": "https://identity.example/auth", "NCS_OIDC_CLIENT_ID": "ncs",
		"NCS_OIDC_REDIRECT_URI": "", "NCS_SESSION_ABSOLUTE_SECONDS": "3600", "NCS_SESSION_IDLE_SECONDS": "", "NCS_HOSTED_MAX_OWNERS": "32",
	} {
		t.Setenv(name, value)
	}
}

func TestResolveHostedConfig(t *testing.T) {
	hostedTestConfig(t)
	cfg, err := resolveHostedConfig()
	if err != nil || cfg.absolute != time.Hour || cfg.idle != 600*time.Second || cfg.capacity != 32 || cfg.callback != "https://ncs.example/api/auth/callback" {
		t.Fatalf("config: %+v %v", cfg, err)
	}
	for _, test := range []struct{ name, value string }{
		{"NCS_SSH_ALLOW_CIDRS", ""}, {"NCS_SSH_DENY_CIDRS", ""}, {"NCS_SSH_ALLOWED_PORTS", ""},
		{"NCS_SSH_KNOWN_HOSTS", ""}, {"NCS_SSH_KNOWN_HOSTS", "/missing/ncs-known-hosts"},
		{"NCS_PUBLIC_ORIGIN", "http://ncs.example"}, {"NCS_PUBLIC_ORIGIN", "https://ncs.example/"}, {"NCS_PUBLIC_ORIGIN", "https://ncs.example:"}, {"NCS_PUBLIC_ORIGIN", "https://ncs.example:99999"},
		{"NCS_PUBLIC_ORIGIN", "https://user@ncs.example"}, {"NCS_OIDC_ISSUER", "https://identity.example?x=1"}, {"NCS_OIDC_ISSUER", "http://identity.example"}, {"NCS_OIDC_CLIENT_ID", " "},
		{"NCS_OIDC_REDIRECT_URI", "https://other.example/api/auth/callback"}, {"NCS_OIDC_REDIRECT_URI", "https://ncs.example/api/auth/callback/"},
		{"NCS_SESSION_ABSOLUTE_SECONDS", ""}, {"NCS_SESSION_ABSOLUTE_SECONDS", "0"}, {"NCS_SESSION_ABSOLUTE_SECONDS", "-1"}, {"NCS_SESSION_ABSOLUTE_SECONDS", "9223372036854775807"}, {"NCS_SESSION_ABSOLUTE_SECONDS", "1.5"},
		{"NCS_SESSION_IDLE_SECONDS", "0"}, {"NCS_SESSION_IDLE_SECONDS", "bad"}, {"NCS_HOSTED_MAX_OWNERS", ""}, {"NCS_HOSTED_MAX_OWNERS", "0"}, {"NCS_HOSTED_MAX_OWNERS", "4097"},
	} {
		t.Run(test.name+"="+test.value, func(t *testing.T) {
			t.Setenv(test.name, test.value)
			if _, err := resolveHostedConfig(); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	t.Setenv("NCS_SESSION_IDLE_SECONDS", "120")
	t.Setenv("NCS_OIDC_REDIRECT_URI", "https://ncs.example/api/auth/callback")
	t.Setenv("NCS_HOSTED_MAX_OWNERS", "4096")
	cfg, err = resolveHostedConfig()
	if err != nil || cfg.idle != 120*time.Second || cfg.capacity != 4096 {
		t.Fatalf("explicit config: %+v %v", cfg, err)
	}
}

func TestSetupHostedRejectsMissingDependenciesBeforeDiscovery(t *testing.T) {
	hostedTestConfig(t)
	if handler, closeHosted, err := setupHosted(context.Background(), nil, "", nil); err == nil || handler != nil || closeHosted != nil {
		t.Fatal("missing dependencies accepted")
	}
}
