package db

import (
	"context"
	"testing"
)

func TestAdminMigrationRollbackAndConstraints(t *testing.T) {
	database := identityMigrationDB(t)
	identityExec(t, database, `DROP TABLE ai_platform_grants`, `DROP TABLE ai_platform_config`, `DROP TABLE user_preferences`, `DROP TABLE admin_audit`, `DROP TABLE user_roles`, `DELETE FROM schema_migrations WHERE version>=14`,
		`INSERT INTO users(id,kind,created_at) VALUES('owner','hosted',1)`,
		`CREATE TRIGGER fail_admin_version BEFORE INSERT ON schema_migrations WHEN NEW.version=14 BEGIN SELECT RAISE(ABORT,'injected failure'); END`)
	ctx := context.Background()
	if err := MigrateBackend(ctx, database, StorageSQLite); err == nil {
		t.Fatal("expected migration failure")
	}
	if v, err := currentVersion(ctx, database); err != nil || v != 13 {
		t.Fatalf("version changed: %d %v", v, err)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('user_roles','admin_audit')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("DDL not rolled back: %d %v", n, err)
	}
	identityExec(t, database, `DROP TRIGGER fail_admin_version`)
	for i := 0; i < 2; i++ {
		if err := MigrateBackend(ctx, database, StorageSQLite); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_roles`).Scan(&n); err != nil || n != 0 {
		t.Fatal("migration bootstrapped role", err)
	}
	identityExec(t, database, `INSERT INTO user_roles(user_id,role,created_at) VALUES('owner','platform_admin',1)`)
	for _, query := range []string{
		`INSERT INTO user_roles(user_id,role,created_at) VALUES('owner','platform_admin',1)`,
		`INSERT INTO user_roles(user_id,role,created_at) VALUES('missing','platform_admin',1)`,
		`INSERT INTO user_roles(user_id,role,created_at) VALUES('owner','admin',1)`,
		`INSERT INTO admin_audit(id,action,target_user_id,summary,created_at) VALUES('id','action','missing','{}',1)`,
	} {
		if _, err := database.Exec(query); err == nil {
			t.Fatalf("constraint accepted: %s", query)
		}
	}
}
