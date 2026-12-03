package auth

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

func NewPreferencesHTTP(sessions *HTTP) (http.Handler, error) {
	if sessions == nil || sessions.store == nil || sessions.store.db == nil {
		return nil, errors.New("preferences require session persistence")
	}
	return sessions.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/preferences" {
			http.NotFound(w, r)
			return
		}
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			http.Error(w, "preferences do not accept query parameters", 400)
			return
		}
		session, _ := RequestSession(r)
		// This is a browser-account precondition, never an identity source.
		// A stale tab must not save its old account's defaults under a new cookie.
		expected := r.Header.Values("X-NCS-Expected-User")
		if len(expected) != 1 || expected[0] != session.UserID {
			http.Error(w, "account changed; verify session", 401)
			return
		}
		var document PreferenceDocument
		var err error
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			document, err = sessions.store.getPreferences(r.Context(), session.UserID)
		case http.MethodPut:
			media, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if parseErr != nil || media != "application/json" {
				http.Error(w, "JSON body required", 415)
				return
			}
			raw, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if readErr != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(readErr, &tooLarge) {
					http.Error(w, "preferences too large", 413)
				} else {
					http.Error(w, "invalid preferences", 400)
				}
				return
			}
			value, parseErr := parsePreferenceJSON(raw)
			if parseErr != nil {
				http.Error(w, "invalid preferences", 400)
				return
			}
			object, ok := value.(map[string]any)
			if !ok || len(object) != 2 {
				http.Error(w, "invalid preferences", 400)
				return
			}
			revision, revisionOK := object["revision"].(string)
			prefs, prefsOK := object["preferences"].(map[string]any)
			if !revisionOK || !prefsOK || !validPreferences(prefs) || (revision != "" && !preferenceRevision.MatchString(revision)) {
				http.Error(w, "invalid preferences", 400)
				return
			}
			document, err = sessions.store.putPreferences(r.Context(), session.UserID, PreferenceDocument{Revision: revision, Preferences: prefs})
		default:
			w.Header().Set("Allow", "GET, HEAD, PUT")
			http.Error(w, "method not allowed", 405)
			return
		}
		if err != nil {
			switch {
			case errors.Is(err, ErrPreferencesConflict):
				http.Error(w, "preferences changed; reload before saving", 409)
			case errors.Is(err, ErrInvalidIdentity):
				http.Error(w, "invalid account", 401)
			default:
				http.Error(w, "preferences service unavailable", 503)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodHead {
			_ = json.NewEncoder(w).Encode(document)
		}
	})), nil
}
