package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"nocodeserver/server/internal/ai"
	"nocodeserver/server/internal/api"
	"nocodeserver/server/internal/archive"
	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
	"nocodeserver/server/internal/filesystem"
	"nocodeserver/server/internal/logging"
	"nocodeserver/server/internal/metrics"
	"nocodeserver/server/internal/secrets"
	"nocodeserver/server/internal/servers"
	"nocodeserver/server/internal/terminal"
)

func main() {
	closeLog, err := logging.Configure(os.Getenv("NOCODE_LOG_PATH"))
	if err != nil {
		log.Fatal("unable to open consolidated log file")
	}
	defer closeLog()
	if err := api.ValidateDeploymentMode(); err != nil {
		log.Fatalf("deployment mode: %v", err)
	}
	hosted := strings.EqualFold(strings.TrimSpace(os.Getenv("NCS_MODE")), "hosted")
	if hosted {
		if _, err := resolveHostedConfig(); err != nil {
			log.Fatalf("hosted configuration: %v", err)
		}
	}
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
	if strings.EqualFold(strings.TrimSpace(os.Getenv("NCS_MODE")), "local") {
		if _, err := auth.EnsureLocalOwner(ctx, sqlDB); err != nil {
			cancel()
			log.Fatal("unable to initialize local identity")
		}
	}
	cancel()

	var handler http.Handler
	if hosted {
		var stopHosted func()
		handler, stopHosted, err = setupHosted(context.Background(), sqlDB, backend, box)
		if err != nil {
			log.Fatal("unable to initialize hosted authentication; verify issuer and configuration")
		}
		defer stopHosted()
	} else {
		svc := servers.NewService(servers.NewSQLStoreBackend(sqlDB, backend), box)
		svc.SetIconDir(servers.IconDirectory(cfg.SQLitePath))
		pool := svc.Pool()
		defer pool.DisconnectAll()

		aiStore := ai.NewStore(sqlDB, box)
		executionService, executionAccess, stopExecutionMaintenance := setupExecution(sqlDB, box, svc, aiStore)
		defer stopExecutionMaintenance()
		if executionService != nil {
			defer executionService.Close()
		}
		files := filesystem.New(pool)
		handler = api.New(
			svc,
			metrics.NewCollector(pool),
			files,
			archive.New(pool, files.List),
			terminal.New(pool),
		).WithAI(ai.NewHandler(aiStore, ai.NewChatProvider(), func() bool {
			return os.Getenv("NOCODE_AI_ENABLED") != "0" && (strings.TrimSpace(os.Getenv("NOCODE_LOCAL_AUTH_TOKEN")) != "" || os.Getenv("NOCODE_AI_TRUSTED_PROXY") == "1" || api.WebGatewayEnabled())
		}).WithTargetResolver(func(ctx context.Context, id string) (string, bool, error) {
			server, err := svc.Get(ctx, id)
			return server.Name, server.Connected, err
		}).WithExecution(executionService, executionAccess)).Handler()

		handler = api.WithWebGateway(handler)
	}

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
