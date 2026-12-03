package db

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestIdentityMigrationPostgres(t *testing.T) {
	raw := os.Getenv("NCS_TEST_IDENTITY_DATABASE_URL")
	if raw == "" {
		t.Skip("requires explicit disposable PostgreSQL auth_test DSN")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != "/auth_test" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "host.docker.internal") {
		t.Fatal("only disposable loopback auth_test database allowed")
	}
	admin, err := OpenConfig(Config{Backend: StoragePostgres, PostgresURL: raw})
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("ncs_identity_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	database, err := OpenConfig(Config{Backend: StoragePostgres, PostgresURL: u.String()})
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := context.Background()
	// A same-named table in another schema must not hide a missing local column.
	shadow := schema + "_shadow"
	if _, err := admin.Exec(`CREATE SCHEMA ` + shadow); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(`DROP SCHEMA ` + shadow + ` CASCADE`)
	if _, err := admin.Exec(`CREATE TABLE ` + shadow + `.column_probe (marker TEXT)`); err != nil {
		t.Fatal(err)
	}
	if present, err := hasColumn(ctx, database, StoragePostgres, "column_probe", "marker"); err != nil || present {
		t.Fatalf("column lookup escaped current schema: %t %v", present, err)
	}
	if err := MigrateBackend(ctx, database, StoragePostgres); err != nil {
		t.Fatal(err)
	}
	identityV12(t, database)
	identityExec(t, database, `DROP INDEX servers_owner_idx`, `ALTER TABLE servers DROP COLUMN owner_id`, `DROP TABLE login_transactions`, `DROP TABLE sessions`, `DROP TABLE external_identities`, `DROP TABLE users`, `DELETE FROM schema_migrations`, `INSERT INTO schema_migrations(version,applied_at) VALUES(9,NOW())`, `INSERT INTO ai_profiles(id,name,endpoint,model,encrypted_key,revision) VALUES('legacy','Legacy','https://example.invalid','test','ciphertext','revision')`)
	if err := MigrateBackend(ctx, database, StoragePostgres); err != nil {
		t.Fatal(err)
	}
	if err := MigrateBackend(ctx, database, StoragePostgres); err != nil {
		t.Fatal(err)
	}
	var ciphertext string
	if err := database.QueryRow(`SELECT encrypted_key FROM ai_profiles WHERE id='legacy'`).Scan(&ciphertext); err != nil || ciphertext != "ciphertext" {
		t.Fatalf("legacy data changed: %v", err)
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("owners created: %v", err)
	}
	identityExec(t, database, `INSERT INTO users(id,kind,created_at) VALUES('owner','hosted',1)`, `INSERT INTO external_identities(issuer,subject,user_id,created_at) VALUES('issuer','subject','owner',1)`)
	if _, err := database.Exec(`INSERT INTO external_identities(issuer,subject,user_id,created_at) VALUES('issuer','subject','owner',1)`); err == nil {
		t.Fatal("duplicate identity accepted")
	}
	if _, err := database.Exec(`INSERT INTO sessions(token_hash,user_id,created_at,last_activity_at,absolute_expires_at) VALUES('hash','missing',1,1,2)`); err == nil {
		t.Fatal("foreign user accepted")
	}
}
