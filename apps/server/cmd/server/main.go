package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nocodeserver/server/internal/api"
	"nocodeserver/server/internal/archive"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
	"nocodeserver/server/internal/filesystem"
	"nocodeserver/server/internal/metrics"
	"nocodeserver/server/internal/secrets"
	"nocodeserver/server/internal/servers"
	"nocodeserver/server/internal/terminal"
)

func main() {
	addr := api.ListenAddr()
	vault := secrets.EnvVault{}
	rawKey, err := vault.EncryptionKey()
	if err != nil {
		log.Fatal("NOCODE_CREDENTIAL_ENCRYPTION_KEY must be a 32-byte key (64 hex characters). Generate one with: openssl rand -hex 32")
	}
	box, err := crypto.New(rawKey)
	if err != nil {
		log.Fatal("NOCODE_CREDENTIAL_ENCRYPTION_KEY must be a 32-byte key (64 hex characters). Generate one with: openssl rand -hex 32")
	}

	cfg, err := db.ResolveConfig()
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	sqlDB, err := db.OpenConfig(cfg)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer sqlDB.Close()

	backend := cfg.Backend
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	if err := db.MigrateBackend(ctx, sqlDB, backend); err != nil {
		cancel()
		log.Fatalf("migrate: %v", err)
	}
	cancel()

	svc := servers.NewService(servers.NewSQLStoreBackend(sqlDB, backend), box)
	svc.SetIconDir(servers.IconDirectory(cfg.SQLitePath))
	pool := svc.Pool()
	defer pool.DisconnectAll()

	files := filesystem.New(pool)
	handler := api.New(
		svc,
		metrics.NewCollector(pool),
		files,
		archive.New(pool, files.List),
		terminal.New(pool),
	).Handler()

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	log.Printf("nocodeserver server listening on %s (storage=%s)", addr, backend)

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpServer.ListenAndServe()
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-ch:
		log.Printf("shutting down (%s)", sig)
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = httpServer.Shutdown(shutdownCtx)
}
