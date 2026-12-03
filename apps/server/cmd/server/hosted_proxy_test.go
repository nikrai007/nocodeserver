package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostedProxyTrustBoundary(t *testing.T) {
	prefixes, err := parseTrustedProxies("192.0.2.10/32,2001:db8::1/128")
	if err != nil {
		t.Fatal(err)
	}
	handler := withHostedProxy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(r.RemoteAddr)) }), prefixes)
	for _, tt := range []struct {
		name, peer string
		headers    []string
		code       int
		want       string
	}{
		{"untrusted spoof", "192.0.2.11:90", []string{"203.0.113.4"}, 200, "192.0.2.11:90"},
		{"trusted ipv4", "192.0.2.10:90", []string{"203.0.113.4"}, 200, "203.0.113.4:0"},
		{"trusted ipv6", "[2001:db8::1]:90", []string{"2001:db8::5"}, 200, "[2001:db8::5]:0"},
		{"missing", "192.0.2.10:90", nil, 400, ""},
		{"duplicate", "192.0.2.10:90", []string{"203.0.113.4", "203.0.113.5"}, 400, ""},
		{"appended", "192.0.2.10:90", []string{"203.0.113.4, 203.0.113.5"}, 400, ""},
		{"zone", "192.0.2.10:90", []string{"fe80::1%eth0"}, 400, ""},
		{"wildcard", "192.0.2.10:90", []string{"0.0.0.0"}, 400, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "https://ncs.example/api/auth/session", nil)
			r.RemoteAddr = tt.peer
			for _, v := range tt.headers {
				r.Header.Add("X-Real-IP", v)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tt.code || (tt.want != "" && w.Body.String() != tt.want) {
				t.Fatalf("%d %q", w.Code, w.Body.String())
			}
			if r.RemoteAddr != tt.peer {
				t.Fatal("mutated original request")
			}
		})
	}
	for _, raw := range []string{"0.0.0.0/0", "::/0", "192.0.2.1", "192.0.2.1/32,", "::ffff:192.0.2.1/128"} {
		if _, err := parseTrustedProxies(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
