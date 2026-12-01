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
const CurrentSchemaVersion = 9

// Migrate applies pending schema migrations for the active storage backend.
// It never drops user tables or recreates the database.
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
	if err := recordVersion(ctx, sqlDB, backend, CurrentSchemaVersion); err != nil {
		return err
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

func hasColumn(ctx context.Context, sqlDB *sql.DB, backend StorageBackend, table, column string) (bool, error) {
	var query string
	var args []any
	if backend == StorageSQLite {
		query = `SELECT 1 FROM pragma_table_info(?) WHERE name = ? LIMIT 1`
		args = []any{table, column}
	} else {
		query = `SELECT 1 FROM information_schema.columns WHERE table_name = $1 AND column_name = $2 LIMIT 1`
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

func recordVersion(ctx context.Context, sqlDB *sql.DB, backend StorageBackend, version int) error {
	var q string
	var args []any
	if backend == StorageSQLite {
		q = `INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)`
		args = []any{version, time.Now().UTC().Format(time.RFC3339Nano)}
	} else {
		q = `INSERT INTO schema_migrations (version, applied_at) VALUES ($1, NOW()) ON CONFLICT (version) DO NOTHING`
		args = []any{version}
	}
	if _, err := sqlDB.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("record schema version: %w", err)
	}
	return nil
}
