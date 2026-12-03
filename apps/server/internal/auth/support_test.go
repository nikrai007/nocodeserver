package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	database "nocodeserver/server/internal/db"
)

func TestSupportRoleStatusAndAudit(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprint(postgres), func(t *testing.T) {
			db := sessionDB(t, postgres)
			ctx := context.Background()
			store, err := NewStore(db, time.Hour, nil)
			if err != nil {
				t.Fatal(err)
			}
			sessions, err := NewHTTP(store, "https://ncs.example")
			if err != nil {
				t.Fatal(err)
			}
			handler, err := NewSupportHTTP(sessions)
			if err != nil {
				t.Fatal(err)
			}
			token, err := store.Issue(ctx, "owner")
			if err != nil {
				t.Fatal(err)
			}
			request := func(method, path string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, "https://ncs.example"+path, nil)
				r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
				r.Header.Set("Origin", "https://ncs.example")
				r.Header.Set("X-Role", "support")
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				return w
			}
			if w := request("GET", "/api/support/users/other"); w.Code != 403 {
				t.Fatal("role spoof accepted", w.Code)
			}
			plan, err := RunSupportRole(ctx, db, "grant-support", "owner", false)
			if err != nil || plan.Applied {
				t.Fatal("dry run failed", err)
			}
			if w := request("GET", "/api/support/users/other"); w.Code != 403 {
				t.Fatal("dry run granted access", w.Code)
			}
			if _, err := RunSupportRole(ctx, db, "grant-support", "owner", true); err != nil {
				t.Fatal(err)
			}
			w := request("GET", "/api/support/users/other")
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"other"`) || strings.Contains(w.Body.String(), "email") || strings.Contains(w.Body.String(), "role") || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("unsafe status", w.Code, w.Body.String())
			}
			var summary string
			if err := db.QueryRow(`SELECT summary FROM admin_audit WHERE action='support.status-read' AND target_user_id='other'`).Scan(&summary); err != nil || summary != `{"actor":"owner"}` {
				t.Fatal("missing bounded audit", summary, err)
			}
			for _, path := range []string{"/api/support/users", "/api/support/users/", "/api/support/users/other?limit=50", "/api/support/users/other/extra", "/api/support/users/missing", "/api/support/users/.", "/api/support/users/.."} {
				if w := request("GET", path); w.Code != 404 {
					t.Fatal("non-exact lookup accepted", path, w.Code)
				}
			}
			if w := request("POST", "/api/support/users/other"); w.Code != 405 {
				t.Fatal("support mutation accepted", w.Code)
			}
			admin, err := NewAdminHTTP(sessions)
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("GET", "https://ncs.example/api/admin/users", nil)
			r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
			w = httptest.NewRecorder()
			admin.ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatal("support became admin", w.Code)
			}
			if _, err := RunSupportRole(ctx, db, "revoke-support", "owner", true); err != nil {
				t.Fatal(err)
			}
			if w := request("GET", "/api/support/users/other"); w.Code != 403 {
				t.Fatal("revoked role cached", w.Code)
			}
			if _, err := RunSupportRole(ctx, db, "grant-support", "owner", true); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`DROP TABLE admin_audit`); err != nil {
				t.Fatal(err)
			}
			if w := request("GET", "/api/support/users/other"); w.Code != 503 || strings.Contains(w.Body.String(), `"id"`) {
				t.Fatal("unaudited data returned", w.Code)
			}
		})
	}
}

func TestSupportContactRead(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprint(postgres), func(t *testing.T) {
			db := sessionDB(t, postgres)
			ctx := context.Background()
			store, err := NewStore(db, time.Hour, nil)
			if err != nil {
				t.Fatal(err)
			}
			sessions, err := NewHTTP(store, "https://ncs.example")
			if err != nil {
				t.Fatal(err)
			}
			handler, err := NewSupportHTTP(sessions)
			if err != nil {
				t.Fatal(err)
			}
			token, err := store.Issue(ctx, "owner")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RunSupportRole(ctx, db, "grant-support", "owner", true); err != nil {
				t.Fatal(err)
			}
			request := func(path string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest("GET", "https://ncs.example"+path, nil)
				r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				return w
			}
			// No snapshot yet: empty contact, never a synthesized address.
			w := request("/api/support/users/other/contact")
			if w.Code != 200 || w.Body.String() != "{\"id\":\"other\",\"email\":\"\",\"name\":\"\",\"emailVerifiedAt\":null,\"updatedAt\":0}\n" {
				t.Fatal("unexpected empty contact", w.Code, w.Body.String())
			}
			// A captured verified snapshot is visible to support.
			if _, err := db.Exec(`UPDATE users SET contact_email='person@example.test',contact_name='Person',contact_email_verified_at=1700000000,contact_updated_at=1700000001 WHERE id='other'`); err != nil {
				t.Fatal(err)
			}
			w = request("/api/support/users/other/contact")
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"email":"person@example.test"`) || !strings.Contains(w.Body.String(), `"emailVerifiedAt":1700000000`) || strings.Contains(w.Body.String(), "role") || strings.Contains(w.Body.String(), "session") || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("unsafe contact", w.Code, w.Body.String())
			}
			var count int
			if err := db.QueryRow(`SELECT COUNT(*) FROM admin_audit WHERE action='support.contact-read' AND target_user_id='other'`).Scan(&count); err != nil || count != 2 {
				t.Fatal("contact reads not audited", count, err)
			}
			for _, path := range []string{"/api/support/users/other/contact/extra", "/api/support/users/other/contact?x=1", "/api/support/users/%20/contact", "/api/support/users/contact"} {
				if w := request(path); w.Code != 404 {
					t.Fatal("non-exact contact path accepted", path, w.Code)
				}
			}
			if w := request("/api/support/users/missing/contact"); w.Code != 404 {
				t.Fatal("unknown contact readable", w.Code)
			}
			r := httptest.NewRequest("POST", "https://ncs.example/api/support/users/other/contact", nil)
			r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
			r.Header.Set("Origin", "https://ncs.example")
			w = httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 405 {
				t.Fatal("contact mutation accepted", w.Code)
			}
			// Revocation removes contact access with the same freshness as status.
			if _, err := RunSupportRole(ctx, db, "revoke-support", "owner", true); err != nil {
				t.Fatal(err)
			}
			if w := request("/api/support/users/other/contact"); w.Code != 403 || strings.Contains(w.Body.String(), "person@example.test") {
				t.Fatal("revoked contact access cached", w.Code)
			}
			if _, err := RunSupportRole(ctx, db, "grant-support", "owner", true); err != nil {
				t.Fatal(err)
			}
			// Audit is required before contact bytes are returned.
			if _, err := db.Exec(`DROP TABLE admin_audit`); err != nil {
				t.Fatal(err)
			}
			if w := request("/api/support/users/other/contact"); w.Code != 503 || strings.Contains(w.Body.String(), "person@example.test") {
				t.Fatal("unaudited contact returned", w.Code, w.Body.String())
			}
		})
	}
}

func TestSupportGrantAuditRollback(t *testing.T) {
	db := sessionDB(t, false)
	ctx := context.Background()
	if _, err := db.Exec(`CREATE TRIGGER reject_support_audit BEFORE INSERT ON admin_audit BEGIN SELECT RAISE(ABORT,'audit failed'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := RunSupportRole(ctx, db, "grant-support", "owner", true); err == nil {
		t.Fatal("unaudited role granted")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM user_roles WHERE role='support'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("grant not rolled back", err)
	}
	if _, err := NewSupportHTTP(nil); err == nil {
		t.Fatal("missing session boundary accepted")
	}
}

func TestSupportMigrationPreservesPlatformAdmins(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprint(postgres), func(t *testing.T) {
			db := sessionDB(t, postgres)
			for _, query := range []string{
				`DROP TABLE user_roles`,
				`CREATE TABLE user_roles(user_id TEXT NOT NULL REFERENCES users(id),role TEXT NOT NULL CHECK(role='platform_admin'),created_at BIGINT NOT NULL,PRIMARY KEY(user_id,role))`,
				`INSERT INTO user_roles VALUES('owner','platform_admin',123)`,
				`DELETE FROM schema_migrations WHERE version>=17`,
			} {
				if _, err := db.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			backend := database.StorageSQLite
			if postgres {
				backend = database.StoragePostgres
			}
			for i := 0; i < 2; i++ {
				if err := database.MigrateBackend(context.Background(), db, backend); err != nil {
					t.Fatal(err)
				}
			}
			var created int64
			if err := db.QueryRow(`SELECT created_at FROM user_roles WHERE user_id='owner' AND role='platform_admin'`).Scan(&created); err != nil || created != 123 {
				t.Fatal("administrator changed", err)
			}
			if _, err := db.Exec(`INSERT INTO user_roles VALUES('owner','support',124)`); err != nil {
				t.Fatal(err)
			}
			for _, query := range []string{`INSERT INTO user_roles VALUES('owner','unknown',1)`, `INSERT INTO user_roles VALUES('missing','support',1)`, `INSERT INTO user_roles VALUES('owner','support',1)`} {
				if _, err := db.Exec(query); err == nil {
					t.Fatal("role constraint missing", query)
				}
			}
		})
	}
}
