package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
)

// The support route must be reachable through the real hosted router, must not
// allocate an owner runtime, and must enforce role freshness per request.
func TestHostedSupportRouteEndToEnd(t *testing.T) {
	database, err := db.OpenConfig(db.Config{Backend: db.StorageSQLite, SQLitePath: filepath.Join(t.TempDir(), "support-route.db")})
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
	store, err := auth.NewStore(database, time.Hour, nil)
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
	txns, err := auth.NewLoginTransactions(database, cipher, nil)
	if err != nil {
		t.Fatal(err)
	}
	login, err := auth.NewLoginHTTP(sessions, txns, hostedProvider{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHostedRouter(sessions, login, 1, time.Minute, func(string) (http.Handler, func(), error) {
		t.Fatal("support route allocated owner runtime")
		return nil, nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	token, err := store.Issue(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://ncs.example"+path, nil)
		r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/api/support/users/bob"); w.Code != 403 || strings.Contains(w.Body.String(), `"id"`) {
		t.Fatal("ordinary user read support status", w.Code)
	}
	if _, err := database.Exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('alice','platform_admin',1)`); err != nil {
		t.Fatal(err)
	}
	if w := request("GET", "/api/support/users/bob"); w.Code != 403 {
		t.Fatal("platform admin implicitly granted support", w.Code)
	}
	if _, err := database.Exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('alice','support',1)`); err != nil {
		t.Fatal(err)
	}
	w := request("GET", "/api/support/users/bob")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"bob"`) || strings.Contains(w.Body.String(), "email") {
		t.Fatal("support status read failed", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("support status cacheable")
	}
	if w := request("HEAD", "/api/support/users/bob"); w.Code != 200 {
		t.Fatal("support HEAD rejected", w.Code)
	}
	if w := request("OPTIONS", "/api/support/users/bob"); w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD" {
		t.Fatal("support OPTIONS accepted", w.Code, w.Header().Get("Allow"))
	}
	for _, path := range []string{"/api/support", "/api/support/users", "/api/support/users/", "/api/support/users/bob/extra", "/api/support/users/bob?x=1", "/api/support/users/.", "/api/support/users/.."} {
		if w := request("GET", path); w.Code != 404 {
			t.Fatal("non-exact support path accepted", path, w.Code)
		}
	}
	if w := request("GET", "/api/support/users/alice"); w.Code != 200 {
		t.Fatal("support self-read failed", w.Code)
	}
	if _, err := database.Exec(`DELETE FROM user_roles WHERE user_id='alice'`); err != nil {
		t.Fatal(err)
	}
	if w := request("GET", "/api/support/users/bob"); w.Code != 403 {
		t.Fatal("revoked support role cached in router", w.Code)
	}
	if len(h.owners) != 0 {
		t.Fatal("support requests populated owner registry")
	}
	// Contact read goes through the same router boundary and stays exact-ID only.
	if _, err := database.Exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('alice','support',1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE users SET contact_email='bob@example.test',contact_email_verified_at=2,contact_updated_at=2 WHERE id='bob'`); err != nil {
		t.Fatal(err)
	}
	w = request("GET", "/api/support/users/bob/contact")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"email":"bob@example.test"`) || strings.Contains(w.Body.String(), "role") {
		t.Fatal("support contact read failed", w.Code, w.Body.String())
	}
	for _, path := range []string{"/api/support/users/bob/contact/extra", "/api/support/users/bob/contact?x=1"} {
		if w := request("GET", path); w.Code != 404 {
			t.Fatal("non-exact contact path accepted", path, w.Code)
		}
	}
	// Admin mutations are reachable and bounded; support alone is not admin.
	if w := request("POST", "/api/admin/users/bob/disable"); w.Code != 403 {
		t.Fatal("support role mutated admin account", w.Code)
	}
	if _, err := database.Exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('alice','platform_admin',1)`); err != nil {
		t.Fatal(err)
	}
	mutation := func(path, want string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", "https://ncs.example"+path, nil)
		r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		r.Header.Set("Origin", "https://ncs.example")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if want != "" && !strings.Contains(w.Body.String(), want) {
			t.Fatal("unexpected mutation result", path, w.Code, w.Body.String())
		}
		return w
	}
	if w := mutation("/api/admin/users/bob/disable", `"sessionsRevoked":0`); w.Code != 200 {
		t.Fatal("disable via router failed", w.Code, w.Body.String())
	}
	if w := mutation("/api/admin/users/bob/enable", `"alreadyDisabled":true`); w.Code != 200 {
		t.Fatal("enable via router failed", w.Code, w.Body.String())
	}
	if w := mutation("/api/admin/users/bob/revoke-sessions", `"applied":true`); w.Code != 200 {
		t.Fatal("revoke sessions via router failed", w.Code, w.Body.String())
	}
	r := httptest.NewRequest("GET", "https://ncs.example/api/admin/policy", nil)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"logDestination"`) {
		t.Fatal("policy route unavailable", w.Code, w.Body.String())
	}
	if len(h.owners) != 0 {
		t.Fatal("admin mutations populated owner registry")
	}
}
