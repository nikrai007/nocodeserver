package api

import (
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestGatewayAuthenticationAndPrincipal(t *testing.T) {
 t.Setenv("NOCODE_WEB_UI_URL", "http://web:3000")
 t.Setenv("NOCODE_WEB_AUTH_USER", "owner")
 t.Setenv("NOCODE_WEB_AUTH_PASSWORD", "fake-test-password-only")
 calls := 0
 handler := WithWebGateway(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
  calls++
  if r.Header.Get("Authorization") != "" { t.Error("login secret forwarded") }
  if r.Header.Get("X-NCS-Operator") != "owner" { t.Error("unverified principal") }
  identity,ok := RequestIdentity(r)
  if !ok || identity.Name != "owner" || identity.Kind != IdentityGateway { t.Error("verified identity missing from context") }
  w.WriteHeader(http.StatusNoContent)
 }))
 for _, tc := range []struct{user,password string; status int}{
  {"", "",401}, {"owner","wrong",401}, {"other","fake-test-password-only",401}, {"owner","fake-test-password-only",204},
 } {
  request := httptest.NewRequest("GET","http://localhost/api/ai/config",nil)
  request.Header.Set("X-NCS-Operator","forged-admin")
  if tc.user != "" { request.SetBasicAuth(tc.user,tc.password) }
  response := httptest.NewRecorder()
  handler.ServeHTTP(response,request)
  if response.Code != tc.status { t.Errorf("status %d, want %d",response.Code,tc.status) }
 }
 if calls != 1 { t.Fatalf("unauthenticated requests reached API: %d calls",calls) }
}

func TestGatewayFailsClosedForIncompleteConfiguration(t *testing.T) {
 t.Setenv("NOCODE_WEB_UI_URL","http://web:3000")
 t.Setenv("NOCODE_WEB_AUTH_USER","owner")
 t.Setenv("NOCODE_WEB_AUTH_PASSWORD","short")
 handler := WithWebGateway(http.HandlerFunc(func(http.ResponseWriter,*http.Request){t.Fatal("API exposed")}))
 response:=httptest.NewRecorder()
 handler.ServeHTTP(response,httptest.NewRequest("GET","http://localhost/api/ai/config",nil))
 if response.Code != 503 { t.Fatalf("status %d",response.Code) }
}
