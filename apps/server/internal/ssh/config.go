package sshx

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type Config struct {
	Host            string
	Port            int
	Username        string
	Password        string
	HostKeyCallback ssh.HostKeyCallback
	TargetPolicy *TargetPolicy
}

// LoadConfig reads a single-host SSH target from process environment.
// Production NoCode Server does not use this path: hosts and credentials come from
// the servers store and are dialed through Pool/Manager. Kept for tests and
// local experiments only. Never log SERVER_PASSWORD.
func LoadConfig() Config {
	return Config{
		Host:     envOr("SERVER_HOST", "203.0.113.10"),
		Port:     envInt("SERVER_PORT", 22),
		Username: envOr("SERVER_USER", "deploy"),
		Password: os.Getenv("SERVER_PASSWORD"),
	}
}

func (c Config) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// KnownHosts loads operator-managed trust once. It never accepts or writes an
// unknown key; recreate the service after an operator updates the trust file.
func KnownHosts(path string) (ssh.HostKeyCallback, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("NCS_SSH_KNOWN_HOSTS is required")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("NCS_SSH_KNOWN_HOSTS must be a readable regular file")
	}
	callback, err := knownhosts.New(path)
	if err != nil {
		return nil, fmt.Errorf("NCS_SSH_KNOWN_HOSTS is invalid or unreadable")
	}
	return callback, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
