package servers

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocodeserver/server/internal/crypto"
	"nocodeserver/server/internal/db"
)

func TestOwnedSQLStore(t *testing.T) {
	for _, backend := range []db.StorageBackend{db.StorageSQLite, db.StoragePostgres} {
		t.Run(string(backend), func(t *testing.T) {
			cfg := db.Config{Backend: backend, SQLitePath: filepath.Join(t.TempDir(), "owned.db")}
			if backend == db.StoragePostgres {
				raw := os.Getenv("NCS_TEST_IDENTITY_DATABASE_URL")
				if raw == "" {
					t.Skip("requires explicit disposable PostgreSQL auth_test DSN")
				}
				u, err := url.Parse(raw)
				if err != nil || u.Path != "/auth_test" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "host.docker.internal") {
					t.Fatal("only disposable loopback auth_test database allowed")
				}
				admin, err := db.OpenConfig(db.Config{Backend: backend, PostgresURL: raw})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { admin.Close() })
				schema := fmt.Sprintf("ncs_owned_%d", time.Now().UnixNano())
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
			ctx := context.Background()
			if err := db.MigrateBackend(ctx, database, backend); err != nil {
				t.Fatal(err)
			}
			if _, err := database.Exec(`INSERT INTO users(id,kind,created_at) VALUES('a','hosted',1),('b','hosted',1)`); err != nil {
				t.Fatal(err)
			}
			a, err := NewOwnedSQLStoreBackend(database, backend, "a")
			if err != nil {
				t.Fatal(err)
			}
			b, err := NewOwnedSQLStoreBackend(database, backend, "b")
			if err != nil {
				t.Fatal(err)
			}
			legacy := NewSQLStoreBackend(database, backend)
			for _, owner := range []string{"", " \t"} {
				if _, err := NewOwnedSQLStoreBackend(database, backend, owner); err == nil {
					t.Fatal("accepted empty owner")
				}
			}
			box, err := crypto.New(strings.Repeat("ab", 32))
			if err != nil {
				t.Fatal(err)
			}
			ciphertext, err := box.Encrypt("test-secret")
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			create := func(store *SQLStore, id string) Record {
				t.Helper()
				rec := Record{ID: id, Name: id, Host: "example.invalid", Port: 22, Username: "operator", AuthType: AuthPassword, Status: StatusUnknown, CreatedAt: now, UpdatedAt: now}
				cred := Credential{ID: id + "-cred", ServerID: id, AuthType: AuthPassword, EncryptedSecret: ciphertext, CreatedAt: now, UpdatedAt: now}
				if err := store.Create(ctx, rec, cred); err != nil {
					t.Fatal(err)
				}
				return rec
			}
			ra, rb, old := create(a, "a-server"), create(b, "b-server"), create(legacy, "legacy")
			svcA, svcB := NewService(a, box), NewService(b, box)
			defer svcA.Pool().DisconnectAll()
			defer svcB.Pool().DisconnectAll()
			if _, err := svcA.Pool().Manager(ra.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := svcB.Pool().Manager(ra.ID); !errors.Is(err, ErrNotFound) {
				t.Fatal("foreign service obtained credentials")
			}
			if _, err := database.Exec(`UPDATE servers SET owner_id='b' WHERE id='a-server'`); err != nil {
				t.Fatal(err)
			}
			if _, err := svcA.Pool().Manager(ra.ID); !errors.Is(err, ErrNotFound) {
				t.Fatal("cached connection bypassed ownership change")
			}
			if _, err := database.Exec(`UPDATE servers SET owner_id='a' WHERE id='a-server'`); err != nil {
				t.Fatal(err)
			}
			for _, pair := range []struct {
				store   *SQLStore
				own     Record
				foreign Record
			}{{a, ra, rb}, {b, rb, ra}} {
				list, err := pair.store.List(ctx)
				if err != nil || len(list) != 1 || list[0].ID != pair.own.ID {
					t.Fatalf("owner list: %+v %v", list, err)
				}
				for _, rec := range []Record{pair.foreign, old} {
					if _, err := pair.store.Get(ctx, rec.ID); !errors.Is(err, ErrNotFound) {
						t.Fatalf("foreign read: %v", err)
					}
					if err := pair.store.Update(ctx, rec); !errors.Is(err, ErrNotFound) {
						t.Fatalf("foreign update: %v", err)
					}
					if err := pair.store.Delete(ctx, rec.ID); !errors.Is(err, ErrNotFound) {
						t.Fatalf("foreign delete: %v", err)
					}
					if _, err := pair.store.GetCredential(ctx, rec.ID); !errors.Is(err, ErrNotFound) {
						t.Fatalf("foreign credential: %v", err)
					}
					if err := pair.store.UpsertCredential(ctx, Credential{ID: "spoof", ServerID: rec.ID, AuthType: AuthPassword, EncryptedSecret: "overwrite", CreatedAt: now, UpdatedAt: now}); !errors.Is(err, ErrNotFound) {
						t.Fatalf("foreign credential write: %v", err)
					}
				}
			}
			spoof := ra
			spoof.ID = "spoof"
			if err := a.Create(ctx, spoof, Credential{ID: "spoof-cred", ServerID: rb.ID}); err == nil {
				t.Fatal("accepted mismatched credential server")
			}
			if _, err := legacy.Get(ctx, "spoof"); !errors.Is(err, ErrNotFound) {
				t.Fatal("failed create left server")
			}
			for _, rec := range []Record{ra, rb, old} {
				cred, err := legacy.GetCredential(ctx, rec.ID)
				if err != nil || cred.EncryptedSecret != ciphertext {
					t.Fatalf("ciphertext changed: %v", err)
				}
			}
			ra.Name = "renamed"
			if err := a.Update(ctx, ra); err != nil {
				t.Fatal(err)
			}
			if got, err := a.Get(ctx, ra.ID); err != nil || got.Name != "renamed" {
				t.Fatalf("own update: %v", err)
			}
			cred, err := a.GetCredential(ctx, ra.ID)
			if err != nil {
				t.Fatal(err)
			}
			cred.EncryptedSecret = "replacement"
			if err := a.UpsertCredential(ctx, cred); err != nil {
				t.Fatal(err)
			}
			if got, err := a.GetCredential(ctx, ra.ID); err != nil || got.EncryptedSecret != "replacement" {
				t.Fatalf("own upsert: %v", err)
			}
			if err := a.Delete(ctx, ra.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := a.GetCredential(ctx, ra.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleted credential remains: %v", err)
			}
			var owner string
			if err := database.QueryRow(`SELECT owner_id FROM servers WHERE id='b-server'`).Scan(&owner); err != nil || owner != "b" {
				t.Fatalf("owner not captured: %q %v", owner, err)
			}
			var nullCount int
			if err := database.QueryRow(`SELECT COUNT(*) FROM servers WHERE id='legacy' AND owner_id IS NULL`).Scan(&nullCount); err != nil || nullCount != 1 {
				t.Fatalf("legacy implicitly assigned: %v", err)
			}
		})
	}
}
