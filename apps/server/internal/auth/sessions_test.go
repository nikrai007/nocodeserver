package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	database "nocodeserver/server/internal/db"
)

func sessionDB(t *testing.T, postgres bool) *sql.DB {
	t.Helper()
	cfg := database.Config{Backend: database.StorageSQLite, SQLitePath: filepath.Join(t.TempDir(), "sessions.db")}
	if postgres {
		raw := os.Getenv("NCS_TEST_IDENTITY_DATABASE_URL")
		if raw == "" {
			t.Skip("requires explicit disposable PostgreSQL auth_test DSN")
		}
		u, err := url.Parse(raw)
		if err != nil || u.Path != "/auth_test" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "host.docker.internal") {
			t.Fatal("only disposable loopback auth_test database allowed")
		}
		admin, err := database.OpenConfig(database.Config{Backend: database.StoragePostgres, PostgresURL: raw})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { admin.Close() })
		schema := fmt.Sprintf("ncs_sessions_%d", time.Now().UnixNano())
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
		cfg = database.Config{Backend: database.StoragePostgres, PostgresURL: u.String()}
	}
	db, err := database.OpenConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.MigrateBackend(context.Background(), db, cfg.Backend); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,kind,created_at) VALUES('owner','hosted',1),('other','hosted',1)`); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSessions(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		name := "sqlite"
		if postgres {
			name = "postgres"
		}
		t.Run(name, func(t *testing.T) {
			db := sessionDB(t, postgres)
			ctx := context.Background()
			now := time.Unix(100000, 0)
			store, err := NewStore(db, time.Hour, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			issue := func(user string) string {
				t.Helper()
				token, err := store.Issue(ctx, user)
				if err != nil {
					t.Fatal(err)
				}
				return token
			}
			invalid := func(token string) {
				t.Helper()
				if _, err := store.Read(ctx, token); !errors.Is(err, ErrInvalidSession) {
					t.Fatalf("read should reject: %v", err)
				}
				if err := store.Activity(ctx, token); !errors.Is(err, ErrInvalidSession) {
					t.Fatalf("activity should reject: %v", err)
				}
			}
			token := issue("owner")
			var stored string
			if err := db.QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored); err != nil || stored == token || len(stored) != 64 {
				t.Fatalf("not a hash: %v", err)
			}
			// A fresh store instance recovers a persisted session without in-memory state.
			restarted, _ := NewStore(db, time.Hour, func() time.Time { return now })
			if session, err := restarted.Read(ctx, token); err != nil || session.UserID != "owner" {
				t.Fatalf("restart read: %v", err)
			}
			now = now.Add(599 * time.Second)
			if session, err := store.Read(ctx, token); err != nil || session.LastActivityAt != 100000 {
				t.Fatalf("polling renewed activity: %+v %v", session, err)
			}
			now = now.Add(time.Second)
			invalid(token)
			token = issue("owner")
			initial, _ := store.Read(ctx, token)
			for i := 0; i < 7; i++ {
				now = now.Add(500 * time.Second)
				if err := store.Activity(ctx, token); err != nil {
					t.Fatal(err)
				}
			}
			active, err := store.Read(ctx, token)
			if err != nil || active.AbsoluteExpiresAt != initial.AbsoluteExpiresAt {
				t.Fatalf("activity extended lifetime: %v", err)
			}
			now = now.Add(100 * time.Second)
			invalid(token)
			token = issue("owner")
			if err := store.Revoke(ctx, token); err != nil {
				t.Fatal(err)
			}
			if err := store.Revoke(ctx, token); err != nil {
				t.Fatal(err)
			}
			invalid(token)
			first, second, other := issue("owner"), issue("owner"), issue("other")
			if first == second {
				t.Fatal("tokens reused")
			}
			if err := store.RevokeUser(ctx, "owner"); err != nil {
				t.Fatal(err)
			}
			invalid(first)
			invalid(second)
			if _, err := store.Read(ctx, other); err != nil {
				t.Fatal("other user revoked", err)
			}
			token = issue("owner")
			if _, err := db.Exec(`UPDATE users SET disabled_at=1 WHERE id='owner'`); err != nil {
				t.Fatal(err)
			}
			invalid(token)
			if _, err := store.Issue(ctx, "owner"); !errors.Is(err, ErrInvalidSession) {
				t.Fatalf("disabled user issued session: %v", err)
			}
			if _, err := store.Issue(ctx, "missing"); !errors.Is(err, ErrInvalidSession) {
				t.Fatalf("unknown user issued session: %v", err)
			}
			for _, bad := range []string{"", "short", strings.Repeat("!", 43), strings.Repeat("A", 42) + "B"} {
				invalid(bad)
			}
			// Concurrent activity may precede revocation, but cannot undo it.
			for i := 0; i < 10; i++ {
				token := issue("other")
				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					if err := store.Activity(ctx, token); err != nil && !errors.Is(err, ErrInvalidSession) {
						t.Error(err)
					}
				}()
				go func() {
					defer wg.Done()
					if err := store.Revoke(ctx, token); err != nil {
						t.Error(err)
					}
				}()
				wg.Wait()
				invalid(token)
			}
		})
	}
}

func TestSessionConfiguration(t *testing.T) {
	db := sessionDB(t, false)
	for _, lifetime := range []time.Duration{0, -time.Second, time.Nanosecond, time.Second + time.Nanosecond} {
		if _, err := NewStore(db, lifetime, nil); err == nil {
			t.Fatalf("accepted lifetime %s", lifetime)
		}
	}
	if _, err := NewStore(nil, time.Hour, nil); err == nil {
		t.Fatal("accepted nil database")
	}
	for _, idle := range []time.Duration{-time.Second, time.Nanosecond, time.Second + time.Nanosecond} {
		if _, err := NewStoreWithIdleTimeout(db, time.Hour, idle, nil); err == nil {
			t.Fatalf("accepted idle timeout %s", idle)
		}
	}
}

func TestSessionPrune(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		for _, idle := range []time.Duration{0, 30 * time.Second} {
			t.Run(fmt.Sprintf("postgres=%t/idle=%s", postgres, idle), func(t *testing.T) {
				db := sessionDB(t, postgres)
				now := time.Unix(100000, 0)
				store, err := NewStoreWithIdleTimeout(db, time.Hour, idle, func() time.Time { return now })
				if err != nil {
					t.Fatal(err)
				}
				seconds := int64(idle / time.Second)
				if idle == 0 {
					seconds = 600
				}
				ctx := context.Background()
				for _, row := range []struct {
					id               string
					activity, expiry int64
					revoked          any
				}{
					{"active", now.Unix() - seconds + 1, now.Unix() + 1, nil},
					{"idle-boundary", now.Unix() - seconds, now.Unix() + 60, nil},
					{"absolute-boundary", now.Unix(), now.Unix(), nil},
					{"revoked", now.Unix(), now.Unix() + 60, now.Unix()},
					{"older", now.Unix() - seconds - 1, now.Unix() - 1, nil},
				} {
					if _, err := db.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,created_at,last_activity_at,absolute_expires_at,revoked_at) VALUES($1,'owner',1,$2,$3,$4)`, row.id, row.activity, row.expiry, row.revoked); err != nil {
						t.Fatal(err)
					}
				}
				for i := 0; i < 2; i++ {
					if err := store.Prune(ctx); err != nil {
						t.Fatal(err)
					}
				}
				var count int
				if err := db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil || count != 1 {
					t.Fatalf("prune retained expired or removed active: %d %v", count, err)
				}
				var activity int64
				if err := db.QueryRow(`SELECT last_activity_at FROM sessions WHERE token_hash='active'`).Scan(&activity); err != nil || activity != now.Unix()-seconds+1 {
					t.Fatalf("active session changed: %d %v", activity, err)
				}
				now = now.Add(time.Second)
				if err := store.Prune(ctx); err != nil {
					t.Fatal(err)
				}
				if err := db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil || count != 0 {
					t.Fatalf("clock boundary not honored: %d %v", count, err)
				}
			})
		}
	}
}

func TestConfiguredIdleTimeout(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		for _, idle := range []time.Duration{0, time.Second, 30 * time.Second, 20 * time.Minute, 2 * time.Hour} {
			t.Run(fmt.Sprintf("postgres=%t/idle=%s", postgres, idle), func(t *testing.T) {
				db := sessionDB(t, postgres)
				ctx := context.Background()
				start := time.Unix(100000, 0)
				now := start
				store, err := NewStoreWithIdleTimeout(db, time.Hour, idle, func() time.Time { return now })
				if err != nil {
					t.Fatal(err)
				}
				token, err := store.Issue(ctx, "owner")
				if err != nil {
					t.Fatal(err)
				}
				timeout := idle
				if timeout == 0 {
					timeout = 600 * time.Second
				}
				if timeout > time.Hour {
					timeout = time.Hour // Absolute expiry wins over a longer idle timeout.
				}
				now = start.Add(timeout - time.Second)
				if session, err := store.Read(ctx, token); err != nil || session.LastActivityAt != start.Unix() {
					t.Fatalf("read before boundary renewed or rejected: %+v %v", session, err)
				}
				now = start.Add(timeout)
				if _, err := store.Read(ctx, token); !errors.Is(err, ErrInvalidSession) {
					t.Fatalf("read accepted expiry boundary: %v", err)
				}
				if err := store.Activity(ctx, token); !errors.Is(err, ErrInvalidSession) {
					t.Fatalf("activity revived expired session: %v", err)
				}
				// Intentional activity moves the idle deadline, never the absolute one.
				now = start
				token, err = store.Issue(ctx, "owner")
				if err != nil {
					t.Fatal(err)
				}
				now = start.Add(timeout - time.Second)
				if err := store.Activity(ctx, token); err != nil {
					t.Fatal(err)
				}
				if session, err := store.Read(ctx, token); err != nil || session.LastActivityAt != now.Unix() || session.AbsoluteExpiresAt != start.Add(time.Hour).Unix() {
					t.Fatalf("activity did not preserve deadlines: %+v %v", session, err)
				}
			})
		}
	}
}

func TestVerifiedContactSnapshot(t *testing.T) {
	db := sessionDB(t, false)
	ctx := context.Background()
	clock := time.Unix(100000, 0)
	store, _ := NewStore(db, time.Hour, func() time.Time { return clock })
	identity := VerifiedIdentity{Issuer: "https://id.example", Subject: "subject-1", Email: "first@example.test", Name: "First"}
	user, err := store.ResolveVerifiedIdentity(ctx, identity)
	if err != nil {
		t.Fatal(err)
	}
	var email, name string
	var verified, updated sql.NullInt64
	if err := db.QueryRow(`SELECT contact_email,contact_name,contact_email_verified_at,contact_updated_at FROM users WHERE id=$1`, user).Scan(&email, &name, &verified, &updated); err != nil {
		t.Fatal(err)
	}
	if email != "first@example.test" || name != "First" || verified.Int64 != clock.Unix() || updated.Int64 != clock.Unix() {
		t.Fatal("initial snapshot not captured", email, name, verified, updated)
	}
	// Re-login with unchanged contact keeps the original capture time but
	// refreshes the verification time of the still-verified provider email.
	clock = clock.Add(time.Hour)
	if again, err := store.ResolveVerifiedIdentity(ctx, identity); err != nil || again != user {
		t.Fatal("stable mapping failed", err)
	}
	if err := db.QueryRow(`SELECT contact_updated_at,contact_email_verified_at FROM users WHERE id=$1`, user).Scan(&updated, &verified); err != nil || updated.Int64 != 100000 || verified.Int64 != clock.Unix() {
		t.Fatal("unchanged contact rewritten or verification not refreshed", updated, verified, err)
	}
	// A verified provider change updates the snapshot, never the account key.
	identity.Email, identity.Name = "second@example.test", "Second"
	if again, err := store.ResolveVerifiedIdentity(ctx, identity); err != nil || again != user {
		t.Fatal("contact change split the account", err)
	}
	if err := db.QueryRow(`SELECT contact_email,contact_updated_at FROM users WHERE id=$1`, user).Scan(&email, &updated); err != nil || email != "second@example.test" || updated.Int64 != clock.Unix() {
		t.Fatal("contact update not captured", email, updated, err)
	}
	// Equal email from a different subject must not link or merge accounts.
	other, err := store.ResolveVerifiedIdentity(ctx, VerifiedIdentity{Issuer: "https://id.example", Subject: "subject-2", Email: "second@example.test", Name: "Second"})
	if err != nil || other == user {
		t.Fatal("email linked separate identities", err)
	}
	// A provider response without email never clears or invents a snapshot.
	if again, err := store.ResolveVerifiedIdentity(ctx, VerifiedIdentity{Issuer: "https://id.example", Subject: "subject-1"}); err != nil || again != user {
		t.Fatal("email-less verified login failed", err)
	}
	if err := db.QueryRow(`SELECT contact_email FROM users WHERE id=$1`, user).Scan(&email); err != nil || email != "second@example.test" {
		t.Fatal("snapshot cleared unexpectedly", email, err)
	}
	// Contact values are bounded and control characters rejected.
	for _, bad := range []VerifiedIdentity{
		{Issuer: "https://id.example", Subject: "s3", Email: strings.Repeat("e", 255) + "@example.test"},
		{Issuer: "https://id.example", Subject: "s4", Email: "a@example.test\nBcc: x@example.test"},
		{Issuer: "https://id.example", Subject: "s5", Name: strings.Repeat("n", 201)},
	} {
		if _, err := store.ResolveVerifiedIdentity(ctx, bad); !errors.Is(err, ErrInvalidIdentity) {
			t.Fatal("invalid contact accepted", bad)
		}
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&updated); err != nil || updated.Int64 != 4 {
		t.Fatal("invalid contact leaked a user row", updated, err)
	}
}

func TestIdentityMapping(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		name := "sqlite"
		if postgres {
			name = "postgres"
		}
		t.Run(name, func(t *testing.T) {
			db := sessionDB(t, postgres)
			ctx := context.Background()
			store, _ := NewStore(db, time.Hour, nil)
			local, err := store.EnsureLocalOwner(ctx)
			if err != nil || local != LocalOwnerID {
				t.Fatalf("local owner: %q %v", local, err)
			}
			again, err := store.EnsureLocalOwner(ctx)
			if err != nil || again != local {
				t.Fatalf("local owner unstable: %v", err)
			}
			if id, err := EnsureLocalOwner(ctx, db); err != nil || id != local {
				t.Fatalf("session-independent local initialization: %v", err)
			}
			var wg sync.WaitGroup
			ids := make(chan string, 12)
			for i := 0; i < 12; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					id, err := store.ResolveVerifiedIdentity(ctx, VerifiedIdentity{Issuer: "https://issuer.invalid", Subject: "subject"})
					if err != nil {
						t.Error(err)
						return
					}
					ids <- id
				}()
			}
			wg.Wait()
			close(ids)
			var owner string
			for id := range ids {
				if owner != "" && owner != id {
					t.Fatal("concurrent login split account")
				}
				owner = id
			}
			if owner == "" || owner == local {
				t.Fatal("invalid hosted mapping")
			}
			var count int
			if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 4 {
				t.Fatalf("orphaned users: %d %v", count, err)
			}
			other, err := store.ResolveVerifiedIdentity(ctx, VerifiedIdentity{Issuer: "https://other.invalid", Subject: "subject"})
			if err != nil || other == owner {
				t.Fatalf("issuers conflated: %v", err)
			}
			if _, err := db.Exec(`UPDATE users SET disabled_at=1 WHERE id=$1`, owner); err != nil {
				t.Fatal(err)
			}
			if _, err := store.ResolveVerifiedIdentity(ctx, VerifiedIdentity{Issuer: "https://issuer.invalid", Subject: "subject"}); !errors.Is(err, ErrInvalidIdentity) {
				t.Fatalf("disabled user remapped: %v", err)
			}
			if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 5 {
				t.Fatalf("failed mapping leaked user: %d %v", count, err)
			}
			for _, pair := range [][2]string{{"", "subject"}, {"issuer", ""}, {"issuer", strings.Repeat("s", 256)}} {
				if _, err := store.ResolveVerifiedIdentity(ctx, VerifiedIdentity{Issuer: pair[0], Subject: pair[1]}); !errors.Is(err, ErrInvalidIdentity) {
					t.Fatalf("bad identity accepted: %v", err)
				}
			}
			if _, err := db.Exec(`UPDATE users SET kind='hosted' WHERE id=$1`, local); err != nil {
				t.Fatal(err)
			}
			if _, err := store.EnsureLocalOwner(ctx); !errors.Is(err, ErrInvalidIdentity) {
				t.Fatalf("local ID collision accepted: %v", err)
			}
		})
	}
}
