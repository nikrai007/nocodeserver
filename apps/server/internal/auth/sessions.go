// Package auth persists sessions; it does not authenticate caller-supplied identities.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

const IdleTimeout = 10 * time.Minute

var ErrInvalidSession = errors.New("invalid or expired session")

type Store struct {
	db          *sql.DB
	now         func() time.Time
	lifetime    time.Duration
	idleTimeout time.Duration
}

// NewStore requires an explicit absolute lifetime in whole seconds. A nil clock
// uses time.Now. Reads never refresh activity; timestamps are Unix seconds.
func NewStore(db *sql.DB, lifetime time.Duration, now func() time.Time) (*Store, error) {
	return NewStoreWithIdleTimeout(db, lifetime, 0, now)
}

// NewStoreWithIdleTimeout captures a whole-second idle timeout; zero selects
// the 600-second default. Configuration is fixed for the lifetime of the store.
func NewStoreWithIdleTimeout(db *sql.DB, lifetime, idleTimeout time.Duration, now func() time.Time) (*Store, error) {
	if db == nil || lifetime < time.Second || lifetime%time.Second != 0 {
		return nil, errors.New("database and positive whole-second session lifetime required")
	}
	if idleTimeout == 0 {
		idleTimeout = IdleTimeout
	}
	if idleTimeout < time.Second || idleTimeout%time.Second != 0 {
		return nil, errors.New("positive whole-second session idle timeout required")
	}
	if now == nil {
		now = time.Now
	}
	return &Store{db: db, now: now, lifetime: lifetime, idleTimeout: idleTimeout}, nil
}

type Session struct {
	UserID            string
	CreatedAt         int64
	LastActivityAt    int64
	AbsoluteExpiresAt int64
}

// Issue is an internal boundary for a future verified-login adapter. It must
// never be exposed as an endpoint accepting an arbitrary user ID. The returned
// bearer token belongs only in a secure cookie, never JSON or logs.
func (s *Store) Issue(ctx context.Context, userID string) (string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	hash, _ := tokenHash(token)
	now := s.now().Unix()
	result, err := s.db.ExecContext(ctx, `INSERT INTO sessions
 (token_hash,user_id,created_at,last_activity_at,absolute_expires_at)
 SELECT $1,id,$2,$2,$3 FROM users WHERE id=$4 AND disabled_at IS NULL`,
		hash, now, now+int64(s.lifetime/time.Second), userID)
	if err != nil {
		return "", err
	}
	if err := requireRow(result); err != nil {
		return "", err
	}
	return token, nil
}

// Read validates without recording activity, including when called by polling.
func (s *Store) Read(ctx context.Context, token string) (Session, error) {
	var session Session
	hash, err := tokenHash(token)
	if err != nil {
		return session, err
	}
	now := s.now().Unix()
	err = s.db.QueryRowContext(ctx, `SELECT user_id,created_at,last_activity_at,absolute_expires_at
 FROM sessions WHERE token_hash=$1 AND revoked_at IS NULL
 AND last_activity_at>$2 AND absolute_expires_at>$3
 AND EXISTS (SELECT 1 FROM users WHERE users.id=sessions.user_id AND disabled_at IS NULL)`,
		hash, now-int64(s.idleTimeout/time.Second), now).Scan(&session.UserID, &session.CreatedAt, &session.LastActivityAt, &session.AbsoluteExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrInvalidSession
	}
	return session, err
}

// Activity checks validity in the same statement as its update. It cannot
// revive an expired/revoked session or extend the absolute expiry.
func (s *Store) Activity(ctx context.Context, token string) error {
	hash, err := tokenHash(token)
	if err != nil {
		return err
	}
	now := s.now().Unix()
	result, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_activity_at=
 CASE WHEN last_activity_at<$2 THEN $2 ELSE last_activity_at END
 WHERE token_hash=$1 AND revoked_at IS NULL AND last_activity_at>$3
 AND absolute_expires_at>$2
 AND EXISTS (SELECT 1 FROM users WHERE users.id=sessions.user_id AND disabled_at IS NULL)`,
		hash, now, now-int64(s.idleTimeout/time.Second))
	if err != nil {
		return err
	}
	return requireRow(result)
}

// Revoke is idempotent and does not reveal whether a well-formed token existed.
func (s *Store) Revoke(ctx context.Context, token string) error {
	hash, err := tokenHash(token)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at=$2 WHERE token_hash=$1 AND revoked_at IS NULL`, hash, s.now().Unix())
	return err
}

// RevokeUser invalidates existing sessions. Account disabling must separately
// set users.disabled_at to prevent later issuance through a verified login.
func (s *Store) RevokeUser(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at=$2 WHERE user_id=$1 AND revoked_at IS NULL`, userID, s.now().Unix())
	return err
}

// Prune removes expired or revoked sessions; it never records activity.
func (s *Store) Prune(ctx context.Context) error {
	now := s.now().Unix()
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE revoked_at IS NOT NULL
 OR absolute_expires_at<=$1 OR last_activity_at<=$2`, now, now-int64(s.idleTimeout/time.Second))
	return err
}

func tokenHash(token string) (string, error) {
	if len(token) != 43 {
		return "", ErrInvalidSession
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 {
		return "", ErrInvalidSession
	}
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:]), nil
}

func requireRow(result sql.Result) error {
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrInvalidSession
	}
	return nil
}
