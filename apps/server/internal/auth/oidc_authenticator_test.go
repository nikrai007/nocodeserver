package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// This opt-in transport exists only in tests. It preserves provider paths while
// routing the exact synthetic HTTPS identity origin to the disposable fixture.
type authenticatorBridgeTransport struct {
	base      *url.URL
	transport http.RoundTripper
}

func (b authenticatorBridgeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "https" || request.URL.Host != "identity.example.test" || request.URL.User != nil || !strings.HasPrefix(request.URL.Path, "/api/auth/") {
		return nil, errors.New("test bridge rejected unexpected destination")
	}
	clone := request.Clone(request.Context())
	target := *request.URL
	target.Scheme, target.Host = b.base.Scheme, b.base.Host
	clone.URL = &target
	clone.Host = request.URL.Host
	return b.transport.RoundTrip(clone)
}

func TestOIDCAuthenticator(t *testing.T) {
	fixturePath := os.Getenv("NCS_TEST_OIDC_FIXTURE")
	if fixturePath == "" {
		t.Skip("requires explicitly started disposable authenticator bridge fixture")
	}
	clean, err := filepath.EvalSymlinks(fixturePath)
	if err != nil || (!strings.HasPrefix(clean, "/tmp/") && !strings.HasPrefix(clean, "/private/tmp/")) || filepath.Ext(clean) != ".json" {
		t.Fatal("bridge fixture must be an explicit JSON file under temporary storage")
	}
	stat, err := os.Stat(clean)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > 16384 || stat.Mode().Perm()&0077 != 0 {
		t.Fatal("unsafe bridge fixture file")
	}
	file, err := os.Open(clean)
	if err != nil {
		t.Fatal("cannot open bridge fixture")
	}
	defer file.Close()
	var fixture struct {
		Issuer          string `json:"issuer"`
		ClientID        string `json:"clientID"`
		RedirectURI     string `json:"redirectURI"`
		ExpectedSubject string `json:"expectedSubject"`
		Code            string `json:"code"`
		Nonce           string `json:"nonce"`
		Verifier        string `json:"verifier"`
		Started         int64  `json:"started"`
		TransportURL    string `json:"transportURL"`
	}
	decoder := json.NewDecoder(io.LimitReader(file, 16385))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&fixture) != nil || decoder.Decode(new(any)) != io.EOF {
		t.Fatal("invalid bridge fixture")
	}
	if fixture.Issuer != "https://identity.example.test/api/auth" || fixture.ClientID != "ncs-bridge-test" || fixture.RedirectURI != "https://ncs.example/api/auth/callback" || fixture.ExpectedSubject == "" {
		t.Fatal("unexpected bridge identity configuration")
	}
	base, err := url.Parse(fixture.TransportURL)
	if err != nil || base.Scheme != "http" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || base.Path != "" ||
		(base.Hostname() != "127.0.0.1" && base.Hostname() != "localhost" && base.Hostname() != "host.docker.internal") {
		t.Fatal("bridge transport requires explicit loopback HTTP")
	}
	port, err := strconv.Atoi(base.Port())
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("invalid bridge transport port")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: authenticatorBridgeTransport{base, transport}, Timeout: 10 * time.Second}
	provider, err := NewOIDC(context.Background(), OIDCConfig{Issuer: fixture.Issuer, ClientID: fixture.ClientID, RedirectURI: fixture.RedirectURI, HTTPClient: client})
	if err != nil {
		t.Fatal("actual authenticator discovery failed")
	}
	identity, err := provider.Exchange(context.Background(), fixture.Code, fixture.Nonce, fixture.Verifier, fixture.Started)
	if err != nil || identity.Issuer != fixture.Issuer || identity.Subject != fixture.ExpectedSubject {
		t.Fatal("actual OTP identity verification failed")
	}
	if _, err := provider.Exchange(context.Background(), fixture.Code, fixture.Nonce, fixture.Verifier, fixture.Started); !errors.Is(err, ErrOIDC) {
		t.Fatal("actual authenticator accepted authorization code replay")
	}
	database := sessionDB(t, false)
	store, err := NewStore(database, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	user, err := store.ResolveVerifiedIdentity(context.Background(), identity)
	if err != nil {
		t.Fatal("verified identity mapping failed")
	}
	token, err := store.Issue(context.Background(), user)
	if err != nil {
		t.Fatal("verified identity session issuance failed")
	}
	boundary, err := NewHTTP(store, "https://ncs.example")
	if err != nil {
		t.Fatal(err)
	}
	cookieResponse := httptest.NewRecorder()
	if err := boundary.SetSessionCookie(context.Background(), cookieResponse, token); err != nil {
		t.Fatal("session cookie failed")
	}
	cookies := cookieResponse.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].Name != SessionCookieName {
		t.Fatal("unsafe session cookie")
	}
	request := httptest.NewRequest(http.MethodGet, "https://ncs.example/api/auth/session", nil)
	request.AddCookie(cookies[0])
	response := httptest.NewRecorder()
	boundary.Handler().ServeHTTP(response, request)
	var session struct {
		UserID string `json:"userId"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &session) != nil || session.UserID != user || strings.Contains(response.Body.String(), token) {
		t.Fatal("actual identity did not establish an isolated NCS session")
	}
}
