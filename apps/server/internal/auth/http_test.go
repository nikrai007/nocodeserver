package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPOriginConfiguration(t *testing.T) {
	store, err := NewStore(sessionDB(t, false), time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"", "http://ncs.example", "https://ncs.example/", "https://user@ncs.example", "https://ncs.example?", "https://ncs.example#", "https://ncs.example/path", "https://ncs.example:99999", "https://ncs.example:0", "https://"} {
		if _, err := NewHTTP(store, origin); err == nil {
			t.Errorf("accepted invalid origin %q", origin)
		}
	}
	for _, origin := range []string{"https://ncs.example", "https://ncs.example:8443", "https://[::1]:8443"} {
		if _, err := NewHTTP(store, origin); err != nil {
			t.Errorf("rejected origin %q: %v", origin, err)
		}
	}
	if _, err := NewHTTP(nil, "https://ncs.example"); err == nil {
		t.Fatal("accepted nil store")
	}
}

func TestHTTPSessionBoundary(t *testing.T) {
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
	token, err := store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	handler := boundary.Handler()
	request := func(method, path, origin, bearer string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://ncs.example"+path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if bearer != "" {
			r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: bearer})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("response may be cached")
		}
		if strings.Contains(w.Body.String(), token) {
			t.Fatal("response disclosed bearer token")
		}
		return w
	}
	check := func(w *httptest.ResponseRecorder, want int) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("status %d, want %d: %s", w.Code, want, w.Body.String())
		}
	}
	check(request("GET", "/api/auth/session", "", ""), 401)
	check(request("GET", "/api/auth/session?localToken="+token, "", ""), 401)
	check(request("GET", "/api/auth/session", "", "malformed"), 401)
	inspect := request("GET", "/api/auth/session", "", token)
	check(inspect, 200)
	if !strings.Contains(inspect.Body.String(), `"userId":"owner"`) || inspect.Header().Get("Set-Cookie") != "" {
		t.Fatal("inspection must expose metadata without refreshing cookie")
	}
	for _, origin := range []string{"", "null", "http://ncs.example", "https://evil.example", "https://ncs.example/", "https://ncs.example:443"} {
		check(request("POST", "/api/auth/activity", origin, token), 403)
		check(request("POST", "/api/auth/logout", origin, token), 403)
	}
	check(request("GET", "/api/auth/activity", "", token), 405)
	check(request("GET", "/api/auth/logout", "", token), 405)
	check(request("POST", "/api/auth/activity", "https://ncs.example", ""), 401)

	now = now.Add(599 * time.Second)
	check(request("GET", "/api/auth/session", "", token), 200)
	now = now.Add(time.Second)
	check(request("GET", "/api/auth/session", "", token), 401)
	check(request("POST", "/api/auth/activity", "https://ncs.example", token), 401)
	token, err = store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(599 * time.Second)
	check(request("POST", "/api/auth/activity", "https://ncs.example", token), 204)
	now = now.Add(time.Second)
	check(request("GET", "/api/auth/session", "", token), 200)

	w := httptest.NewRecorder()
	if err := boundary.SetSessionCookie(context.Background(), w, token); err != nil {
		t.Fatal(err)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected one cookie")
	}
	cookie := cookies[0]
	if cookie.Name != SessionCookieName || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode || cookie.Value != token || cookie.Expires.IsZero() {
		t.Fatal("incorrect secure host cookie attributes")
	}
	logout := request("POST", "/api/auth/logout", "https://ncs.example", token)
	check(logout, 204)
	deleted := logout.Result().Cookies()
	if len(deleted) != 1 || deleted[0].MaxAge != -1 || deleted[0].Value != "" || !deleted[0].Secure || !deleted[0].HttpOnly || deleted[0].Path != "/" || deleted[0].Domain != "" {
		t.Fatal("logout failed to delete host cookie")
	}
	check(request("GET", "/api/auth/session", "", token), 401)
	if _, err := store.Read(context.Background(), token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("logout failed to revoke server session: %v", err)
	}
	if err := boundary.SetSessionCookie(context.Background(), httptest.NewRecorder(), token); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("revoked token accepted for cookie")
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	check(request("GET", "/api/auth/session", "", token), 503)
	check(request("POST", "/api/auth/activity", "https://ncs.example", token), 503)
	check(request("POST", "/api/auth/logout", "https://ncs.example", token), 503)
}

func TestHTTPMiddlewareContextAndAmbiguousCredentials(t *testing.T) {
	store, err := NewStore(sessionDB(t, false), time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := NewHTTP(store, "https://ncs.example")
	if err != nil {
		t.Fatal(err)
	}
	token, err := store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	called := 0
	handler := boundary.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		if session, ok := RequestSession(r); !ok || session.UserID != "owner" {
			t.Fatal("missing authenticated metadata")
		}
		w.WriteHeader(204)
	}))
	r := httptest.NewRequest("GET", "https://ncs.example/private", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 204 || called != 1 {
		t.Fatal("valid session did not reach downstream")
	}
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 401 || called != 1 {
		t.Fatal("duplicate session cookie accepted")
	}
	r = httptest.NewRequest("POST", "https://ncs.example/private", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
	r.Header.Add("Origin", "https://ncs.example")
	r.Header.Add("Origin", "https://ncs.example")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 403 || called != 1 {
		t.Fatal("multiple Origin headers accepted")
	}
	for _, origin := range []string{"", "https://evil.example", "https://ncs.example"} {
		r = httptest.NewRequest("GET", "https://ncs.example/socket", nil)
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
		r.Header.Set("Upgrade", "websocket")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		want := 403
		if origin == "https://ncs.example" {
			want = 204
		}
		if w.Code != want {
			t.Errorf("websocket origin %q status=%d want=%d", origin, w.Code, want)
		}
	}
	r = httptest.NewRequest("GET", "https://ncs.example/private", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
	r.Header.Set("Origin", "https://evil.example")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross-origin GET accepted")
	}
}

func TestRequestSessionValidationRechecksStoreWithoutRenewal(t *testing.T) {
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
	token, err := store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	var boundContext context.Context
	r := httptest.NewRequest("GET", "https://ncs.example/private", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
	boundary.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		boundContext = context.WithoutCancel(r.Context())
	})).ServeHTTP(httptest.NewRecorder(), r)
	if boundContext == nil {
		t.Fatal("session context missing")
	}
	if bound, err := ValidateRequestSession(context.Background()); bound || err != nil {
		t.Fatal("legacy context misidentified")
	}
	now = now.Add(599 * time.Second)
	if bound, err := ValidateRequestSession(boundContext); !bound || err != nil {
		t.Fatalf("valid session: %v %v", bound, err)
	}
	now = now.Add(time.Second)
	if bound, err := ValidateRequestSession(boundContext); !bound || !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("idle read renewed or lost binding: %v %v", bound, err)
	}
	now = now.Add(-time.Second)
	if err := store.Revoke(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if bound, err := ValidateRequestSession(boundContext); !bound || !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("revocation ignored: %v %v", bound, err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	if bound, err := ValidateRequestSession(boundContext); !bound || err == nil || errors.Is(err, ErrInvalidSession) {
		t.Fatalf("DB failure lost: %v %v", bound, err)
	}
}

func TestExpectedUserIsOnlyAWorkspacePrecondition(t *testing.T) {
	store, err := NewStore(sessionDB(t, false), time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := NewHTTP(store, "https://ncs.example")
	if err != nil {
		t.Fatal(err)
	}
	token, err := store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		values []string
		token  string
		want   int
	}{
		{"absent", nil, token, 204}, {"matching", []string{"owner"}, token, 204},
		{"wrong", []string{"other"}, token, 401}, {"empty", []string{""}, token, 401},
		{"duplicate", []string{"owner", "owner"}, token, 401}, {"header without cookie", []string{"owner"}, "", 401},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reached := false
			handler := boundary.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true; w.WriteHeader(204) }))
			r := httptest.NewRequest("POST", "https://ncs.example/api/servers", nil)
			r.Header.Set("Origin", "https://ncs.example")
			for _, v := range tt.values {
				r.Header.Add("X-NCS-Expected-User", v)
			}
			if tt.token != "" {
				r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: tt.token})
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tt.want || reached != (tt.want == 204) {
				t.Fatalf("status=%d reached=%v", w.Code, reached)
			}
			if w.Header().Get("Set-Cookie") != "" {
				t.Fatal("stale workspace changed shared cookie")
			}
			if _, err := store.Read(context.Background(), token); err != nil {
				t.Fatal("stale workspace revoked valid current session")
			}
		})
	}
}
