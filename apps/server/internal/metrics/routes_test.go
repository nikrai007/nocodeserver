package metrics

import (
	"strings"
	"testing"
	"time"
)

func TestParseProxyRoutes(t *testing.T) {
	raw := `__NCS_NGINX__
# configuration file /etc/nginx/sites-enabled/api.conf:
server {
  listen 443 ssl;
  server_name api.example.com www.api.example.com;
  location / { proxy_pass http://127.0.0.1:8080; }
}
__NCS_CADDY__
# NCS_FILE=/etc/caddy/Caddyfile
admin.example.com {
  reverse_proxy localhost:3000
}`
	routes := ParseProxyRoutes(raw)
	if len(routes) != 3 {
		t.Fatalf("routes = %#v", routes)
	}
	if routes[0].Provider != "nginx" || routes[0].Port != 8080 || routes[0].TLS != "configured" {
		t.Fatalf("unexpected nginx route: %#v", routes[0])
	}
	if routes[2].Provider != "caddy" || routes[2].Port != 3000 || routes[2].TLS != "automatic" {
		t.Fatalf("unexpected caddy route: %#v", routes[2])
	}
}

func TestParseTLSCertificate(t *testing.T) {
	raw := "subject=CN = api.example.com\nissuer=C = US, O = Let's Encrypt\nnotBefore=Nov  1 00:00:00 2026 GMT\nnotAfter=Feb  1 00:00:00 2027 GMT\nserial=AB12\nsha256 Fingerprint=AA:BB"
	now := time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC)
	cert, err := ParseTLSCertificate("api.example.com", raw, now)
	if err != nil {
		t.Fatal(err)
	}
	if cert.Status != "expiring" || cert.DaysRemaining != 12 || cert.Serial != "AB12" {
		t.Fatalf("unexpected certificate: %#v", cert)
	}
}

func TestTLSProbeTargetRejectsUnsafeDomains(t *testing.T) {
	for _, domain := range []string{"*.example.com", "https://example.com", "example.com; reboot", "example.com:99999"} {
		if _, _, err := tlsProbeTarget(domain); err == nil {
			t.Fatalf("unsafe domain accepted: %q", domain)
		}
	}
	host, address, err := tlsProbeTarget("api.example.com:8443")
	if err != nil || host != "api.example.com" || address != "api.example.com:8443" {
		t.Fatalf("unexpected target: %q %q %v", host, address, err)
	}
}

func TestManagedRouteConfig(t *testing.T) {
	content, target, validate, _, err := managedRouteConfig(ManageProxyRouteInput{
		Domain: "api.example.com", Port: 8080, Provider: "caddy", TLS: "automatic",
	})
	if err != nil || !strings.Contains(content, "reverse_proxy 127.0.0.1:8080") || !strings.HasPrefix(target, "/etc/caddy/conf.d/ncs-") || !strings.Contains(validate, "caddy validate") {
		t.Fatalf("unexpected Caddy route: %q %q %q %v", content, target, validate, err)
	}
	if _, _, _, _, err := managedRouteConfig(ManageProxyRouteInput{Domain: "api.example.com", Port: 8080, Provider: "nginx", TLS: "automatic"}); err == nil {
		t.Fatal("expected unsupported automatic Nginx TLS to be rejected")
	}
	if _, _, _, _, err := managedRouteConfig(ManageProxyRouteInput{Domain: "bad;host", Port: 80, Provider: "nginx", TLS: "off"}); err == nil {
		t.Fatal("expected unsafe hostname to be rejected")
	}
}
