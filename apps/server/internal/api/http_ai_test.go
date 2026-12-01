package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAIUsesExistingAuthenticationMiddleware(t *testing.T) {
	t.Setenv("NOCODE_LOCAL_AUTH_TOKEN", "test-local-token")
	calls := 0
	handler := New(nil, nil, nil, nil, nil).WithAI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusNoContent)
	})).Handler()
	request := httptest.NewRequest("GET", "/api/ai/config", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || calls != 0 {
		t.Fatal("AI bypassed existing authentication")
	}
	request = httptest.NewRequest("GET", "/api/ai/config", nil)
	request.Header.Set(LocalAuthHeader, "test-local-token")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || calls != 1 {
		t.Fatal("authenticated AI request did not reach handler")
	}
}
