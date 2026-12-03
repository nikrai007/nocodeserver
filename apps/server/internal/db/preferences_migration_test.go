package db

import (
	"context"
	"testing"
)

func TestPreferencesMigrationRollbackAndNoImport(t *testing.T) {
	database := identityMigrationDB(t)
	identityExec(t, database, `DROP TABLE ai_platform_grants`, `DROP TABLE ai_platform_config`, `DROP TABLE user_preferences`, `DELETE FROM schema_migrations WHERE version>=15`,
		`INSERT INTO users(id,kind,created_at) VALUES('owner','hosted',1)`,
		`CREATE TRIGGER fail_preferences BEFORE INSERT ON schema_migrations WHEN NEW.version=15 BEGIN SELECT RAISE(ABORT,'injected failure'); END`)
	ctx := context.Background()
	if err := MigrateBackend(ctx, database, StorageSQLite); err == nil {
		t.Fatal("expected injected failure")
	}
	if version, err := currentVersion(ctx, database); err != nil || version != 14 {
		t.Fatalf("version=%d err=%v", version, err)
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='user_preferences'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("schema not rolled back")
	}
	identityExec(t, database, `DROP TRIGGER fail_preferences`)
	for i := 0; i < 2; i++ {
		if err := MigrateBackend(ctx, database, StorageSQLite); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_preferences`).Scan(&count); err != nil || count != 0 {
		t.Fatal("migration imported preferences")
	}
	if _, err := database.Exec(`INSERT INTO user_preferences(owner_id,document,revision) VALUES('missing','{}','test')`); err == nil {
		t.Fatal("foreign owner accepted")
	}
	identityExec(t, database, `INSERT INTO user_preferences(owner_id,document,revision) VALUES('owner','{}','test')`)
	if _, err := database.Exec(`INSERT INTO user_preferences(owner_id,document,revision) VALUES('owner','{}','other')`); err == nil {
		t.Fatal("duplicate owner row accepted")
	}
}
