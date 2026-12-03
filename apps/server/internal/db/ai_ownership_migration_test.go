package db

import (
	"context"
	"database/sql"
	"testing"
)

func identityV12(t *testing.T, database *sql.DB) {
	t.Helper()
	identityExec(t, database, `DROP TABLE ai_platform_grants`, `DROP TABLE ai_platform_config`, `DROP TABLE user_preferences`, `DROP TABLE admin_audit`, `DROP TABLE user_roles`, `DROP TABLE ai_user_config`,
		`DROP INDEX ai_profiles_owner_idx`, `ALTER TABLE ai_profiles DROP COLUMN owner_id`,
		`DROP INDEX ai_widgets_owner_idx`, `ALTER TABLE ai_widgets DROP COLUMN owner_id`,
		`DELETE FROM schema_migrations WHERE version>=13`)
}

func TestAIOwnershipMigrationRollbackAndPreservation(t *testing.T) {
	database := identityMigrationDB(t)
	identityV12(t, database)
	identityExec(t, database,
		`INSERT INTO ai_profiles(id,name,endpoint,model,encrypted_key,revision) VALUES('old','Old','endpoint','model','ciphertext','revision')`,
		`INSERT INTO ai_widgets(id,revision,encrypted_spec,updated_at) VALUES('old','revision','ciphertext',1)`,
		`CREATE TRIGGER fail_ai_owner BEFORE INSERT ON schema_migrations WHEN NEW.version=13 BEGIN SELECT RAISE(ABORT,'test failure'); END`)
	ctx := context.Background()
	if err := MigrateBackend(ctx, database, StorageSQLite); err == nil {
		t.Fatal("expected migration failure")
	}
	if version, err := currentVersion(ctx, database); err != nil || version != 12 {
		t.Fatalf("version advanced: %d %v", version, err)
	}
	if present, err := hasColumn(ctx, database, StorageSQLite, "ai_profiles", "owner_id"); err != nil || present {
		t.Fatalf("DDL not rolled back: %v", err)
	}
	identityExec(t, database, `DROP TRIGGER fail_ai_owner`)
	for i := 0; i < 2; i++ {
		if err := MigrateBackend(ctx, database, StorageSQLite); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM ai_profiles p JOIN ai_widgets w ON p.id=w.id WHERE p.owner_id IS NULL AND w.owner_id IS NULL AND p.encrypted_key='ciphertext' AND w.encrypted_spec='ciphertext' AND p.revision='revision'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("legacy data altered: %v", err)
	}
	if _, err := database.Exec(`UPDATE ai_profiles SET owner_id='missing'`); err == nil {
		t.Fatal("missing owner accepted")
	}
}
