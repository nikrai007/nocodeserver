package ai

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"nocodeserver/server/internal/crypto"
	database "nocodeserver/server/internal/db"
)

func ownedAITestStore(t *testing.T, postgres bool) *Store {
	t.Helper()
	if !postgres {
		return testStore(t)
	}
	raw := os.Getenv("NCS_TEST_IDENTITY_DATABASE_URL")
	if raw == "" {
		t.Skip("requires disposable auth_test PostgreSQL DSN")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != "/auth_test" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "host.docker.internal") {
		t.Fatal("only disposable loopback auth_test allowed")
	}
	admin, err := database.OpenConfig(database.Config{Backend: database.StoragePostgres, PostgresURL: raw})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := fmt.Sprintf("ncs_ai_%d", time.Now().UnixNano())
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
	db, err := database.OpenConfig(database.Config{Backend: database.StoragePostgres, PostgresURL: u.String()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.MigrateBackend(context.Background(), db, database.StoragePostgres); err != nil {
		t.Fatal(err)
	}
	box, err := crypto.New(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	return NewStore(db, box)
}

func TestOwnedAIResources(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			legacy := ownedAITestStore(t, postgres)
			ctx := context.Background()
			if _, err := legacy.db.Exec(`INSERT INTO users(id,kind,created_at) VALUES('a','hosted',1),('b','hosted',1)`); err != nil {
				t.Fatal(err)
			}
			a, err := NewOwnedStore(legacy.db, legacy.cipher, "a")
			if err != nil {
				t.Fatal(err)
			}
			b, err := NewOwnedStore(legacy.db, legacy.cipher, "b")
			if err != nil {
				t.Fatal(err)
			}
			config := Config{Endpoint: "https://api.example.test", Model: "test"}
			for i, s := range []*Store{legacy, a, b} {
				if err := s.Save(ctx, config, fmt.Sprintf("private-key-%d", i)); err != nil {
					t.Fatal(err)
				}
			}
			for i, s := range []*Store{legacy, a, b} {
				_, key, err := s.Load(ctx)
				if err != nil || key != fmt.Sprintf("private-key-%d", i) {
					t.Fatalf("default leak: %v", err)
				}
			}
			if err := a.Delete(ctx); err != nil {
				t.Fatal(err)
			}
			if c, _, err := b.Load(ctx); err != nil || !c.Configured {
				t.Fatalf("other default deleted: %v", err)
			}
			config.ID = "new"
			old, err := legacy.saveProfile(ctx, config, "legacy-key")
			if err != nil {
				t.Fatal(err)
			}
			id, err := a.saveProfile(ctx, config, "owner-key")
			if err != nil {
				t.Fatal(err)
			}
			own, key, err := a.LoadProfile(ctx, id)
			if err != nil || key != "owner-key" {
				t.Fatal(err)
			}
			for _, target := range []string{id, old} {
				if _, _, err := b.LoadProfile(ctx, target); !errors.Is(err, sql.ErrNoRows) {
					t.Fatalf("foreign profile read: %v", err)
				}
			}
			own.Name = "forged"
			if _, err := b.saveProfile(ctx, own, "forged-key"); err == nil {
				t.Fatal("foreign profile overwritten")
			}
			if err := b.deleteProfile(ctx, id, own.Revision); !errors.Is(err, sql.ErrNoRows) {
				t.Fatal("foreign profile deleted")
			}
			if _, key, err := a.LoadProfile(ctx, id); err != nil || key != "owner-key" {
				t.Fatal("ciphertext changed")
			}
			handlers := map[*Store]*Handler{}
			for _, s := range []*Store{a, b, legacy} {
				handlers[s] = NewHandler(s, nil, func() bool { return true }).WithTargetResolver(func(context.Context, string) (string, bool, error) { return "Target", false, nil })
			}
			call := func(s *Store, method, path string, body any) *httptest.ResponseRecorder {
				t.Helper()
				raw, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				r := httptest.NewRequest(method, path, bytes.NewReader(raw))
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				handlers[s].ServeHTTP(w, r)
				return w
			}
			if w := call(b, "GET", "/api/ai/profiles", nil); w.Code != 200 || strings.Contains(w.Body.String(), id) || strings.Contains(w.Body.String(), old) {
				t.Fatal("profile list leaked")
			}
			createWidget := func(s *Store) InstalledWidget {
				t.Helper()
				w := call(s, "POST", "/api/ai/widgets", map[string]any{"spec": json.RawMessage(validWidget)})
				if w.Code != 200 {
					t.Fatalf("widget create %d %s", w.Code, w.Body.String())
				}
				var item InstalledWidget
				if err := json.Unmarshal(w.Body.Bytes(), &item); err != nil {
					t.Fatal(err)
				}
				return item
			}
			widget := createWidget(a)
			legacyWidget := createWidget(legacy)
			if w := call(b, "GET", "/api/ai/widgets", nil); w.Code != 200 || strings.Contains(w.Body.String(), widget.ID) || strings.Contains(w.Body.String(), legacyWidget.ID) {
				t.Fatal("widget list leaked")
			}
			path := "/api/ai/widgets/" + widget.ID
			if w := call(b, "GET", path, nil); w.Code != 404 {
				t.Fatal("foreign widget readable")
			}
			for _, method := range []string{"PUT", "DELETE"} {
				if w := call(b, method, path, map[string]any{"spec": json.RawMessage(validWidget), "revision": widget.Revision}); w.Code != 409 {
					t.Fatalf("foreign widget mutation accepted %s %d", method, w.Code)
				}
			}
			if _, err := a.widget(ctx, widget.ID); err != nil {
				t.Fatal("owned widget lost")
			}
			if _, err := legacy.db.Exec(`INSERT INTO servers(id,name,host,username,auth_type,created_at,updated_at,owner_id) VALUES('owned-server','Target','example.invalid','user','password',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,'a')`); err != nil {
				t.Fatal(err)
			}
			notesPath := "/api/ai/server-notes?serverId=owned-server"
			w := call(a, "PUT", notesPath, ServerNotes{Notes: "owner-private-notes"})
			if w.Code != 200 {
				t.Fatalf("notes %d %s", w.Code, w.Body.String())
			}
			notes, err := a.LoadNotes(ctx, "owned-server")
			if err != nil || notes.Notes != "owner-private-notes" {
				t.Fatal(err)
			}
			if _, err := b.LoadNotes(ctx, "owned-server"); !errors.Is(err, sql.ErrNoRows) {
				t.Fatal("foreign notes readable")
			}
			if w := call(b, "PUT", notesPath, ServerNotes{Notes: "forged", Revision: notes.Revision}); w.Code >= 200 && w.Code < 300 {
				t.Fatal("foreign notes overwritten")
			}
			if got, err := a.LoadNotes(ctx, "owned-server"); err != nil || got.Notes != notes.Notes {
				t.Fatal("notes changed")
			}
			var encrypted string
			if err := legacy.db.QueryRow(`SELECT encrypted_notes FROM ai_server_notes WHERE server_id='owned-server'`).Scan(&encrypted); err != nil || strings.Contains(encrypted, notes.Notes) {
				t.Fatal("notes plaintext")
			}
			if _, err := NewOwnedStore(legacy.db, legacy.cipher, " "); err == nil {
				t.Fatal("blank scope accepted")
			}
		})
	}
}
