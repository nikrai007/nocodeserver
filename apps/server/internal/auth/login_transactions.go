package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"nocodeserver/server/internal/crypto"
)

const LoginTransactionTTL = 5 * time.Minute

var ErrInvalidLogin = errors.New("invalid or expired login transaction")

type LoginTransactions struct {
	db     *sql.DB
	cipher crypto.Cipher
	now    func() time.Time
}

// LoginTransaction contains bearer secrets for the login adapter, never a JSON
// response or log. Only the nonce, verifier and start time are encrypted on disk.
type LoginTransaction struct {
	State    string `json:"-"`
	Browser  string `json:"-"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	Started  int64  `json:"started"`
}

func NewLoginTransactions(db *sql.DB, cipher crypto.Cipher, now func() time.Time) (*LoginTransactions, error) {
	if db == nil || cipher == nil {
		return nil, errors.New("database and login encryption cipher required")
	}
	if now == nil {
		now = time.Now
	}
	return &LoginTransactions{db: db, cipher: cipher, now: now}, nil
}

func (s *LoginTransactions) Begin(ctx context.Context) (LoginTransaction, error) {
	var login LoginTransaction
	for _, token := range []*string{&login.State, &login.Browser, &login.Nonce, &login.Verifier} {
		var random [32]byte
		if _, err := rand.Read(random[:]); err != nil {
			return LoginTransaction{}, err
		}
		*token = base64.RawURLEncoding.EncodeToString(random[:])
	}
	login.Started = s.now().Unix()
	payload, err := json.Marshal(login)
	if err != nil {
		return LoginTransaction{}, err
	}
	encrypted, err := s.cipher.Encrypt(string(payload))
	if err != nil {
		return LoginTransaction{}, err
	}
	stateHash, _ := tokenHash(login.State)
	browserHash, _ := tokenHash(login.Browser)
	_, err = s.db.ExecContext(ctx, `INSERT INTO login_transactions
 (state_hash,browser_hash,encrypted_payload,expires_at) VALUES($1,$2,$3,$4)`,
		stateHash, browserHash, encrypted, login.Started+int64(LoginTransactionTTL/time.Second))
	if err != nil {
		return LoginTransaction{}, err
	}
	return login, nil
}

// Consume atomically claims a still-valid transaction for its initiating browser.
// Even a decryption failure consumes the transaction, so callbacks cannot replay.
func (s *LoginTransactions) Consume(ctx context.Context, state, browser string) (LoginTransaction, error) {
	stateHash, err := tokenHash(state)
	if err != nil {
		return LoginTransaction{}, ErrInvalidLogin
	}
	browserHash, err := tokenHash(browser)
	if err != nil {
		return LoginTransaction{}, ErrInvalidLogin
	}
	var encrypted string
	err = s.db.QueryRowContext(ctx, `DELETE FROM login_transactions
 WHERE state_hash=$1 AND browser_hash=$2 AND expires_at>$3 RETURNING encrypted_payload`,
		stateHash, browserHash, s.now().Unix()).Scan(&encrypted)
	if errors.Is(err, sql.ErrNoRows) {
		return LoginTransaction{}, ErrInvalidLogin
	}
	if err != nil {
		return LoginTransaction{}, err
	}
	payload, err := s.cipher.Decrypt(encrypted)
	if err != nil {
		return LoginTransaction{}, ErrInvalidLogin
	}
	var login LoginTransaction
	if err := json.Unmarshal([]byte(payload), &login); err != nil {
		return LoginTransaction{}, ErrInvalidLogin
	}
	if _, err := tokenHash(login.Nonce); err != nil {
		return LoginTransaction{}, ErrInvalidLogin
	}
	if _, err := tokenHash(login.Verifier); err != nil {
		return LoginTransaction{}, ErrInvalidLogin
	}
	return login, nil
}

func (s *LoginTransactions) Prune(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM login_transactions WHERE expires_at<=$1`, s.now().Unix())
	return err
}
