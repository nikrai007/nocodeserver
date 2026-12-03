package ai

import (
	"context"
	"database/sql"
 "crypto/rand"
 "encoding/hex"
	"errors"
 "strings"

	"nocodeserver/server/internal/crypto"
)

// Config is deliberately safe to return to the UI. The API key never appears here.
type Config struct {
 ID string `json:"id,omitempty"`
 Name string `json:"name,omitempty"`
	Revision string `json:"revision"`
	Endpoint   string `json:"endpoint"`
	Model      string `json:"model"`
	Configured bool   `json:"configured"`
}

type Store struct {
	db     *sql.DB
	cipher crypto.Cipher
 ownerID string
}

func NewStore(db *sql.DB, cipher crypto.Cipher) *Store {
	return &Store{db: db, cipher: cipher}
}

// NewOwnedStore accepts an owner only from a verified server-side identity.
func NewOwnedStore(db *sql.DB, cipher crypto.Cipher, ownerID string) (*Store, error) {
 if db == nil || cipher == nil || strings.TrimSpace(ownerID) == "" { return nil, errors.New("database, cipher and AI owner required") }
 return &Store{db:db,cipher:cipher,ownerID:ownerID},nil
}

func (s *Store) Load(ctx context.Context) (Config, string, error) {
	var c Config
	var encrypted string
	query := `SELECT endpoint, model, encrypted_key, revision FROM ai_config WHERE id=1`
 var args []any
 if s.ownerID!="" { query=`SELECT endpoint,model,encrypted_key,revision FROM ai_user_config WHERE user_id=$1`;args=[]any{s.ownerID} }
 err := s.db.QueryRowContext(ctx, query,args...).Scan(&c.Endpoint, &c.Model, &encrypted, &c.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return c, "", nil
	}
	if err != nil {
		return c, "", err
	}
	key, err := s.cipher.Decrypt(encrypted)
	c.Configured = err == nil
	return c, key, err
}

func (s *Store) Save(ctx context.Context, c Config, key string) error {
	encrypted, err := s.cipher.Encrypt(key)
	if err != nil {
		return err
	}
	var revision [16]byte
 if _, err := rand.Read(revision[:]); err != nil { return err }
 if s.ownerID!="" {
  _,err=s.db.ExecContext(ctx,`INSERT INTO ai_user_config(user_id,endpoint,model,encrypted_key,revision) VALUES($1,$2,$3,$4,$5) ON CONFLICT(user_id) DO UPDATE SET endpoint=excluded.endpoint,model=excluded.model,encrypted_key=excluded.encrypted_key,revision=excluded.revision`,s.ownerID,c.Endpoint,c.Model,encrypted,hex.EncodeToString(revision[:]))
  return err
 }
 // Numbered parameters and ON CONFLICT work with both existing NCS drivers.
	_, err = s.db.ExecContext(ctx, `INSERT INTO ai_config (id,endpoint,model,encrypted_key,revision)
		VALUES (1,$1,$2,$3,$4) ON CONFLICT(id) DO UPDATE SET
		endpoint=excluded.endpoint, model=excluded.model, encrypted_key=excluded.encrypted_key, revision=excluded.revision`,
		c.Endpoint, c.Model, encrypted, hex.EncodeToString(revision[:]))
	return err
}

func (s *Store) Delete(ctx context.Context) error {
 if s.ownerID!="" { _,err:=s.db.ExecContext(ctx,`DELETE FROM ai_user_config WHERE user_id=$1`,s.ownerID);return err }
	_, err := s.db.ExecContext(ctx, `DELETE FROM ai_config WHERE id=1`)
	return err
}
