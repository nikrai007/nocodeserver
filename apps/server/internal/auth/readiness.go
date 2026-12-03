package auth

import (
	"context"
	"time"
)

// Ready checks persistence connectivity only, without inspecting or renewing a
// session. It does not certify schema, issuer, SMTP or remote SSH readiness.
func (h *HTTP) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return h.store.db.PingContext(ctx)
}
