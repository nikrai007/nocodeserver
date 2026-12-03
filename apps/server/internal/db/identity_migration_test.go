package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func identityMigrationDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := OpenConfig(Config{Backend: StorageSQLite, SQLitePath: filepath.Join(t.TempDir(), "identity.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if err := MigrateBackend(context.Background(), database, StorageSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

func identityExec(t *testing.T, database *sql.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// Retain the actual prior schema while removing only the additive identity/login objects.
func identityV9(t *testing.T, database *sql.DB) {
	t.Helper()
	identityV12(t, database)
	identityExec(t, database,
		`DROP INDEX servers_owner_idx`, `ALTER TABLE servers DROP COLUMN owner_id`, `DROP TABLE login_transactions`, `DROP TABLE sessions`, `DROP TABLE external_identities`, `DROP TABLE users`,
		`DELETE FROM schema_migrations`,
		`INSERT INTO schema_migrations(version,applied_at) VALUES(9,'test')`,
	)
}

func TestIdentityMigrationFreshAndIdempotent(t *testing.T) {
	database := identityMigrationDB(t)
	for _, table := range []string{"users", "external_identities", "sessions", "login_transactions"} {
		var count int
		if err := database.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s must start empty: count=%d error=%v", table, count, err)
		}
	}
	identityExec(t, database, `INSERT INTO users(id,kind,created_at) VALUES('owner','local',1)`)
	if err := MigrateBackend(context.Background(), database, StorageSQLite); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM users WHERE id='owner'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("repeat migration changed user: count=%d error=%v", count, err)
	}
	version, err := currentVersion(context.Background(), database)
	if err != nil || version != CurrentSchemaVersion {
		t.Fatalf("version=%d error=%v", version, err)
	}
}

func TestIdentityMigrationV9PreservesExistingData(t *testing.T) {
	database := identityMigrationDB(t)
	identityV9(t, database)
	identityExec(t, database,
		`INSERT INTO servers(id,name,host,username,auth_type,created_at,updated_at) VALUES('old-server','Existing','example.invalid','operator','password','before','before')`,
		`INSERT INTO server_credentials(id,server_id,auth_type,encrypted_secret,created_at,updated_at) VALUES('old-credential','old-server','password','unchanged-ciphertext','before','before')`,
		`INSERT INTO ai_execution_events(id,plan_id,owner,state,created_at) VALUES('old-event','old-plan','desktop','proposed',1)`,
	)
	if err := MigrateBackend(context.Background(), database, StorageSQLite); err != nil {
		t.Fatal(err)
	}
	var id, name, host, credentialID, ciphertext, updated, owner string
	err := database.QueryRow(`SELECT s.id,s.name,s.host,c.id,c.encrypted_secret,s.updated_at,e.owner FROM servers s JOIN server_credentials c ON c.server_id=s.id CROSS JOIN ai_execution_events e WHERE s.id='old-server' AND e.id='old-event'`).Scan(&id, &name, &host, &credentialID, &ciphertext, &updated, &owner)
	if err != nil || id != "old-server" || name != "Existing" || host != "example.invalid" || credentialID != "old-credential" || ciphertext != "unchanged-ciphertext" || updated != "before" || owner != "desktop" {
		t.Fatalf("existing data changed: %q %q %q %q %q %q %q: %v", id, name, host, credentialID, ciphertext, updated, owner, err)
	}
	var users int
	if err := database.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users); err != nil || users != 0 {
		t.Fatalf("migration must not assign owners: users=%d error=%v", users, err)
	}
}

func TestIdentityMigrationConstraints(t *testing.T) {
	database := identityMigrationDB(t)
	identityExec(t, database,
		`INSERT INTO users(id,kind,created_at) VALUES('local-owner','local',1),('hosted-owner','hosted',1)`,
		`INSERT INTO external_identities(issuer,subject,user_id,created_at) VALUES('issuer','subject','hosted-owner',1),('other-issuer','subject','hosted-owner',1)`,
		`INSERT INTO sessions(token_hash,user_id,created_at,last_activity_at,absolute_expires_at) VALUES('hash','hosted-owner',1,1,3601)`,
	)
	for _, statement := range []string{
		`INSERT INTO users(id,kind,created_at) VALUES('bad','admin',1)`,
		`INSERT INTO users(id,kind,created_at) VALUES('local-owner','local',1)`,
		`INSERT INTO external_identities(issuer,subject,user_id,created_at) VALUES('issuer','subject','local-owner',1)`,
		`INSERT INTO external_identities(issuer,subject,user_id,created_at) VALUES('issuer','unknown','missing',1)`,
		`INSERT INTO external_identities(issuer,subject,user_id,created_at) VALUES(NULL,'unknown','hosted-owner',1)`,
		`INSERT INTO sessions(token_hash,user_id,created_at,last_activity_at,absolute_expires_at) VALUES('unknown','missing',1,1,3601)`,
		`INSERT INTO sessions(token_hash,user_id,created_at,last_activity_at,absolute_expires_at) VALUES('hash','local-owner',1,1,3601)`,
		`INSERT INTO sessions(token_hash,user_id,created_at,last_activity_at,absolute_expires_at) VALUES('null-time','local-owner',1,NULL,3601)`,
		`DELETE FROM users WHERE id='hosted-owner'`,
	} {
		if _, err := database.Exec(statement); err == nil {
			t.Errorf("constraint accepted %s", statement)
		}
	}
	var index int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_index_info('sessions_user_idx') WHERE name='user_id'`).Scan(&index); err != nil || index != 1 {
		t.Fatalf("missing user lookup index: count=%d error=%v", index, err)
	}
}

func TestIdentityMigrationRollsBackDDLAndVersion(t *testing.T) {
	database := identityMigrationDB(t)
	identityV9(t, database)
	identityExec(t, database, `CREATE TRIGGER fail_identity_version BEFORE INSERT ON schema_migrations WHEN NEW.version=10 BEGIN SELECT RAISE(ABORT,'injected version failure'); END`)
	if err := MigrateBackend(context.Background(), database, StorageSQLite); err == nil {
		t.Fatal("expected injected version failure")
	}
	version, err := currentVersion(context.Background(), database)
	if err != nil || version != 9 {
		t.Fatalf("failed migration changed version: version=%d error=%v", version, err)
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('users','external_identities','sessions','sessions_user_idx')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed migration left schema objects: count=%d error=%v", count, err)
	}
	identityExec(t, database, `DROP TRIGGER fail_identity_version`)
	if err := MigrateBackend(context.Background(), database, StorageSQLite); err != nil {
		t.Fatalf("retry: %v", err)
	}
}

func TestLoginMigrationV10RollbackAndRetry(t *testing.T) {
	database := identityMigrationDB(t)
	identityV12(t, database)
	identityExec(t, database,
		`DROP INDEX servers_owner_idx`, `ALTER TABLE servers DROP COLUMN owner_id`, `DROP TABLE login_transactions`,
		`DELETE FROM schema_migrations WHERE version>=11`,
		`INSERT INTO users(id,kind,created_at) VALUES('existing-owner','hosted',1)`,
		`CREATE TRIGGER fail_login_version BEFORE INSERT ON schema_migrations WHEN NEW.version=11 BEGIN SELECT RAISE(ABORT,'injected version failure'); END`,
	)
	if err := MigrateBackend(context.Background(), database, StorageSQLite); err == nil {
		t.Fatal("expected injected version failure")
	}
	version, err := currentVersion(context.Background(), database)
	if err != nil || version != 10 {
		t.Fatalf("failed login migration changed version: %d %v", version, err)
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('login_transactions','login_transactions_expiry_idx')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed migration left login schema: %d %v", count, err)
	}
	identityExec(t, database, `DROP TRIGGER fail_login_version`)
	for i := 0; i < 2; i++ {
		if err := MigrateBackend(context.Background(), database, StorageSQLite); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM users WHERE id='existing-owner'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("v10 owner changed: %d %v", count, err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_index_info('login_transactions_expiry_idx') WHERE name='expires_at'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("missing expiry index: %d %v", count, err)
	}
	identityExec(t, database, `INSERT INTO login_transactions VALUES('state','browser','ciphertext',123)`)
	for _, statement := range []string{
		`INSERT INTO login_transactions VALUES('state','other','ciphertext',123)`,
		`INSERT INTO login_transactions VALUES(NULL,'browser','ciphertext',123)`,
		`INSERT INTO login_transactions VALUES('other',NULL,'ciphertext',123)`,
		`INSERT INTO login_transactions VALUES('other','browser',NULL,123)`,
		`INSERT INTO login_transactions VALUES('other','browser','ciphertext',NULL)`,
	} {
		if _, err := database.Exec(statement); err == nil {
			t.Fatalf("constraint accepted %s", statement)
		}
	}
}
