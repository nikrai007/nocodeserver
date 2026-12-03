package sshx

import (
	"context"
	"errors"
	"net"
	"testing"
)

// Pool.Test probes user-supplied targets without Service.dial; it must still
// pass through the destination policy.
func TestTargetPolicyPoolTestCannotBypass(t *testing.T) {
	policy, err := NewTargetPolicy("203.0.113.0/24", "10.0.0.0/8", "22")
	if err != nil {
		t.Fatal(err)
	}
	policy.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("denied literal address reached transport")
		return nil, errors.New("unreachable")
	}
	pool := NewPool(func(string) (Config, AuthMethod, error) {
		return Config{Host: "127.0.0.1", Port: 22, Username: "operator", TargetPolicy: policy}, PasswordAuth{Password: "test"}, nil
	})
	t.Cleanup(pool.Close)
	if _, err := pool.Test("loopback"); err == nil {
		t.Fatal("pool test bypassed destination policy")
	}
}

func TestTargetPolicyDialRejectsCanceledContextBeforeAnyAnswer(t *testing.T) {
	p, err := NewTargetPolicy("203.0.113.0/24", "10.0.0.0/8", "22")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	attempts := 0
	p.lookup = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("203.0.113.10")}, {IP: net.ParseIP("203.0.113.11")}}, nil
	}
	p.dial = func(context.Context, string, string) (net.Conn, error) {
		attempts++
		return nil, errors.New("synthetic failure")
	}
	if _, err := dialTCP(ctx, Config{Host: "target.example", Port: 22, TargetPolicy: p}); err == nil {
		t.Fatal("canceled context dialed")
	}
	if attempts != 0 {
		t.Fatalf("canceled context attempted %d dials", attempts)
	}
}

func TestTargetPolicyFallsBackToSecondApprovedAnswer(t *testing.T) {
	p, err := NewTargetPolicy("203.0.113.0/24", "10.0.0.0/8", "22")
	if err != nil {
		t.Fatal(err)
	}
	p.lookup = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("203.0.113.10")}, {IP: net.ParseIP("203.0.113.11")}}, nil
	}
	dialed := []string{}
	server, client := net.Pipe()
	t.Cleanup(func() { _ = server.Close() })
	p.dial = func(_ context.Context, _ string, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		if len(dialed) == 1 {
			return nil, errors.New("synthetic first-answer failure")
		}
		return client, nil
	}
	connection, err := dialTCP(context.Background(), Config{Host: "target.example", Port: 22, TargetPolicy: p})
	if err != nil {
		t.Fatal(err)
	}
	_ = connection.Close()
	if len(dialed) != 2 || dialed[0] != "203.0.113.10:22" || dialed[1] != "203.0.113.11:22" {
		t.Fatalf("approved fallback wrong: %v", dialed)
	}
}

func TestTargetPolicyResolverFailureDenies(t *testing.T) {
	p, err := NewTargetPolicy("203.0.113.0/24", "10.0.0.0/8", "22")
	if err != nil {
		t.Fatal(err)
	}
	p.lookup = func(context.Context, string) ([]net.IPAddr, error) { return nil, errors.New("resolver failure") }
	p.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("resolver failure still dialed")
		return nil, errors.New("unreachable")
	}
	if _, err := dialTCP(context.Background(), Config{Host: "target.example", Port: 22, TargetPolicy: p}); !errors.Is(err, errTargetDenied) {
		t.Fatalf("resolver failure not denied: %v", err)
	}
}

func TestTargetPolicyRequiresExplicitHostTrust(t *testing.T) {
	p, err := NewTargetPolicy("203.0.113.0/24", "10.0.0.0/8", "22")
	if err != nil {
		t.Fatal(err)
	}
	p.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("policy dial without trust opened socket")
		return nil, errors.New("unreachable")
	}
	if _, err := Dial(Config{Host: "203.0.113.10", Port: 22, Username: "operator", TargetPolicy: p}, PasswordAuth{Password: "test"}); err == nil {
		t.Fatal("policy dial accepted nil host trust callback")
	}
}
