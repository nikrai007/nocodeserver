package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// AdminRequest is an explicit local operator instruction, never an HTTP input.
// UserID is the existing internal hosted user ID, not an email or OIDC subject.
type AdminRequest struct {
	Action            string   `json:"action"`
	UserID            string   `json:"userId"`
	ServerIDs         []string `json:"serverIds,omitempty"`
	ProfileIDs        []string `json:"profileIds,omitempty"`
	WidgetIDs         []string `json:"widgetIds,omitempty"`
	CopyDefaultConfig bool     `json:"copyDefaultConfig,omitempty"`
}

type AdminPlan struct {
	AdminRequest
	AlreadyAdmin bool `json:"alreadyAdmin,omitempty"`
	Applied      bool `json:"applied"`
}

// AccountStatusPlan is the bounded result of an explicit account-status change.
// It never includes contact details, resources or secrets.
type AccountStatusPlan struct {
	Action          string `json:"action"`
	UserID          string `json:"userId"`
	AlreadyDisabled bool   `json:"alreadyDisabled,omitempty"`
	AlreadyEnabled  bool   `json:"alreadyEnabled,omitempty"`
	SessionsRevoked int64  `json:"sessionsRevoked"`
	Applied         bool   `json:"applied"`
}

// ErrActorNotAdmin reports that the acting account is not an enabled platform
// administrator at transaction time. HTTP callers map it to 403.
var ErrActorNotAdmin = errors.New("administrator role required")

// RunAccountStatus disables, enables or revokes sessions for one exact hosted
// account with local-operator authority (the CLI path). Disabling revokes
// sessions in the same transaction so cached session reads, owner-runtime
// access and reconnects fail immediately; the user row remains for audit and
// resource ownership. The actor is recorded in the same audited transaction.
// Administrators cannot disable themselves, and disabling must leave at least
// one enabled administrator. Dry runs only read.
func RunAccountStatus(ctx context.Context, db *sql.DB, actor, action, userID string, apply bool) (AccountStatusPlan, error) {
	return runAccountStatus(ctx, db, actor, action, userID, false, apply)
}

// RunAccountStatusByAdmin is the HTTP mutation path. Beyond the request-time
// role precheck, the acting account must still be an enabled hosted
// platform_admin when this transaction runs, so a role/session revoked between
// precheck and write cannot authorize the mutation. The CLI keeps the separate
// local-operator authority through RunAccountStatus.
func RunAccountStatusByAdmin(ctx context.Context, db *sql.DB, actor, action, userID string) (AccountStatusPlan, error) {
	return runAccountStatus(ctx, db, actor, action, userID, true, true)
}

func runAccountStatus(ctx context.Context, db *sql.DB, actor, action, userID string, requireAdmin, apply bool) (AccountStatusPlan, error) {
	plan := AccountStatusPlan{Action: action, UserID: userID}
	if db == nil || !validAccountID(actor) || !validAccountID(userID) ||
		(action != "disable-user" && action != "enable-user" && action != "revoke-sessions") {
		return plan, errors.New("explicit account action, actor and internal user ID required")
	}
	if action == "disable-user" && actor == userID {
		return plan, errors.New("administrators cannot disable their own account")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return plan, errors.New("account operation unavailable")
	}
	defer tx.Rollback()
	if requireAdmin {
		// Same-transaction authority check: the actor's enabled status and role
		// are part of this serializable transaction, not an earlier request read.
		var allowed bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
  SELECT 1 FROM users u JOIN user_roles roles ON roles.user_id=u.id
  WHERE u.id=$1 AND u.kind='hosted' AND u.disabled_at IS NULL AND roles.role='platform_admin')`, actor).Scan(&allowed); err != nil {
			return plan, errors.New("account operation unavailable")
		}
		if !allowed {
			return plan, ErrActorNotAdmin
		}
	}
	var disabled sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT disabled_at FROM users WHERE id=$1 AND kind='hosted'`, userID).Scan(&disabled); err != nil {
		return plan, errors.New("existing hosted user required")
	}
	plan.AlreadyDisabled = disabled.Valid
	plan.AlreadyEnabled = !disabled.Valid
	if action == "disable-user" && !disabled.Valid {
		var targetAdmin, otherAdmins int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_roles WHERE user_id=$1 AND role='platform_admin'`, userID).Scan(&targetAdmin); err != nil {
			return plan, errors.New("account operation unavailable")
		}
		if targetAdmin == 1 {
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users u JOIN user_roles roles ON roles.user_id=u.id
  WHERE roles.role='platform_admin' AND u.kind='hosted' AND u.disabled_at IS NULL AND u.id<>$1`, userID).Scan(&otherAdmins); err != nil {
				return plan, errors.New("account operation unavailable")
			}
			if otherAdmins == 0 {
				return plan, errors.New("cannot disable the last enabled administrator")
			}
		}
	}
	if !apply {
		return plan, nil
	}
	now := time.Now().Unix()
	if action == "disable-user" && !disabled.Valid {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET disabled_at=$2 WHERE id=$1 AND kind='hosted' AND disabled_at IS NULL`, userID, now); err != nil {
			return plan, errors.New("account operation unavailable")
		}
	}
	if action == "enable-user" {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET disabled_at=NULL WHERE id=$1 AND kind='hosted'`, userID); err != nil {
			return plan, errors.New("account operation unavailable")
		}
	}
	if action == "disable-user" || action == "revoke-sessions" {
		result, err := tx.ExecContext(ctx, `UPDATE sessions SET revoked_at=$2 WHERE user_id=$1 AND revoked_at IS NULL`, userID, now)
		if err != nil {
			return plan, errors.New("account operation unavailable")
		}
		if plan.SessionsRevoked, err = result.RowsAffected(); err != nil {
			return plan, errors.New("account operation unavailable")
		}
	}
	if err := supportAudit(ctx, tx, actor, userID, action); err != nil {
		return plan, errors.New("account operation audit unavailable")
	}
	if err := tx.Commit(); err != nil {
		return plan, errors.New("account operation unavailable")
	}
	plan.Applied = true
	return plan, nil
}

func validAccountID(id string) bool {
	return id != "" && id != "." && id != ".." && id == strings.TrimSpace(id) && len(id) <= 255 &&
		!strings.Contains(id, "/") && strings.IndexFunc(id, unicode.IsControl) < 0
}

// RunAdmin validates a concrete plan before any writes. Dry runs use only reads;
// apply revalidates inside a serializable transaction and audits the same commit.
// It does not migrate schemas, discover an owner, or copy/decrypt secret values.
func RunAdmin(ctx context.Context, db *sql.DB, request AdminRequest, apply bool) (AdminPlan, error) {
	plan := AdminPlan{AdminRequest: request}
	validID := func(id string) bool {
		return strings.TrimSpace(id) != "" && len(id) <= 255 && strings.IndexFunc(id, unicode.IsControl) < 0
	}
	if db == nil || !validID(request.UserID) {
		return plan, errors.New("existing internal user ID and database required")
	}
	groups := []struct {
		table string
		ids   []string
	}{{"servers", request.ServerIDs}, {"ai_profiles", request.ProfileIDs}, {"ai_widgets", request.WidgetIDs}}
	count := 0
	for _, group := range groups {
		seen := map[string]bool{}
		for _, id := range group.ids {
			if !validID(id) || seen[id] {
				return plan, errors.New("resource IDs must be nonempty, valid and unique")
			}
			seen[id] = true
			count++
		}
	}
	if count > 1000 {
		return plan, errors.New("at most 1000 explicit resources per operation")
	}
	switch request.Action {
	case "bootstrap-admin":
		if count != 0 || request.CopyDefaultConfig {
			return plan, errors.New("bootstrap cannot assign resources")
		}
	case "assign-legacy":
		if count == 0 && !request.CopyDefaultConfig {
			return plan, errors.New("select explicit legacy resources or default configuration")
		}
	default:
		return plan, errors.New("action must be bootstrap-admin or assign-legacy")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return plan, err
	}
	defer tx.Rollback()
	var user string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND kind='hosted' AND disabled_at IS NULL`, request.UserID).Scan(&user); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return plan, errors.New("target must be an existing enabled hosted user")
		}
		return plan, err
	}
	if request.Action == "bootstrap-admin" {
		var roles int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_roles WHERE user_id=$1 AND role='platform_admin'`, user).Scan(&roles); err != nil {
			return plan, err
		}
		plan.AlreadyAdmin = roles == 1
	} else {
		for _, group := range groups {
			for _, id := range group.ids {
				var owner sql.NullString
				if err := tx.QueryRowContext(ctx, `SELECT owner_id FROM `+group.table+` WHERE id=$1`, id).Scan(&owner); err != nil {
					if errors.Is(err, sql.ErrNoRows) {
						return plan, fmt.Errorf("unknown %s ID %q", group.table, id)
					}
					return plan, err
				}
				if owner.Valid {
					return plan, fmt.Errorf("%s ID %q is already owned", group.table, id)
				}
			}
		}
		if request.CopyDefaultConfig {
			var legacy, target int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_config WHERE id=1`).Scan(&legacy); err != nil {
				return plan, err
			}
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_user_config WHERE user_id=$1`, user).Scan(&target); err != nil {
				return plan, err
			}
			if legacy != 1 || target != 0 {
				return plan, errors.New("default copy requires legacy configuration and no target configuration")
			}
		}
	}
	if !apply {
		return plan, nil
	}
	if plan.AlreadyAdmin {
		plan.Applied = true
		return plan, nil
	}
	if request.Action == "bootstrap-admin" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_roles(user_id,role,created_at) VALUES($1,'platform_admin',$2)`, user, time.Now().Unix()); err != nil {
			return plan, err
		}
	} else {
		for _, group := range groups {
			for _, id := range group.ids {
				result, err := tx.ExecContext(ctx, `UPDATE `+group.table+` SET owner_id=$1 WHERE id=$2 AND owner_id IS NULL`, user, id)
				if err != nil {
					return plan, err
				}
				n, err := result.RowsAffected()
				if err != nil {
					return plan, err
				}
				if n != 1 {
					return plan, errors.New("resource changed; rerun dry run")
				}
			}
		}
		if request.CopyDefaultConfig {
			result, err := tx.ExecContext(ctx, `INSERT INTO ai_user_config(user_id,endpoint,model,encrypted_key,revision) SELECT $1,endpoint,model,encrypted_key,revision FROM ai_config WHERE id=1`, user)
			if err != nil {
				return plan, err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return plan, err
			}
			if n != 1 {
				return plan, errors.New("legacy configuration changed; rerun dry run")
			}
		}
	}
	// Audit contains only explicit IDs/action flags; never names, endpoints or secrets.
	summary, err := json.Marshal(request)
	if err != nil {
		return plan, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return plan, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO admin_audit(id,action,target_user_id,summary,created_at) VALUES($1,$2,$3,$4,$5)`, hex.EncodeToString(random[:]), request.Action, user, string(summary), time.Now().Unix()); err != nil {
		return plan, err
	}
	if err := tx.Commit(); err != nil {
		return plan, err
	}
	plan.Applied = true
	return plan, nil
}
