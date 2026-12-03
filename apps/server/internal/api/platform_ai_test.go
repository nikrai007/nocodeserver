package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nocodeserver/server/internal/ai"
	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
)

func TestPlatformAIHTTPAuthorizationAndSafeContracts(t *testing.T) {
	for _, backend := range []db.StorageBackend{db.StorageSQLite, db.StoragePostgres} {
		t.Run(string(backend), func(t *testing.T) {
			t.Setenv("NOCODE_AI_ALLOWED_HOSTS", "api.openai.com")
			t.Setenv("NOCODE_AI_ENABLED", "1")
			database := ownedAPIDatabase(t, backend)
			ctx := context.Background()
			if err := db.MigrateBackend(ctx, database, backend); err != nil {
				t.Fatal(err)
			}
			if _, err := database.Exec(`INSERT INTO users(id,kind,created_at) VALUES('admin','hosted',1),('member','hosted',1)`); err != nil {
				t.Fatal(err)
			}
			if _, err := database.Exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('admin','platform_admin',1)`); err != nil {
				t.Fatal(err)
			}
			box, err := crypto.New(strings.Repeat("ab", 32))
			if err != nil {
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
			handler, err := NewPlatformAIHTTP(database, box, sessions)
			if err != nil {
				t.Fatal(err)
			}
			txns, err := auth.NewLoginTransactions(database, box, nil)
			if err != nil {
				t.Fatal(err)
			}
			login, err := auth.NewLoginHTTP(sessions, txns, hostedProvider{})
			if err != nil {
				t.Fatal(err)
			}
			router, err := NewHostedRouter(sessions, login, 1, time.Minute, func(string) (http.Handler, func(), error) {
				t.Fatal("platform route allocated owner runtime")
				return nil, nil, nil
			}, handler)
			if err != nil {
				t.Fatal(err)
			}
			defer router.Close()
			tokens := map[string]string{}
			for _, user := range []string{"admin", "member"} {
				tokens[user], err = store.Issue(ctx, user)
				if err != nil {
					t.Fatal(err)
				}
			}
			request := func(method, path, user, body, expected, origin string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, "https://ncs.example"+path, strings.NewReader(body))
				if user != "" {
					r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: tokens[user]})
				}
				if origin != "" {
					r.Header.Set("Origin", origin)
				}
				if expected != "" {
					r.Header.Set("X-NCS-Expected-User", expected)
				}
				r.Header.Set("X-User-ID", "admin")
				r.Header.Set("X-Role", "platform_admin")
				w := httptest.NewRecorder()
				router.ServeHTTP(w, r)
				if strings.Contains(w.Body.String(), "platform-private-key") || strings.Contains(w.Body.String(), "apiKey") {
					t.Fatal("platform key leaked")
				}
				noStore := false
				for _, directive := range strings.Split(w.Header().Get("Cache-Control"), ",") {
					if strings.TrimSpace(directive) == "no-store" {
						noStore = true
					}
				}
				if !noStore {
					t.Fatal("cacheable platform response")
				}
				return w
			}
			for _, path := range []string{"/api/admin/ai/platform", "/api/admin/ai/eligibility/member"} {
				if w := request("GET", path, "", "", "", ""); w.Code != 401 {
					t.Fatal(w.Code)
				}
				if w := request("GET", path, "member", "", "", ""); w.Code != 403 {
					t.Fatal("ordinary admin read", w.Code)
				}
				if w := request("PUT", path, "member", "{}", "", "https://ncs.example"); w.Code != 403 {
					t.Fatal("ordinary admin write", w.Code)
				}
			}
			if w := request("GET", "/api/ai/platform", "member", "", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"available":false`) {
				t.Fatal("automatic availability", w.Code, w.Body.String())
			}
			body := `{"revision":"","enabled":true,"endpoint":"https://api.openai.com/v1/chat/completions","model":"test-model","apiKey":"platform-private-key"}`
			if w := request("PUT", "/api/admin/ai/platform", "admin", body, "", ""); w.Code != 403 {
				t.Fatal("missing origin accepted", w.Code)
			}
			w := request("PUT", "/api/admin/ai/platform", "admin", body, "admin", "https://ncs.example")
			var config ai.PlatformConfig
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &config) != nil || config.Revision == "" || !config.Configured {
				t.Fatalf("save platform: %d %s", w.Code, w.Body.String())
			}
			if w := request("PUT", "/api/admin/ai/platform", "admin", body, "", "https://ncs.example"); w.Code != 409 {
				t.Fatal("stale config accepted", w.Code)
			}
			if w := request("GET", "/api/admin/ai/platform", "admin", "", "", ""); w.Code != 200 {
				t.Fatal(w.Code)
			}
			grant := `{"revision":"","eligible":true,"requestLimit":2}`
			if w := request("PUT", "/api/admin/ai/eligibility/member", "admin", grant, "", "https://ncs.example"); w.Code != 200 {
				t.Fatal("grant failed", w.Code, w.Body.String())
			}
			w = request("GET", "/api/ai/platform", "member", "", "member", "")
			var available ai.PlatformAvailability
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &available) != nil || !available.Available || available.RequestsRemaining != 2 || available.Model != "test-model" {
				t.Fatalf("availability: %d %s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "endpoint") {
				t.Fatal("user availability exposes endpoint")
			}
			if w := request("GET", "/api/ai/platform?userId=admin", "member", "", "", ""); w.Code != 400 {
				t.Fatal("owner selector accepted", w.Code)
			}
			if w := request("GET", "/api/ai/platform", "member", "", "admin", ""); w.Code != 401 {
				t.Fatal("stale workspace accepted", w.Code)
			}
			if _, err := store.Read(ctx, tokens["member"]); err != nil {
				t.Fatal("workspace mismatch revoked current login", err)
			}
			for _, invalid := range []string{grant + `{}`, `{"eligible":true,"requestLimit":2,"requestsUsed":0}`, `{"userId":"admin"}`} {
				if w := request("PUT", "/api/admin/ai/eligibility/member", "admin", invalid, "", "https://ncs.example"); w.Code != 400 {
					t.Fatal("invalid grant accepted", w.Code)
				}
			}
			if w := request("GET", "/api/admin/ai/eligibility/missing", "admin", "", "", ""); w.Code != 404 {
				t.Fatal("unknown target", w.Code)
			}
			var audits int
			if err := database.QueryRow(`SELECT COUNT(*) FROM admin_audit`).Scan(&audits); err != nil || audits != 2 {
				t.Fatalf("mutation audit count %d: %v", audits, err)
			}
			if _, err := database.Exec(`DELETE FROM user_roles WHERE user_id='admin'`); err != nil {
				t.Fatal(err)
			}
			if w := request("GET", "/api/admin/ai/platform", "admin", "", "", ""); w.Code != 403 {
				t.Fatal("role cached", w.Code)
			}
		})
	}
}
