package db

import (
	"context"
	"testing"
)

func TestOwnershipMigrationPreservesLegacyAndRollsBack(t *testing.T) {
	database := identityMigrationDB(t)
	identityV12(t, database)
	identityExec(t, database,
		`DROP INDEX servers_owner_idx`, `ALTER TABLE servers DROP COLUMN owner_id`,
		`DELETE FROM schema_migrations WHERE version=12`,
		`INSERT INTO servers(id,name,host,username,auth_type,created_at,updated_at) VALUES('legacy','Existing','example.invalid','operator','password','before','before')`,
		`INSERT INTO server_credentials(id,server_id,auth_type,encrypted_secret,created_at,updated_at) VALUES('credential','legacy','password','unchanged-ciphertext','before','before')`,
		`CREATE TRIGGER fail_owner_version BEFORE INSERT ON schema_migrations WHEN NEW.version=12 BEGIN SELECT RAISE(ABORT,'injected version failure'); END`,
	)
	ctx := context.Background()
	if err := MigrateBackend(ctx, database, StorageSQLite); err == nil {
		t.Fatal("expected injected failure")
	}
	if version, err := currentVersion(ctx, database); err != nil || version != 11 {
		t.Fatalf("version changed: %d %v", version, err)
	}
	if present, err := hasColumn(ctx, database, StorageSQLite, "servers", "owner_id"); err != nil || present {
		t.Fatalf("column not rolled back: %v", err)
	}
	identityExec(t, database, `DROP TRIGGER fail_owner_version`)
	for i := 0; i < 2; i++ {
		if err := MigrateBackend(ctx, database, StorageSQLite); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM servers s JOIN server_credentials c ON c.server_id=s.id WHERE s.id='legacy' AND s.owner_id IS NULL AND s.name='Existing' AND c.encrypted_secret='unchanged-ciphertext'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("legacy data changed/claimed: %v", err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_index_info('servers_owner_idx') WHERE name='owner_id'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("missing owner index: %v", err)
	}
	if _, err := database.Exec(`UPDATE servers SET owner_id='missing' WHERE id='legacy'`); err == nil {
		t.Fatal("unknown owner accepted")
	}
}
