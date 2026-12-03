package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestIdentityRequiresAuthenticatedContext(t *testing.T) {
	request := httptest.NewRequest("GET", "/api/ai/execution/capabilities", nil)
	request.Header.Set("X-NCS-Operator", "forged-admin")
	if _, ok := RequestIdentity(request); ok {
		t.Fatal("identity inferred from an untrusted header")
	}
}

func TestDesktopTokenEstablishesDesktopIdentity(t *testing.T) {
	t.Setenv("NCS_MODE", "")
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "test-local-token")
	var identity Identity
	var ok bool
	handler := New(nil, nil, nil, nil, nil).WithAI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok = RequestIdentity(r)
		w.WriteHeader(http.StatusNoContent)
	})).Handler()

	request := httptest.NewRequest("GET", "/api/ai/config", nil)
	request.Header.Set(LocalAuthHeader, "test-local-token")
	request.Header.Set("X-NCS-Operator", "forged-admin")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status %d", response.Code)
	}
	if !ok || identity.Name != DesktopPrincipal || identity.Kind != IdentityDesktop || identity.UserID != "" {
		t.Fatalf("identity %#v ok %v", identity, ok)
	}
}

func TestExplicitLocalIdentityPreservesExecutionPrincipal(t *testing.T) {
	t.Setenv("NCS_MODE", "local")
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "local-test")
	handler:=New(nil,nil,nil,nil,nil).WithAI(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		identity,ok:=RequestIdentity(r)
		if !ok || identity.UserID!="local-owner" || identity.Name!=DesktopPrincipal || identity.Kind!=IdentityDesktop {t.Errorf("wrong local identity: %+v",identity)}
		w.WriteHeader(http.StatusNoContent)
	})).Handler()
	r:=httptest.NewRequest("GET","/api/ai/config",nil);r.Header.Set(LocalAuthHeader,"local-test")
	w:=httptest.NewRecorder();handler.ServeHTTP(w,r)
	if w.Code!=http.StatusNoContent {t.Fatalf("status %d",w.Code)}
}

func TestInvalidDesktopTokenEstablishesNoIdentity(t *testing.T) {
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "test-local-token")
	calls := 0
	handler := New(nil, nil, nil, nil, nil).WithAI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusNoContent)
	})).Handler()

	request := httptest.NewRequest("GET", "/api/ai/config", nil)
	request.Header.Set(LocalAuthHeader, "wrong-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || calls != 0 {
		t.Fatalf("status %d calls %d", response.Code, calls)
	}
}
