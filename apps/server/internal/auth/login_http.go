package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
)

const LoginCookieName = "__Host-ncs-login"

// LoginOIDC is the verified provider boundary; HTTP never accepts an asserted
// issuer or subject from the browser.
type LoginOIDC interface {
	AuthURL(state, nonce, verifier string) string
	Exchange(ctx context.Context, code, nonce, verifier string, started int64) (VerifiedIdentity, error)
}

type LoginHTTP struct {
	sessions *HTTP
	txns     *LoginTransactions
	provider LoginOIDC
}

// NewLoginHTTP composes an UNWIRED login flow, not permission to enable hosted mode.
func NewLoginHTTP(sessions *HTTP, txns *LoginTransactions, provider LoginOIDC) (*LoginHTTP, error) {
	if sessions == nil || txns == nil || provider == nil {
		return nil, errors.New("login HTTP requires sessions, transactions, and verified OIDC")
	}
	return &LoginHTTP{sessions: sessions, txns: txns, provider: provider}, nil
}

func loginCookie(value string) *http.Cookie {
	return &http.Cookie{Name: LoginCookieName, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func (h *LoginHTTP) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", h.begin)
	mux.HandleFunc("GET /api/auth/callback", h.callback)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

// AllowsBegin shares login's method/origin check with admission control.
func (h *LoginHTTP) AllowsBegin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	return r.Method == http.MethodPost && len(origins) == 1 && origins[0] == h.sessions.origin
}

func (h *LoginHTTP) begin(w http.ResponseWriter, r *http.Request) {
	if !h.AllowsBegin(r) {
		http.Error(w, "invalid request origin", http.StatusForbidden)
		return
	}
	txn, err := h.txns.Begin(r.Context())
	if err != nil {
		http.Error(w, "login service unavailable", http.StatusServiceUnavailable)
		return
	}
	target := h.provider.AuthURL(txn.State, txn.Nonce, txn.Verifier)
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		http.Error(w, "login service unavailable", http.StatusServiceUnavailable)
		return
	}
	cookie := loginCookie(txn.Browser)
	cookie.Expires = time.Unix(txn.Started, 0).Add(LoginTransactionTTL)
	cookie.MaxAge = int(LoginTransactionTTL / time.Second)
	http.SetCookie(w, cookie)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *LoginHTTP) callback(w http.ResponseWriter, r *http.Request) {
	// ServeMux also matches HEAD to GET; exchanging codes is GET-only.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	fail := func(status int) { http.Error(w, "login failed", status) }
	query, err := url.ParseQuery(r.URL.RawQuery)
	providerError := query.Has("error")
	if err != nil || query.Get("state") == "" || (providerError && (query.Get("error") == "" || query.Has("code"))) || (!providerError && query.Get("code") == "") {
		fail(http.StatusBadRequest)
		return
	}
	for _, values := range query {
		if len(values) != 1 {
			fail(http.StatusBadRequest)
			return
		}
	}
	var browser string
	for _, cookie := range r.Cookies() {
		if cookie.Name == LoginCookieName {
			if browser != "" || cookie.Value == "" {
				fail(http.StatusUnauthorized)
				return
			}
			browser = cookie.Value
		}
	}
	txn, err := h.txns.Consume(r.Context(), query.Get("state"), browser)
	if err != nil {
		if errors.Is(err, ErrInvalidLogin) {
			fail(http.StatusUnauthorized)
		} else {
			fail(http.StatusServiceUnavailable)
		}
		return
	}
	// Only the initiating browser's successfully consumed transaction may clear
	// its cookie. A malformed or foreign callback must not cancel another login.
	clear := loginCookie("")
	clear.MaxAge = -1
	clear.Expires = time.Unix(1, 0)
	http.SetCookie(w, clear)
	if providerError {
		fail(http.StatusBadRequest)
		return
	}
	identity, err := h.provider.Exchange(r.Context(), query.Get("code"), txn.Nonce, txn.Verifier, txn.Started)
	if err != nil {
		fail(http.StatusUnauthorized)
		return
	}
	user, err := h.sessions.store.ResolveVerifiedIdentity(r.Context(), identity)
	if err != nil {
		if errors.Is(err, ErrInvalidIdentity) {
			fail(http.StatusUnauthorized)
		} else {
			fail(http.StatusServiceUnavailable)
		}
		return
	}
	// Rotate a presented prior session before issuing its replacement. Failure
	// must not leave a new usable session behind.
	if prior := sessionToken(r); prior != "" {
		if err := h.sessions.store.Revoke(r.Context(), prior); err != nil && !errors.Is(err, ErrInvalidSession) {
			fail(http.StatusServiceUnavailable)
			return
		}
	}
	token, err := h.sessions.store.Issue(r.Context(), user)
	if err != nil {
		fail(http.StatusServiceUnavailable)
		return
	}
	if err := h.sessions.SetSessionCookie(r.Context(), w, token); err != nil {
		_ = h.sessions.store.Revoke(r.Context(), token)
		fail(http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
