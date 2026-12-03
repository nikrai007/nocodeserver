package sshx

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestSinglePinnedKeyWithMultiHostKeyServer(t *testing.T) {
	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecdsaSigner, err := ssh.NewSignerFromKey(ecdsaKey)
	if err != nil {
		t.Fatal(err)
	}
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	edSigner, err := ssh.NewSignerFromKey(edKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, pinned := range []ssh.Signer{edSigner, testClientSigner(t)} {
		t.Run(pinned.PublicKey().Type(), func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			var passwords atomic.Int32
			serverConfig := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { passwords.Add(1); return nil, nil }}
			serverConfig.AddHostKey(ecdsaSigner)
			serverConfig.AddHostKey(pinned)
			go func() {
				for {
					connection, err := listener.Accept()
					if err != nil {
						return
					}
					go func() {
						defer connection.Close()
						_ = connection.SetDeadline(time.Now().Add(5 * time.Second))
						server, _, _, err := ssh.NewServerConn(connection, serverConfig)
						if err == nil {
							server.Close()
						}
					}()
				}
			}()
			path := filepath.Join(t.TempDir(), "known_hosts")
			if err := os.WriteFile(path, []byte(knownhosts.Line([]string{"[target.example]:2222"}, pinned.PublicKey())+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			verify, err := KnownHosts(path)
			if err != nil {
				t.Fatal(err)
			}
			policy := testTargetPolicy(t)
			lookups, dials := 0, 0
			policy.lookup = func(context.Context, string) ([]net.IPAddr, error) {
				lookups++
				return []net.IPAddr{{IP: net.ParseIP("10.1.0.5")}}, nil
			}
			policy.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
				dials++
				if address != "10.1.0.5:2222" {
					return nil, fmt.Errorf("not pinned numeric address")
				}
				return (&net.Dialer{}).DialContext(ctx, network, listener.Addr().String())
			}
			client, err := Dial(Config{Host: "target.example", Port: 2222, Username: "test", HostKeyCallback: verify, TargetPolicy: policy}, PasswordAuth{Password: "synthetic"})
			if err != nil {
				t.Fatal(err)
			}
			client.Close()
			if lookups != 2 || dials != 2 || passwords.Load() != 1 {
				t.Fatalf("lookups=%d dials=%d authentications=%d", lookups, dials, passwords.Load())
			}
		})
	}
}

func TestTypedHostTrustErrorsClassifyBeforeHandshake(t *testing.T) {
	for _, failure := range []error{&knownhosts.KeyError{}, &knownhosts.KeyError{Want: []knownhosts.KnownKey{{Key: testClientSigner(t).PublicKey()}}}, &knownhosts.RevokedError{}} {
		wrapped := fmt.Errorf("ssh: handshake failed: %w", failure)
		code, message := ClassifyError(wrapped)
		if code != CodeHostKeyUntrusted || message == "" || PublicError(wrapped) != "SSH host identity is not trusted" {
			t.Fatalf("trust error classified as %q: %s", code, message)
		}
	}
	if code, _ := ClassifyError(errors.New("ssh: handshake failed: EOF")); code != CodeNotSSH {
		t.Fatal("nontrust handshake classification changed")
	}
}
