package main

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Only an explicitly trusted socket peer may replace the client address. The
// edge proxy must overwrite X-Real-IP rather than append caller-supplied values.
func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var prefixes []netip.Prefix
	for _, value := range strings.Split(raw, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err != nil || prefix.Bits() == 0 || prefix.Addr().Is4In6() {
			return nil, errors.New("NCS_TRUSTED_PROXY_CIDRS requires explicit non-universal IP CIDRs")
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

func withHostedProxy(next http.Handler, prefixes []netip.Prefix) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		peer, parseErr := netip.ParseAddr(host)
		trusted := false
		if err == nil && parseErr == nil {
			for _, prefix := range prefixes {
				if prefix.Contains(peer.Unmap()) {
					trusted = true
					break
				}
			}
		}
		if trusted {
			values := r.Header.Values("X-Real-IP")
			var client netip.Addr
			if len(values) == 1 {
				client, err = netip.ParseAddr(values[0])
			} else {
				err = errors.New("missing client address")
			}
			if err != nil || !client.IsValid() || client.Zone() != "" || client.IsUnspecified() || client.IsMulticast() {
				http.Error(w, "invalid proxy client address", http.StatusBadRequest)
				return
			}
			r = r.Clone(r.Context())
			r.RemoteAddr = net.JoinHostPort(client.Unmap().String(), "0")
		}
		next.ServeHTTP(w, r)
	})
}
