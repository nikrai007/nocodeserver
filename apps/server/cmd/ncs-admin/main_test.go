package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/db"
)

func TestAdminCLIDryRunAndApply(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.db")
	database, err := db.OpenConfig(db.Config{Backend: db.StorageSQLite, SQLitePath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := db.MigrateBackend(context.Background(), database, db.StorageSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users(id,kind,created_at) VALUES('exact-user','hosted',1)`); err != nil {
		t.Fatal(err)
	}
	args := []string{"--sqlite-path", path, "--action", "bootstrap-admin", "--user-id", "exact-user"}
	var output bytes.Buffer
	if err := run(args, &output); err != nil {
		t.Fatal(err)
	}
	var plan auth.AdminPlan
	if err := json.Unmarshal(output.Bytes(), &plan); err != nil || plan.Applied || plan.UserID != "exact-user" {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_roles`).Scan(&n); err != nil || n != 0 {
		t.Fatal("dry run mutated", err)
	}
	output.Reset()
	if err := run(append(args, "--apply"), &output); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_roles`).Scan(&n); err != nil || n != 1 {
		t.Fatal("apply did not grant role", err)
	}
}

func TestAdminCLIRequiresExplicitDatabase(t *testing.T) {
	t.Setenv("ADMIN_EMPTY_DSN", "")
	for _, args := range [][]string{
		{},
		{"--sqlite-path", "missing-file", "--action", "bootstrap-admin", "--user-id", "user"},
		{"--postgres-url-env", "ADMIN_EMPTY_DSN", "--action", "bootstrap-admin", "--user-id", "user"},
		{"--sqlite-path", "x", "--postgres-url-env", "ADMIN_EMPTY_DSN"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil {
			t.Fatalf("accepted invalid arguments: %v", args)
		}
	}
}

func TestSupportCLIDryRunGrantRevoke(t *testing.T) {
	path := filepath.Join(t.TempDir(), "support.db")
	database, err := db.OpenConfig(db.Config{Backend: db.StorageSQLite, SQLitePath: path}); if err != nil { t.Fatal(err) }; defer database.Close()
	if err := db.MigrateBackend(context.Background(), database, db.StorageSQLite); err != nil { t.Fatal(err) }
	if _, err := database.Exec(`INSERT INTO users(id,kind,created_at) VALUES('support-user','hosted',1)`); err != nil { t.Fatal(err) }
	if _, err := database.Exec(`INSERT INTO user_roles VALUES('support-user','platform_admin',1)`); err != nil { t.Fatal(err) }
	for _, action := range []string{"grant-support", "revoke-support"} {
		args := []string{"--sqlite-path", path, "--action", action, "--user-id", "support-user"}
		var before, after int
		if err := database.QueryRow(`SELECT COUNT(*) FROM admin_audit`).Scan(&before); err != nil { t.Fatal(err) }
		var output bytes.Buffer
		if err := run(args, &output); err != nil { t.Fatal(err) }
		var plan auth.SupportRolePlan
		if err := json.Unmarshal(output.Bytes(), &plan); err != nil || plan.Applied { t.Fatal("support dry run failed", err) }
		if err := database.QueryRow(`SELECT COUNT(*) FROM admin_audit`).Scan(&after); err != nil || after != before { t.Fatal("dry run wrote audit", err) }
		output.Reset()
		if err := run(append(args, "--apply"), &output); err != nil { t.Fatal(err) }
		if err := database.QueryRow(`SELECT COUNT(*) FROM admin_audit WHERE action=$1`, action).Scan(&after); err != nil || after != 1 { t.Fatal("missing role audit", err) }
		var count int
		if err := database.QueryRow(`SELECT COUNT(*) FROM user_roles WHERE role='support'`).Scan(&count); err != nil { t.Fatal(err) }
		if (action == "grant-support" && count != 1) || (action == "revoke-support" && count != 0) { t.Fatal("role not updated", action, count) }
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_roles WHERE role='platform_admin'`).Scan(&count); err != nil || count != 1 { t.Fatal("support revoke changed administrator", err) }
	var output bytes.Buffer
	if err := run([]string{"--sqlite-path", path, "--action", "grant-support", "--user-id", "support-user", "--server-id", "server"}, &output); err == nil { t.Fatal("mixed support/resource assignment accepted") }
}
