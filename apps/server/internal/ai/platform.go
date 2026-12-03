package ai

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"

	"nocodeserver/server/internal/crypto"
)

var (
	ErrPlatformForbidden   = errors.New("platform administrator required")
	ErrPlatformInvalid     = errors.New("invalid platform AI configuration")
	ErrPlatformConflict    = errors.New("platform AI configuration changed")
	ErrPlatformUnavailable = errors.New("platform AI unavailable")
	ErrPlatformQuota       = errors.New("platform AI unavailable or request allotment exhausted")
)

type PlatformConfig struct {
	Revision   string `json:"revision"`
	Enabled    bool   `json:"enabled"`
	Endpoint   string `json:"endpoint"`
	Model      string `json:"model"`
	Configured bool   `json:"configured"`
}

type PlatformConfigUpdate struct {
	Revision string `json:"revision"`
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	APIKey   string `json:"apiKey"`
}

type PlatformGrant struct {
	Revision     string `json:"revision"`
	Eligible     bool   `json:"eligible"`
	RequestLimit int64  `json:"requestLimit"`
	RequestsUsed int64  `json:"requestsUsed"`
}

type PlatformGrantUpdate struct {
	Revision     string `json:"revision"`
	Eligible     bool   `json:"eligible"`
	RequestLimit int64  `json:"requestLimit"`
}

type PlatformAvailability struct {
	Available         bool   `json:"available"`
	Revision          string `json:"revision"`
	Model             string `json:"model"`
	RequestsRemaining int64  `json:"requestsRemaining"`
}

type PlatformStore struct {
	db     *sql.DB
	cipher crypto.Cipher
}

func NewPlatformStore(db *sql.DB, cipher crypto.Cipher) (*PlatformStore, error) {
	if db == nil || cipher == nil {
		return nil, ErrPlatformInvalid
	}
	return &PlatformStore{db: db, cipher: cipher}, nil
}

type platformQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func platformAdmin(ctx context.Context, q platformQuery, actor string) error {
	var allowed bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users u JOIN user_roles r ON r.user_id=u.id WHERE u.id=$1 AND u.kind='hosted' AND u.disabled_at IS NULL AND r.role='platform_admin')`, actor).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrPlatformForbidden
	}
	return nil
}

func readPlatformConfig(ctx context.Context, q platformQuery) (PlatformConfig, string, error) {
	var c PlatformConfig
	var encrypted string
	err := q.QueryRowContext(ctx, `SELECT enabled,endpoint,model,encrypted_key,revision FROM ai_platform_config WHERE id=1`).Scan(&c.Enabled, &c.Endpoint, &c.Model, &encrypted, &c.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return c, "", nil
	}
	c.Configured = encrypted != ""
	return c, encrypted, err
}

func (s *PlatformStore) GetConfig(ctx context.Context, actor string) (PlatformConfig, error) {
	if err := platformAdmin(ctx, s.db, actor); err != nil {
		return PlatformConfig{}, err
	}
	c, _, err := readPlatformConfig(ctx, s.db)
	return c, err
}

func platformAudit(ctx context.Context, tx *sql.Tx, actor, target, action string) error {
	id, err := widgetID()
	if err != nil {
		return err
	}
	// Only internal actor identity is retained; never keys, prompts or endpoints.
	_, err = tx.ExecContext(ctx, `INSERT INTO admin_audit(id,action,target_user_id,summary,created_at) VALUES($1,$2,$3,$4,$5)`, id, action, target, "actor="+actor, time.Now().Unix())
	return err
}

func (s *PlatformStore) PutConfig(ctx context.Context, actor string, in PlatformConfigUpdate) (PlatformConfig, error) {
	if !profileIDValid(in.Revision) || in.Revision == "new" || len(in.APIKey) > 8192 || strings.ContainsAny(in.APIKey, "\r\n") {
		return PlatformConfig{}, ErrPlatformInvalid
	}
	// Enabling requires explicit host policy; disabling must remain possible even
	// after that policy is removed. Disabled metadata is never used for dispatch.
	if len(in.Endpoint) > 2048 || len(in.Model) > 200 || (in.Enabled && (strings.TrimSpace(os.Getenv("NOCODE_AI_ALLOWED_HOSTS")) == "" || ValidateConfig(Config{Endpoint: in.Endpoint, Model: in.Model}, os.Getenv("NOCODE_AI_ALLOWED_HOSTS")) != nil)) {
		return PlatformConfig{}, ErrPlatformInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return PlatformConfig{}, err
	}
	defer tx.Rollback()
	if err := platformAdmin(ctx, tx, actor); err != nil {
		return PlatformConfig{}, err
	}
	old, encrypted, err := readPlatformConfig(ctx, tx)
	if err != nil {
		return PlatformConfig{}, err
	}
	if old.Revision != in.Revision {
		return PlatformConfig{}, ErrPlatformConflict
	}
	if strings.TrimSpace(in.APIKey) != "" {
		encrypted, err = s.cipher.Encrypt(strings.TrimSpace(in.APIKey))
		if err != nil {
			return PlatformConfig{}, err
		}
	}
	if in.Enabled && encrypted == "" {
		return PlatformConfig{}, ErrPlatformInvalid
	}
	revision, err := widgetID()
	if err != nil {
		return PlatformConfig{}, err
	}
	var result sql.Result
	if in.Revision == "" {
		result, err = tx.ExecContext(ctx, `INSERT INTO ai_platform_config(id,enabled,endpoint,model,encrypted_key,revision) VALUES(1,$1,$2,$3,$4,$5) ON CONFLICT(id) DO NOTHING`, in.Enabled, in.Endpoint, in.Model, encrypted, revision)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE ai_platform_config SET enabled=$1,endpoint=$2,model=$3,encrypted_key=$4,revision=$5 WHERE id=1 AND revision=$6`, in.Enabled, in.Endpoint, in.Model, encrypted, revision, in.Revision)
	}
	if err != nil {
		return PlatformConfig{}, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return PlatformConfig{}, err
	}
	if count != 1 {
		return PlatformConfig{}, ErrPlatformConflict
	}
	if err := platformAudit(ctx, tx, actor, actor, "ai-platform-config"); err != nil {
		return PlatformConfig{}, err
	}
	if err := tx.Commit(); err != nil {
		return PlatformConfig{}, err
	}
	return PlatformConfig{Revision: revision, Enabled: in.Enabled, Endpoint: in.Endpoint, Model: in.Model, Configured: encrypted != ""}, nil
}

func readPlatformGrant(ctx context.Context, q platformQuery, user string) (PlatformGrant, error) {
	var g PlatformGrant
	var revision sql.NullString
	err := q.QueryRowContext(ctx, `SELECT g.revision,COALESCE(g.eligible,FALSE),COALESCE(g.request_limit,0),COALESCE(g.requests_used,0) FROM users u LEFT JOIN ai_platform_grants g ON g.user_id=u.id WHERE u.id=$1 AND u.kind='hosted' AND u.disabled_at IS NULL`, user).Scan(&revision, &g.Eligible, &g.RequestLimit, &g.RequestsUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrPlatformUnavailable
	}
	g.Revision = revision.String
	return g, err
}

func (s *PlatformStore) GetGrant(ctx context.Context, actor, user string) (PlatformGrant, error) {
	if err := platformAdmin(ctx, s.db, actor); err != nil {
		return PlatformGrant{}, err
	}
	return readPlatformGrant(ctx, s.db, user)
}

func (s *PlatformStore) PutGrant(ctx context.Context, actor, user string, in PlatformGrantUpdate) (PlatformGrant, error) {
	if !profileIDValid(in.Revision) || in.Revision == "new" || in.RequestLimit < 0 || in.RequestLimit > 9007199254740991 {
		return PlatformGrant{}, ErrPlatformInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return PlatformGrant{}, err
	}
	defer tx.Rollback()
	if err := platformAdmin(ctx, tx, actor); err != nil {
		return PlatformGrant{}, err
	}
	old, err := readPlatformGrant(ctx, tx, user)
	if err != nil {
		return PlatformGrant{}, err
	}
	if old.Revision != in.Revision {
		return PlatformGrant{}, ErrPlatformConflict
	}
	if in.RequestLimit < old.RequestsUsed {
		return PlatformGrant{}, ErrPlatformInvalid
	}
	revision, err := widgetID()
	if err != nil {
		return PlatformGrant{}, err
	}
	var result sql.Result
	if in.Revision == "" {
		result, err = tx.ExecContext(ctx, `INSERT INTO ai_platform_grants(user_id,eligible,request_limit,requests_used,revision) VALUES($1,$2,$3,0,$4) ON CONFLICT(user_id) DO NOTHING`, user, in.Eligible, in.RequestLimit, revision)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE ai_platform_grants SET eligible=$1,request_limit=$2,revision=$3 WHERE user_id=$4 AND revision=$5 AND requests_used<=$2`, in.Eligible, in.RequestLimit, revision, user, in.Revision)
	}
	if err != nil {
		return PlatformGrant{}, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return PlatformGrant{}, err
	}
	if count != 1 {
		return PlatformGrant{}, ErrPlatformConflict
	}
	if err := platformAudit(ctx, tx, actor, user, "ai-platform-grant"); err != nil {
		return PlatformGrant{}, err
	}
	if err := tx.Commit(); err != nil {
		return PlatformGrant{}, err
	}
	return PlatformGrant{Revision: revision, Eligible: in.Eligible, RequestLimit: in.RequestLimit, RequestsUsed: old.RequestsUsed}, nil
}

func (s *PlatformStore) Availability(ctx context.Context, user string) (PlatformAvailability, error) {
	g, err := readPlatformGrant(ctx, s.db, user)
	if err != nil {
		return PlatformAvailability{}, err
	}
	if !g.Eligible {
		return PlatformAvailability{}, nil
	}
	c, _, err := readPlatformConfig(ctx, s.db)
	if err != nil {
		return PlatformAvailability{}, err
	}
	if !c.Enabled || !c.Configured {
		return PlatformAvailability{}, nil
	}
	return PlatformAvailability{Available: g.RequestsUsed < g.RequestLimit, Revision: c.Revision, Model: c.Model, RequestsRemaining: g.RequestLimit - g.RequestsUsed}, nil
}

// load is deliberately separate from personal LoadProfile: no fallback can expose
// a platform credential to model discovery, widget drafts or execution planners.
func (s *PlatformStore) load(ctx context.Context, user string) (Config, string, error) {
	if strings.TrimSpace(os.Getenv("NOCODE_AI_ALLOWED_HOSTS")) == "" {
		return Config{}, "", ErrPlatformUnavailable
	}
	g, err := readPlatformGrant(ctx, s.db, user)
	if err != nil {
		return Config{}, "", err
	}
	if !g.Eligible {
		return Config{}, "", ErrPlatformUnavailable
	}
	c, encrypted, err := readPlatformConfig(ctx, s.db)
	if err != nil {
		return Config{}, "", err
	}
	if !c.Enabled || !c.Configured {
		return Config{}, "", ErrPlatformUnavailable
	}
	key, err := s.cipher.Decrypt(encrypted)
	return Config{ID: "platform", Revision: c.Revision, Endpoint: c.Endpoint, Model: c.Model, Configured: err == nil}, key, err
}

func (s *PlatformStore) reserve(ctx context.Context, user, revision string) error {
	// ponytail: lifetime request allotments need no reset scheduler. This is not a
	// token/cost budget; add provider usage reconciliation before promising one.
	result, err := s.db.ExecContext(ctx, `UPDATE ai_platform_grants SET requests_used=requests_used+1
 WHERE user_id=$1 AND eligible=TRUE AND requests_used<request_limit
 AND EXISTS(SELECT 1 FROM users WHERE id=$1 AND kind='hosted' AND disabled_at IS NULL)
 AND EXISTS(SELECT 1 FROM ai_platform_config WHERE id=1 AND enabled=TRUE AND revision=$2)`, user, revision)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrPlatformQuota
	}
	// Reservations are never refunded: disconnects and upstream failures may cost money.
	return nil
}
