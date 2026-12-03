package db

import (
	"context"
	"testing"
)

func TestSupportMigrationRollbackPreservesRoles(t *testing.T) {
	database := identityMigrationDB(t)
	identityExec(t, database,
		`DROP TABLE user_roles`,
		`CREATE TABLE user_roles(user_id TEXT NOT NULL REFERENCES users(id),role TEXT NOT NULL CHECK(role='platform_admin'),created_at BIGINT NOT NULL,PRIMARY KEY(user_id,role))`,
		`INSERT INTO users(id,kind,created_at) VALUES('support-migration-owner','hosted',1)`,
		`INSERT INTO user_roles VALUES('support-migration-owner','platform_admin',7)`,
		`DELETE FROM schema_migrations WHERE version>=17`,
		`CREATE TRIGGER reject_support_version BEFORE INSERT ON schema_migrations WHEN NEW.version=17 BEGIN SELECT RAISE(ABORT,'injected'); END`)
	ctx := context.Background()
	if err := MigrateBackend(ctx, database, StorageSQLite); err == nil { t.Fatal("migration failure not observed") }
	var created int64
	if err := database.QueryRow(`SELECT created_at FROM user_roles WHERE user_id='support-migration-owner' AND role='platform_admin'`).Scan(&created); err != nil || created != 7 { t.Fatal("existing administrator lost", err) }
	if version, err := currentVersion(ctx, database); err != nil || version != 16 { t.Fatal("failed version committed", version, err) }
	if _, err := database.Exec(`INSERT INTO user_roles VALUES('support-migration-owner','support',8)`); err == nil { t.Fatal("failed rebuild changed constraint") }
	identityExec(t, database, `DROP TRIGGER reject_support_version`)
	if err := MigrateBackend(ctx, database, StorageSQLite); err != nil { t.Fatal(err) }
}
