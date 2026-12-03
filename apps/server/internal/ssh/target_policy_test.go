package sshx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func testTargetPolicy(t *testing.T) *TargetPolicy {
	t.Helper()
	p, err := NewTargetPolicy("0.0.0.0/1,128.0.0.0/1,::/1,8000::/1", "10.99.0.0/16,2001:db8:99::/48", "22,2222")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTargetPolicyConfiguration(t *testing.T) {
	for _, input := range [][3]string{
		{"", "10.99.0.0/16", "22"}, {"10.0.0.0/8", "", "22"}, {"10.0.0.0/8", "10.99.0.0/16", ""},
		{"0.0.0.0/0", "10.99.0.0/16", "22"}, {"::/0", "10.99.0.0/16", "22"},
		{"10.0.0.1/8", "10.99.0.0/16", "22"}, {"::ffff:10.0.0.0/104", "10.99.0.0/16", "22"},
		{"10.0.0.0/8,10.0.0.0/8", "10.99.0.0/16", "22"}, {"10.0.0.0/8,", "10.99.0.0/16", "22"},
		{"10.0.0.0/8", "10.99.0.0/16", "0"}, {"10.0.0.0/8", "10.99.0.0/16", "65536"},
		{"10.0.0.0/8", "10.99.0.0/16", "22,22"}, {"10.0.0.0/8", "10.99.0.0/16", "+22"},
	} {
		if _, err := NewTargetPolicy(input[0], input[1], input[2]); err == nil {
			t.Fatalf("accepted invalid policy %v", input)
		}
	}
	p, err := NewTargetPolicy("10.0.0.0/8", "0.0.0.0/0", "22")
	if err != nil || p.permits(netip.MustParseAddr("10.0.0.1")) {
		t.Fatal("deny-all configuration invalid", err)
	}
}

func TestTargetPolicySpecialAddressesAndPrivateOptIn(t *testing.T) {
	p := testTargetPolicy(t)
	for _, raw := range []string{"0.0.0.0", "0.1.2.3", "240.1.2.3", "127.0.0.1", "169.254.169.254", "224.0.0.1", "255.255.255.255", "::", "::1", "fe80::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:169.254.169.254", "::ffff:0.1.2.3", "::ffff:240.1.2.3", "fe80::1%eth0", "10.99.0.1", "2001:db8:99::1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::1", "2002:7f00:1::1", "2001::1"} {
		if p.permits(netip.MustParseAddr(raw)) {
			t.Errorf("permitted protected/special target %s", raw)
		}
	}
	if !p.permits(netip.MustParseAddr("10.1.0.1")) || !p.permits(netip.MustParseAddr("::ffff:10.1.0.1")) {
		t.Fatal("explicit private target rejected")
	}
	restricted, err := NewTargetPolicy("198.51.100.0/24", "10.99.0.0/16", "22")
	if err != nil {
		t.Fatal(err)
	}
	if restricted.permits(netip.MustParseAddr("10.1.0.1")) {
		t.Fatal("implicit private access")
	}
}

func TestTargetPolicyChecksAllDNSBeforeDialAndPinsAddress(t *testing.T) {
	for _, mixed := range []bool{true, false} {
		t.Run(fmt.Sprintf("mixed=%t", mixed), func(t *testing.T) {
			p := testTargetPolicy(t)
			lookups, dials := 0, 0
			p.lookup = func(context.Context, string) ([]net.IPAddr, error) {
				lookups++
				answers := []net.IPAddr{{IP: net.ParseIP("10.1.0.5")}}
				if mixed {
					answers = append(answers, net.IPAddr{IP: net.ParseIP("10.99.0.5")})
				}
				return answers, nil
			}
			p.dial = func(_ context.Context, network, address string) (net.Conn, error) {
				dials++
				if network != "tcp" || address != "10.1.0.5:22" {
					t.Fatalf("dial resolved hostname again: %s %s", network, address)
				}
				return nil, errors.New("synthetic connection failure")
			}
			if _, err := dialTCP(context.Background(), Config{Host: "target.example", Port: 22, TargetPolicy: p}); err == nil {
				t.Fatal("unexpected connection")
			}
			if lookups != 1 || (mixed && dials != 0) || (!mixed && dials != 1) {
				t.Fatalf("lookups=%d dials=%d", lookups, dials)
			}
		})
	}
}

func TestTargetPolicyPortAndDiagnosticCannotBypass(t *testing.T) {
	p := testTargetPolicy(t)
	p.lookup = func(context.Context, string) ([]net.IPAddr, error) {
		t.Fatal("denied port/loopback performed DNS")
		return nil, nil
	}
	p.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("denied target opened TCP")
		return nil, nil
	}
	for _, cfg := range []Config{{Host: "target.example", Port: 80, TargetPolicy: p}, {Host: "127.0.0.1", Port: 22, TargetPolicy: p}} {
		cfg.Username = "operator"
		cfg.HostKeyCallback = func(string, net.Addr, ssh.PublicKey) error { return nil }
		if _, err := Dial(cfg, PasswordAuth{Password: "test"}); err == nil {
			t.Fatal("pooled/test dial bypassed policy")
		}
		if _, err := runDiagnostic(context.Background(), cfg, PasswordAuth{Password: "test"}, "pinned", "never execute", func() error { return nil }); err == nil {
			t.Fatal("diagnostic bypassed policy")
		}
	}
}

func TestTargetPolicyPreservesHostnameForHostKeyVerification(t *testing.T) {
	address := startTestSSHServer(t, "operator", "test-password", nil)
	p := testTargetPolicy(t)
	lookups, dials := 0, 0
	verified := false
	p.lookup = func(_ context.Context, host string) ([]net.IPAddr, error) {
		lookups++
		if host != "target.example" {
			t.Fatal("unexpected lookup", host)
		}
		return []net.IPAddr{{IP: net.ParseIP("10.1.0.5")}}, nil
	}
	p.dial = func(ctx context.Context, network, target string) (net.Conn, error) {
		dials++
		if target != "10.1.0.5:2222" {
			t.Fatal("unapproved numeric dial", target)
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	client, err := Dial(Config{Host: "target.example", Port: 2222, Username: "operator", TargetPolicy: p, HostKeyCallback: func(host string, _ net.Addr, _ ssh.PublicKey) error {
		if host != "target.example:2222" {
			return errors.New("lost original host identity")
		}
		verified = true
		return nil
	}}, PasswordAuth{Password: "test-password"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if !verified || lookups != 1 || dials != 1 {
		t.Fatalf("verified=%t lookups=%d dials=%d", verified, lookups, dials)
	}
}

func TestDiagnosticPolicyCancellationClosesHandshake(t *testing.T) {
	p := testTargetPolicy(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client, peer := net.Pipe()
	defer peer.Close()
	p.dial = func(context.Context, string, string) (net.Conn, error) { cancel(); return client, nil }
	done := make(chan error, 1)
	go func() {
		_, err := runDiagnostic(ctx, Config{Host: "10.1.0.5", Port: 22, Username: "operator", TargetPolicy: p}, PasswordAuth{Password: "test"}, "pinned", "never", func() error { return nil })
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled handshake succeeded")
		}
	case <-time.After(time.Second):
		client.Close()
		t.Fatal("canceled handshake did not stop")
	}
	if _, err := client.Write([]byte("must be closed")); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatal("raw socket not closed", err)
	}
}
