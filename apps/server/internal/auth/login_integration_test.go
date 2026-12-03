package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"nocodeserver/server/internal/crypto"
)

// This composes NCS against a signed-JWKS TLS fixture, not the live authenticator.
func TestLoginOIDCIntegration(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		name := "sqlite"
		if postgres {
			name = "postgres"
		}
		t.Run(name, func(t *testing.T) {
			database := sessionDB(t, postgres)
			// Start behind wall time so advancing the persistence clock by 600 seconds
			// also remains valid under the real OIDC verifier's future-time checks.
			initial := time.Now().Truncate(time.Second).Add(-IdleTimeout)
			now := initial
			store, err := NewStore(database, time.Hour, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			boundary, err := NewHTTP(store, "https://ncs.example")
			if err != nil {
				t.Fatal(err)
			}
			cipher, err := crypto.New(strings.Repeat("ab", 32))
			if err != nil {
				t.Fatal(err)
			}
			transactions, err := NewLoginTransactions(database, cipher, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			fixture := newOIDCFixture(t)
			fixture.expectedRedirect = "https://ncs.example/api/auth/callback"
			config := fixture.config()
			config.RedirectURI = fixture.expectedRedirect
			provider, err := NewOIDC(context.Background(), config)
			if err != nil {
				t.Fatal(err)
			}
			login, err := NewLoginHTTP(boundary, transactions, provider)
			if err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			mux.Handle("/api/auth/login", login.Handler())
			mux.Handle("/api/auth/callback", login.Handler())
			mux.Handle("/api/auth/", boundary.Handler())
			request := func(method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
				t.Helper()
				req := httptest.NewRequest(method, "https://ncs.example"+path, nil)
				if method == http.MethodPost {
					req.Header.Set("Origin", "https://ncs.example")
				}
				for _, cookie := range cookies {
					req.AddCookie(cookie)
				}
				response := httptest.NewRecorder()
				mux.ServeHTTP(response, req)
				if response.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("missing no-store boundary")
				}
				if strings.Contains(response.Body.String(), "private-test-access") {
					t.Fatal("provider token disclosed")
				}
				return response
			}
			status := func(response *httptest.ResponseRecorder, want int) {
				t.Helper()
				if response.Code != want {
					t.Fatalf("status=%d want=%d", response.Code, want)
				}
			}
			cookieFrom := func(response *httptest.ResponseRecorder, name string) *http.Cookie {
				t.Helper()
				for _, cookie := range response.Result().Cookies() {
					if cookie.Name == name && cookie.Value != "" {
						if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" {
							t.Fatal("unsafe authentication cookie")
						}
						return cookie
					}
				}
				t.Fatal("missing authentication cookie")
				return nil
			}
			begin := func() (url.Values, *http.Cookie) {
				t.Helper()
				response := request(http.MethodPost, "/api/auth/login")
				status(response, http.StatusSeeOther)
				authorization, err := url.Parse(response.Header().Get("Location"))
				if err != nil || authorization.Scheme+"://"+authorization.Host != fixture.server.URL || authorization.Path != "/authorize" {
					t.Fatal("invalid provider authorization destination")
				}
				query := authorization.Query()
				if query.Get("redirect_uri") != fixture.expectedRedirect {
					t.Fatal("authorization callback mismatch")
				}
				for _, key := range []string{"state", "nonce", "code_challenge"} {
					if len(query.Get(key)) != 43 {
						t.Fatalf("missing generated %s", key)
					}
				}
				if query.Get("code_challenge_method") != "S256" || query.Get("prompt") != "login" || query.Get("max_age") != "0" {
					t.Fatal("missing PKCE or fresh-authentication parameters")
				}
				fixture.expectedChallenge = query.Get("code_challenge")
				fixture.claims["nonce"] = query.Get("nonce")
				return query, cookieFrom(response, LoginCookieName)
			}
			callback := func(query url.Values, browser *http.Cookie, session ...*http.Cookie) *httptest.ResponseRecorder {
				t.Helper()
				cookies := append([]*http.Cookie{browser}, session...)
				return request(http.MethodGet, "/api/auth/callback?code=one-use-code&state="+url.QueryEscape(query.Get("state")), cookies...)
			}
			inspect := func(cookie *http.Cookie) string {
				t.Helper()
				response := request(http.MethodGet, "/api/auth/session", cookie)
				status(response, http.StatusOK)
				var result struct {
					UserID         string `json:"userId"`
					LastActivityAt int64  `json:"lastActivityAt"`
				}
				if json.Unmarshal(response.Body.Bytes(), &result) != nil || result.UserID == "" || result.LastActivityAt != now.Unix() {
					t.Fatal("session inspection does not match verified login")
				}
				if strings.Contains(response.Body.String(), cookie.Value) {
					t.Fatal("session token disclosed in JSON")
				}
				return result.UserID
			}

			first, firstBrowser := begin()
			fixture.claims["auth_time"] = now.Unix()
			signedIn := callback(first, firstBrowser)
			status(signedIn, http.StatusSeeOther)
			if signedIn.Header().Get("Location") != "/" {
				t.Fatal("callback did not use fixed destination")
			}
			firstSession := cookieFrom(signedIn, SessionCookieName)
			user := inspect(firstSession)
			status(callback(first, firstBrowser), http.StatusUnauthorized)
			if fixture.tokenCalls.Load() != 1 {
				t.Fatal("callback replay reached token exchange")
			}

			now = initial.Add(599 * time.Second)
			status(request(http.MethodGet, "/api/auth/session", firstSession), http.StatusOK)
			now = initial.Add(600 * time.Second)
			status(request(http.MethodGet, "/api/auth/session", firstSession), http.StatusUnauthorized)
			status(request(http.MethodPost, "/api/auth/activity", firstSession), http.StatusUnauthorized)

			stale, staleBrowser := begin()
			for _, key := range []string{"state", "nonce", "code_challenge"} {
				if first.Get(key) == stale.Get(key) {
					t.Fatalf("reauthentication reused %s", key)
				}
			}
			// A freshly signed assertion with the new nonce but the old authentication
			// time must not restore the expired session.
			status(callback(stale, staleBrowser, firstSession), http.StatusUnauthorized)
			status(callback(stale, staleBrowser, firstSession), http.StatusUnauthorized)
			if fixture.tokenCalls.Load() != 2 {
				t.Fatal("failed callback was replayable")
			}

			fresh, freshBrowser := begin()
			for _, key := range []string{"state", "nonce", "code_challenge"} {
				if stale.Get(key) == fresh.Get(key) || first.Get(key) == fresh.Get(key) {
					t.Fatalf("retry reused %s", key)
				}
			}
			fixture.claims["auth_time"] = now.Unix()
			renewed := callback(fresh, freshBrowser, firstSession)
			status(renewed, http.StatusSeeOther)
			freshSession := cookieFrom(renewed, SessionCookieName)
			if freshSession.Value == firstSession.Value || inspect(freshSession) != user {
				t.Fatal("session rotation or stable identity mapping failed")
			}
			status(request(http.MethodGet, "/api/auth/session", firstSession), http.StatusUnauthorized)
			status(callback(fresh, freshBrowser), http.StatusUnauthorized)
			if fixture.tokenCalls.Load() != 3 {
				t.Fatal("successful retry callback was replayable")
			}
			var identities, sessions int
			if err := database.QueryRow(`SELECT COUNT(*) FROM external_identities`).Scan(&identities); err != nil {
				t.Fatal(err)
			}
			if err := database.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions); err != nil {
				t.Fatal(err)
			}
			if identities != 1 || sessions != 2 {
				t.Fatal("login duplicated identity or failed login issued a session")
			}
		})
	}
}
