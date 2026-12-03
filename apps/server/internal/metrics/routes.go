package metrics

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const proxyRoutesScript = `sh -c 'printf "__NCS_NGINX__\n"; if command -v nginx >/dev/null 2>&1; then nginx -T 2>/dev/null | head -c 262144; fi; printf "\n__NCS_CADDY__\n"; for f in /etc/caddy/Caddyfile "$HOME/.config/caddy/Caddyfile"; do if [ -r "$f" ]; then printf "# NCS_FILE=%s\n" "$f"; head -c 131072 "$f"; for g in /etc/caddy/conf.d/*.caddy; do [ -r "$g" ] || continue; printf "\n# NCS_FILE=%s\n" "$g"; head -c 65536 "$g"; done; break; fi; done'`

type ProxyRoute struct {
	Domain     string `json:"domain"`
	Upstream   string `json:"upstream"`
	Port       int    `json:"port"`
	Provider   string `json:"provider"`
	TLS        string `json:"tls"`
	ConfigPath string `json:"configPath"`
}

type TLSCertificate struct {
	Domain        string    `json:"domain"`
	Subject       string    `json:"subject"`
	Issuer        string    `json:"issuer"`
	Serial        string    `json:"serial"`
	Fingerprint   string    `json:"fingerprint"`
	NotBefore     time.Time `json:"notBefore"`
	NotAfter      time.Time `json:"notAfter"`
	DaysRemaining int       `json:"daysRemaining"`
	Status        string    `json:"status"`
}

type ManageProxyRouteInput struct {
	Domain   string
	Port     int
	Provider string
	TLS      string
}

var tlsHostnameRE = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

func (c *Collector) ProxyRoutes(id string) ([]ProxyRoute, error) {
	raw, err := c.pool.Run(id, proxyRoutesScript)
	if err != nil {
		return nil, err
	}
	return ParseProxyRoutes(string(raw)), nil
}

func (c *Collector) CheckTLSCertificate(id, domain string) (TLSCertificate, error) {
	host, address, err := tlsProbeTarget(domain)
	if err != nil {
		return TLSCertificate{}, err
	}
	command := "timeout 7 openssl s_client -connect " + shellQuote(address) + " -servername " + shellQuote(host) +
		" </dev/null 2>/dev/null | openssl x509 -noout -subject -issuer -startdate -enddate -serial -fingerprint -sha256 2>/dev/null"
	raw, err := c.pool.Run(id, command)
	if err != nil {
		return TLSCertificate{}, fmt.Errorf("TLS handshake or certificate inspection failed")
	}
	return ParseTLSCertificate(domain, string(raw), time.Now())
}

func tlsProbeTarget(domain string) (string, string, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" || len(domain) > 260 || strings.ContainsAny(domain, "/\\*\r\n\x00") {
		return "", "", fmt.Errorf("invalid TLS domain")
	}
	host, port := domain, "443"
	if parsedHost, parsedPort, err := net.SplitHostPort(domain); err == nil {
		host, port = parsedHost, parsedPort
	}
	if net.ParseIP(host) == nil && (!tlsHostnameRE.MatchString(host) || strings.Contains(host, "..")) {
		return "", "", fmt.Errorf("invalid TLS domain")
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return "", "", fmt.Errorf("invalid TLS port")
	}
	return host, net.JoinHostPort(host, port), nil
}

func ParseTLSCertificate(domain, raw string, now time.Time) (TLSCertificate, error) {
	values := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			values[key] = strings.TrimSpace(value)
		}
	}
	const opensslTime = "Jan 2 15:04:05 2006 MST"
	notBefore, startErr := time.Parse(opensslTime, values["notBefore"])
	notAfter, endErr := time.Parse(opensslTime, values["notAfter"])
	if startErr != nil || endErr != nil {
		return TLSCertificate{}, fmt.Errorf("remote certificate dates were unavailable")
	}
	days := int(time.Until(notAfter).Hours() / 24)
	if !now.IsZero() {
		days = int(notAfter.Sub(now).Hours() / 24)
	}
	status := "valid"
	if now.After(notAfter) {
		status = "expired"
	} else if days <= 30 {
		status = "expiring"
	} else if now.Before(notBefore) {
		status = "not-yet-valid"
	}
	return TLSCertificate{
		Domain: domain, Subject: values["subject"], Issuer: values["issuer"], Serial: values["serial"],
		Fingerprint: values["sha256 Fingerprint"], NotBefore: notBefore, NotAfter: notAfter,
		DaysRemaining: days, Status: status,
	}, nil
}

func ParseProxyRoutes(raw string) []ProxyRoute {
	sections := SplitSections(raw)
	routes := parseNginxRoutes(sections["NGINX"])
	routes = append(routes, parseCaddyRoutes(sections["CADDY"])...)
	return routes
}

func (c *Collector) ManageProxyRoute(id string, in ManageProxyRouteInput) error {
	content, target, validate, reload, err := managedRouteConfig(in)
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	command := managedConfigWriteCommand(target, encoded, validate, reload)
	if _, err := c.pool.Run(id, command); err != nil {
		return fmt.Errorf("proxy configuration validation or reload failed")
	}
	c.Invalidate(id)
	return nil
}

func (c *Collector) DeleteProxyRoute(id, provider, domain string) error {
	in := ManageProxyRouteInput{Domain: domain, Port: 1, Provider: provider, TLS: "off"}
	_, target, validate, reload, err := managedRouteConfig(in)
	if err != nil {
		return err
	}
	command := managedConfigDeleteCommand(target, validate, reload)
	if _, err := c.pool.Run(id, command); err != nil {
		return fmt.Errorf("proxy configuration validation or reload failed")
	}
	c.Invalidate(id)
	return nil
}

func managedRouteConfig(in ManageProxyRouteInput) (content, target, validate, reload string, err error) {
	domain := strings.ToLower(strings.TrimSpace(in.Domain))
	if _, _, err = tlsProbeTarget(domain); err != nil || strings.Contains(domain, ":") {
		return "", "", "", "", fmt.Errorf("route domain must be a hostname without scheme, wildcard, or port")
	}
	if in.Port < 1 || in.Port > 65535 {
		return "", "", "", "", fmt.Errorf("upstream port must be between 1 and 65535")
	}
	if in.TLS != "off" && in.TLS != "automatic" {
		return "", "", "", "", fmt.Errorf("TLS mode must be off or automatic")
	}
	name := managedRouteName(domain)
	switch in.Provider {
	case "caddy":
		site := domain
		if in.TLS == "off" {
			site = "http://" + domain
		}
		content = site + " {\n\treverse_proxy 127.0.0.1:" + strconv.Itoa(in.Port) + "\n}\n"
		target = "/etc/caddy/conf.d/" + name + ".caddy"
		validate = "sudo -n grep -Eq '^[[:space:]]*import[[:space:]]+/etc/caddy/conf\\.d/\\*\\.caddy' /etc/caddy/Caddyfile && sudo -n caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile"
		reload = "sudo -n caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile"
	case "nginx":
		if in.TLS != "off" {
			return "", "", "", "", fmt.Errorf("automatic TLS is available only through the Caddy adapter")
		}
		content = "server {\n    listen 80;\n    server_name " + domain + ";\n    location / {\n        proxy_pass http://127.0.0.1:" + strconv.Itoa(in.Port) + ";\n        proxy_set_header Host $host;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n    }\n}\n"
		target = "/etc/nginx/conf.d/" + name + ".conf"
		validate = "sudo -n nginx -T 2>&1 | grep -Eq 'include[[:space:]]+/etc/nginx/conf\\.d/\\*\\.conf;' && sudo -n nginx -t"
		reload = "sudo -n nginx -s reload"
	default:
		return "", "", "", "", fmt.Errorf("provider must be caddy or nginx")
	}
	return content, target, validate, reload, nil
}

func managedRouteName(domain string) string {
	slug := strings.Trim(unitSlugRE.ReplaceAllString(domain, "-"), "-")
	if len(slug) > 36 {
		slug = slug[:36]
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(domain)))[:8]
	return "ncs-" + slug + "-" + hash
}

func managedConfigWriteCommand(target, encoded, validate, reload string) string {
	directory := target[:strings.LastIndex(target, "/")]
	return "set -e; sudo -n mkdir -p " + shellQuote(directory) + "; backup=$(mktemp); existed=0; " +
		"if sudo -n test -f " + shellQuote(target) + "; then sudo -n cat " + shellQuote(target) + " > \"$backup\"; existed=1; fi; " +
		"restore(){ if [ \"$existed\" = 1 ]; then sudo -n tee " + shellQuote(target) + " < \"$backup\" >/dev/null; else sudo -n rm -f -- " + shellQuote(target) + "; fi; }; " +
		"printf %s " + encoded + " | base64 -d | sudo -n tee " + shellQuote(target) + " >/dev/null; " +
		"if " + validate + " >/dev/null 2>&1 && " + reload + " >/dev/null 2>&1; then rm -f \"$backup\"; else restore; " + validate + " >/dev/null 2>&1 && " + reload + " >/dev/null 2>&1 || true; rm -f \"$backup\"; exit 1; fi"
}

func managedConfigDeleteCommand(target, validate, reload string) string {
	return "set -e; sudo -n test -f " + shellQuote(target) + "; backup=$(mktemp); sudo -n cat " + shellQuote(target) + " > \"$backup\"; sudo -n rm -- " + shellQuote(target) + "; " +
		"if " + validate + " >/dev/null 2>&1 && " + reload + " >/dev/null 2>&1; then rm -f \"$backup\"; else sudo -n tee " + shellQuote(target) + " < \"$backup\" >/dev/null; " + validate + " >/dev/null 2>&1 && " + reload + " >/dev/null 2>&1 || true; rm -f \"$backup\"; exit 1; fi"
}

func parseNginxRoutes(raw string) []ProxyRoute {
	var routes []ProxyRoute
	configPath := "/etc/nginx/nginx.conf"
	depth := 0
	active := false
	var domains []string
	upstream, tls := "", "off"
	for _, sourceLine := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(strings.SplitN(sourceLine, "#", 2)[0])
		if strings.HasPrefix(strings.TrimSpace(sourceLine), "# configuration file ") {
			configPath = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(sourceLine), "# configuration file "), ":")
			continue
		}
		if !active && strings.HasPrefix(line, "server") && strings.Contains(line, "{") {
			active, depth, domains, upstream, tls = true, 0, nil, "", "off"
		}
		if !active {
			continue
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		fields := strings.Fields(strings.TrimSuffix(line, ";"))
		if len(fields) > 1 && fields[0] == "server_name" {
			for _, domain := range fields[1:] {
				if domain != "_" && !strings.HasPrefix(domain, "~") {
					domains = append(domains, domain)
				}
			}
		}
		if index := strings.Index(line, "proxy_pass "); index >= 0 && upstream == "" {
			value := strings.Fields(strings.TrimSuffix(line[index+len("proxy_pass "):], "; }"))
			if len(value) > 0 {
				upstream = strings.TrimSuffix(value[0], ";")
			}
		}
		if len(fields) > 1 && fields[0] == "listen" && (strings.Contains(line, "443") || strings.Contains(line, "ssl")) {
			tls = "configured"
		}
		if depth <= 0 {
			for _, domain := range domains {
				if upstream != "" {
					routes = append(routes, newProxyRoute(domain, upstream, "nginx", tls, configPath))
				}
			}
			active = false
		}
	}
	return routes
}

func parseCaddyRoutes(raw string) []ProxyRoute {
	var routes []ProxyRoute
	configPath := "/etc/caddy/Caddyfile"
	depth := 0
	var domains []string
	for _, sourceLine := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(strings.SplitN(sourceLine, "#", 2)[0])
		if strings.HasPrefix(strings.TrimSpace(sourceLine), "# NCS_FILE=") {
			configPath = strings.TrimPrefix(strings.TrimSpace(sourceLine), "# NCS_FILE=")
			continue
		}
		if depth == 0 && strings.HasSuffix(line, "{") {
			site := strings.TrimSpace(strings.TrimSuffix(line, "{"))
			domains = splitCaddySites(site)
		}
		if depth > 0 && strings.HasPrefix(line, "reverse_proxy ") && len(domains) > 0 {
			fields := strings.Fields(line)
			if len(fields) > 1 {
				for _, domain := range domains {
					tls := "automatic"
					if strings.HasPrefix(domain, "http://") || strings.HasPrefix(domain, ":") {
						tls = "off"
					}
					routes = append(routes, newProxyRoute(domain, fields[1], "caddy", tls, configPath))
				}
				domains = nil // ponytail: report the first upstream per site block; path-level routing comes later.
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if depth <= 0 {
			depth, domains = 0, nil
		}
	}
	return routes
}

func splitCaddySites(value string) []string {
	if value == "" || value == "{" || strings.HasPrefix(value, "(") {
		return nil
	}
	return strings.Fields(strings.ReplaceAll(value, ",", " "))
}

func newProxyRoute(domain, upstream, provider, tls, configPath string) ProxyRoute {
	rawDomain := strings.TrimSpace(domain)
	domain = strings.TrimPrefix(strings.TrimPrefix(rawDomain, "https://"), "http://")
	upstream = strings.TrimSuffix(strings.TrimSpace(upstream), "/")
	parsed := upstream
	if !strings.Contains(parsed, "://") {
		parsed = "http://" + parsed
	}
	u, _ := url.Parse(parsed)
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		if host, value, err := net.SplitHostPort(u.Host); err == nil && host != "" {
			port, _ = strconv.Atoi(value)
		}
	}
	return ProxyRoute{Domain: domain, Upstream: upstream, Port: port, Provider: provider, TLS: tls, ConfigPath: configPath}
}
