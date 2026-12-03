package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
)

func validSupportID(id string) bool {
	return id != "" && id != "." && id != ".." && id == strings.TrimSpace(id) && len(id) <= 255 && !strings.Contains(id, "/") && strings.IndexFunc(id, unicode.IsControl) < 0
}

func supportAudit(ctx context.Context, tx *sql.Tx, actor, target, action string) error {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	summary, err := json.Marshal(struct {
		Actor string `json:"actor"`
	}{actor})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO admin_audit(id,action,target_user_id,summary,created_at) VALUES($1,$2,$3,$4,$5)`, hex.EncodeToString(id[:]), action, target, string(summary), time.Now().Unix())
	return err
}

type SupportRolePlan struct {
	Action         string `json:"action"`
	UserID         string `json:"userId"`
	AlreadySupport bool   `json:"alreadySupport"`
	Applied        bool   `json:"applied"`
}

// RunSupportRole is local operator-only, never an HTTP grant or public signup path.
// Revocation also accepts disabled hosted accounts. Dry runs make no writes.
func RunSupportRole(ctx context.Context, database *sql.DB, action, userID string, apply bool) (SupportRolePlan, error) {
	plan := SupportRolePlan{Action: action, UserID: userID}
	if database == nil || !validSupportID(userID) || (action != "grant-support" && action != "revoke-support") {
		return plan, errors.New("explicit support action and internal user ID required")
	}
	tx, err := database.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return plan, errors.New("support role operation unavailable")
	}
	defer tx.Rollback()
	var disabled sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT disabled_at FROM users WHERE id=$1 AND kind='hosted'`, userID).Scan(&disabled); err != nil {
		return plan, errors.New("existing hosted user required")
	}
	if action == "grant-support" && disabled.Valid {
		return plan, errors.New("support grants require an enabled user")
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_roles WHERE user_id=$1 AND role='support')`, userID).Scan(&plan.AlreadySupport); err != nil {
		return plan, errors.New("support role operation unavailable")
	}
	if !apply {
		return plan, nil
	}
	if action == "grant-support" {
		_, err = tx.ExecContext(ctx, `INSERT INTO user_roles(user_id,role,created_at) VALUES($1,'support',$2) ON CONFLICT(user_id,role) DO NOTHING`, userID, time.Now().Unix())
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM user_roles WHERE user_id=$1 AND role='support'`, userID)
	}
	if err != nil {
		return plan, errors.New("support role operation unavailable")
	}
	if err := supportAudit(ctx, tx, "local-operator", userID, action); err != nil {
		return plan, errors.New("support role audit unavailable")
	}
	if err := tx.Commit(); err != nil {
		return plan, errors.New("support role operation unavailable")
	}
	plan.Applied = true
	return plan, nil
}

// NewSupportHTTP exposes one exact account status or its verified contact
// snapshot. It returns no roles, resource identifiers, credentials, chat,
// sessions or other workspace data. Every successful read is audited in the
// same transaction that produces it.
func NewSupportHTTP(sessions *HTTP) (http.Handler, error) {
	if sessions == nil || sessions.store == nil || sessions.store.db == nil {
		return nil, errors.New("support HTTP requires session persistence")
	}
	return sessions.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", 405)
			return
		}
		const prefix = "/api/support/users/"
		const contactSuffix = "/contact"
		path := r.URL.Path
		id := strings.TrimPrefix(path, prefix)
		contact := false
		if strings.HasSuffix(id, contactSuffix) {
			contact = true
			id = strings.TrimSuffix(id, contactSuffix)
		}
		if !strings.HasPrefix(path, prefix) || !validSupportID(id) || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		actor, _ := RequestSession(r)
		tx, err := sessions.store.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			http.Error(w, "support service unavailable", 503)
			return
		}
		defer tx.Rollback()
		var allowed bool
		if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users u JOIN user_roles roles ON roles.user_id=u.id WHERE u.id=$1 AND u.kind='hosted' AND u.disabled_at IS NULL AND roles.role='support')`, actor.UserID).Scan(&allowed); err != nil {
			http.Error(w, "support service unavailable", 503)
			return
		}
		if !allowed {
			http.Error(w, "support role required", 403)
			return
		}
		if contact {
			var record struct {
				ID              string `json:"id"`
				Email           string `json:"email"`
				Name            string `json:"name"`
				EmailVerifiedAt *int64 `json:"emailVerifiedAt"`
				UpdatedAt       int64  `json:"updatedAt"`
			}
			var verified, updated sql.NullInt64
			err = tx.QueryRowContext(r.Context(), `SELECT id,contact_email,contact_name,contact_email_verified_at,contact_updated_at FROM users WHERE id=$1 AND kind='hosted'`, id).Scan(&record.ID, &record.Email, &record.Name, &verified, &updated)
			if errors.Is(err, sql.ErrNoRows) {
				http.NotFound(w, r)
				return
			}
			if err != nil {
				http.Error(w, "support service unavailable", 503)
				return
			}
			if record.Email == "" {
				// No verified snapshot was captured (older account or a provider that
				// stopped returning one). Never synthesize a contact from elsewhere.
				record.Name = ""
				record.EmailVerifiedAt = nil
				record.UpdatedAt = 0
			} else {
				if verified.Valid {
					record.EmailVerifiedAt = &verified.Int64
				}
				if updated.Valid {
					record.UpdatedAt = updated.Int64
				}
			}
			if err := supportAudit(r.Context(), tx, actor.UserID, id, "support.contact-read"); err != nil {
				http.Error(w, "support audit unavailable", 503)
				return
			}
			if err := tx.Commit(); err != nil {
				http.Error(w, "support service unavailable", 503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(record)
			return
		}
		var status struct {
			ID         string `json:"id"`
			CreatedAt  int64  `json:"createdAt"`
			DisabledAt *int64 `json:"disabledAt"`
		}
		var disabled sql.NullInt64
		err = tx.QueryRowContext(r.Context(), `SELECT id,created_at,disabled_at FROM users WHERE id=$1 AND kind='hosted'`, id).Scan(&status.ID, &status.CreatedAt, &disabled)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "support service unavailable", 503)
			return
		}
		if disabled.Valid {
			status.DisabledAt = &disabled.Int64
		}
		if err := supportAudit(r.Context(), tx, actor.UserID, id, "support.status-read"); err != nil {
			http.Error(w, "support audit unavailable", 503)
			return
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "support service unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
	})), nil
}
