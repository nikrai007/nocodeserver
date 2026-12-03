package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync/atomic"

	"nocodeserver/server/internal/ai"
	"nocodeserver/server/internal/archive"
	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
	"nocodeserver/server/internal/filesystem"
	"nocodeserver/server/internal/metrics"
	"nocodeserver/server/internal/servers"
	sshx "nocodeserver/server/internal/ssh"
	"nocodeserver/server/internal/terminal"
)

type ownedHandler struct {
	http.Handler
	archives *archive.Service
}

func (h *ownedHandler) ActiveJobs() bool { return h.archives.ActiveJobs() }

// NewOwnedAPI builds one immutable owner's services. The caller must obtain the
// owner from verified identity, manage this instance's lifetime, and call cleanup.
// Hosted startup supplies an immutable destination policy before any owner is allocated.
func NewOwnedAPI(database *sql.DB, backend db.StorageBackend, cipher crypto.Cipher, ownerID string, sessions *auth.HTTP, policy *sshx.TargetPolicy) (http.Handler, func(), error) {
	mixedMode := func() bool {
		return DesktopMode() || strings.EqualFold(strings.TrimSpace(os.Getenv("NCS_MODE")), "local") ||
			strings.TrimSpace(os.Getenv("NOCODE_WEB_UI_URL")) != "" || WebGatewayEnabled()
	}
	if policy == nil || sessions == nil || database == nil || cipher == nil || strings.TrimSpace(ownerID) == "" || mixedMode() ||
		(backend != db.StorageSQLite && backend != db.StoragePostgres) {
		return nil, nil, errors.New("owned API requires a verified owner, session boundary, database and cipher without legacy authentication")
	}
	hostKeys, err := sshx.KnownHosts(os.Getenv("NCS_SSH_KNOWN_HOSTS"))
	if err != nil {
		return nil, nil, err
	}
	store, err := servers.NewOwnedSQLStoreBackend(database, backend, ownerID)
	if err != nil {
		return nil, nil, err
	}
	aiStore, err := ai.NewOwnedStore(database, cipher, ownerID)
	if err != nil {
		return nil, nil, err
	}
	platformStore, err := ai.NewPlatformStore(database, cipher)
	if err != nil {
		return nil, nil, err
	}
	service := servers.NewServiceWithSSHPolicy(store, cipher, hostKeys, policy)
	service.SetIconDir(servers.IconDirectory(""))
	pool := service.Pool()
	files := filesystem.New(pool)
	archives := archive.New(pool, files.List)
	assistant := ai.NewHandler(aiStore, ai.NewChatProvider(), func() bool { return os.Getenv("NOCODE_AI_ENABLED") != "0" }).WithPlatform(platformStore).WithTargetResolver(func(ctx context.Context, id string) (string, bool, error) {
		server, err := service.Get(ctx, id)
		return server.Name, server.Connected, err
	})
	handler := New(service, metrics.NewCollector(pool), files, archives, terminal.New(pool)).WithAI(assistant).Handler()
	var closed atomic.Bool
	cleanup := func() {
		if closed.Swap(true) {
			return
		}
		archives.Close()
		pool.Close()
	}
	return &ownedHandler{Handler: sessions.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := auth.RequestSession(r)
		if !ok || session.UserID != ownerID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "workspace unavailable"})
			return
		}
		if closed.Load() || mixedMode() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "workspace unavailable"})
			return
		}
		identity := Identity{Name: ownerID, UserID: ownerID, Kind: IdentityHosted}
		handler.ServeHTTP(w, r.WithContext(withIdentity(r.Context(), identity)))
	})), archives: archives}, cleanup, nil
}
