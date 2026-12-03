package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var ErrOIDC = errors.New("identity provider authentication failed")

type OIDCConfig struct {
	Issuer      string
	ClientID    string
	RedirectURI string
	// HTTPClient supplies operator-managed transport/TLS trust, never request input.
	HTTPClient *http.Client
}

// VerifiedIdentity is the only identity surface NCS persists. Email/name are
// provider-verified contact attributes, never account-linking keys.
type VerifiedIdentity struct{ Issuer, Subject, Email, Name string }

type OIDC struct {
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    oauth2.Config
	client   *http.Client
	issuer   string
}

func oidcHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		!strings.ContainsAny(raw, "#\\ \t\r\n") && !strings.Contains(raw, "*") && u.Opaque == ""
}

// NewOIDC discovers only the configured issuer. It does not enable hosted mode.
func NewOIDC(ctx context.Context, cfg OIDCConfig) (*OIDC, error) {
	if !oidcHTTPS(cfg.Issuer) || !oidcHTTPS(cfg.RedirectURI) || strings.TrimSpace(cfg.ClientID) == "" {
		return nil, ErrOIDC
	}
	issuerURL, _ := url.Parse(cfg.Issuer)
	if issuerURL.RawQuery != "" || issuerURL.ForceQuery {
		return nil, ErrOIDC
	}
	client := http.Client{}
	if cfg.HTTPClient != nil {
		client = *cfg.HTTPClient
	}
	if client.Timeout <= 0 || client.Timeout > 10*time.Second {
		client.Timeout = 10 * time.Second
	}
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, &client), 15*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, ErrOIDC
	}
	var metadata struct {
		Authorization string `json:"authorization_endpoint"`
		Token         string `json:"token_endpoint"`
		UserInfo      string `json:"userinfo_endpoint"`
		JWKS          string `json:"jwks_uri"`
	}
	if provider.Claims(&metadata) != nil {
		return nil, ErrOIDC
	}
	for _, endpoint := range []string{metadata.Authorization, metadata.Token, metadata.UserInfo, metadata.JWKS} {
		if !oidcHTTPS(endpoint) {
			return nil, ErrOIDC
		}
	}
	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &OIDC{
		provider: provider,
		verifier: provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		oauth: oauth2.Config{ClientID: cfg.ClientID, RedirectURL: cfg.RedirectURI, Endpoint: endpoint,
			Scopes: []string{oidc.ScopeOpenID, oidc.ScopeEmail, oidc.ScopeProfile}},
		client: &client, issuer: cfg.Issuer,
	}, nil
}

// AuthURL receives values from a server-owned, one-use login transaction.
func (o *OIDC) AuthURL(state, nonce, verifier string) string {
	if state == "" || nonce == "" || verifier == "" {
		return ""
	}
	return o.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
}

// Exchange must follow atomic transaction consumption and browser/state binding.
// Tokens remain transient here; only verified stable identity crosses this boundary.
func (o *OIDC) Exchange(ctx context.Context, code, nonce, verifier string, started int64) (VerifiedIdentity, error) {
	empty := VerifiedIdentity{}
	if code == "" || nonce == "" || verifier == "" || started <= 0 || started > time.Now().Unix() {
		return empty, ErrOIDC
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, o.client), 15*time.Second)
	defer cancel()
	token, err := o.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil || token.AccessToken == "" {
		return empty, ErrOIDC
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return empty, ErrOIDC
	}
	id, err := o.verifier.Verify(ctx, raw)
	if err != nil || id.Nonce != nonce || strings.TrimSpace(id.Subject) == "" || id.Issuer != o.issuer {
		return empty, ErrOIDC
	}
	var claims struct {
		AuthorizedParty *string `json:"azp"`
		AuthTime        int64   `json:"auth_time"`
	}
	if id.Claims(&claims) != nil || claims.AuthTime < started || claims.AuthTime > time.Now().Unix()+30 {
		return empty, ErrOIDC
	}
	if (len(id.Audience) > 1 && claims.AuthorizedParty == nil) ||
		(claims.AuthorizedParty != nil && *claims.AuthorizedParty != o.oauth.ClientID) {
		return empty, ErrOIDC
	}
	if id.AccessTokenHash != "" && id.VerifyAccessToken(token.AccessToken) != nil {
		return empty, ErrOIDC
	}
	info, err := o.provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil || info.Subject != id.Subject || !info.EmailVerified || strings.TrimSpace(info.Email) == "" {
		return empty, ErrOIDC
	}
	var profile struct {
		Name string `json:"name"`
	}
	_ = info.Claims(&profile)
	return VerifiedIdentity{Issuer: id.Issuer, Subject: id.Subject, Email: strings.TrimSpace(info.Email), Name: strings.TrimSpace(profile.Name)}, nil
}
