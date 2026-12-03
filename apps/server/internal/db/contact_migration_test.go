package db

import (
	"context"
	"testing"
)

func TestContactSnapshotMigrationV18(t *testing.T) {
	database := identityMigrationDB(t)
	identityExec(t, database,
		`DROP TABLE user_roles`,
		`CREATE TABLE user_roles(user_id TEXT NOT NULL REFERENCES users(id),role TEXT NOT NULL CHECK(role='platform_admin'),created_at BIGINT NOT NULL,PRIMARY KEY(user_id,role))`,
		`INSERT INTO users(id,kind,created_at) VALUES('pre-contact','hosted',9)`,
		`DELETE FROM schema_migrations WHERE version>=17`,
	)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := MigrateBackend(ctx, database, StorageSQLite); err != nil {
			t.Fatal(err)
		}
	}
	var version int
	if err := database.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil || version != 18 {
		t.Fatalf("version=%d error=%v", version, err)
	}
	// Existing accounts keep empty snapshots: migration never invents contacts.
	var email, name string
	var verified, updated int64
	if err := database.QueryRow(`SELECT contact_email,contact_name,COALESCE(contact_email_verified_at,0),contact_updated_at FROM users WHERE id='pre-contact'`).Scan(&email, &name, &verified, &updated); err != nil || email != "" || name != "" || verified != 0 || updated != 0 {
		t.Fatalf("pre-existing account changed: %q %q %d %d %v", email, name, verified, updated, err)
	}
	if _, err := database.Exec(`UPDATE users SET contact_email='a@example.test',contact_email_verified_at=5,contact_updated_at=6 WHERE id='pre-contact'`); err != nil {
		t.Fatal("snapshot columns unusable", err)
	}
}

func TestContactSnapshotMigrationRollback(t *testing.T) {
	database := identityMigrationDB(t)
	identityExec(t, database,
		`INSERT INTO users(id,kind,created_at) VALUES('rollback-contact','hosted',3)`,
		`DELETE FROM schema_migrations WHERE version>=18`,
		`CREATE TRIGGER reject_contact_version BEFORE INSERT ON schema_migrations WHEN NEW.version=18 BEGIN SELECT RAISE(ABORT,'injected'); END`,
	)
	ctx := context.Background()
	if err := MigrateBackend(ctx, database, StorageSQLite); err == nil {
		t.Fatal("migration failure not observed")
	}
	if version, err := currentVersion(ctx, database); err != nil || version != 17 {
		t.Fatalf("failed version committed: %d %v", version, err)
	}
	if _, err := database.Exec(`DROP TRIGGER reject_contact_version`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateBackend(ctx, database, StorageSQLite); err != nil {
		t.Fatal(err)
	}
	var updated int64
	if err := database.QueryRow(`SELECT contact_updated_at FROM users WHERE id='rollback-contact'`).Scan(&updated); err != nil || updated != 0 {
		t.Fatal("retry after injected failure did not complete", updated, err)
	}
}
