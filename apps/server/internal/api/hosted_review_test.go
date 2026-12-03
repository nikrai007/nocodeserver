package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"nocodeserver/server/internal/archive"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nocodeserver/server/internal/auth"
)

func TestHostedReviewInvalidLoginDoesNotStarveCallback(t *testing.T) {
	h, _, _ := hostedRouterTest(t, 1, func(string) (http.Handler, func(), error) { t.Fatal("login allocated owner"); return nil, nil, nil })
	request := func(method, path, origin string) int {
		r := httptest.NewRequest(method, "https://ncs.example"+path, nil)
		r.RemoteAddr = "192.0.2.10:44300"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for i := 0; i < 12; i++ {
		if code := request("GET", "/api/auth/login", ""); code != 405 {
			t.Fatalf("invalid method: %d", code)
		}
		if code := request("POST", "/api/auth/login", "https://foreign.example"); code != 403 {
			t.Fatalf("invalid origin: %d", code)
		}
	}
	if h.admissions != 0 {
		t.Fatal("invalid login consumed admission")
	}
	for i := 0; i < 10; i++ {
		if code := request("POST", "/api/auth/login", "https://ncs.example"); code != 303 {
			t.Fatalf("valid begin: %d", code)
		}
	}
	if code := request("POST", "/api/auth/login", "https://ncs.example"); code != 429 {
		t.Fatalf("begin quota missing: %d", code)
	}
	// Invalid transaction reaches callback validation instead of the begin quota.
	if code := request("GET", "/api/auth/callback?state=state&code=code", ""); code != 401 {
		t.Fatalf("callback starved by begin quota: %d", code)
	}
}

type reviewArchiveRunner struct {
	started chan struct{}
	once    sync.Once
}

func (r *reviewArchiveRunner) Stream(ctx context.Context, _ string, _ string, _ func(string)) ([]byte, error) {
	r.once.Do(func() { close(r.started) })
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestHostedReviewActiveArchiveSurvivesIdleRuntimePrune(t *testing.T) {
	runner := &reviewArchiveRunner{started: make(chan struct{})}
	archives := archive.New(runner, nil)
	defer archives.Close()
	var closes atomic.Int64
	h, tokens, clock := hostedRouterTest(t, 1, func(string) (http.Handler, func(), error) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := archives.StartGuarded("server", "/tmp/input.zip", "", archive.ModeHere, func(ctx context.Context) error { _, err := auth.ValidateRequestSession(r.Context()); return err })
			// Preserve the initiating login context in the validator used by the job.
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			w.WriteHeader(202)
		})
		return &ownedHandler{Handler: handler, archives: archives}, func() { closes.Add(1); archives.Close() }, nil
	})
	if w := hostedRequest(h, "/api/files/extract", tokens["alice"]); w.Code != 202 {
		t.Fatal(w.Code)
	}
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatal("archive did not start")
	}
	clock.Add(60)
	h.Prune()
	if closes.Load() != 0 || !archives.ActiveJobs() {
		t.Fatal("active archive was evicted")
	}
	// Logout still cancels the guarded job, after which idle eviction is allowed.
	logout := httptest.NewRequest("POST", "https://ncs.example/api/auth/logout", nil)
	logout.Header.Set("Origin", "https://ncs.example")
	logout.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: tokens["alice"]})
	response := httptest.NewRecorder()
	h.ServeHTTP(response, logout)
	if response.Code != 204 {
		t.Fatal(response.Code)
	}
	deadline := time.Now().Add(4 * time.Second)
	for archives.ActiveJobs() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if archives.ActiveJobs() {
		t.Fatal("archive survived logout")
	}
	h.Prune()
	if closes.Load() != 1 {
		t.Fatal("cancelled archive pinned runtime")
	}
	h.Close()
	if closes.Load() != 1 {
		t.Fatal("runtime closed twice")
	}
}

func TestHostedReviewOriginAndExpiryRejectBeforeRuntimeAllocation(t *testing.T) {
	var allocations atomic.Int64
	h, tokens, clock := hostedRouterTest(t, 1, func(string) (http.Handler, func(), error) {
		allocations.Add(1)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), func() {}, nil
	})
	for _, upgrade := range []bool{false, true} {
		r := httptest.NewRequest(http.MethodPost, "https://ncs.example/api/servers", nil)
		if upgrade {
			r.Method = http.MethodGet
			r.Header.Set("Upgrade", "websocket")
		}
		r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: tokens["alice"]})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("missing origin accepted: %d", w.Code)
		}
	}
	clock.Add(3600)
	for _, path := range []string{"/api/auth/session", "/api/servers"} {
		if w := hostedRequest(h, path, tokens["alice"]); w.Code != http.StatusUnauthorized {
			t.Fatalf("expired session accepted on %s: %d", path, w.Code)
		}
	}
	if allocations.Load() != 0 {
		t.Fatal("rejected request allocated runtime")
	}
}

func TestHostedAdminRoutesDoNotAllocateRuntime(t *testing.T) {
	h, tokens, _ := hostedRouterTest(t, 1, func(string) (http.Handler, func(), error) {
		t.Fatal("admin route allocated owner runtime")
		return nil, nil, nil
	})
	for _, path := range []string{"/api/admin/users", "/api/admin/audit"} {
		if w := hostedRequest(h, path, ""); w.Code != 401 {
			t.Fatalf("unauthenticated admin=%d", w.Code)
		}
		if w := hostedRequest(h, path, tokens["alice"]); w.Code != 403 {
			t.Fatalf("non-admin=%d", w.Code)
		}
	}
	if len(h.owners) != 0 {
		t.Fatal("admin request allocated runtime")
	}
}
