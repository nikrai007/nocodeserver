package api

import (
	"context"
	"net/http"
	"strings"
)

// DesktopPrincipal is the stable owner name for a locally authenticated desktop session.
const DesktopPrincipal = "desktop"

// IdentityKind identifies which authenticated entry point established the identity.
type IdentityKind string

const (
	IdentityDesktop IdentityKind = "desktop"
	IdentityGateway IdentityKind = "gateway"
	IdentityHosted IdentityKind = "hosted"
)

// Identity is an authenticated caller established by NCS middleware.
type Identity struct {
	Name string
	Kind IdentityKind
	UserID string
}

type identityContextKey struct{}

func withIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, identityContextKey{}, identity)
}

// RequestIdentity returns the authenticated identity, if one was established by NCS.
func RequestIdentity(r *http.Request) (Identity, bool) {
	if r == nil {
		return Identity{}, false
	}
	identity, ok := r.Context().Value(identityContextKey{}).(Identity)
	if !ok {
		return Identity{}, false
	}
	identity.Name = strings.TrimSpace(identity.Name)
	if identity.Name == "" {
		return Identity{}, false
	}
	return identity, true
}
