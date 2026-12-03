package auth

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const SessionCookieName = "__Host-ncs-session"

// HTTP is an unwired session boundary. It does not issue sessions or authenticate
// identities; a future verified-login adapter must do that separately.
type HTTP struct {
	store  *Store
	origin string
}

func NewHTTP(store *Store, origin string) (*HTTP, error) {
	u, err := url.Parse(origin)
	if store == nil || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || origin != "https://"+u.Host {
		return nil, errors.New("session HTTP requires a store and an exact HTTPS origin without path, credentials, query, or fragment")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("session HTTP origin has invalid port")
		}
	}
	return &HTTP{store: store, origin: origin}, nil
}

type sessionContextKey struct{}

type requestSession struct {
	Session
	validate func(context.Context) error
}

// RequestSession returns only metadata established by Middleware, never a token.
func RequestSession(r *http.Request) (Session, bool) {
	session, ok := r.Context().Value(sessionContextKey{}).(requestSession)
	return session.Session, ok
}

// ValidateRequestSession distinguishes an unbound legacy request (false, nil)
// from a session-bound request, including one that has since become invalid.
// The bearer token remains private to the middleware closure. Reads never renew.
func ValidateRequestSession(ctx context.Context) (bool, error) {
	session, ok := ctx.Value(sessionContextKey{}).(requestSession)
	if !ok {
		return false, nil
	}
	return true, session.validate(ctx)
}

func sessionToken(r *http.Request) string {
	var token string
	for _, cookie := range r.Cookies() {
		if cookie.Name == SessionCookieName {
			if token != "" || cookie.Value == "" {
				return ""
			}
			token = cookie.Value
		}
	}
	return token
}

func sessionHTTPError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrInvalidSession) {
		http.Error(w, "invalid or expired session", http.StatusUnauthorized)
		return
	}
	http.Error(w, "session service unavailable", http.StatusServiceUnavailable)
}

// Middleware validates without sliding idle expiry. All unsafe methods require
// exactly the configured Origin; forwarded headers are not trusted.
func (h *HTTP) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		origins := r.Header.Values("Origin")
		if len(origins) != 0 || strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || (r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions) {
			if len(origins) != 1 || origins[0] != h.origin {
				http.Error(w, "invalid request origin", http.StatusForbidden)
				return
			}
		}
		token := sessionToken(r)
		session, err := h.store.Read(r.Context(), token)
		if err != nil {
			sessionHTTPError(w, err)
			return
		}
		// This is a stale-workspace precondition, never an authentication source.
		// A different tab may have replaced the shared cookie since this UI loaded.
		expected := r.Header.Values("X-NCS-Expected-User")
		if len(expected) != 0 && (len(expected) != 1 || expected[0] != session.UserID) {
			http.Error(w, "workspace session changed", http.StatusUnauthorized)
			return
		}
		bound := requestSession{Session: session, validate: func(ctx context.Context) error {
			_, err := h.store.Read(ctx, token)
			return err
		}}
		ctx := context.WithValue(r.Context(), sessionContextKey{}, bound)
		if _, nested := RequestSession(r); nested {
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		ctx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			// ponytail: only requests lasting a second incur repeated validation;
			// O(active long requests) polling can become shared revocation notices.
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					checkCtx, stop := context.WithTimeout(ctx, 2*time.Second)
					err := bound.validate(checkCtx)
					stop()
					if ctx.Err() != nil {
						return
					}
					if err != nil {
						cancel()
						controller := http.NewResponseController(w)
						_ = controller.SetReadDeadline(time.Now())
						_ = controller.SetWriteDeadline(time.Now())
						if r.Body != nil {
							_ = r.Body.Close()
						}
						return
					}
				}
			}
		}()
		defer func() { cancel(); <-done }()
		next.ServeHTTP(&sessionResponse{ResponseWriter: w, ctx: ctx}, r.WithContext(ctx))
	})
}

// Unwrap preserves ResponseController support; Hijack preserves terminal upgrades.
// Do not expose ReaderFrom: io.Copy must pass through the cancellation check.
type sessionResponse struct {
	http.ResponseWriter
	ctx context.Context
}

func (w *sessionResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *sessionResponse) Write(data []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.ResponseWriter.Write(data)
}
func (w *sessionResponse) WriteHeader(status int) {
	if w.ctx.Err() == nil {
		w.ResponseWriter.WriteHeader(status)
	}
}
func (w *sessionResponse) FlushError() error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}
func (w *sessionResponse) Flush() { _ = w.FlushError() }
func (w *sessionResponse) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if err := w.ctx.Err(); err != nil {
		return nil, nil, err
	}
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

// Handler exposes inspection, intentional activity, and logout only. It must
// not be mounted until verified login and resource authorization are integrated.
func (h *HTTP) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/auth/session", func(w http.ResponseWriter, r *http.Request) {
		session, _ := RequestSession(r)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			UserID            string `json:"userId"`
			LastActivityAt    int64  `json:"lastActivityAt"`
			AbsoluteExpiresAt int64  `json:"absoluteExpiresAt"`
		}{session.UserID, session.LastActivityAt, session.AbsoluteExpiresAt})
	})
	mux.HandleFunc("POST /api/auth/activity", func(w http.ResponseWriter, r *http.Request) {
		if err := h.store.Activity(r.Context(), sessionToken(r)); err != nil {
			sessionHTTPError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if err := h.store.Revoke(r.Context(), sessionToken(r)); err != nil {
			sessionHTTPError(w, err)
			return
		}
		cookie := sessionCookie("")
		cookie.MaxAge = -1
		cookie.Expires = time.Unix(1, 0)
		http.SetCookie(w, cookie)
		w.WriteHeader(http.StatusNoContent)
	})
	return h.Middleware(mux)
}

func sessionCookie(token string) *http.Cookie {
	return &http.Cookie{Name: SessionCookieName, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

// SetSessionCookie is only for a future verified-login caller holding an already
// issued token. No HTTP endpoint accepts or returns that token in JSON.
func (h *HTTP) SetSessionCookie(ctx context.Context, w http.ResponseWriter, token string) error {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.store.Read(ctx, token)
	if err != nil {
		return err
	}
	cookie := sessionCookie(token)
	cookie.Expires = time.Unix(session.AbsoluteExpiresAt, 0)
	http.SetCookie(w, cookie)
	return nil
}
