package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
)

type hostedProvider struct{}

func (hostedProvider) AuthURL(string, string, string) string {
	return "https://identity.example/authorize"
}
func (hostedProvider) Exchange(context.Context, string, string, string, int64) (auth.VerifiedIdentity, error) {
	return auth.VerifiedIdentity{}, errors.New("not used")
}

func hostedRouterTest(t *testing.T, capacity int, factory func(string) (http.Handler, func(), error)) (*HostedRouter, map[string]string, *atomic.Int64) {
	t.Helper()
	database, err := db.OpenConfig(db.Config{Backend: db.StorageSQLite, SQLitePath: filepath.Join(t.TempDir(), "hosted.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.MigrateBackend(context.Background(), database, db.StorageSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users(id,kind,created_at) VALUES('alice','hosted',1),('bob','hosted',1)`); err != nil {
		t.Fatal(err)
	}
	clock := &atomic.Int64{}
	clock.Store(2000000000)
	now := func() time.Time { return time.Unix(clock.Load(), 0) }
	store, err := auth.NewStoreWithIdleTimeout(database, 24*time.Hour, time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := auth.NewHTTP(store, "https://ncs.example")
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.New(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	txns, err := auth.NewLoginTransactions(database, cipher, now)
	if err != nil {
		t.Fatal(err)
	}
	login, err := auth.NewLoginHTTP(sessions, txns, hostedProvider{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHostedRouter(sessions, login, capacity, time.Minute, factory)
	if err != nil {
		t.Fatal(err)
	}
	h.now = now
	t.Cleanup(h.Close)
	tokens := map[string]string{}
	for _, owner := range []string{"alice", "bob"} {
		tokens[owner], err = store.Issue(context.Background(), owner)
		if err != nil {
			t.Fatal(err)
		}
	}
	return h, tokens, clock
}

func hostedRequest(handler http.Handler, path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "https://ncs.example"+path, nil)
	if token != "" {
		r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestHostedRouterOwnerIsolationAndCapacity(t *testing.T) {
	created := []string{}
	closed := map[string]int{}
	h, tokens, clock := hostedRouterTest(t, 1, func(owner string) (http.Handler, func(), error) {
		created = append(created, owner)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(owner)) }), func() { closed[owner]++ }, nil
	})
	if w := hostedRequest(h, "/api/servers?owner=bob", ""); w.Code != 401 || len(created) != 0 {
		t.Fatal("unauthenticated cache allocation")
	}
	if w := hostedRequest(h, "/api/servers?owner=bob", tokens["alice"]); w.Code != 200 || w.Body.String() != "alice" {
		t.Fatal("owner came from request parameters")
	}
	if w := hostedRequest(h, "/api/servers", tokens["bob"]); w.Code != 503 || len(created) != 1 {
		t.Fatal("capacity exceeded")
	}
	if w := hostedRequest(h, "/api/auth/session", tokens["bob"]); w.Code != 200 || len(created) != 1 {
		t.Fatal("session route allocated owner runtime")
	}
	preferencesRequest := httptest.NewRequest("GET", "https://ncs.example/api/preferences", nil)
	preferencesRequest.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: tokens["bob"]})
	preferencesRequest.Header.Set("X-NCS-Expected-User", "bob")
	preferencesResponse := httptest.NewRecorder()
	h.ServeHTTP(preferencesResponse, preferencesRequest)
	if preferencesResponse.Code != 200 || len(created) != 1 {
		t.Fatal("preference route allocated owner runtime")
	}
	clock.Add(60)
	h.Prune()
	if closed["alice"] != 1 {
		t.Fatal("idle runtime not disposed")
	}
	if w := hostedRequest(h, "/api/servers", tokens["bob"]); w.Code != 200 || w.Body.String() != "bob" {
		t.Fatal("new owner runtime failed")
	}
	h.Close()
	h.Close()
	if closed["bob"] != 1 {
		t.Fatal("shutdown cleanup not exactly once")
	}
	if w := hostedRequest(h, "/api/servers", tokens["alice"]); w.Code != 503 {
		t.Fatal("request accepted after shutdown")
	}
}

func TestHostedRouterActiveRequestNotEvictedAndShutdownCloses(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	var closeOnce sync.Once
	var closes atomic.Int64
	h, tokens, clock := hostedRouterTest(t, 1, func(owner string) (http.Handler, func(), error) {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-release; w.WriteHeader(204) }), func() { closes.Add(1); closeOnce.Do(func() { close(release) }) }, nil
	})
	go func() { defer close(done); hostedRequest(h, "/ws/terminal", tokens["alice"]) }()
	<-entered
	clock.Add(120)
	h.Prune()
	if closes.Load() != 0 {
		t.Fatal("active request evicted")
	}
	if w := hostedRequest(h, "/api/servers", tokens["bob"]); w.Code != 503 {
		t.Fatal("active runtime displaced")
	}
	h.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown left active request blocked")
	}
	if closes.Load() != 1 {
		t.Fatal("active runtime not closed once")
	}
}

func TestHostedRouterLoginAdmissionBounded(t *testing.T) {
	h, _, clock := hostedRouterTest(t, 1, func(string) (http.Handler, func(), error) { t.Fatal("login allocated owner"); return nil, nil, nil })
	for i := 0; i < 10; i++ {
		if !h.admitLogin("192.0.2.1:1234") {
			t.Fatal("early peer rejection")
		}
	}
	if h.admitLogin("192.0.2.1:9999") {
		t.Fatal("port bypassed peer budget")
	}
	if h.admitLogin("malformed") {
		t.Fatal("malformed peer accepted")
	}
	for i := 0; i < 110; i++ {
		if !h.admitLogin("192.0.2." + strconv.Itoa(i+2) + ":1234") {
			t.Fatal("early global rejection")
		}
	}
	if h.admitLogin("198.51.100.2:1234") || len(h.peers) > 120 {
		t.Fatal("global budget unbounded")
	}
	clock.Add(60)
	if !h.admitLogin("192.0.2.1:1234") || len(h.peers) != 1 {
		t.Fatal("window did not reset bounded peer state")
	}
	for i := 0; i < 10; i++ {
		r := httptest.NewRequest("POST", "https://ncs.example/api/auth/login", nil)
		r.RemoteAddr = "203.0.113.1:1234"
		r.Header.Set("Origin", "https://ncs.example")
		r.Header.Set("X-Forwarded-For", "different-client")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 303 {
			t.Fatalf("login code=%d", w.Code)
		}
	}
	r := httptest.NewRequest("POST", "https://ncs.example/api/auth/login", nil)
	r.RemoteAddr = "203.0.113.1:1234"
	r.Header.Set("X-Forwarded-For", "new-client")
	r.Header.Set("Origin", "https://ncs.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 429 {
		t.Fatal("forwarded header bypassed budget")
	}
	for i := 0; i < cap(h.loginSlots); i++ {
		h.loginSlots <- struct{}{}
	}
	r = httptest.NewRequest("POST", "https://ncs.example/api/auth/login", nil)
	r.RemoteAddr = "198.51.100.1:1234"
	r.Header.Set("Origin", "https://ncs.example")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatal("in-flight login admission unbounded")
	}
	for i := 0; i < cap(h.loginSlots); i++ {
		<-h.loginSlots
	}
}

func TestHostedRouterFactoryFailureDoesNotConsumeCapacity(t *testing.T) {
	var failedCleanup int
	h, tokens, _ := hostedRouterTest(t, 1, func(string) (http.Handler, func(), error) {
		return nil, func() { failedCleanup++ }, errors.New("private error")
	})
	w := hostedRequest(h, "/api/servers", tokens["alice"])
	if w.Code != 503 || strings.Contains(w.Body.String(), "private error") || len(h.owners) != 0 || failedCleanup != 1 {
		t.Fatal("failed runtime allocation leaked")
	}
	for _, capacity := range []int{0, 4097} {
		if _, err := NewHostedRouter(nil, nil, capacity, time.Minute, nil); err == nil {
			t.Fatal("invalid constructor accepted")
		}
	}
}

func TestHostedLivenessIsPublicAndDoesNotAllocateOwner(t *testing.T) {
	h, _, _ := hostedRouterTest(t, 1, func(string) (http.Handler, func(), error) {
		t.Fatal("liveness allocated owner runtime")
		return nil, nil, nil
	})
	for _, method := range []string{"GET", "HEAD", "POST"} {
		r := httptest.NewRequest(method, "https://ncs.example/healthz", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		want := 200
		if method == "POST" {
			want = 405
		}
		if w.Code != want || len(h.owners) != 0 {
			t.Fatalf("%s status=%d owners=%d", method, w.Code, len(h.owners))
		}
		if method == "GET" && w.Body.String() != `{"status":"ok"}` {
			t.Fatal("liveness disclosed extra detail")
		}
		if method == "HEAD" && w.Body.Len() != 0 {
			t.Fatal("HEAD has body")
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable liveness")
		}
	}
	h.Close()
	if w := hostedRequest(h, "/healthz", ""); w.Code != 503 {
		t.Fatal("closed router reported alive")
	}
}
