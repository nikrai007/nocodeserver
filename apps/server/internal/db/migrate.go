package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"strings"
	"time"
)

//go:embed schema.sql schema_sqlite.sql
var schemaFS embed.FS

// CurrentSchemaVersion is the latest migration version applied by Migrate.
// Version 1: servers + server_credentials (+ schema_migrations bookkeeping).
// Version 2: servers.logo, kept so older databases still open.
// Version 3: servers.icon_id and servers.custom_icon. Icon bytes live on disk.
// Version 4: encrypted AI provider configuration in this same database.
// Version 5: provider configuration revision for stale-chat protection.
// Version 6: encrypted, server-scoped AI reference notes.
// Version 7: approved diagnostic plans and metadata audit.
// Version 8: encrypted installed declarative widgets in the same DB.
// Version 9: encrypted AI profiles.
// Version 10: users, external identities, and opaque login-session hashes.
// Version 11: expiring encrypted OIDC login transactions.
// Version 12: nullable server ownership, without legacy resource assignment.
// Version 13: user-scoped AI defaults, profiles and widgets without backfill.
// Version 14: explicit platform administrator roles and operator audit metadata.
// Version 15: account-scoped bounded appearance preferences, without browser import.
// Version 16: disabled-by-default platform AI and durable per-user request allotments.
// Version 17: explicit support role, preserving existing platform administrators.
// Version 18: verified OIDC contact snapshot on users for audited support reads.
const CurrentSchemaVersion = 18

// Migrate applies pending schema migrations for the active storage backend.
// It preserves user data and never recreates the database.
func Migrate(ctx context.Context, sqlDB *sql.DB) error {
	return MigrateBackend(ctx, sqlDB, ActiveBackend())
}

// MigrateBackend applies migrations for an explicit backend (tests).
func MigrateBackend(ctx context.Context, sqlDB *sql.DB, backend StorageBackend) error {
	if err := ensureMigrationsTable(ctx, sqlDB, backend); err != nil {
		return err
	}
	applied, err := currentVersion(ctx, sqlDB)
	if err != nil {
		return err
	}
	if applied >= CurrentSchemaVersion {
		return nil
	}

	if applied < 1 {
		schemaFile := "schema.sql"
		if backend == StorageSQLite {
			schemaFile = "schema_sqlite.sql"
		}
		sqlBytes, err := schemaFS.ReadFile(schemaFile)
		if err != nil {
			return fmt.Errorf("read schema: %w", err)
		}
		if _, err := sqlDB.ExecContext(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("apply schema: %w", err)
		}
	}

	if applied < 2 {
		if err := ensureLogoColumn(ctx, sqlDB, backend); err != nil {
			return err
		}
	}
	if applied < 3 {
		if err := ensureTextColumn(ctx, sqlDB, backend, "icon_id", "TEXT NOT NULL DEFAULT 'server'"); err != nil {
			return err
		}
		if err := ensureTextColumn(ctx, sqlDB, backend, "custom_icon", "TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}

	if applied < 4 {
		if _, err := sqlDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS ai_config (
			id INTEGER PRIMARY KEY CHECK (id=1), endpoint TEXT NOT NULL,
			model TEXT NOT NULL, encrypted_key TEXT NOT NULL
		)`); err != nil {
			return fmt.Errorf("add ai_config: %w", err)
		}
	}

	if applied < 5 {
		present, err := hasColumn(ctx, sqlDB, backend, "ai_config", "revision")
		if err != nil { return err }
		if !present {
			if _, err := sqlDB.ExecContext(ctx, `ALTER TABLE ai_config ADD COLUMN revision TEXT NOT NULL DEFAULT ''`); err != nil {
				return fmt.Errorf("add ai_config.revision: %w", err)
			}
		}
	}

 if applied < 6 {
  if _,err := sqlDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS ai_server_notes (
   server_id TEXT PRIMARY KEY REFERENCES servers(id) ON DELETE CASCADE,
   encrypted_notes TEXT NOT NULL, revision TEXT NOT NULL
  )`); err != nil { return fmt.Errorf("add ai_server_notes: %w",err) }
 }

 if applied < 7 {
  statements := []string{
   `CREATE TABLE IF NOT EXISTS ai_execution_plans (
    id TEXT PRIMARY KEY, owner TEXT NOT NULL, target_id TEXT NOT NULL,
    target_label TEXT NOT NULL, target_host TEXT NOT NULL, target_port INTEGER NOT NULL,
    target_username TEXT NOT NULL, target_fingerprint TEXT NOT NULL,
    provider_revision TEXT NOT NULL, policy TEXT NOT NULL, actions TEXT NOT NULL,
    digest TEXT NOT NULL, status TEXT NOT NULL, created_at BIGINT NOT NULL,
    expires_at BIGINT NOT NULL, updated_at BIGINT NOT NULL,
    output_cipher TEXT NOT NULL DEFAULT '', error_code TEXT NOT NULL DEFAULT ''
   )`,
   `CREATE TABLE IF NOT EXISTS ai_execution_events (
    id TEXT PRIMARY KEY, plan_id TEXT NOT NULL, owner TEXT NOT NULL,
    state TEXT NOT NULL, created_at BIGINT NOT NULL
   )`,
   `CREATE INDEX IF NOT EXISTS ai_execution_owner_idx ON ai_execution_plans(owner,created_at)`,
   `CREATE INDEX IF NOT EXISTS ai_execution_event_age_idx ON ai_execution_events(created_at)`,
  }
  for _, statement := range statements {
   if _, err := sqlDB.ExecContext(ctx, statement); err != nil { return fmt.Errorf("execution schema: %w", err) }
  }
 }

 if applied < 8 {
  if _,err:=sqlDB.ExecContext(ctx,`CREATE TABLE IF NOT EXISTS ai_widgets (id TEXT PRIMARY KEY, revision TEXT NOT NULL, encrypted_spec TEXT NOT NULL, updated_at BIGINT NOT NULL)`);err!=nil{return fmt.Errorf("widget schema: %w",err)}
 }
 if applied < 9 {
  if _,err:=sqlDB.ExecContext(ctx,`CREATE TABLE IF NOT EXISTS ai_profiles (id TEXT PRIMARY KEY,name TEXT NOT NULL,endpoint TEXT NOT NULL,model TEXT NOT NULL,encrypted_key TEXT NOT NULL,revision TEXT NOT NULL)`);err!=nil{return fmt.Errorf("profile schema: %w",err)}
 }
	if applied < 10 {
		// ponytail: only the new identity schema is transactional; older migrations
		// retain their existing retry behavior rather than being rewritten here.
		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin identity schema: %w", err)
		}
		defer tx.Rollback()
		statements := []string{
			`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY, kind TEXT NOT NULL CHECK (kind IN ('local','hosted')),
			created_at BIGINT NOT NULL, disabled_at BIGINT NULL
		)`,
			`CREATE TABLE IF NOT EXISTS external_identities (
			issuer TEXT NOT NULL, subject TEXT NOT NULL,
			user_id TEXT NOT NULL REFERENCES users(id), created_at BIGINT NOT NULL,
			PRIMARY KEY (issuer,subject)
		)`,
			`CREATE TABLE IF NOT EXISTS sessions (
			token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id),
			created_at BIGINT NOT NULL, last_activity_at BIGINT NOT NULL,
			absolute_expires_at BIGINT NOT NULL, revoked_at BIGINT NULL
		)`,
			`CREATE INDEX IF NOT EXISTS sessions_user_idx ON sessions(user_id)`,
		}
		for _, statement := range statements {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("identity schema: %w", err)
			}
		}
		if err := recordVersion(ctx, tx, backend, 10); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit identity schema: %w", err)
		}
	}
	if applied < 11 {
		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin login transaction schema: %w", err)
		}
		defer tx.Rollback()
		for _, statement := range []string{
			`CREATE TABLE login_transactions (
				state_hash TEXT PRIMARY KEY NOT NULL, browser_hash TEXT NOT NULL,
				encrypted_payload TEXT NOT NULL, expires_at BIGINT NOT NULL
			)`,
			`CREATE INDEX login_transactions_expiry_idx ON login_transactions(expires_at)`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("login transaction schema: %w", err)
			}
		}
		if err := recordVersion(ctx, tx, backend, 11); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit login transaction schema: %w", err)
		}
	}
	if applied < 12 {
		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin server ownership schema: %w", err)
		}
		defer tx.Rollback()
		for _, statement := range []string{
			`ALTER TABLE servers ADD COLUMN owner_id TEXT REFERENCES users(id)`,
			`CREATE INDEX servers_owner_idx ON servers(owner_id)`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("server ownership schema: %w", err)
			}
		}
		if err := recordVersion(ctx, tx, backend, 12); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit server ownership schema: %w", err)
		}
	}
	if applied < 13 {
		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin AI ownership schema: %w", err)
		}
		defer tx.Rollback()
		for _, statement := range []string{
			`CREATE TABLE ai_user_config(user_id TEXT PRIMARY KEY NOT NULL REFERENCES users(id),endpoint TEXT NOT NULL,model TEXT NOT NULL,encrypted_key TEXT NOT NULL,revision TEXT NOT NULL)`,
			`ALTER TABLE ai_profiles ADD COLUMN owner_id TEXT REFERENCES users(id)`,
			`CREATE INDEX ai_profiles_owner_idx ON ai_profiles(owner_id)`,
			`ALTER TABLE ai_widgets ADD COLUMN owner_id TEXT REFERENCES users(id)`,
			`CREATE INDEX ai_widgets_owner_idx ON ai_widgets(owner_id)`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("AI ownership schema: %w", err)
			}
		}
		if err := recordVersion(ctx, tx, backend, 13); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit AI ownership schema: %w", err)
		}
	}
	if applied < 14 {
 tx,err:=sqlDB.BeginTx(ctx,nil);if err!=nil{return fmt.Errorf("begin administrator schema: %w",err)}
 defer tx.Rollback()
 for _,statement:=range []string{
 `CREATE TABLE user_roles(user_id TEXT NOT NULL REFERENCES users(id),role TEXT NOT NULL CHECK(role='platform_admin'),created_at BIGINT NOT NULL,PRIMARY KEY(user_id,role))`,
 `CREATE TABLE admin_audit(id TEXT PRIMARY KEY NOT NULL,action TEXT NOT NULL,target_user_id TEXT NOT NULL REFERENCES users(id),summary TEXT NOT NULL,created_at BIGINT NOT NULL)`,
 } {if _,err:=tx.ExecContext(ctx,statement);err!=nil{return fmt.Errorf("administrator schema: %w",err)}}
 if err:=recordVersion(ctx,tx,backend,14);err!=nil{return err}
 if err:=tx.Commit();err!=nil{return fmt.Errorf("commit administrator schema: %w",err)}
 }
	if applied < 15 {
		tx,err:=sqlDB.BeginTx(ctx,nil);if err!=nil{return fmt.Errorf("begin preferences schema: %w",err)}
		defer tx.Rollback()
		if _,err:=tx.ExecContext(ctx,`CREATE TABLE user_preferences (
 owner_id TEXT PRIMARY KEY NOT NULL REFERENCES users(id), document TEXT NOT NULL, revision TEXT NOT NULL
 )`);err!=nil{return fmt.Errorf("preferences schema: %w",err)}
		if err:=recordVersion(ctx,tx,backend,15);err!=nil{return err}
		if err:=tx.Commit();err!=nil{return fmt.Errorf("commit preferences schema: %w",err)}
	}
	if applied < 16 {
		tx,err:=sqlDB.BeginTx(ctx,nil); if err!=nil{return fmt.Errorf("begin platform AI schema: %w",err)}
		defer tx.Rollback()
		for _,statement:=range []string{
			`CREATE TABLE ai_platform_config(id INTEGER PRIMARY KEY CHECK(id=1),enabled BOOLEAN NOT NULL CHECK(enabled IN (TRUE,FALSE)),endpoint TEXT NOT NULL,model TEXT NOT NULL,encrypted_key TEXT NOT NULL,revision TEXT NOT NULL)`,
			`CREATE TABLE ai_platform_grants(user_id TEXT PRIMARY KEY NOT NULL REFERENCES users(id),eligible BOOLEAN NOT NULL CHECK(eligible IN (TRUE,FALSE)),request_limit BIGINT NOT NULL CHECK(request_limit>=0 AND request_limit<=9007199254740991),requests_used BIGINT NOT NULL CHECK(requests_used>=0 AND requests_used<=request_limit),revision TEXT NOT NULL)`,
		} {if _,err:=tx.ExecContext(ctx,statement);err!=nil{return fmt.Errorf("platform AI schema: %w",err)}}
		if err:=recordVersion(ctx,tx,backend,16);err!=nil{return err}
		if err:=tx.Commit();err!=nil{return fmt.Errorf("commit platform AI schema: %w",err)}
	}
	if applied < 17 {
		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil { return fmt.Errorf("begin support role schema: %w", err) }
		defer tx.Rollback()
		// SQLite requires a table rebuild; PostgreSQL can replace only the check.
		statements := []string{
			`CREATE TABLE user_roles_v17(user_id TEXT NOT NULL REFERENCES users(id),role TEXT NOT NULL CHECK(role IN ('platform_admin','support')),created_at BIGINT NOT NULL,PRIMARY KEY(user_id,role))`,
			`INSERT INTO user_roles_v17(user_id,role,created_at) SELECT user_id,role,created_at FROM user_roles`,
			`DROP TABLE user_roles`,
			`ALTER TABLE user_roles_v17 RENAME TO user_roles`,
		}
		if backend == StoragePostgres {
			statements = []string{`ALTER TABLE user_roles DROP CONSTRAINT user_roles_role_check`, `ALTER TABLE user_roles ADD CONSTRAINT user_roles_role_check CHECK(role IN ('platform_admin','support'))`}
		}
		for _, statement := range statements {
			if _, err := tx.ExecContext(ctx, statement); err != nil { return fmt.Errorf("support role schema: %w", err) }
		}
		if err := recordVersion(ctx, tx, backend, 17); err != nil { return err }
		if err := tx.Commit(); err != nil { return fmt.Errorf("commit support role schema: %w", err) }
	}
	if applied < 18 {
		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin contact snapshot schema: %w", err)
		}
		defer tx.Rollback()
		// Snapshot columns stay empty for accounts created before capture existed;
		// nothing is inferred or backfilled and emails never link identities.
		for _, column := range []struct{ name, definition string }{
			{"contact_email", "TEXT NOT NULL DEFAULT ''"},
			{"contact_name", "TEXT NOT NULL DEFAULT ''"},
			{"contact_email_verified_at", "BIGINT NULL"},
			{"contact_updated_at", "BIGINT NOT NULL DEFAULT 0"},
		} {
			present, err := hasColumn(ctx, tx, backend, "users", column.name)
			if err != nil {
				return err
			}
			if present {
				continue
			}
			if _, err := tx.ExecContext(ctx, `ALTER TABLE users ADD COLUMN `+column.name+` `+column.definition); err != nil {
				return fmt.Errorf("add users.%s: %w", column.name, err)
			}
		}
		if err := recordVersion(ctx, tx, backend, 18); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit contact snapshot schema: %w", err)
		}
	}
	return nil
}

func ensureLogoColumn(ctx context.Context, sqlDB *sql.DB, backend StorageBackend) error {
	return ensureTextColumn(ctx, sqlDB, backend, "logo", "TEXT NOT NULL DEFAULT ''")
}

func ensureTextColumn(ctx context.Context, sqlDB *sql.DB, backend StorageBackend, column, definition string) error {
	present, err := hasColumn(ctx, sqlDB, backend, "servers", column)
	if err != nil {
		return err
	}
	if present {
		return nil
	}
	query := `ALTER TABLE servers ADD COLUMN ` + column + ` ` + definition
	if _, err := sqlDB.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("add servers.%s: %w", column, err)
	}
	return nil
}

// rowQuerier is satisfied by *sql.DB and *sql.Tx for read-only probes.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func hasColumn(ctx context.Context, sqlDB rowQuerier, backend StorageBackend, table, column string) (bool, error) {
	var query string
	var args []any
	if backend == StorageSQLite {
		query = `SELECT 1 FROM pragma_table_info(?) WHERE name = ? LIMIT 1`
		args = []any{table, column}
	} else {
		query = `SELECT 1 FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2 LIMIT 1`
		args = []any{table, column}
	}
	var one int
	err := sqlDB.QueryRowContext(ctx, query, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check %s.%s: %w", table, column, err)
	}
	return true, nil
}

func ensureMigrationsTable(ctx context.Context, sqlDB *sql.DB, backend StorageBackend) error {
	var ddl string
	if backend == StorageSQLite {
		ddl = `CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY NOT NULL,
			applied_at TEXT NOT NULL
		)`
	} else {
		ddl = `CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`
	}
	_, err := sqlDB.ExecContext(ctx, ddl)
	if err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}
	return nil
}

func currentVersion(ctx context.Context, sqlDB *sql.DB) (int, error) {
	var version sql.NullInt64
	err := sqlDB.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version)
	if err != nil {
		// Table might be empty / fresh.
		if strings.Contains(err.Error(), "no such table") {
			return 0, nil
		}
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	if !version.Valid {
		return 0, nil
	}
	return int(version.Int64), nil
}

func recordVersion(ctx context.Context, tx *sql.Tx, backend StorageBackend, version int) error {
	var q string
	var args []any
	if backend == StorageSQLite {
		q = `INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)`
		args = []any{version, time.Now().UTC().Format(time.RFC3339Nano)}
	} else {
		q = `INSERT INTO schema_migrations (version, applied_at) VALUES ($1, NOW()) ON CONFLICT (version) DO NOTHING`
		args = []any{version}
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("record schema version: %w", err)
	}
	return nil
}
