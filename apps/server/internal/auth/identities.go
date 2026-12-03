package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode"
)

const LocalOwnerID = "local-owner"

var ErrInvalidIdentity = errors.New("invalid or disabled identity")

// EnsureLocalOwner is only for explicitly validated local mode. It neither
// claims legacy resources nor changes the existing desktop execution principal.
func (s *Store) EnsureLocalOwner(ctx context.Context) (string, error) {
	return ensureLocalOwner(ctx, s.db, s.now().Unix())
}

// EnsureLocalOwner initializes local identity without browser-session policy or
// SMTP. Call only after explicit local deployment configuration is validated.
func EnsureLocalOwner(ctx context.Context, db *sql.DB) (string, error) {
	if db == nil {
		return "", ErrInvalidIdentity
	}
	return ensureLocalOwner(ctx, db, time.Now().Unix())
}

func ensureLocalOwner(ctx context.Context, db *sql.DB, now int64) (string, error) {
	_, err := db.ExecContext(ctx, `INSERT INTO users(id,kind,created_at)
 VALUES($1,'local',$2) ON CONFLICT(id) DO NOTHING`, LocalOwnerID, now)
	if err != nil {
		return "", err
	}
	var id string
	err = db.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND kind='local' AND disabled_at IS NULL`, LocalOwnerID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalidIdentity
	}
	return id, err
}

// ResolveVerifiedIdentity accepts only an identity from a verified OIDC adapter,
// never request parameters. Email is a contact attribute only: this function
// never matches, links or merges users by email. An existing verified contact
// snapshot is replaced only when the provider supplies a new verified email or
// a different display name; equal values leave contact_updated_at untouched.
func (s *Store) ResolveVerifiedIdentity(ctx context.Context, identity VerifiedIdentity) (string, error) {
	issuer, subject := identity.Issuer, identity.Subject
	email := strings.TrimSpace(identity.Email)
	name := strings.TrimSpace(identity.Name)
	if strings.TrimSpace(issuer) == "" || len(issuer) > 2048 || strings.TrimSpace(subject) == "" || len(subject) > 255 ||
		len(email) > 254 || len(name) > 200 || strings.IndexFunc(email, unicode.IsControl) >= 0 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", ErrInvalidIdentity
	}
	const lookup = `SELECT u.id FROM external_identities i JOIN users u ON u.id=i.user_id
 WHERE i.issuer=$1 AND i.subject=$2 AND u.kind='hosted' AND u.disabled_at IS NULL`
	var id string
	err := s.db.QueryRowContext(ctx, lookup, issuer, subject).Scan(&id)
	if err == nil {
		if email == "" {
			return id, nil
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE users SET contact_email=$2,contact_name=$3,contact_email_verified_at=$4,
 contact_updated_at=CASE WHEN contact_email<>$2 OR contact_name<>$3 THEN $4 ELSE contact_updated_at END
 WHERE id=$1 AND kind='hosted' AND disabled_at IS NULL`, id, email, name, s.now().Unix()); err != nil {
			return "", err
		}
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	candidate := hex.EncodeToString(random[:])
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now := s.now().Unix()
	verifiedAt := sql.NullInt64{}
	if email != "" {
		verifiedAt = sql.NullInt64{Int64: now, Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO users(id,kind,created_at,contact_email,contact_name,contact_email_verified_at,contact_updated_at)
 VALUES($1,'hosted',$2,$3,$4,$5,$2)`, candidate, now, email, name, verifiedAt); err != nil {
		return "", err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO external_identities(issuer,subject,user_id,created_at)
 VALUES($1,$2,$3,$4) ON CONFLICT(issuer,subject) DO NOTHING`, issuer, subject, candidate, now)
	if err != nil {
		return "", err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if count == 0 {
		// A concurrent first login already won. Remove only our unused candidate.
		if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id=$1`, candidate); err != nil {
			return "", err
		}
	}
	err = tx.QueryRowContext(ctx, lookup, issuer, subject).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalidIdentity
	}
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}
