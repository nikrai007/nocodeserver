package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nocodeserver/server/internal/crypto"
)

func TestLoginTransactions(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			db := sessionDB(t, postgres)
			box, err := crypto.New(strings.Repeat("ab", 32))
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			now := time.Unix(100000, 0)
			store, err := NewLoginTransactions(db, box, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			begin := func() LoginTransaction {
				t.Helper()
				login, err := store.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				return login
			}
			invalid := func(state, browser string) {
				t.Helper()
				if _, err := store.Consume(ctx, state, browser); !errors.Is(err, ErrInvalidLogin) {
					t.Fatalf("expected invalid login: %v", err)
				}
			}
			login := begin()
			var stateHash, browserHash, payload string
			var expiry int64
			if err := db.QueryRow(`SELECT state_hash,browser_hash,encrypted_payload,expires_at FROM login_transactions`).Scan(&stateHash, &browserHash, &payload, &expiry); err != nil {
				t.Fatal(err)
			}
			expectedState, _ := tokenHash(login.State)
			expectedBrowser, _ := tokenHash(login.Browser)
			if stateHash != expectedState || browserHash != expectedBrowser || expiry != login.Started+300 {
				t.Fatal("invalid persisted hashes or expiry")
			}
			for _, secret := range []string{login.State, login.Browser, login.Nonce, login.Verifier} {
				if _, err := tokenHash(secret); err != nil || strings.Contains(payload, secret) {
					t.Fatal("invalid random token or plaintext secret on disk")
				}
			}
			other := begin()
			invalid(login.State, other.Browser)
			invalid("", login.Browser)
			invalid(login.State, strings.Repeat("A", 42)+"B")
			now = now.Add(299 * time.Second)
			consumed, err := store.Consume(ctx, login.State, login.Browser)
			if err != nil || consumed.Nonce != login.Nonce || consumed.Verifier != login.Verifier || consumed.Started != login.Started {
				t.Fatalf("wrong-browser attempt consumed login or payload changed: %v", err)
			}
			invalid(login.State, login.Browser)
			now = now.Add(time.Second)
			invalid(other.State, other.Browser)
			fresh := begin()
			if err := store.Prune(ctx); err != nil {
				t.Fatal(err)
			}
			var count int
			if err := db.QueryRow(`SELECT COUNT(*) FROM login_transactions`).Scan(&count); err != nil || count != 1 {
				t.Fatalf("prune removed fresh or retained expired transactions: %d %v", count, err)
			}
			var wg sync.WaitGroup
			var successes atomic.Int32
			for i := 0; i < 12; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					_, err := store.Consume(ctx, fresh.State, fresh.Browser)
					if err == nil {
						successes.Add(1)
					} else if !errors.Is(err, ErrInvalidLogin) {
						t.Error(err)
					}
				}()
			}
			wg.Wait()
			if successes.Load() != 1 {
				t.Fatalf("concurrent callback successes=%d", successes.Load())
			}
			broken := begin()
			if _, err := db.Exec(`UPDATE login_transactions SET encrypted_payload='invalid'`); err != nil {
				t.Fatal(err)
			}
			invalid(broken.State, broken.Browser)
			if err := db.QueryRow(`SELECT COUNT(*) FROM login_transactions`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("bad ciphertext was not consumed: %d %v", count, err)
			}
			if _, err := NewLoginTransactions(nil, box, nil); err == nil {
				t.Fatal("accepted nil database")
			}
			if _, err := NewLoginTransactions(db, nil, nil); err == nil {
				t.Fatal("accepted nil cipher")
			}
		})
	}
}
