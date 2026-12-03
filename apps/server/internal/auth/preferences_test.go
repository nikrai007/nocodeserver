package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPreferenceStoreIsolationAndConcurrentRevision(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			database := sessionDB(t, postgres)
			store, err := NewStore(database, time.Hour, nil)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			defaults, err := store.getPreferences(ctx, "owner")
			if err != nil || defaults.Revision != "" || defaults.Preferences["theme"] != "dark" {
				t.Fatalf("defaults: %+v %v", defaults, err)
			}
			var count int
			if err := database.QueryRow(`SELECT COUNT(*) FROM user_preferences`).Scan(&count); err != nil || count != 0 {
				t.Fatal("default read created a row")
			}
			defaults.Preferences["theme"] = "light"
			created, err := store.putPreferences(ctx, "owner", defaults)
			if err != nil || len(created.Revision) != 32 {
				t.Fatalf("create: %+v %v", created, err)
			}
			if _, err := store.putPreferences(ctx, "owner", defaults); !errors.Is(err, ErrPreferencesConflict) {
				t.Fatalf("stale initial revision: %v", err)
			}
			other, err := store.getPreferences(ctx, "other")
			if err != nil || other.Revision != "" || other.Preferences["theme"] != "dark" {
				t.Fatal("other owner observed preference")
			}
			var wg sync.WaitGroup
			results := make(chan error, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() { defer wg.Done(); _, err := store.putPreferences(ctx, "owner", created); results <- err }()
			}
			wg.Wait()
			close(results)
			winners, conflicts := 0, 0
			for err := range results {
				if err == nil {
					winners++
				} else if errors.Is(err, ErrPreferencesConflict) {
					conflicts++
				} else {
					t.Fatal(err)
				}
			}
			if winners != 1 || conflicts != 1 {
				t.Fatalf("non-atomic update: wins=%d conflicts=%d", winners, conflicts)
			}
			fresh, err := NewStore(database, time.Hour, nil)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := fresh.getPreferences(ctx, "owner")
			if err != nil || loaded.Preferences["theme"] != "light" || loaded.Revision == created.Revision {
				t.Fatal("preferences not persisted")
			}
			if _, err := database.Exec(`UPDATE users SET disabled_at=1 WHERE id='owner'`); err != nil {
				t.Fatal(err)
			}
			if _, err := store.getPreferences(ctx, "owner"); !errors.Is(err, ErrInvalidIdentity) {
				t.Fatal("disabled owner read preferences")
			}
			if _, err := store.putPreferences(ctx, "owner", loaded); !errors.Is(err, ErrPreferencesConflict) {
				t.Fatal("disabled owner wrote preferences")
			}
		})
	}
}

func TestPreferenceHTTPValidationAndIdentity(t *testing.T) {
	database := sessionDB(t, false)
	store, err := NewStore(database, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewHTTP(store, "https://ncs.example")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewPreferencesHTTP(sessions)
	if err != nil {
		t.Fatal(err)
	}
	token, err := store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body, bearer, origin string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://ncs.example"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-NCS-Expected-User", "owner")
		if bearer != "" {
			r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: bearer})
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable preferences")
		}
		return w
	}
	raw, _ := json.Marshal(defaultPreferenceDocument())
	valid := string(raw)
	if w := request("GET", "/api/preferences", "", "", ""); w.Code != 401 {
		t.Fatal("unauthenticated read")
	}
	if w := request("PUT", "/api/preferences", valid, token, ""); w.Code != 403 {
		t.Fatal("write without origin")
	}
	if w := request("GET", "/api/preferences?owner=other", "", token, ""); w.Code != 400 {
		t.Fatal("owner query accepted")
	}
	for _, expected := range [][]string{nil, {"other"}, {"owner", "owner"}} {
		r := httptest.NewRequest("PUT", "https://ncs.example/api/preferences", strings.NewReader(valid))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://ncs.example")
		r.Header["X-Ncs-Expected-User"] = expected
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 401 || w.Header().Get("Set-Cookie") != "" {
			t.Fatal("stale/ambiguous account accepted or cookie cleared")
		}
	}
	invalidBodies := []string{`null`, `{}`, `{"revision":null,"preferences":` + defaultPreferences + `}`, valid + `{}`}
	for _, replacement := range [][2]string{
		{`"theme":"dark"`, `"theme":null`}, {`"theme":"dark"`, `"theme":"system"`}, {`"theme":"dark"`, `"theme":"dark","theme":"light"`},
		{`"right":false`, `"right":null`}, {`"blur":14`, `"blur":"14"`}, {`"blur":14`, `"blur":31`}, {`"opacity":94`, `"opacity":59`},
		{`"accent":"#d0bcff"`, `"accent":"url(evil)"`}, {`"materialDockCollapsed":false`, `"unknown":false`},
		{`"wallpaper-1"`, `"custom"`}, {`"servers"`, `"widget"`}, {`"dashboard"`, `"servers"`},
		{`"revision":""`, `"revision":"wrong"`}, {`"preferences":`, `"ownerId":"other","preferences":`},
		{`"hiddenApps":[]`, `"hiddenApps":null`}, {`"hiddenApps":[]`, `"hiddenApps":["foreign"]`},
		{`"hiddenApps":[]`, `"hiddenApps":["files","files"]`}, {`"hiddenApps":[]`, `"hiddenApps":[1]`},
		{`"hiddenApps":[]`, `"unknown":[]`},
	} {
		invalidBodies = append(invalidBodies, strings.Replace(valid, replacement[0], replacement[1], 1))
	}
	for _, invalid := range invalidBodies {
		w := request("PUT", "/api/preferences", invalid, token, "https://ncs.example")
		if w.Code != 400 {
			t.Fatalf("invalid body status=%d: %s", w.Code, invalid)
		}
	}
	if w := request("PUT", "/api/preferences", strings.Repeat(" ", 65537), token, "https://ncs.example"); w.Code != 413 {
		t.Fatalf("body limit: %d", w.Code)
	}
	if w := request("POST", "/api/preferences", valid, token, "https://ncs.example"); w.Code != 405 {
		t.Fatal("unsupported method accepted")
	}
	if w := request("PUT", "/api/preferences", valid, token, "https://ncs.example"); w.Code != 200 {
		t.Fatalf("valid write: %d %s", w.Code, w.Body.String())
	}
	if w := request("PUT", "/api/preferences", valid, token, "https://ncs.example"); w.Code != 409 {
		t.Fatal("stale write accepted")
	}
	w := request("GET", "/api/preferences", "", token, "")
	var loaded PreferenceDocument
	if err := json.Unmarshal(w.Body.Bytes(), &loaded); err != nil || w.Code != 200 || len(loaded.Revision) != 32 {
		t.Fatal("read response invalid")
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	if w := request("GET", "/api/preferences", "", token, ""); w.Code != 503 || strings.Contains(w.Body.String(), "database") {
		t.Fatal("database error not safely classified")
	}
	if _, err := NewPreferencesHTTP(nil); err == nil {
		t.Fatal("nil session store accepted")
	}
}

func TestPreferencesLegacyVisibilityCompatibility(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			database := sessionDB(t, postgres)
			store, err := NewStore(database, time.Hour, nil)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			revision := strings.Repeat("a", 32)
			if _, err := database.Exec(`INSERT INTO user_preferences(owner_id,document,revision) VALUES('owner',$1,$2)`, defaultPreferences, revision); err != nil {
				t.Fatal(err)
			}
			loaded, err := store.getPreferences(ctx, "owner")
			if err != nil || loaded.Revision != revision || len(loaded.Preferences["hiddenApps"].([]any)) != 0 {
				t.Fatalf("legacy read: %+v %v", loaded, err)
			}
			var raw string
			if err := database.QueryRow(`SELECT document FROM user_preferences WHERE owner_id='owner'`).Scan(&raw); err != nil || raw != defaultPreferences {
				t.Fatal("read rewrote legacy document")
			}
			loaded.Preferences["hiddenApps"] = []any{"browser", "studio", "files"}
			saved, err := store.putPreferences(ctx, "owner", loaded)
			if err != nil || saved.Revision == revision {
				t.Fatalf("compatible update: %+v %v", saved, err)
			}
			if _, err := store.putPreferences(ctx, "owner", loaded); !errors.Is(err, ErrPreferencesConflict) {
				t.Fatalf("legacy revision remained valid: %v", err)
			}
			fresh, err := store.getPreferences(ctx, "owner")
			if err != nil || len(fresh.Preferences["hiddenApps"].([]any)) != 3 {
				t.Fatal("visibility did not persist")
			}
			other, err := store.getPreferences(ctx, "other")
			if err != nil || len(other.Preferences["hiddenApps"].([]any)) != 0 {
				t.Fatal("visibility crossed owners")
			}
			delete(loaded.Preferences, "hiddenApps")
			if _, err := store.putPreferences(ctx, "owner", loaded); !errors.Is(err, errPreferencesInvalid) {
				t.Fatal("PUT accepted missing visibility")
			}
			if _, err := database.Exec(`UPDATE user_preferences SET document=$1 WHERE owner_id='owner'`, strings.Replace(defaultPreferences, `"theme":"dark"`, `"theme":"dark","unknown":true`, 1)); err != nil {
				t.Fatal(err)
			}
			if _, err := store.getPreferences(ctx, "owner"); !errors.Is(err, errPreferencesInvalid) {
				t.Fatal("legacy compatibility accepted unknown field")
			}
		})
	}
}
