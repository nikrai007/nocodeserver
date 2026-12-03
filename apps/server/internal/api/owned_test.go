package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nocodeserver/server/internal/ai"
	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
	"nocodeserver/server/internal/servers"
 sshx "nocodeserver/server/internal/ssh"
)

func TestOwnedAPIIsolation(t *testing.T) {
	for _, backend := range []db.StorageBackend{db.StorageSQLite, db.StoragePostgres} {
		t.Run(string(backend), func(t *testing.T) { testOwnedAPIIsolation(t, backend) })
	}
}

func testOwnedAPIIsolation(t *testing.T, backend db.StorageBackend) {
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(knownHosts, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NCS_SSH_KNOWN_HOSTS", knownHosts)
 policy, err := sshx.NewTargetPolicy("203.0.113.0/24", "10.0.0.0/8", "22")
 if err != nil { t.Fatal(err) }
	for _, key := range []string{"NOCODE_LOCAL_AUTH_TOKEN", "NOCODE_DESKTOP", "NOCODE_WEB_UI_URL", "NOCODE_WEB_AUTH_USER", "NOCODE_WEB_AUTH_PASSWORD", "NCS_MODE", "NOCODE_AI_ALLOWED_ORIGINS"} {
		t.Setenv(key, "")
	}
	t.Setenv("NOCODE_AI_ENABLED", "1")
	database := ownedAPIDatabase(t, backend)
	ctx := context.Background()
	if err := db.MigrateBackend(ctx, database, backend); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users(id,kind,created_at) VALUES('a','hosted',1),('b','hosted',1)`); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.New(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := auth.NewStore(database, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := auth.NewHTTP(sessions, "https://ncs.example")
	if err != nil {
		t.Fatal(err)
	}
	handlers := map[string]http.Handler{}
	cookies := map[string]*http.Cookie{}
	cleanups := map[string]func(){}
	stores := map[string]*servers.SQLStore{}
	for _, owner := range []string{"a", "b"} {
		handler, cleanup, err := NewOwnedAPI(database, backend, cipher, owner, boundary, policy)
		if err != nil {
			t.Fatal(err)
		}
		handlers[owner], cleanups[owner] = handler, cleanup
		t.Cleanup(cleanup)
		token, err := sessions.Issue(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		cookieResponse := httptest.NewRecorder()
		if err := boundary.SetSessionCookie(ctx, cookieResponse, token); err != nil {
			t.Fatal(err)
		}
		issued := cookieResponse.Result().Cookies()
		if len(issued) != 1 || !issued[0].Secure || !issued[0].HttpOnly {
			t.Fatal("invalid issued session cookie")
		}
		cookies[owner] = issued[0]
		stores[owner], err = servers.NewOwnedSQLStoreBackend(database, backend, owner)
		if err != nil {
			t.Fatal(err)
		}
		assistant, err := ai.NewOwnedStore(database, cipher, owner)
		if err != nil {
			t.Fatal(err)
		}
		if err := assistant.Save(ctx, ai.Config{Endpoint: "https://" + owner + ".example.test/chat/completions", Model: "model-" + owner}, "private-ai-"+owner); err != nil {
			t.Fatal(err)
		}
	}
	// A loopback sentinel counts any attempted SSH connection. Foreign resources
	// must be rejected before reaching even this local transport.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	var dials atomic.Int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			dials.Add(1)
			conn.Close()
		}
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	for _, owner := range []string{"a", "b"} {
		encrypted, err := cipher.Encrypt("private-ssh-" + owner)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		record := servers.Record{ID: "server-" + owner, Name: "Owned " + owner, Host: "127.0.0.1", Port: port, Username: "test", AuthType: servers.AuthPassword, Status: servers.StatusOffline, CreatedAt: now, UpdatedAt: now}
		credential := servers.Credential{ID: "credential-" + owner, ServerID: record.ID, AuthType: servers.AuthPassword, EncryptedSecret: encrypted, CreatedAt: now, UpdatedAt: now}
		if err := stores[owner].Create(ctx, record, credential); err != nil {
			t.Fatal(err)
		}
	}
	request := func(handlerOwner, sessionOwner, method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "https://ncs.example"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://ncs.example")
		req.Header.Set("X-NCS-Operator", "b")
		if sessionOwner != "" {
			req.AddCookie(cookies[sessionOwner])
		}
		response := httptest.NewRecorder()
		handlers[handlerOwner].ServeHTTP(response, req)
		for _, secret := range []string{"private-ssh-a", "private-ssh-b", "private-ai-a", "private-ai-b", "changed-secret", "new-test-secret", cookies["a"].Value, cookies["b"].Value} {
			if strings.Contains(response.Body.String(), secret) {
				t.Fatal("credential or session token leaked")
			}
		}
		return response
	}
	expect := func(response *httptest.ResponseRecorder, want int) {
		t.Helper()
		if response.Code != want {
			t.Fatalf("status=%d want=%d body=%s", response.Code, want, response.Body.String())
		}
	}
	expect(request("a", "", http.MethodGet, "/api/servers", nil), 401)
	expect(request("a", "b", http.MethodGet, "/healthz", nil), 403)
	expect(request("b", "a", http.MethodGet, "/api/servers/server-b", nil), 403)
	for _, owner := range []string{"a", "b"} {
		response := request(owner, owner, http.MethodGet, "/api/servers", nil)
		expect(response, 200)
		var result struct {
			Servers []servers.Public `json:"servers"`
		}
		if json.Unmarshal(response.Body.Bytes(), &result) != nil || len(result.Servers) != 1 || result.Servers[0].ID != "server-"+owner {
			t.Fatal("server list escaped owner scope")
		}
		expect(request(owner, owner, http.MethodGet, "/api/servers/server-"+owner, nil), 200)
		response = request(owner, owner, http.MethodGet, "/api/ai/config", nil)
		expect(response, 200)
		var config ai.Config
		if json.Unmarshal(response.Body.Bytes(), &config) != nil || config.Model != "model-"+owner {
			t.Fatal("AI default escaped owner scope")
		}
		response = request(owner, owner, http.MethodGet, "/api/ai/execution/capabilities", nil)
		expect(response, 200)
		var capability struct {
			Available bool `json:"available"`
		}
		if json.Unmarshal(response.Body.Bytes(), &capability) != nil || capability.Available {
			t.Fatal("execution unexpectedly enabled")
		}
	}
	before, err := stores["b"].GetCredential(ctx, "server-b")
	if err != nil {
		t.Fatal(err)
	}
	forged := map[string]any{"name": "forged", "host": "127.0.0.1", "port": port, "username": "test", "authType": "password", "password": "changed-secret"}
	for _, test := range []struct {
		method, path string
		body         any
		status       int
	}{
		{"GET", "/api/servers/server-b", nil, 404},
		{"PUT", "/api/servers/server-b", forged, 404},
		{"DELETE", "/api/servers/server-b", nil, 404},
		{"POST", "/api/servers/server-b/test-connection", nil, 404},
		{"POST", "/api/servers/server-b/connect", nil, 404},
		{"POST", "/api/servers/server-b/disconnect", nil, 404},
		{"GET", "/api/servers/server-b/status", nil, 404},
		{"GET", "/api/servers/server-b/icon", nil, 404},
		{"GET", "/api/files?serverId=server-b&path=/", nil, 404},
		{"GET", "/api/files/read?serverId=server-b&path=/private.txt", nil, 404},
		{"GET", "/api/files/download?serverId=server-b&path=/private.txt", nil, 404},
		{"GET", "/api/server/metrics?serverId=server-b", nil, 404},
		{"GET", "/api/domains?serverId=server-b", nil, 404},
		{"GET", "/ws/terminal?serverId=server-b", nil, 503},
		{"POST", "/api/files/transfer", map[string]any{"fromServerId": "server-a", "toServerId": "server-b", "from": "/source.txt", "toDir": "/"}, 404},
		{"POST", "/api/files/transfer", map[string]any{"fromServerId": "server-b", "toServerId": "server-a", "from": "/source.txt", "toDir": "/"}, 404},
		{"GET", "/api/files/extract/foreign-job?serverId=server-b", nil, 404},
		{"POST", "/api/files/extract/foreign-job/resolve", map[string]any{"serverId": "server-b", "policy": "skip"}, 404},
		{"DELETE", "/api/files/extract/foreign-job?serverId=server-b", nil, 404},
	} {
		response := request("a", "a", test.method, test.path, test.body)
		if response.Code != test.status {
			t.Fatalf("%s %s: status=%d want=%d body=%s", test.method, test.path, response.Code, test.status, response.Body.String())
		}
	}
	if dials.Load() != 0 {
		t.Fatal("foreign operation attempted an SSH connection")
	}
	after, err := stores["b"].GetCredential(ctx, "server-b")
	if err != nil || after.EncryptedSecret != before.EncryptedSecret {
		t.Fatal("foreign credentials changed")
	}
	record, err := stores["b"].Get(ctx, "server-b")
	if err != nil || record.Name != "Owned b" {
		t.Fatal("foreign record changed")
	}
	// Valid create preserves shared handler behavior, including its connection test
	// against only our local sentinel; owner comes from the factory, never JSON.
	created := request("a", "a", "POST", "/api/servers", map[string]any{"name": "Created", "host": "127.0.0.1", "port": port, "username": "test", "authType": "password", "password": "new-test-secret", "ownerId": "b"})
	expect(created, 201)
	var item servers.Public
	if json.Unmarshal(created.Body.Bytes(), &item) != nil || item.ID == "" {
		t.Fatal("create failed")
	}
	if _, err := stores["a"].Get(ctx, item.ID); err != nil {
		t.Fatal("created server not owned by session")
	}
	if _, err := stores["b"].Get(ctx, item.ID); err == nil {
		t.Fatal("browser selected foreign owner")
	}
	update := map[string]any{"name": "Renamed", "host": "127.0.0.1", "port": port, "username": "test", "authType": "password"}
	expect(request("a", "a", "PUT", "/api/servers/"+item.ID, update), 200)
	// Create/update/connect must be denied by destination policy before the
	// loopback sentinel sees any socket; otherwise a dropped TargetPolicy would
	// silently reintroduce an unguarded dial path.
	expect(request("a", "a", "POST", "/api/servers/"+item.ID+"/connect", nil), 502)
	if dials.Load() != 0 {
		t.Fatal("hosted create/update/connect bypassed SSH destination policy")
	}
	expect(request("a", "a", "DELETE", "/api/servers/"+item.ID, nil), 200)
	if _, err := stores["a"].GetCredential(ctx, item.ID); err == nil {
		t.Fatal("deleted server retained accessible credential")
	}
	req := httptest.NewRequest("GET", "https://ncs.example/api/servers", nil)
	req.AddCookie(cookies["a"])
	req.Header.Set("Origin", "https://foreign.example")
	response := httptest.NewRecorder()
	handlers["a"].ServeHTTP(response, req)
	expect(response, 403)
	cleanups["a"]()
	cleanups["a"]()
	expect(request("a", "a", "GET", "/api/servers", nil), 503)
	expect(request("b", "b", "GET", "/api/servers", nil), 200)
	if _, _, err := NewOwnedAPI(database, backend, cipher, "", boundary, policy); err == nil {
		t.Fatal("empty owner accepted")
	}
	if _, _, err := NewOwnedAPI(database, backend, cipher, "a", boundary, nil); err == nil {
		t.Fatal("owned API accepted nil SSH destination policy")
	}
	t.Setenv("NCS_SSH_KNOWN_HOSTS", "")
	if _, _, err := NewOwnedAPI(database, backend, cipher, "a", boundary, policy); err == nil {
		t.Fatal("owned API accepted missing SSH trust file")
	}
	t.Setenv("NCS_SSH_KNOWN_HOSTS", knownHosts)
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "legacy-token")
	if _, _, err := NewOwnedAPI(database, backend, cipher, "a", boundary, policy); err == nil {
		t.Fatal("mixed authentication accepted")
	}
	expect(request("b", "b", "GET", "/api/servers", nil), 503)
}

func ownedAPIDatabase(t *testing.T, backend db.StorageBackend) *sql.DB {
	t.Helper()
	cfg := db.Config{Backend: backend, SQLitePath: filepath.Join(t.TempDir(), "owned-api.db")}
	if backend == db.StoragePostgres {
		raw := os.Getenv("NCS_TEST_IDENTITY_DATABASE_URL")
		if raw == "" {
			t.Skip("requires disposable PostgreSQL auth_test DSN")
		}
		u, err := url.Parse(raw)
		if err != nil || u.Path != "/auth_test" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "host.docker.internal") {
			t.Fatal("only disposable loopback auth_test allowed")
		}
		admin, err := db.OpenConfig(db.Config{Backend: backend, PostgresURL: raw})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { admin.Close() })
		schema := fmt.Sprintf("ncs_api_%d", time.Now().UnixNano())
		if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
				t.Error(err)
			}
		})
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		cfg.PostgresURL = u.String()
	}
	database, err := db.OpenConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}
