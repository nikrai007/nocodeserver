// ncs-admin is a local operator command. It never selects an account by email,
// discovers production connection settings or applies database migrations.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/db"
)

type ids []string

func (v *ids) String() string      { return fmt.Sprint([]string(*v)) }
func (v *ids) Set(id string) error { *v = append(*v, id); return nil }

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("ncs-admin", flag.ContinueOnError)
	flags.SetOutput(out)
	var request auth.AdminRequest
	var servers, profiles, widgets ids
	flags.StringVar(&request.Action, "action", "", "bootstrap-admin, assign-legacy, grant-support, revoke-support, disable-user, enable-user or revoke-sessions")
	flags.StringVar(&request.UserID, "user-id", "", "exact existing enabled internal hosted user ID")
	flags.Var(&servers, "server-id", "explicit NULL-owned server ID (repeatable)")
	flags.Var(&profiles, "profile-id", "explicit NULL-owned profile ID (repeatable)")
	flags.Var(&widgets, "widget-id", "explicit NULL-owned widget ID (repeatable)")
	flags.BoolVar(&request.CopyDefaultConfig, "copy-default-config", false, "copy legacy default AI configuration only if target has none")
	sqlite := flags.String("sqlite-path", "", "explicit existing SQLite database file")
	postgresEnv := flags.String("postgres-url-env", "", "name of environment variable containing the explicit PostgreSQL DSN")
	apply := flags.Bool("apply", false, "apply the validated plan; default is read-only dry run")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if (*sqlite == "") == (*postgresEnv == "") {
		return errors.New("provide exactly one of --sqlite-path or --postgres-url-env")
	}
	supportAction := request.Action == "grant-support" || request.Action == "revoke-support"
	accountAction := request.Action == "disable-user" || request.Action == "enable-user" || request.Action == "revoke-sessions"
	if request.UserID == "" || (request.Action != "bootstrap-admin" && request.Action != "assign-legacy" && !supportAction && !accountAction) {
		return errors.New("explicit --user-id and valid --action required")
	}
	request.ServerIDs = []string(servers)
	request.ProfileIDs = []string(profiles)
	request.WidgetIDs = []string(widgets)
	if (supportAction || accountAction) && (len(servers)+len(profiles)+len(widgets) != 0 || request.CopyDefaultConfig) {
		return errors.New("role and account operations cannot assign resources")
	}
	cfg := db.Config{Backend: db.StorageSQLite, SQLitePath: *sqlite}
	if *sqlite != "" {
		info, err := os.Stat(*sqlite)
		if err != nil {
			return errors.New("SQLite database must already exist")
		}
		if !info.Mode().IsRegular() {
			return errors.New("SQLite database must be a regular file")
		}
	} else {
		dsn := os.Getenv(*postgresEnv)
		if dsn == "" {
			return errors.New("explicit PostgreSQL DSN environment variable is empty")
		}
		cfg = db.Config{Backend: db.StoragePostgres, PostgresURL: dsn}
	}
	database, err := db.OpenConfig(cfg)
	if err != nil {
		return errors.New("cannot open explicit database; verify connection configuration")
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if supportAction {
		plan, err := auth.RunSupportRole(ctx, database, request.Action, request.UserID, *apply)
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(plan)
	}
	if accountAction {
		plan, err := auth.RunAccountStatus(ctx, database, "local-operator", request.Action, request.UserID, *apply)
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(plan)
	}
	plan, err := auth.RunAdmin(ctx, database, request, *apply)
	if err != nil {
		return fmt.Errorf("admin operation rejected (database must already be migrated): %w", err)
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(plan)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
