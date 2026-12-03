package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"

	"nocodeserver/server/internal/ai"
	"nocodeserver/server/internal/auth"
	"nocodeserver/server/internal/crypto"
)

// NewPlatformAIHTTP never resolves an actor from request parameters. Admin reads
// recheck roles; the store repeats authorization and audit within write transactions.
func NewPlatformAIHTTP(database *sql.DB, cipher crypto.Cipher, sessions *auth.HTTP) (http.Handler, error) {
	if sessions == nil {
		return nil, errors.New("platform AI requires session boundary")
	}
	store, err := ai.NewPlatformStore(database, cipher)
	if err != nil {
		return nil, err
	}
	return sessions.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, _ := auth.RequestSession(r)
		fail := func(err error) {
			status, message := http.StatusServiceUnavailable, "platform AI unavailable"
			switch {
			case errors.Is(err, ai.ErrPlatformForbidden):
				status, message = 403, "administrator role required"
			case errors.Is(err, ai.ErrPlatformInvalid):
				status, message = 400, "invalid platform AI request"
			case errors.Is(err, ai.ErrPlatformConflict):
				status, message = 409, "platform AI settings changed; reload before saving"
			case errors.Is(err, ai.ErrPlatformUnavailable):
				status, message = 404, "platform AI target unavailable"
			case errors.Is(err, ai.ErrPlatformQuota):
				status, message = 429, "platform AI request allotment unavailable"
			}
			writeJSON(w, status, map[string]string{"error": message})
		}
		decode := func(value any) bool {
			r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			if decoder.Decode(value) != nil || decoder.Decode(new(any)) != io.EOF {
				fail(ai.ErrPlatformInvalid)
				return false
			}
			return true
		}
		if r.URL.Path == "/api/ai/platform" {
			if r.URL.RawQuery != "" {
				fail(ai.ErrPlatformInvalid)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				w.WriteHeader(405)
				return
			}
			availability, err := store.Availability(r.Context(), session.UserID)
			if err != nil {
				fail(err)
				return
			}
			writeJSON(w, 200, availability)
			return
		}
		config, err := store.GetConfig(r.Context(), session.UserID)
		if err != nil {
			fail(err)
			return
		}
		if r.URL.RawQuery != "" {
			fail(ai.ErrPlatformInvalid)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodPut {
			w.Header().Set("Allow", "GET, HEAD, PUT")
			w.WriteHeader(405)
			return
		}
		if r.URL.Path == "/api/admin/ai/platform" {
			if r.Method == http.MethodPut {
				var input ai.PlatformConfigUpdate
				if !decode(&input) {
					return
				}
				config, err = store.PutConfig(r.Context(), session.UserID, input)
				if err != nil {
					fail(err)
					return
				}
			}
			writeJSON(w, 200, config)
			return
		}
		const prefix = "/api/admin/ai/eligibility/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		target := strings.TrimPrefix(r.URL.Path, prefix)
		if strings.TrimSpace(target) == "" || len(target) > 255 || strings.Contains(target, "/") || strings.IndexFunc(target, unicode.IsControl) >= 0 {
			fail(ai.ErrPlatformInvalid)
			return
		}
		var grant ai.PlatformGrant
		if r.Method == http.MethodPut {
			var input ai.PlatformGrantUpdate
			if !decode(&input) {
				return
			}
			grant, err = store.PutGrant(r.Context(), session.UserID, target, input)
		} else {
			grant, err = store.GetGrant(r.Context(), session.UserID, target)
		}
		if err != nil {
			fail(err)
			return
		}
		writeJSON(w, 200, grant)
	})), nil
}
