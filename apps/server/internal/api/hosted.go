package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"nocodeserver/server/internal/auth"
)

type ownedRuntime struct {
	handler  http.Handler
	close    func()
	refs     int
	lastUsed time.Time
}

// HostedRouter owns a bounded registry. An entry's owner never changes, and
// references remain held for the entire request, including WebSocket lifetime.
type HostedRouter struct {
	mu          sync.Mutex
	owners      map[string]*ownedRuntime
	capacity    int
	idle        time.Duration
	closed      bool
	factory     func(string) (http.Handler, func(), error)
	protected   http.Handler
	login       http.Handler
	allowsBegin func(*http.Request) bool
	sessions    http.Handler
	admin       http.Handler
	support     http.Handler
	preferences http.Handler
	ready       func(context.Context) error
	platformAI  http.Handler
	now         func() time.Time
	peers       map[string]int
	window      time.Time
	admissions  int
	loginSlots  chan struct{}
}

func NewHostedRouter(sessions *auth.HTTP, login *auth.LoginHTTP, capacity int, idle time.Duration, factory func(string) (http.Handler, func(), error), platformAI ...http.Handler) (*HostedRouter, error) {
	if len(platformAI) > 1 || (len(platformAI) == 1 && platformAI[0] == nil) {
		return nil, errors.New("at most one configured platform AI handler allowed")
	}
	if sessions == nil || login == nil || factory == nil || capacity < 1 || capacity > 4096 || idle <= 0 {
		return nil, errors.New("hosted router requires authentication, factory, capacity 1..4096, and positive idle lifetime")
	}
	h := &HostedRouter{owners: make(map[string]*ownedRuntime), capacity: capacity, idle: idle, factory: factory, now: time.Now,
		login: login.Handler(), allowsBegin: login.AllowsBegin, sessions: sessions.Handler(), peers: make(map[string]int), loginSlots: make(chan struct{}, 16)}
	h.protected = sessions.Middleware(http.HandlerFunc(h.serveOwner))
	h.ready = sessions.Ready
	if len(platformAI) == 1 {
		h.platformAI = platformAI[0]
	}
	var err error
	h.admin, err = auth.NewAdminHTTP(sessions)
	if err != nil {
		return nil, err
	}
	h.support, err = auth.NewSupportHTTP(sessions)
	if err != nil {
		return nil, err
	}
	h.preferences, err = auth.NewPreferencesHTTP(sessions)
	if err != nil {
		return nil, err
	}
	return h, nil
}

func (h *HostedRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mu.Lock()
	closed := h.closed
	h.mu.Unlock()
	if closed {
		http.Error(w, "workspace unavailable", 503)
		return
	}
	if r.URL.Path == "/api/support" || strings.HasPrefix(r.URL.Path, "/api/support/") {
		h.support.ServeHTTP(w, r)
		return
	}
	if r.URL.Path == "/api/ai/platform" || r.URL.Path == "/api/admin/ai/platform" || strings.HasPrefix(r.URL.Path, "/api/admin/ai/eligibility/") {
		if h.platformAI == nil {
			http.Error(w, "platform AI unavailable", 503)
			return
		}
		h.platformAI.ServeHTTP(w, r)
		return
	}
	switch r.URL.Path {
	case "/readyz":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if h.ready(r.Context()) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{"status":"unavailable"}`))
			}
			return
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"status":"ready"}`))
		}
	case "/healthz":
		// Liveness only: no database/readiness details or owner allocation.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}
	case "/api/auth/login", "/api/auth/callback":
		if r.URL.Path == "/api/auth/login" {
			if !h.allowsBegin(r) {
				h.login.ServeHTTP(w, r)
				return
			}
			if !h.admitLogin(r.RemoteAddr) {
				w.Header().Set("Retry-After", "60")
				http.Error(w, "login temporarily unavailable", http.StatusTooManyRequests)
				return
			}
		}
		select {
		case h.loginSlots <- struct{}{}:
			defer func() { <-h.loginSlots }()
		default:
			http.Error(w, "login temporarily unavailable", 503)
			return
		}
		h.login.ServeHTTP(w, r)
	case "/api/auth/session", "/api/auth/activity", "/api/auth/logout":
		h.sessions.ServeHTTP(w, r)
	case "/api/admin/users", "/api/admin/audit", "/api/admin/policy":
		h.admin.ServeHTTP(w, r)
	case "/api/preferences":
		h.preferences.ServeHTTP(w, r)
	default:
		if strings.HasPrefix(r.URL.Path, "/api/admin/users/") {
			h.admin.ServeHTTP(w, r)
			return
		}
		h.protected.ServeHTTP(w, r)
	}
}

// Socket peers, never forwarded headers, determine admission. Behind a proxy
// all clients share its ten-per-minute budget until trusted proxy policy exists.
// Fixed global admission bounds both bursts (120/minute) and peer-map memory.
func (h *HostedRouter) admitLogin(remote string) bool {
	peer, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	if h.window.IsZero() || !now.Before(h.window.Add(time.Minute)) {
		h.window = now
		h.admissions = 0
		h.peers = make(map[string]int)
	}
	if h.closed || h.admissions >= 120 || h.peers[peer] >= 10 {
		return false
	}
	h.admissions++
	h.peers[peer]++
	return true
}

func (h *HostedRouter) serveOwner(w http.ResponseWriter, r *http.Request) {
	session, ok := auth.RequestSession(r)
	if !ok || session.UserID == "" {
		http.Error(w, "invalid session", 401)
		return
	}
	h.Prune()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		http.Error(w, "workspace unavailable", 503)
		return
	}
	entry := h.owners[session.UserID]
	if entry == nil {
		if len(h.owners) >= h.capacity {
			h.mu.Unlock()
			http.Error(w, "workspace unavailable", 503)
			return
		}
		// ponytail: construction is serialized under the registry lock. The
		// factory must only compose local handlers; slow initialization should
		// move to bounded per-owner initialization if that requirement changes.
		handler, closeRuntime, err := h.factory(session.UserID)
		if err != nil || handler == nil || closeRuntime == nil {
			h.mu.Unlock()
			if closeRuntime != nil {
				closeRuntime()
			}
			http.Error(w, "workspace unavailable", 503)
			return
		}
		entry = &ownedRuntime{handler: handler, close: closeRuntime}
		h.owners[session.UserID] = entry
	}
	entry.refs++
	h.mu.Unlock()
	defer func() { h.mu.Lock(); entry.refs--; entry.lastUsed = h.now(); h.mu.Unlock() }()
	entry.handler.ServeHTTP(w, r)
}

// Prune evicts only inactive entries, never active requests or WebSockets.
// Caller supplies one shared maintenance schedule; the registry starts no timers.
func (h *HostedRouter) Prune() {
	var closeRuntimes []func()
	h.mu.Lock()
	now := h.now()
	for owner, entry := range h.owners {
		if entry.refs == 0 && !now.Before(entry.lastUsed.Add(h.idle)) {
			if jobs, ok := entry.handler.(interface{ ActiveJobs() bool }); ok && jobs.ActiveJobs() {
				continue
			}
			delete(h.owners, owner)
			closeRuntimes = append(closeRuntimes, entry.close)
		}
	}
	h.mu.Unlock()
	for _, closeRuntime := range closeRuntimes {
		closeRuntime()
	}
}

// Close rejects new requests and closes every runtime, including active sockets.
func (h *HostedRouter) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	owners := h.owners
	h.owners = make(map[string]*ownedRuntime)
	h.mu.Unlock()
	for _, entry := range owners {
		entry.close()
	}
}
