package auth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"nocodeserver/server/internal/logging"
)

// AdminPolicy is a read-only snapshot of deployment policy already enforced by
// configuration. It never includes secrets, file paths or provider credentials.
type AdminPolicy struct {
	SessionIdleSeconds     int64  `json:"sessionIdleSeconds"`
	SessionAbsoluteSeconds int64  `json:"sessionAbsoluteSeconds"`
	LogDestination         string `json:"logDestination"`
	LogRetentionScope      string `json:"logRetentionScope"`
	LogMaxMB               *int   `json:"logMaxMB"`
	LogBackups             *int   `json:"logBackups"`
}

func (h *HTTP) policy() AdminPolicy {
	// Report application-enforced file limits only. Container retention remains
	// external/unknown, and a fresh env read cannot alter the running snapshot.
	effective := logging.ActivePolicy()
	return AdminPolicy{
		SessionIdleSeconds:     int64(h.store.idleTimeout / time.Second),
		SessionAbsoluteSeconds: int64(h.store.lifetime / time.Second),
		LogDestination:         effective.Destination,
		LogRetentionScope:      effective.RetentionScope,
		LogMaxMB:               effective.MaxMB,
		LogBackups:             effective.Backups,
	}
}

func actionSuffixAction(suffix string) string {
	switch suffix {
	case "disable":
		return "disable-user"
	case "enable":
		return "enable-user"
	}
	return "revoke-sessions"
}

// NewAdminHTTP exposes hosted account status and redacted operator audit, plus
// audited account-status mutations. A platform role never grants access to
// another user's resources, contact snapshot or secrets.
func NewAdminHTTP(sessions *HTTP) (http.Handler, error) {
	if sessions == nil || sessions.store == nil || sessions.store.db == nil {
		return nil, errors.New("admin HTTP requires session persistence")
	}
	const usersPath = "/api/admin/users"
	const mutationPrefix = usersPath + "/"
	mutate := func(w http.ResponseWriter, r *http.Request, actor, id, action string) {
		if r.Method != http.MethodPost || r.URL.RawQuery != "" || !validAccountID(id) || r.ContentLength != 0 {
			http.NotFound(w, r)
			return
		}
		plan, err := RunAccountStatusByAdmin(r.Context(), sessions.store.db, actor, action, id)
		if errors.Is(err, ErrActorNotAdmin) {
			http.Error(w, "administrator role required", http.StatusForbidden)
			return
		}
		if err != nil {
			http.Error(w, "admin operation rejected", http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(plan)
	}
	return sessions.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, _ := RequestSession(r)
		var allowed bool
		err := sessions.store.db.QueryRowContext(r.Context(), `SELECT EXISTS (
  SELECT 1 FROM users u JOIN user_roles roles ON roles.user_id=u.id
  WHERE u.id=$1 AND u.kind='hosted' AND u.disabled_at IS NULL AND roles.role='platform_admin')`, session.UserID).Scan(&allowed)
		if err != nil {
			http.Error(w, "admin service unavailable", http.StatusServiceUnavailable)
			return
		}
		if !allowed {
			http.Error(w, "administrator role required", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, mutationPrefix) {
			rest := strings.TrimPrefix(r.URL.Path, mutationPrefix)
			for _, action := range []string{"disable", "enable", "revoke-sessions"} {
				if strings.HasSuffix(rest, "/"+action) {
					mutate(w, r, session.UserID, strings.TrimSuffix(rest, "/"+action), actionSuffixAction(action))
					return
				}
			}
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/api/admin/policy" {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if r.URL.RawQuery != "" {
				http.Error(w, "invalid query", 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(sessions.policy())
			return
		}
		if r.URL.Path != usersPath && r.URL.Path != "/api/admin/audit" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			http.Error(w, "invalid query", 400)
			return
		}
		limit := 50
		for key, values := range query {
			if len(values) != 1 || (key != "limit" && (key != "after" || r.URL.Path != usersPath)) {
				http.Error(w, "invalid query", 400)
				return
			}
		}
		if query.Has("limit") {
			limit, err = strconv.Atoi(query.Get("limit"))
		}
		after := query.Get("after")
		if err != nil || limit < 1 || limit > 100 || len(after) > 255 || strings.IndexFunc(after, unicode.IsControl) >= 0 {
			http.Error(w, "invalid query", 400)
			return
		}
		if r.URL.Path == usersPath {
			type account struct {
				ID            string `json:"id"`
				CreatedAt     int64  `json:"createdAt"`
				DisabledAt    *int64 `json:"disabledAt"`
				PlatformAdmin bool   `json:"platformAdmin"`
			}
			rows, err := sessions.store.db.QueryContext(r.Context(), `SELECT id,created_at,disabled_at,
  EXISTS(SELECT 1 FROM user_roles WHERE user_id=users.id AND role='platform_admin')
  FROM users WHERE kind='hosted' AND id>$1 ORDER BY id LIMIT $2`, after, limit+1)
			if err != nil {
				http.Error(w, "admin service unavailable", 503)
				return
			}
			defer rows.Close()
			accounts := []account{}
			for rows.Next() {
				var item account
				var disabled sql.NullInt64
				if err := rows.Scan(&item.ID, &item.CreatedAt, &disabled, &item.PlatformAdmin); err != nil {
					http.Error(w, "admin service unavailable", 503)
					return
				}
				if disabled.Valid {
					item.DisabledAt = &disabled.Int64
				}
				accounts = append(accounts, item)
			}
			if err := rows.Err(); err != nil {
				http.Error(w, "admin service unavailable", 503)
				return
			}
			next := ""
			if len(accounts) > limit {
				accounts = accounts[:limit]
				next = accounts[len(accounts)-1].ID
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				Users      []account `json:"users"`
				NextCursor string    `json:"nextCursor,omitempty"`
			}{accounts, next})
			return
		}
		type audit struct {
			ID           string `json:"id"`
			Action       string `json:"action"`
			TargetUserID string `json:"targetUserId"`
			CreatedAt    int64  `json:"createdAt"`
		}
		rows, err := sessions.store.db.QueryContext(r.Context(), `SELECT id,action,target_user_id,created_at FROM admin_audit ORDER BY created_at DESC,id DESC LIMIT $1`, limit)
		if err != nil {
			http.Error(w, "admin service unavailable", 503)
			return
		}
		defer rows.Close()
		events := []audit{}
		for rows.Next() {
			var event audit
			if err := rows.Scan(&event.ID, &event.Action, &event.TargetUserID, &event.CreatedAt); err != nil {
				http.Error(w, "admin service unavailable", 503)
				return
			}
			events = append(events, event)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "admin service unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Events []audit `json:"events"`
		}{events})
	})), nil
}
