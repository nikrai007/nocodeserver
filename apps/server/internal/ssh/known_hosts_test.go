package sshx

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestKnownHostsRejectsUnknownAndChangedBeforePassword(t *testing.T) {
	t.Setenv("NCS_SSH_KNOWN_HOSTS", "")
	serverKey := testClientSigner(t)
	otherKey := testClientSigner(t)
	for _, kind := range []string{"known", "hashed", "unknown", "changed"} {
		t.Run(kind, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			var passwords atomic.Int64
			cfg := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { passwords.Add(1); return nil, nil }}
			cfg.AddHostKey(serverKey)
			done := make(chan struct{})
			go func() {
				defer close(done)
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(5 * time.Second))
				server, _, _, err := ssh.NewServerConn(conn, cfg)
				if err == nil {
					server.Close()
				}
			}()
			host, portText, err := net.SplitHostPort(listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.Atoi(portText)
			if err != nil {
				t.Fatal(err)
			}
			address := knownhosts.Normalize(listener.Addr().String())
			key := serverKey.PublicKey()
			if kind == "changed" {
				key = otherKey.PublicKey()
			}
			if kind == "hashed" {
				address = knownhosts.HashHostname(address)
			}
			content := knownhosts.Line([]string{address}, key) + "\n"
			if kind == "unknown" {
				content = ""
			}
			path := filepath.Join(t.TempDir(), "known_hosts")
			if err := os.WriteFile(path, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			callback, err := KnownHosts(path)
			if err != nil {
				t.Fatal(err)
			}
			client, err := Dial(Config{Host: host, Port: port, Username: "operator", HostKeyCallback: callback}, PasswordAuth{Password: "must-not-leak"})
			if client != nil {
				client.Close()
			}
			select {
			case <-done:
			case <-time.After(6 * time.Second):
				t.Fatal("SSH handshake did not finish")
			}
			if kind == "known" || kind == "hashed" {
				if err != nil || passwords.Load() != 1 {
					t.Fatalf("trusted key failed: %v passwords=%d", err, passwords.Load())
				}
			} else if err == nil || passwords.Load() != 0 {
				t.Fatalf("untrusted key reached password authentication: %v passwords=%d", err, passwords.Load())
			}
		})
	}
}

func TestKnownHostsConfiguration(t *testing.T) {
	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid")
	if err := os.WriteFile(invalid, []byte("not a known-hosts entry\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", filepath.Join(dir, "missing"), dir, invalid} {
		if _, err := KnownHosts(path); err == nil {
			t.Errorf("accepted invalid known_hosts %q", path)
		}
	}
	t.Setenv("NCS_SSH_KNOWN_HOSTS", filepath.Join(dir, "missing"))
	if _, err := Dial(Config{Host: "127.0.0.1", Port: 1, Username: "test"}, PasswordAuth{Password: "test"}); err == nil {
		t.Fatal("invalid opt-in trust allowed dial")
	}
	if got := (Config{Host: "::1", Port: 2222}).Addr(); got != "[::1]:2222" {
		t.Fatalf("IPv6 address=%q", got)
	}
}
