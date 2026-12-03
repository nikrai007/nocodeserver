package db

import (
	"context"
	"testing"
)

func TestPlatformMigrationRollbackAndDisabledDefaults(t *testing.T) {
	database := identityMigrationDB(t)
	identityExec(t, database, `DROP TABLE ai_platform_grants`, `DROP TABLE ai_platform_config`, `DELETE FROM schema_migrations WHERE version>=16`,
		`INSERT INTO users(id,kind,created_at) VALUES('owner','hosted',1)`,
		`INSERT INTO user_preferences(owner_id,document,revision) VALUES('owner','legacy-document','legacy-revision')`,
		`CREATE TRIGGER fail_platform BEFORE INSERT ON schema_migrations WHEN NEW.version=16 BEGIN SELECT RAISE(ABORT,'injected'); END`)
	ctx := context.Background()
	if err := MigrateBackend(ctx, database, StorageSQLite); err == nil {
		t.Fatal("expected migration failure")
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('ai_platform_config','ai_platform_grants')`).Scan(&count); err != nil || count != 0 {
		t.Fatal("migration did not roll back", err)
	}
	if version, err := currentVersion(ctx, database); err != nil || version != 15 {
		t.Fatal("failed migration changed version", version, err)
	}
	identityExec(t, database, `DROP TRIGGER fail_platform`)
	for i := 0; i < 2; i++ {
		if err := MigrateBackend(ctx, database, StorageSQLite); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"ai_platform_config", "ai_platform_grants"} {
		if err := database.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil || count != 0 {
			t.Fatal("migration seeded platform access", err)
		}
	}
	var document, revision string
	if err := database.QueryRow(`SELECT document,revision FROM user_preferences WHERE owner_id='owner'`).Scan(&document, &revision); err != nil || document != "legacy-document" || revision != "legacy-revision" {
		t.Fatal("migration changed existing preferences", err)
	}
	for _, query := range []string{
		`INSERT INTO ai_platform_grants VALUES('missing',TRUE,1,0,'r')`,
		`INSERT INTO ai_platform_grants VALUES('owner',TRUE,1,2,'r')`,
		`INSERT INTO ai_platform_grants VALUES('owner',TRUE,-1,0,'r')`,
		`INSERT INTO ai_platform_config VALUES(2,FALSE,'','','','r')`,
	} {
		if _, err := database.Exec(query); err == nil {
			t.Fatal("constraint accepted", query)
		}
	}
}
