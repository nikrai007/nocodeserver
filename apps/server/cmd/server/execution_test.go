package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nocodeserver/server/internal/api"
)

func TestExecutionGatewayOwnerLengthLimit(t *testing.T) {
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "")
	t.Setenv("NOCODE_WEB_UI_URL", "http://web:3000")
	t.Setenv("NOCODE_WEB_AUTH_PASSWORD", "fake-test-password-only")
	for _, size := range []int{128, 129} {
		owner := strings.Repeat("a", size)
		t.Setenv("NOCODE_WEB_AUTH_USER", owner)
		handler := api.WithWebGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, ok := executionPrincipal(r)
			if ok != (size == 128) {
				t.Errorf("owner length %d accepted=%v", size, ok)
			}
		}))
		request := httptest.NewRequest("GET", "/api/ai/execution/capabilities", nil)
		request.SetBasicAuth(owner, "fake-test-password-only")
		handler.ServeHTTP(httptest.NewRecorder(), request)
	}
}

func TestExecutionRejectsDesktopQueryToken(t *testing.T) {
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "test-local-token")
	called := false
	handler := api.New(nil, nil, nil, nil, nil).WithAI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if _, ok := executionPrincipal(r); ok {
			t.Error("query-token execution accepted")
		}
	})).Handler()
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/ai/execution/capabilities?localToken=test-local-token", nil))
	if !called {
		t.Fatal("request did not reach execution check")
	}
}

func TestExecutionAccessRejectsForgedHeaderWithGateway(t *testing.T) {
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "")
	t.Setenv("NOCODE_AI_TRUSTED_PROXY", "")
	t.Setenv("NOCODE_WEB_UI_URL", "http://web:3000")
	t.Setenv("NOCODE_WEB_AUTH_USER", "owner")
	t.Setenv("NOCODE_WEB_AUTH_PASSWORD", "fake-test-password-only")

	request := httptest.NewRequest("GET", "/api/ai/execution/capabilities", nil)
	request.Header.Set("X-NCS-Operator", "forged-admin")
	if principal, ok := executionPrincipal(request); ok || principal != "" {
		t.Fatalf("forged header yielded identity %q", principal)
	}
}

func TestExecutionAccessUsesVerifiedGatewayIdentity(t *testing.T) {
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "")
	t.Setenv("NOCODE_AI_TRUSTED_PROXY", "")
	t.Setenv("NOCODE_WEB_UI_URL", "http://web:3000")
	t.Setenv("NOCODE_WEB_AUTH_USER", "owner")
	t.Setenv("NOCODE_WEB_AUTH_PASSWORD", "fake-test-password-only")

	var principal string
	var ok bool
	handler := api.WithWebGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok = executionPrincipal(r)
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest("GET", "/api/ai/execution/capabilities", nil)
	request.Header.Set("X-NCS-Operator", "forged-admin")
	request.SetBasicAuth("owner", "fake-test-password-only")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status %d", response.Code)
	}
	if !ok || principal != "owner" {
		t.Fatalf("principal %q ok %v", principal, ok)
	}
}

func TestExecutionAccessUsesValidatedDesktopToken(t *testing.T) {
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "test-local-token")
	t.Setenv("NOCODE_WEB_UI_URL", "")
	t.Setenv("NOCODE_AI_TRUSTED_PROXY", "")

	var principal string
	var ok bool
	handler := api.New(nil, nil, nil, nil, nil).WithAI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok = executionPrincipal(r)
		w.WriteHeader(http.StatusNoContent)
	})).Handler()

	request := httptest.NewRequest("GET", "/api/ai/execution/capabilities", nil)
	request.Header.Set(api.LocalAuthHeader, "test-local-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status %d", response.Code)
	}
	if !ok || principal != api.DesktopPrincipal {
		t.Fatalf("principal %q ok %v", principal, ok)
	}
}
