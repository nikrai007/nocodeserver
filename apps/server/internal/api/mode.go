package api

import (
	"fmt"
	"os"
	"strings"
)

// ValidateDeploymentMode rejects unsupported explicit deployment promises.
// Call before opening storage or serving requests.
func ValidateDeploymentMode() error {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("NCS_MODE")))
	auth := strings.ToLower(strings.TrimSpace(os.Getenv("NCS_AUTH_MODE")))
	switch mode {
	case "":
		if auth != "" {
			return fmt.Errorf("NCS_AUTH_MODE requires explicit NCS_MODE=local or hosted")
		}
		return nil
	case "local":
		if auth != "" && auth != "local" {
			return fmt.Errorf("NCS_MODE=local requires NCS_AUTH_MODE=local or unset")
		}
		if localAuthToken() == "" {
			return fmt.Errorf("NCS_MODE=local requires NOCODE_LOCAL_AUTH_TOKEN")
		}
		if allowNonLoopback() {
			return fmt.Errorf("NCS_MODE=local forbids NOCODE_ALLOW_NON_LOOPBACK")
		}
		if host := strings.TrimSpace(os.Getenv("NOCODE_LISTEN_HOST")); host != "" && !isLoopbackHost(host) {
			return fmt.Errorf("NCS_MODE=local requires a loopback NOCODE_LISTEN_HOST or unset")
		}
		return nil
	case "hosted":
		if auth != "" && auth != "oidc" {
			return fmt.Errorf("NCS_MODE=hosted requires NCS_AUTH_MODE=oidc or unset")
		}
		if DesktopMode() || strings.TrimSpace(os.Getenv("NOCODE_WEB_UI_URL")) != "" || truthy(os.Getenv("NOCODE_AI_TRUSTED_PROXY")) {
			return fmt.Errorf("NCS_MODE=hosted forbids desktop, Basic gateway and trusted-proxy authentication")
		}
		return nil
	default:
		return fmt.Errorf("unsupported NCS_MODE (want local or hosted)")
	}
}
