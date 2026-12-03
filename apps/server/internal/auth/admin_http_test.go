package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocodeserver/server/internal/logging"
)

func TestAdminHTTPRoleStatusAndRedaction(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprint(postgres), func(t *testing.T) {
			db := sessionDB(t, postgres)
			now := time.Unix(100000, 0)
			store, err := NewStore(db, time.Hour, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			sessions, err := NewHTTP(store, "https://ncs.example")
			if err != nil {
				t.Fatal(err)
			}
			handler, err := NewAdminHTTP(sessions)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			admin, err := store.Issue(ctx, "owner")
			if err != nil {
				t.Fatal(err)
			}
			ordinary, err := store.Issue(ctx, "other")
			if err != nil {
				t.Fatal(err)
			}
			exec := func(query string) {
				t.Helper()
				if _, err := db.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('owner','platform_admin',1)`)
			exec(`INSERT INTO users(id,kind,created_at,disabled_at) VALUES('disabled','hosted',2,3),('local','local',2,NULL)`)
			exec(`INSERT INTO admin_audit(id,action,target_user_id,summary,created_at) VALUES('audit','assign-legacy','owner','secret-resource-and-private-summary',1)`)
			request := func(method, path, token, origin string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, "https://ncs.example"+path, nil)
				if token != "" {
					r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
				}
				if origin != "" {
					r.Header.Set("Origin", origin)
				}
				r.Header.Set("X-User-ID", "owner")
				r.Header.Set("X-Role", "platform_admin")
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				return w
			}
			for _, path := range []string{"/api/admin/users", "/api/admin/audit"} {
				if w := request("GET", path, "", ""); w.Code != 401 {
					t.Fatal("unauthenticated admin", w.Code)
				}
				if w := request("GET", path, ordinary, ""); w.Code != 403 {
					t.Fatal("role spoof bypass", w.Code)
				}
			}
			w := request("GET", "/api/admin/users?limit=1", admin, "")
			var page struct {
				Users []struct {
					ID         string `json:"id"`
					DisabledAt *int64 `json:"disabledAt"`
				} `json:"users"`
				NextCursor string `json:"nextCursor"`
			}
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page.Users) != 1 || page.Users[0].ID != "disabled" || page.Users[0].DisabledAt == nil || page.NextCursor != "disabled" {
				t.Fatalf("first page: %d %s", w.Code, w.Body.String())
			}
			w = request("GET", "/api/admin/users?limit=2&after="+page.NextCursor, admin, "")
			page.NextCursor = ""
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page.Users) != 2 || page.Users[0].ID != "other" || page.Users[1].ID != "owner" || page.NextCursor != "" {
				t.Fatalf("second page: %d %s", w.Code, w.Body.String())
			}
			if w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "local") {
				t.Fatal("unsafe account response")
			}
			w = request("GET", "/api/admin/audit", admin, "")
			if w.Code != 200 || strings.Contains(w.Body.String(), "summary") || strings.Contains(w.Body.String(), "secret-resource") || !strings.Contains(w.Body.String(), "assign-legacy") {
				t.Fatalf("audit response: %d %s", w.Code, w.Body.String())
			}
			for _, query := range []string{"limit=0", "limit=101", "limit=1&limit=2", "ownerId=owner", "after=%00", "limit=%zz"} {
				if w := request("GET", "/api/admin/users?"+query, admin, ""); w.Code != 400 {
					t.Fatalf("invalid query %q accepted: %d", query, w.Code)
				}
			}
			if w := request("POST", "/api/admin/users", admin, "https://ncs.example"); w.Code != 405 {
				t.Fatal("unexpected mutation endpoint", w.Code)
			}
			if w := request("GET", "/api/admin/users", admin, "https://foreign.example"); w.Code != 403 {
				t.Fatal("cross origin admin", w.Code)
			}
			exec(`DELETE FROM user_roles WHERE user_id='owner'`)
			if w := request("GET", "/api/admin/users", admin, ""); w.Code != 403 {
				t.Fatal("stale cached role", w.Code)
			}
			exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('owner','platform_admin',1)`)
			exec(`UPDATE users SET disabled_at=1 WHERE id='owner'`)
			if w := request("GET", "/api/admin/users", admin, ""); w.Code != 401 {
				t.Fatal("disabled admin", w.Code)
			}
			exec(`UPDATE users SET disabled_at=NULL WHERE id='owner'`)
			if err := store.Revoke(ctx, admin); err != nil {
				t.Fatal(err)
			}
			if w := request("GET", "/api/admin/users", admin, ""); w.Code != 401 {
				t.Fatal("revoked admin", w.Code)
			}
		})
	}
}

func TestAdminHTTPAccountMutations(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprint(postgres), func(t *testing.T) {
			db := sessionDB(t, postgres)
			store, err := NewStore(db, time.Hour, nil)
			if err != nil {
				t.Fatal(err)
			}
			sessions, err := NewHTTP(store, "https://ncs.example")
			if err != nil {
				t.Fatal(err)
			}
			handler, err := NewAdminHTTP(sessions)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			admin, err := store.Issue(ctx, "owner")
			if err != nil {
				t.Fatal(err)
			}
			victim, err := store.Issue(ctx, "other")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('owner','platform_admin',1)`); err != nil {
				t.Fatal(err)
			}
			request := func(method, path, token, origin string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, "https://ncs.example"+path, nil)
				if token != "" {
					r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
				}
				if origin != "" {
					r.Header.Set("Origin", origin)
				}
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				return w
			}
			if w := request("POST", "/api/admin/users/other/disable", admin, "https://ncs.example"); w.Code != 200 || !strings.Contains(w.Body.String(), `"sessionsRevoked":1`) {
				t.Fatalf("disable: %d %s", w.Code, w.Body.String())
			}
			// The account's own middleware must reject the cached session next request.
			if w := request("GET", "/api/admin/audit", victim, ""); w.Code != 401 {
				t.Fatal("cached session survived disable", w.Code)
			}
			var disabledAt int64
			if err := db.QueryRow(`SELECT disabled_at FROM users WHERE id='other'`).Scan(&disabledAt); err != nil || disabledAt == 0 {
				t.Fatal("account not disabled", err)
			}
			if w := request("POST", "/api/admin/users/other/disable", admin, "https://ncs.example"); w.Code != 200 || !strings.Contains(w.Body.String(), `"alreadyDisabled":true`) {
				t.Fatal("idempotent disable not reported", w.Code, w.Body.String())
			}
			if w := request("POST", "/api/admin/users/other/enable", admin, "https://ncs.example"); w.Code != 200 {
				t.Fatalf("enable: %d %s", w.Code, w.Body.String())
			}
			fresh, err := store.Issue(ctx, "other")
			if err != nil {
				t.Fatal("enabled account could not sign in")
			}
			if w := request("POST", "/api/admin/users/other/revoke-sessions", admin, "https://ncs.example"); w.Code != 200 || !strings.Contains(w.Body.String(), `"sessionsRevoked":1`) {
				t.Fatalf("revoke sessions: %d %s", w.Code, w.Body.String())
			}
			if _, err := store.Read(ctx, fresh); !errors.Is(err, ErrInvalidSession) {
				t.Fatal("revoked session still valid")
			}
			// Every mutation is audited with the acting administrator and bounded summary.
			var events int
			if err := db.QueryRow(`SELECT COUNT(*) FROM admin_audit WHERE target_user_id='other' AND action IN ('disable-user','enable-user','revoke-sessions')`).Scan(&events); err != nil || events != 4 {
				t.Fatal("missing mutation audit", events, err)
			}
			var actor string
			if err := db.QueryRow(`SELECT summary FROM admin_audit WHERE action='disable-user' AND target_user_id='other'`).Scan(&actor); err != nil || actor != `{"actor":"owner"}` {
				t.Fatal("mutation audit actor", actor, err)
			}
			// Self-disable is rejected and audited state stays unchanged.
			if w := request("POST", "/api/admin/users/owner/disable", admin, "https://ncs.example"); w.Code != 409 {
				t.Fatal("self-disable accepted", w.Code)
			}
			// Mutations are admin-only, POST-only, origin-checked and ID-validated.
			for _, path := range []string{"/api/admin/users/owner/disable", "/api/admin/users/other/revoke-sessions"} {
				if w := request("POST", path, victim, "https://ncs.example"); w.Code != 401 {
					t.Fatal("non-admin caller mutated account", path, w.Code)
				}
			}
			for _, path := range []string{"/api/admin/users/other/disable", "/api/admin/users/other/revoke-sessions"} {
				if w := request("GET", path, admin, ""); w.Code != 404 {
					t.Fatal("GET mutation accepted", path, w.Code)
				}
			}
			for _, path := range []string{"/api/admin/users/%20/disable", "/api/admin/users/%2e%2e/disable", "/api/admin/users//disable", "/api/admin/users/other/delete", "/api/admin/users/other/disable?x=1", "/api/admin/users/other/disable/extra"} {
				if w := request("POST", path, admin, "https://ncs.example"); w.Code != 404 {
					t.Fatal("invalid mutation path accepted", path, w.Code)
				}
			}
			if w := request("POST", "/api/admin/users/other/disable", admin, "https://foreign.example"); w.Code != 403 {
				t.Fatal("cross-origin mutation accepted", w.Code)
			}
			if w := request("POST", "/api/admin/users/missing/disable", admin, "https://ncs.example"); w.Code != 409 {
				t.Fatal("unknown account mutated", w.Code)
			}
			if w := request("GET", "/api/admin/policy", admin, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"sessionIdleSeconds":600`) || strings.Contains(w.Body.String(), "NOCODE_LOG_PATH") {
				t.Fatalf("policy snapshot: %d %s", w.Code, w.Body.String())
			}
			// The reported log policy follows the sink Configure enforced, not a
			// later environment change.
			t.Setenv("NOCODE_LOG_MAX_MB", "7")
			t.Setenv("NOCODE_LOG_BACKUPS", "5")
			if closeLog, err := logging.Configure(""); err != nil { t.Fatal(err) } else { closeLog() }
			containerPolicy := request("GET", "/api/admin/policy", admin, "")
			if containerPolicy.Code != 200 || !strings.Contains(containerPolicy.Body.String(), `"logRetentionScope":"external"`) || !strings.Contains(containerPolicy.Body.String(), `"logMaxMB":null`) || !strings.Contains(containerPolicy.Body.String(), `"logBackups":null`) {
				t.Fatalf("container reports unenforced retention: %d %s", containerPolicy.Code, containerPolicy.Body.String())
			}
			t.Setenv("NOCODE_LOG_PATH", filepath.Join(t.TempDir(), "ncs.log"))
			t.Setenv("NOCODE_LOG_MAX_MB", "4")
			t.Setenv("NOCODE_LOG_BACKUPS", "2")
			if closeLog, err := logging.Configure(os.Getenv("NOCODE_LOG_PATH")); err != nil {
				t.Fatal(err)
			} else {
				defer closeLog()
			}
			t.Setenv("NOCODE_LOG_MAX_MB", "1024")
			t.Setenv("NOCODE_LOG_BACKUPS", "20")
			w := request("GET", "/api/admin/policy", admin, "")
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"logDestination":"file"`) || !strings.Contains(w.Body.String(), `"logMaxMB":4`) || !strings.Contains(w.Body.String(), `"logBackups":2`) {
				t.Fatalf("policy did not report enforced sink: %d %s", w.Code, w.Body.String())
			}
			if err := store.Revoke(ctx, admin); err != nil {
				t.Fatal(err)
			}
			if w := request("POST", "/api/admin/users/other/disable", admin, "https://ncs.example"); w.Code != 401 {
				t.Fatal("revoked admin mutated account", w.Code)
			}
		})
	}
}

func TestAdminHTTPRejectsMissingBoundary(t *testing.T) {
	if _, err := NewAdminHTTP(nil); err == nil {
		t.Fatal("accepted missing session boundary")
	}
}
