package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"nocodeserver/server/internal/api"
	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
	sshx "nocodeserver/server/internal/ssh"
)

type hostedConfig struct {
	origin, issuer, clientID, callback string
	absolute, idle                     time.Duration
	capacity                           int
	trustedProxies                     []netip.Prefix
	targetPolicy                       *sshx.TargetPolicy
}

func resolveHostedConfig() (hostedConfig, error) {
	var cfg hostedConfig
	cfg.origin = os.Getenv("NCS_PUBLIC_ORIGIN")
	cfg.issuer = os.Getenv("NCS_OIDC_ISSUER")
	cfg.clientID = strings.TrimSpace(os.Getenv("NCS_OIDC_CLIENT_ID"))
	validHTTPS := func(raw string, origin bool) bool {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || strings.ContainsAny(raw, "#\\ \t\r\n*") || u.RawQuery != "" || u.ForceQuery {
			return false
		}
		if strings.HasSuffix(u.Host, ":") {
			return false
		}
		if port := u.Port(); port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1 || n > 65535 {
				return false
			}
		}
		return !origin || raw == "https://"+u.Host
	}
	if !validHTTPS(cfg.origin, true) || !validHTTPS(cfg.issuer, false) || cfg.clientID == "" {
		return cfg, errors.New("hosted requires valid HTTPS NCS_PUBLIC_ORIGIN, NCS_OIDC_ISSUER and NCS_OIDC_CLIENT_ID")
	}
	cfg.callback = cfg.origin + "/api/auth/callback"
	if raw := os.Getenv("NCS_OIDC_REDIRECT_URI"); raw != "" && raw != cfg.callback {
		return cfg, errors.New("NCS_OIDC_REDIRECT_URI must exactly match public origin /api/auth/callback")
	}
	seconds := func(name string, fallback int64) (time.Duration, error) {
		raw := os.Getenv(name)
		if raw == "" && fallback > 0 {
			return time.Duration(fallback) * time.Second, nil
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 || n > math.MaxInt64/int64(time.Second) {
			return 0, errors.New(name + " requires positive whole seconds")
		}
		return time.Duration(n) * time.Second, nil
	}
	var err error
	cfg.absolute, err = seconds("NCS_SESSION_ABSOLUTE_SECONDS", 0)
	if err != nil {
		return cfg, err
	}
	cfg.idle, err = seconds("NCS_SESSION_IDLE_SECONDS", 600)
	if err != nil {
		return cfg, err
	}
	cfg.capacity, err = strconv.Atoi(os.Getenv("NCS_HOSTED_MAX_OWNERS"))
	if err != nil || cfg.capacity < 1 || cfg.capacity > 4096 {
		return cfg, errors.New("NCS_HOSTED_MAX_OWNERS requires 1..4096")
	}
	if _, err := sshx.KnownHosts(os.Getenv("NCS_SSH_KNOWN_HOSTS")); err != nil {
		return cfg, err
	}
	cfg.targetPolicy, err = sshx.NewTargetPolicy(os.Getenv("NCS_SSH_ALLOW_CIDRS"), os.Getenv("NCS_SSH_DENY_CIDRS"), os.Getenv("NCS_SSH_ALLOWED_PORTS"))
	if err != nil {
		return cfg, err
	}
	cfg.trustedProxies, err = parseTrustedProxies(os.Getenv("NCS_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return cfg, err
	}
	return cfg, nil
}

// setupHosted composes only verified session and owner-scoped handlers.
// It reuses the caller's database/cipher; it never migrates or opens another DB.
func setupHosted(ctx context.Context, database *sql.DB, backend db.StorageBackend, cipher crypto.Cipher) (http.Handler, func(), error) {
	cfg, err := resolveHostedConfig()
	if err != nil {
		return nil, nil, err
	}
	if database == nil || cipher == nil || (backend != db.StorageSQLite && backend != db.StoragePostgres) {
		return nil, nil, errors.New("hosted requires database, backend and cipher")
	}
	store, err := auth.NewStoreWithIdleTimeout(database, cfg.absolute, cfg.idle, nil)
	if err != nil {
		return nil, nil, err
	}
	sessions, err := auth.NewHTTP(store, cfg.origin)
	if err != nil {
		return nil, nil, err
	}
	txns, err := auth.NewLoginTransactions(database, cipher, nil)
	if err != nil {
		return nil, nil, err
	}
	provider, err := auth.NewOIDC(ctx, auth.OIDCConfig{Issuer: cfg.issuer, ClientID: cfg.clientID, RedirectURI: cfg.callback})
	if err != nil {
		return nil, nil, err
	}
	login, err := auth.NewLoginHTTP(sessions, txns, provider)
	if err != nil {
		return nil, nil, err
	}
	platformAI, err := api.NewPlatformAIHTTP(database, cipher, sessions)
	if err != nil {
		return nil, nil, err
	}
	router, err := api.NewHostedRouter(sessions, login, cfg.capacity, cfg.idle, func(owner string) (http.Handler, func(), error) {
		return api.NewOwnedAPI(database, backend, cipher, owner, sessions, cfg.targetPolicy)
	}, platformAI)
	if err != nil {
		return nil, nil, err
	}
	maintenanceCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer router.Close()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-maintenanceCtx.Done():
				return
			case <-ticker.C:
				router.Prune()
				checkCtx, stop := context.WithTimeout(maintenanceCtx, 10*time.Second)
				if err := txns.Prune(checkCtx); err != nil && maintenanceCtx.Err() == nil {
					log.Print("hosted login retention cleanup failed")
				}
				if err := store.Prune(checkCtx); err != nil && maintenanceCtx.Err() == nil {
					log.Print("hosted session retention cleanup failed")
				}
				stop()
			}
		}
	}()
	var once sync.Once
	closeHosted := func() { once.Do(func() { cancel(); router.Close(); <-done }) }
	return withHostedProxy(router, cfg.trustedProxies), closeHosted, nil
}
