package api

import (
	"strings"
	"testing"
)

func TestValidateDeploymentMode(t *testing.T) {
	tests := []struct {
		name, mode, auth, token, host, allow, want string
	}{
		{name: "legacy unset"},
		{name: "legacy nonloopback", host: "0.0.0.0", allow: "1"},
		{name: "blank legacy", mode: "  ", auth: " "},
		{name: "auth without mode", auth: "oidc", want: "requires explicit NCS_MODE"},
		{name: "local token activates desktop", mode: "local", token: "test-token"},
		{name: "local explicit auth", mode: "local", auth: "local", token: "test-token"},
		{name: "normalized", mode: " LOCAL ", auth: " Local ", token: "test-token", host: " localhost "},
		{name: "ipv4 loopback range", mode: "local", token: "test-token", host: "127.0.0.2"},
		{name: "ipv6 loopback", mode: "local", token: "test-token", host: "::1"},
		{name: "missing token", mode: "local", want: "requires NOCODE_LOCAL_AUTH_TOKEN"},
		{name: "blank token", mode: "local", token: " \t ", want: "requires NOCODE_LOCAL_AUTH_TOKEN"},
		{name: "nonloopback host", mode: "local", token: "test-token", host: "0.0.0.0", want: "requires a loopback"},
		{name: "hostname is not loopback", mode: "local", token: "test-token", host: "localhost.example.com", want: "requires a loopback"},
		{name: "nonloopback override", mode: "local", token: "test-token", allow: "1", want: "forbids NOCODE_ALLOW_NON_LOOPBACK"},
		{name: "truthy override", mode: "local", token: "test-token", allow: " YES ", want: "forbids NOCODE_ALLOW_NON_LOOPBACK"},
		{name: "disabled override", mode: "local", token: "test-token", allow: "0"},
		{name: "contradictory local auth", mode: "local", auth: "oidc", token: "test-token", want: "requires NCS_AUTH_MODE=local"},
		{name: "unknown local auth", mode: "local", auth: "none", token: "test-token", want: "requires NCS_AUTH_MODE=local"},
		{name: "hosted explicit", mode: "hosted"},
		{name: "hosted oidc", mode: "hosted", auth: "oidc"},
		{name: "token cannot enable hosted", mode: "hosted", auth: "oidc", token: "test-token", want: "forbids desktop"},
		{name: "contradictory hosted auth", mode: "hosted", auth: "local", want: "requires NCS_AUTH_MODE=oidc"},
		{name: "unknown hosted auth", mode: "hosted", auth: "none", want: "requires NCS_AUTH_MODE=oidc"},
		{name: "unknown mode", mode: "production", want: "unsupported NCS_MODE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("NCS_MODE", tt.mode)
			t.Setenv("NCS_AUTH_MODE", tt.auth)
			t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", tt.token)
			t.Setenv("NOCODE_LISTEN_HOST", tt.host)
			t.Setenv("NOCODE_ALLOW_NON_LOOPBACK", tt.allow)
			t.Setenv("NOCODE_DESKTOP", "0")
			t.Setenv("NOCODE_WEB_UI_URL", "")
			t.Setenv("NOCODE_AI_TRUSTED_PROXY", "")
			err := ValidateDeploymentMode()
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				if strings.EqualFold(strings.TrimSpace(tt.mode), "local") && !DesktopMode() {
					t.Fatal("accepted local configuration must activate desktop policy")
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v; want error containing %q", err, tt.want)
			}
		})
	}
}

func TestHostedModeRejectsLegacyAuthentication(t *testing.T) {
	for _, name := range []string{"NOCODE_DESKTOP", "NOCODE_LOCAL_AUTH_TOKEN", "NOCODE_WEB_UI_URL", "NOCODE_AI_TRUSTED_PROXY"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("NCS_MODE", "hosted")
			t.Setenv("NCS_AUTH_MODE", "oidc")
			for _, key := range []string{"NOCODE_DESKTOP", "NOCODE_LOCAL_AUTH_TOKEN", "NOCODE_WEB_UI_URL", "NOCODE_AI_TRUSTED_PROXY"} {
				t.Setenv(key, "")
			}
			t.Setenv(name, "1")
			if err := ValidateDeploymentMode(); err == nil {
				t.Fatal("mixed authentication accepted")
			}
		})
	}
}
