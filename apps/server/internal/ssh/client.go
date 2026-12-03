package sshx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func Dial(cfg Config, auth AuthMethod) (*ssh.Client, error) {
	if cfg.Host == "" || cfg.Username == "" {
		return nil, fmt.Errorf("ssh host and username are required")
	}
	if auth == nil {
		return nil, fmt.Errorf("ssh auth method is required")
	}
	if password, ok := auth.(PasswordAuth); ok && password.Password == "" {
		return nil, fmt.Errorf("unable to authenticate")
	}
	callback := cfg.HostKeyCallback
	if callback == nil && os.Getenv("NCS_SSH_KNOWN_HOSTS") != "" {
		var err error
		callback, err = KnownHosts(os.Getenv("NCS_SSH_KNOWN_HOSTS"))
		if err != nil {
			return nil, err
		}
	}
	if callback == nil {
		// Legacy deployments retain their existing trust policy unless opted in.
		callback = func(string, net.Addr, ssh.PublicKey) error { return nil }
	}

	config := &ssh.ClientConfig{
		User:            cfg.Username,
		Auth:            []ssh.AuthMethod{auth.SSHAuthMethod()},
		HostKeyCallback: callback,
		Timeout:         12 * time.Second,
	}

	if cfg.TargetPolicy != nil && cfg.HostKeyCallback == nil {
		return nil, fmt.Errorf("SSH target policy requires explicit host trust")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return dialSSH(ctx, cfg, config)
}

// Retry only a known-host algorithm mismatch, before any authentication. Keep
// the original verifier and reapply target policy on the new socket. One shared
// deadline bounds both attempts; unknown/revoked keys never trigger a retry.
func dialSSH(ctx context.Context, cfg Config, config *ssh.ClientConfig) (*ssh.Client, error) {
	negotiatedType := ""
	first := *config
	first.HostKeyCallback = func(host string, remote net.Addr, key ssh.PublicKey) error {
		negotiatedType = key.Type()
		return config.HostKeyCallback(host, remote, key)
	}
	client, err := handshakeSSH(ctx, cfg, &first)
	var mismatch *knownhosts.KeyError
	if err == nil || !errors.As(err, &mismatch) || len(mismatch.Want) == 0 {
		return client, err
	}
	allowed := map[string]bool{}
	for _, want := range mismatch.Want {
		kind := want.Key.Type()
		if kind == negotiatedType {
			continue
		}
		if kind == ssh.KeyAlgoRSA {
			allowed[ssh.KeyAlgoRSASHA512] = true
			allowed[ssh.KeyAlgoRSASHA256] = true
		} else {
			allowed[kind] = true
		}
	}
	algorithms := []string{}
	for _, algorithm := range ssh.SupportedAlgorithms().HostKeys {
		if allowed[algorithm] {
			algorithms = append(algorithms, algorithm)
		}
	}
	if len(algorithms) == 0 {
		return nil, err
	}
	retry := *config
	retry.HostKeyAlgorithms = algorithms
	return handshakeSSH(ctx, cfg, &retry)
}

func handshakeSSH(ctx context.Context, cfg Config, config *ssh.ClientConfig) (*ssh.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	connection, err := dialTCP(ctx, cfg)
	if err != nil {
		return nil, err
	}
	// Closing on context expiry bounds the handshake without leaving a socket
	// deadline on the long-lived SSH client after authentication succeeds.
	stop := context.AfterFunc(ctx, func() { _ = connection.Close() })
	transport, channels, requests, err := ssh.NewClientConn(connection, cfg.Addr(), config)
	stopped := stop()
	if err != nil || !stopped || ctx.Err() != nil {
		_ = connection.Close()
		if err != nil {
			return nil, err
		}
		return nil, ctx.Err()
	}
	return ssh.NewClient(transport, channels, requests), nil
}
