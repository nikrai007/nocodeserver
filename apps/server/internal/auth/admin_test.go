package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAccountStatusOperations(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprint(postgres), func(t *testing.T) {
			db := sessionDB(t, postgres)
			ctx := context.Background()
			store, err := NewStore(db, time.Hour, func() time.Time { return time.Unix(100000, 0) })
			if err != nil {
				t.Fatal(err)
			}
			token, err := store.Issue(ctx, "other")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.Read(ctx, token); err != nil {
				t.Fatal(err)
			}
			if plan, err := RunAccountStatus(ctx, db, "local-operator", "disable-user", "other", false); err != nil || plan.Applied || !plan.AlreadyEnabled {
				t.Fatalf("dry run: %+v %v", plan, err)
			}
			var disabled sql.NullInt64
			if err := db.QueryRow(`SELECT disabled_at FROM users WHERE id='other'`).Scan(&disabled); err != nil || disabled.Valid {
				t.Fatal("dry run disabled account", err)
			}
			// Disabling must revoke cached sessions in the same commit: the token
			// that read successfully above must now fail immediately.
			plan, err := RunAccountStatus(ctx, db, "local-operator", "disable-user", "other", true)
			if err != nil || !plan.Applied || plan.SessionsRevoked != 1 {
				t.Fatalf("disable: %+v %v", plan, err)
			}
			if _, err := store.Read(ctx, token); !errors.Is(err, ErrInvalidSession) {
				t.Fatal("disabled account kept a live session")
			}
			if _, err := store.Issue(ctx, "other"); !errors.Is(err, ErrInvalidSession) {
				t.Fatal("disabled account received a new session")
			}
			// A disabled user must not be able to log back in through the identity mapping.
			if _, err := db.Exec(`INSERT INTO external_identities(issuer,subject,user_id,created_at) VALUES('https://id.example','other-subject','other',1)`); err != nil {
				t.Fatal(err)
			}
			if _, err := store.ResolveVerifiedIdentity(ctx, VerifiedIdentity{Issuer: "https://id.example", Subject: "other-subject"}); !errors.Is(err, ErrInvalidIdentity) {
				t.Fatal("disabled identity remapped")
			}
			if plan, err := RunAccountStatus(ctx, db, "local-operator", "disable-user", "other", true); err != nil || !plan.Applied || !plan.AlreadyDisabled || plan.SessionsRevoked != 0 {
				t.Fatalf("idempotent disable: %+v %v", plan, err)
			}
			if plan, err := RunAccountStatus(ctx, db, "local-operator", "enable-user", "other", true); err != nil || !plan.Applied || !plan.AlreadyDisabled {
				t.Fatalf("enable: %+v %v", plan, err)
			}
			fresh, err := store.Issue(ctx, "other")
			if err != nil {
				t.Fatal("enabled account cannot sign in")
			}
			if _, err := store.ResolveVerifiedIdentity(ctx, VerifiedIdentity{Issuer: "https://id.example", Subject: "other-subject"}); err != nil {
				t.Fatal("enabled identity rejected")
			}
			if plan, err := RunAccountStatus(ctx, db, "local-operator", "revoke-sessions", "other", true); err != nil || !plan.Applied || plan.SessionsRevoked != 1 {
				t.Fatalf("revoke sessions: %+v %v", plan, err)
			}
			if _, err := store.Read(ctx, fresh); !errors.Is(err, ErrInvalidSession) {
				t.Fatal("revoked session still valid")
			}
			if disabled.Valid {
				t.Fatal("unexpected state")
			}
			// Actions remain bounded to existing hosted accounts and require an actor.
			for _, id := range []string{"missing", "local", "", " ", "../owner", "other/contact"} {
				if _, err := RunAccountStatus(ctx, db, "local-operator", "disable-user", id, true); err == nil {
					t.Fatalf("accepted target %q", id)
				}
			}
			if _, err := RunAccountStatus(ctx, db, "", "disable-user", "other", true); err == nil {
				t.Fatal("accepted empty actor")
			}
			if _, err := RunAccountStatus(ctx, db, "local-operator", "delete-user", "other", true); err == nil {
				t.Fatal("accepted unknown action")
			}
			var summary string
			if err := db.QueryRow(`SELECT summary FROM admin_audit WHERE action='disable-user' AND target_user_id='other' ORDER BY created_at DESC LIMIT 1`).Scan(&summary); err != nil || summary != `{"actor":"local-operator"}` {
				t.Fatal("missing bounded audit", summary, err)
			}
			// The HTTP path must record the acting administrator, not a fixed label.
			if _, err := db.Exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('owner','platform_admin',1)`); err != nil {
				t.Fatal(err)
			}
			if _, err := RunAccountStatus(ctx, db, "owner", "disable-user", "other", true); err != nil {
				t.Fatal(err)
			}
			var actorRows int
			if err := db.QueryRow(`SELECT COUNT(*) FROM admin_audit WHERE action='disable-user' AND target_user_id='other' AND summary='{"actor":"owner"}'`).Scan(&actorRows); err != nil || actorRows != 1 {
				t.Fatal("HTTP actor not audited", actorRows, err)
			}
			// The admin HTTP path revalidates the actor inside the mutation
			// transaction: losing the role after any precheck must fail closed,
			// leave the target untouched and write no audit row.
			if _, err := db.Exec(`UPDATE users SET disabled_at=NULL WHERE id='other'`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`DELETE FROM user_roles WHERE user_id='owner' AND role='platform_admin'`); err != nil {
				t.Fatal(err)
			}
			var auditsBefore int
			if err := db.QueryRow(`SELECT COUNT(*) FROM admin_audit`).Scan(&auditsBefore); err != nil {
				t.Fatal(err)
			}
			if _, err := RunAccountStatusByAdmin(ctx, db, "owner", "disable-user", "other"); !errors.Is(err, ErrActorNotAdmin) {
				t.Fatalf("revoked actor authorized mutation: %v", err)
			}
			if err := db.QueryRow(`SELECT disabled_at FROM users WHERE id='other'`).Scan(&disabled); err != nil || disabled.Valid {
				t.Fatal("revoked actor disabled target", err)
			}
			var auditsAfter int
			if err := db.QueryRow(`SELECT COUNT(*) FROM admin_audit`).Scan(&auditsAfter); err != nil || auditsAfter != auditsBefore {
				t.Fatal("revoked actor wrote audit", auditsAfter, auditsBefore, err)
			}
			// A disabled administrator loses authority the same way.
			if _, err := db.Exec(`INSERT INTO user_roles(user_id,role,created_at) VALUES('owner','platform_admin',1)`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE users SET disabled_at=1 WHERE id='owner'`); err != nil {
				t.Fatal(err)
			}
			if _, err := RunAccountStatusByAdmin(ctx, db, "owner", "disable-user", "other"); !errors.Is(err, ErrActorNotAdmin) {
				t.Fatalf("disabled actor authorized mutation: %v", err)
			}
			if _, err := db.Exec(`UPDATE users SET disabled_at=NULL WHERE id='owner'`); err != nil {
				t.Fatal(err)
			}
			// The CLI path keeps its own authority contract and rejects unknown actors
			// only when they are the mutation target; it never uses the role table.
			if _, err := RunAccountStatus(ctx, db, "local-operator", "revoke-sessions", "other", true); err != nil {
				t.Fatal("CLI authority broken", err)
			}
			// Self-disable and disabling the last enabled administrator are refused.
			if _, err := RunAccountStatus(ctx, db, "owner", "disable-user", "owner", true); err == nil {
				t.Fatal("self-disable accepted")
			}
			if _, err := db.Exec(`UPDATE users SET disabled_at=1 WHERE id='other'`); err != nil {
				t.Fatal(err)
			}
			if _, err := RunAccountStatus(ctx, db, "local-operator", "disable-user", "owner", true); err == nil {
				t.Fatal("last enabled administrator disabled")
			}
			// Audit failure must roll the whole account change back.
			if !postgres {
				if _, err := RunAccountStatus(ctx, db, "local-operator", "enable-user", "other", true); err != nil {
					t.Fatal(err)
				}
				if _, err := store.Issue(ctx, "other"); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`CREATE TRIGGER fail_account_audit BEFORE INSERT ON admin_audit WHEN NEW.action='disable-user' BEGIN SELECT RAISE(ABORT,'injected'); END`); err != nil {
					t.Fatal(err)
				}
				if _, err := RunAccountStatus(ctx, db, "local-operator", "disable-user", "other", true); err == nil {
					t.Fatal("unaudited disable applied")
				}
				if err := db.QueryRow(`SELECT disabled_at FROM users WHERE id='other'`).Scan(&disabled); err != nil || disabled.Valid {
					t.Fatal("partial disable left account disabled", err)
				}
				var sessions int
				if err := db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE user_id='other' AND revoked_at IS NULL`).Scan(&sessions); err != nil || sessions != 1 {
					t.Fatal("partial disable revoked sessions", err)
				}
			}
		})
	}
}

func TestAdminOperations(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprint(postgres), func(t *testing.T) {
			db := sessionDB(t, postgres)
			ctx := context.Background()
			exec := func(query string) {
				t.Helper()
				if _, err := db.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			count := func(query string) int {
				t.Helper()
				var n int
				if err := db.QueryRow(query).Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
			bootstrap := AdminRequest{Action: "bootstrap-admin", UserID: "owner"}
			if plan, err := RunAdmin(ctx, db, bootstrap, false); err != nil || plan.Applied || plan.AlreadyAdmin {
				t.Fatalf("dry run: %+v %v", plan, err)
			}
			if count(`SELECT COUNT(*) FROM user_roles`)+count(`SELECT COUNT(*) FROM admin_audit`) != 0 {
				t.Fatal("dry run mutated")
			}
			for i := 0; i < 2; i++ {
				plan, err := RunAdmin(ctx, db, bootstrap, true)
				if err != nil || !plan.Applied || plan.AlreadyAdmin != (i == 1) {
					t.Fatalf("bootstrap: %+v %v", plan, err)
				}
			}
			if count(`SELECT COUNT(*) FROM user_roles`) != 1 || count(`SELECT COUNT(*) FROM admin_audit`) != 1 {
				t.Fatal("duplicate bootstrap mutated role/audit")
			}
			exec(`INSERT INTO users(id,kind,created_at,disabled_at) VALUES('local','local',1,NULL),('disabled','hosted',1,1)`)
			for _, id := range []string{"missing", "local", "disabled", "", " \n"} {
				for _, apply := range []bool{false, true} {
					r := bootstrap
					r.UserID = id
					if _, err := RunAdmin(ctx, db, r, apply); err == nil {
						t.Fatalf("accepted target %q", id)
					}
				}
			}
			exec(`INSERT INTO servers(id,name,host,username,auth_type,created_at,updated_at) VALUES('legacy','Legacy','example.invalid','user','password','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`)
			exec(`INSERT INTO server_credentials(id,server_id,auth_type,encrypted_secret,created_at,updated_at) VALUES('cred','legacy','password','server-ciphertext','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`)
			exec(`INSERT INTO ai_profiles(id,name,endpoint,model,encrypted_key,revision) VALUES('profile','Profile','endpoint','model','profile-ciphertext','revision')`)
			exec(`INSERT INTO ai_widgets(id,revision,encrypted_spec,updated_at) VALUES('widget','revision','widget-ciphertext',1)`)
			exec(`INSERT INTO ai_config(id,endpoint,model,encrypted_key,revision) VALUES(1,'endpoint','model','default-ciphertext','revision')`)
			assign := AdminRequest{Action: "assign-legacy", UserID: "owner", ServerIDs: []string{"legacy"}, ProfileIDs: []string{"profile"}, WidgetIDs: []string{"widget"}, CopyDefaultConfig: true}
			if _, err := RunAdmin(ctx, db, assign, false); err != nil {
				t.Fatal(err)
			}
			if count(`SELECT COUNT(*) FROM servers WHERE owner_id IS NOT NULL`) != 0 || count(`SELECT COUNT(*) FROM ai_user_config`) != 0 {
				t.Fatal("assignment dry run mutated")
			}
			bad := assign
			bad.WidgetIDs = []string{"missing"}
			if _, err := RunAdmin(ctx, db, bad, true); err == nil {
				t.Fatal("missing resource accepted")
			}
			if count(`SELECT COUNT(*) FROM servers WHERE owner_id IS NOT NULL`) != 0 {
				t.Fatal("partial assignment")
			}
			// Failure after all ownership writes must roll every write back.
			if !postgres {
				exec(`CREATE TRIGGER fail_admin_audit BEFORE INSERT ON admin_audit BEGIN SELECT RAISE(ABORT,'injected audit failure'); END`)
				if _, err := RunAdmin(ctx, db, assign, true); err == nil {
					t.Fatal("expected audit failure")
				}
				if count(`SELECT COUNT(*) FROM servers WHERE owner_id IS NOT NULL`) != 0 || count(`SELECT COUNT(*) FROM ai_user_config`) != 0 {
					t.Fatal("audit failure left partial ownership")
				}
				exec(`DROP TRIGGER fail_admin_audit`)
			}
			if plan, err := RunAdmin(ctx, db, assign, true); err != nil || !plan.Applied {
				t.Fatalf("assign: %v", err)
			}
			if count(`SELECT COUNT(*) FROM servers s JOIN server_credentials c ON c.server_id=s.id WHERE s.id='legacy' AND owner_id='owner' AND c.encrypted_secret='server-ciphertext'`) != 1 {
				t.Fatal("server changed")
			}
			if count(`SELECT COUNT(*) FROM ai_profiles WHERE id='profile' AND owner_id='owner' AND encrypted_key='profile-ciphertext' AND revision='revision'`) != 1 {
				t.Fatal("profile changed")
			}
			if count(`SELECT COUNT(*) FROM ai_widgets WHERE id='widget' AND owner_id='owner' AND encrypted_spec='widget-ciphertext' AND revision='revision'`) != 1 {
				t.Fatal("widget changed")
			}
			if count(`SELECT COUNT(*) FROM ai_config WHERE encrypted_key='default-ciphertext'`) != 1 || count(`SELECT COUNT(*) FROM ai_user_config WHERE user_id='owner' AND encrypted_key='default-ciphertext' AND revision='revision'`) != 1 {
				t.Fatal("default not preserved/copied")
			}
			if _, err := RunAdmin(ctx, db, assign, true); err == nil {
				t.Fatal("already owned resources accepted")
			}
			if _, err := RunAdmin(ctx, db, AdminRequest{Action: "assign-legacy", UserID: "owner", CopyDefaultConfig: true}, true); err == nil {
				t.Fatal("target config overwritten")
			}
			var summary string
			if err := db.QueryRow(`SELECT summary FROM admin_audit WHERE action='assign-legacy'`).Scan(&summary); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(summary, "ciphertext") || strings.Contains(summary, "endpoint") || strings.Contains(summary, "password") {
				t.Fatal("audit leaked secret/config")
			}
		})
	}
}
