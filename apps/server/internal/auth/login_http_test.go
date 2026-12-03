package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"nocodeserver/server/internal/crypto"
)

type testLoginOIDC struct {
	state, nonce, verifier string
	calls                  int
	fail                   bool
}

func (p *testLoginOIDC) AuthURL(state, nonce, verifier string) string {
	p.state, p.nonce, p.verifier = state, nonce, verifier
	return "https://id.example/authorize?state=" + url.QueryEscape(state)
}

func (p *testLoginOIDC) Exchange(_ context.Context, code, nonce, verifier string, started int64) (VerifiedIdentity, error) {
	p.calls++
	if p.fail || code != "verified-code" || nonce != p.nonce || verifier != p.verifier || started <= 0 {
		return VerifiedIdentity{}, errors.New("provider secret must not reach browser")
	}
	return VerifiedIdentity{Issuer: "https://id.example", Subject: "verified-subject", Email: "person@example.test", Name: "Person"}, nil
}

func TestLoginHTTP(t *testing.T) {
	database := sessionDB(t, false)
	now := time.Unix(2000000000, 0)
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
	txns, err := NewLoginTransactions(database, cipher, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	provider := &testLoginOIDC{}
	login, err := NewLoginHTTP(boundary, txns, provider)
	if err != nil {
		t.Fatal(err)
	}
	handler := login.Handler()
	request := func(method, path, origin string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://ncs.example"+path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("login response cache/referrer policy missing")
		}
		if strings.Contains(w.Body.String(), "provider secret") {
			t.Fatal("provider error disclosed")
		}
		return w
	}
	check := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("status=%d want=%d body=%s", w.Code, status, w.Body.String())
		}
	}
	begin := func() *http.Cookie {
		t.Helper()
		w := request("POST", "/api/auth/login", "https://ncs.example")
		check(w, 303)
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatal("missing login cookie")
		}
		c := cookies[0]
		if c.Name != LoginCookieName || !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 300 || !c.Expires.Equal(now.Add(5*time.Minute)) {
			t.Fatal("unsafe login cookie")
		}
		if !strings.HasPrefix(w.Header().Get("Location"), "https://id.example/authorize?") {
			t.Fatal("not redirected to provider")
		}
		return c
	}
	callback := func(state string) string {
		return "/api/auth/callback?code=verified-code&state=" + url.QueryEscape(state)
	}
	check(request("GET", "/api/auth/login", ""), 405)
	check(request("POST", "/api/auth/login", ""), 403)
	check(request("POST", "/api/auth/login", "https://evil.example"), 403)
	first := begin()
	state := provider.state
	jar, _ := cookiejar.New(nil)
	origin, _ := url.Parse("https://ncs.example")
	jar.SetCookies(origin, []*http.Cookie{first})
	for _, method := range []string{"POST", "HEAD"} {
		check(request(method, callback(state), "", first), 405)
	}
	for _, query := range []string{"?code=verified-code", "?state=" + state, "?code=verified-code&state=" + state + "&state=" + state, "?code=verified-code&code=other&state=" + state, "?code=verified-code&state=" + state + "&error=", "?code=%ZZ&state=" + state} {
		w := request("GET", "/api/auth/callback"+query, "", first)
		check(w, 400)
		jar.SetCookies(origin, w.Result().Cookies())
		if cookies := jar.Cookies(origin); len(cookies) != 1 || cookies[0].Value != first.Value {
			t.Fatal("invalid callback cancelled valid login")
		}
	}
	check(request("GET", callback(state), ""), 401)
	foreign := request("GET", callback("wrong-state"), "", first)
	check(foreign, 401)
	jar.SetCookies(origin, foreign.Result().Cookies())
	if cookies := jar.Cookies(origin); len(cookies) != 1 || cookies[0].Value != first.Value {
		t.Fatal("foreign callback cleared valid binding")
	}
	wrong := *first
	wrong.Value = strings.Repeat("a", 43)
	check(request("GET", callback(state), "", &wrong), 401)
	check(request("GET", callback(state), "", first, first), 401)
	if provider.calls != 0 {
		t.Fatal("state/browser rejection must precede exchange")
	}
	prior, err := store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	success := request("GET", callback(state), "", first, &http.Cookie{Name: SessionCookieName, Value: prior})
	check(success, 303)
	if success.Header().Get("Location") != "/" {
		t.Fatal("callback redirect is not fixed")
	}
	var sessionCookieValue string
	cleared := false
	for _, c := range success.Result().Cookies() {
		if c.Name == LoginCookieName && c.MaxAge == -1 {
			cleared = true
		}
		if c.Name == SessionCookieName {
			sessionCookieValue = c.Value
		}
	}
	if !cleared || sessionCookieValue == "" || sessionCookieValue == prior || strings.Contains(success.Body.String(), sessionCookieValue) {
		t.Fatal("session rotation/cookie clearing failed")
	}
	if _, err := store.Read(context.Background(), prior); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("prior session not revoked")
	}
	session, err := store.Read(context.Background(), sessionCookieValue)
	if err != nil || session.UserID == "owner" {
		t.Fatal("verified external identity not resolved")
	}
	// The verified login persists the provider contact snapshot for audited support.
	var email string
	var verifiedAt int64
	if err := database.QueryRow(`SELECT contact_email,contact_email_verified_at FROM users WHERE id=$1`, session.UserID).Scan(&email, &verifiedAt); err != nil || email != "person@example.test" || verifiedAt == 0 {
		t.Fatal("login did not persist verified contact", email, verifiedAt, err)
	}
	check(request("GET", callback(state), "", first), 401)
	if provider.calls != 1 {
		t.Fatal("replayed exchange")
	}

	failed := begin()
	failedState := provider.state
	provider.fail = true
	var before, after int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	check(request("GET", callback(failedState), "", failed), 401)
	if err := database.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&after); err != nil || after != before {
		t.Fatal("failed provider issued a session")
	}
	check(request("GET", callback(failedState), "", failed), 401)
	if provider.calls != 2 {
		t.Fatal("failed exchange transaction was replayable")
	}
	provider.fail = false
	expired := begin()
	expiredState := provider.state
	now = now.Add(5 * time.Minute)
	check(request("GET", callback(expiredState), "", expired), 401)
	if provider.calls != 2 {
		t.Fatal("expired transaction exchanged")
	}
	denied := begin()
	deniedState := provider.state
	denial := request("GET", "/api/auth/callback?error=access_denied&state="+url.QueryEscape(deniedState), "", denied)
	check(denial, 400)
	if cookies := denial.Result().Cookies(); len(cookies) != 1 || cookies[0].MaxAge != -1 {
		t.Fatal("bound denial did not clear cookie")
	}
	check(request("GET", callback(deniedState), "", denied), 401)
	if provider.calls != 2 {
		t.Fatal("denial reached token endpoint")
	}
	if _, err := NewLoginHTTP(nil, txns, provider); err == nil {
		t.Fatal("nil boundary accepted")
	}
	if _, err := NewLoginHTTP(boundary, nil, provider); err == nil {
		t.Fatal("nil transaction store accepted")
	}
	if _, err := NewLoginHTTP(boundary, txns, nil); err == nil {
		t.Fatal("nil provider accepted")
	}
}
