package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"golang.org/x/oauth2"
)

type oidcFixture struct {
	server            *httptest.Server
	claims            map[string]any
	info              map[string]any
	metadata          map[string]any
	signer            jose.Signer
	redirectToken     bool
	expectedChallenge string
	expectedRedirect  string
	tokenCalls        atomic.Int32
}

func newOIDCFixture(t *testing.T) *oidcFixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
	if err != nil {
		t.Fatal(err)
	}
	f := &oidcFixture{signer: signer}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(f.metadata)
		case "/jwks":
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "ES256", Use: "sig"}}})
		case "/token":
			f.tokenCalls.Add(1)
			if f.redirectToken {
				http.Redirect(w, r, f.server.URL+"/unexpected", http.StatusTemporaryRedirect)
				return
			}
			challenge := f.expectedChallenge
			if challenge == "" {
				challenge = oauth2.S256ChallengeFromVerifier(testOIDCVerifier)
			}
			redirect := f.expectedRedirect
			if redirect == "" {
				redirect = "https://ncs.example/auth/callback"
			}
			if r.Method != http.MethodPost || r.ParseForm() != nil || r.Form.Get("code") != "one-use-code" ||
				oauth2.S256ChallengeFromVerifier(r.Form.Get("code_verifier")) != challenge ||
				r.Form.Get("client_id") != "ncs-client" || r.Form.Get("redirect_uri") != redirect {
				t.Error("unexpected token exchange parameters")
				http.Error(w, "invalid", 400)
				return
			}
			payload, _ := json.Marshal(f.claims)
			signed, err := f.signer.Sign(payload)
			if err != nil {
				t.Error(err)
				http.Error(w, "signing failed", 500)
				return
			}
			compact, err := signed.CompactSerialize()
			if err != nil {
				t.Error(err)
				http.Error(w, "signing failed", 500)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "private-test-access", "token_type": "Bearer", "id_token": compact, "expires_in": 300})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer private-test-access" {
				t.Error("missing access token")
				http.Error(w, "unauthorized", 401)
				return
			}
			json.NewEncoder(w).Encode(f.info)
		case "/unexpected":
			t.Error("followed forbidden redirect")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	f.metadata = map[string]any{"issuer": f.server.URL, "authorization_endpoint": f.server.URL + "/authorize",
		"token_endpoint": f.server.URL + "/token", "userinfo_endpoint": f.server.URL + "/userinfo",
		"jwks_uri": f.server.URL + "/jwks", "id_token_signing_alg_values_supported": []string{"ES256"}}
	f.claims = map[string]any{"iss": f.server.URL, "sub": "stable-subject", "aud": "ncs-client",
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "nonce": "test-nonce", "auth_time": time.Now().Unix()}
	f.info = map[string]any{"sub": "stable-subject", "email": "test@example.com", "email_verified": true}
	return f
}

func (f *oidcFixture) config() OIDCConfig {
	return OIDCConfig{Issuer: f.server.URL, ClientID: "ncs-client", RedirectURI: "https://ncs.example/auth/callback", HTTPClient: f.server.Client()}
}

const testOIDCVerifier = "test-verifier-that-is-at-least-forty-three-characters"

func TestOIDCVerifiedIdentity(t *testing.T) {
	f := newOIDCFixture(t)
	adapter, err := NewOIDC(context.Background(), f.config())
	if err != nil {
		t.Fatal(err)
	}
	authorization, err := url.Parse(adapter.AuthURL("test-state", "test-nonce", testOIDCVerifier))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"state": "test-state", "nonce": "test-nonce", "prompt": "login", "max_age": "0", "code_challenge_method": "S256", "code_challenge": oauth2.S256ChallengeFromVerifier(testOIDCVerifier), "response_type": "code", "scope": "openid email profile", "redirect_uri": "https://ncs.example/auth/callback"} {
		if authorization.Query().Get(key) != want {
			t.Errorf("authorization parameter %s mismatch", key)
		}
	}
	identity, err := adapter.Exchange(context.Background(), "one-use-code", "test-nonce", testOIDCVerifier, time.Now().Unix()-1)
	if err != nil || identity != (VerifiedIdentity{Issuer: f.server.URL, Subject: "stable-subject", Email: "test@example.com"}) {
		t.Fatalf("verified identity rejected: %v", err)
	}
}

func TestOIDCRejectsInvalidIdentity(t *testing.T) {
	cases := map[string]func(*oidcFixture){
		"issuer":                           func(f *oidcFixture) { f.claims["iss"] = "https://other.example" },
		"audience":                         func(f *oidcFixture) { f.claims["aud"] = "other-client" },
		"expired":                          func(f *oidcFixture) { f.claims["exp"] = time.Now().Add(-time.Hour).Unix() },
		"nonce":                            func(f *oidcFixture) { f.claims["nonce"] = "different" },
		"missing-auth-time":                func(f *oidcFixture) { delete(f.claims, "auth_time") },
		"old-auth-time":                    func(f *oidcFixture) { f.claims["auth_time"] = time.Now().Add(-time.Minute).Unix() },
		"future-auth-time":                 func(f *oidcFixture) { f.claims["auth_time"] = time.Now().Add(time.Hour).Unix() },
		"authorized-party":                 func(f *oidcFixture) { f.claims["azp"] = "other-client" },
		"multiple-audiences-without-party": func(f *oidcFixture) { f.claims["aud"] = []string{"ncs-client", "other-client"} },
		"userinfo-subject":                 func(f *oidcFixture) { f.info["sub"] = "different" },
		"unverified-email":                 func(f *oidcFixture) { f.info["email_verified"] = false },
		"missing-email":                    func(f *oidcFixture) { delete(f.info, "email") },
		"access-token-hash":                func(f *oidcFixture) { f.claims["at_hash"] = "incorrect" },
		"redirect":                         func(f *oidcFixture) { f.redirectToken = true },
		"signature": func(f *oidcFixture) {
			key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			f.signer, err = jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
			if err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := newOIDCFixture(t)
			mutate(f)
			adapter, err := NewOIDC(context.Background(), f.config())
			if err != nil {
				t.Fatal(err)
			}
			identity, err := adapter.Exchange(context.Background(), "one-use-code", "test-nonce", testOIDCVerifier, time.Now().Unix()-1)
			if !errors.Is(err, ErrOIDC) || identity != (VerifiedIdentity{}) {
				t.Fatal("invalid identity accepted or unsafe error returned")
			}
		})
	}
}

func TestOIDCRequiresSecureEndpoints(t *testing.T) {
	f := newOIDCFixture(t)
	for _, raw := range []string{"http://example.com", "https://user@example.com", "https://example.com/#", "https://*.example.com"} {
		cfg := f.config()
		cfg.Issuer = raw
		if _, err := NewOIDC(context.Background(), cfg); !errors.Is(err, ErrOIDC) {
			t.Fatal("unsafe issuer accepted")
		}
		cfg = f.config()
		cfg.RedirectURI = raw
		if _, err := NewOIDC(context.Background(), cfg); !errors.Is(err, ErrOIDC) {
			t.Fatal("unsafe callback accepted")
		}
	}
	for _, field := range []string{"authorization_endpoint", "token_endpoint", "userinfo_endpoint", "jwks_uri"} {
		original := f.metadata[field]
		f.metadata[field] = "http://insecure.example/endpoint"
		if _, err := NewOIDC(context.Background(), f.config()); !errors.Is(err, ErrOIDC) {
			t.Fatalf("unsafe %s accepted", field)
		}
		f.metadata[field] = original
	}
	cfg := f.config()
	cfg.HTTPClient = nil
	if _, err := NewOIDC(context.Background(), cfg); !errors.Is(err, ErrOIDC) {
		t.Fatal("untrusted TLS certificate accepted")
	}
}
