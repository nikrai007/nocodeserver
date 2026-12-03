# P2: identity and session persistence task

Status: identity/session persistence, OIDC/login HTTP composition and scoped storage
are implemented in source (schema versions 10–13); production runtime composition
remains pending. See current-work.md for the latest lead-run verification.
No production migration or activation has been performed. Hosted source wiring is
now being integrated behind explicit OIDC configuration, scoped runtime isolation,
and mandatory operator-managed SSH known_hosts; lead verification is pending. Do not start the production server, migrate its database, deploy,
or claim existing resources.

## Verified integration points

- `cmd/server/main.go`: validates mode, resolves/opens storage, then calls
  `db.MigrateBackend`; constructs `servers.NewSQLStoreBackend`, `ai.NewStore`,
  `setupExecution`, and `api.New(...).Handler()` wrapped by `api.WithWebGateway`.
- `internal/db/migrate.go`: schema version 13; each additive identity step and its
  version record share a transaction. Earlier migrations retain their behavior. Existing tables:
  `schema_migrations`, `servers`, `server_credentials`, `ai_config`,
  `ai_server_notes`, `ai_execution_plans`, `ai_execution_events`, `ai_widgets`,
  `ai_profiles`, plus `users`, `external_identities`, and `sessions` in version 10.
- `internal/auth`: internal persistence only; no HTTP endpoints or callers in the
  server runtime yet. Identity resolution keys on exact verified issuer/subject,
  keeps concurrent first logins on one user, and never links by email. The local
  owner adapter is explicit and does not claim old resources. Session reads do
  not renew activity; conditional activity checks expiry/revocation/disabled user.
  Absolute lifetime is mandatory in whole seconds. Idle timeout accepts a validated
  whole-second configuration and defaults to 600 seconds; admin wiring is pending.
- `internal/api/http.go`: validates the local token before assigning
  `Identity{Name: DesktopPrincipal, Kind: IdentityDesktop}`; explicit local mode
  also carries the stable local-owner UserID initialized by main after migration.
  `web_gateway.go` assigns gateway identity only after Basic authentication.
  `principal.go` stores identity in request context; `RequestIdentity` reads it.
- `cmd/server/execution.go:executionPrincipal` consumes these identities and also
  retains a legacy trusted-proxy path. `setupExecution` passes that owner into
  policy grants and `internal/ai/execution.go`; `internal/execution/store.go`
  scopes plans/events by owner strings. Local execution owner is exactly
  `desktop`; gateway owners are configured usernames.
- `internal/servers/store.go` now provides an explicit immutable owned constructor;
  `internal/ai/store.go` provides scoped defaults/profiles/widgets/notes. Existing
  runtime constructors still use legacy access, including singleton `ai_config`.
  `api.NewOwnedAPI` now composes these scoped stores with session-owner matching
  and has two-user HTTP tests on both engines, but main does not route to it yet.
  Session authentication alone cannot make the legacy runtime hosted-safe.
- `apps/web/src/lib/api/client.ts:apiRequest/apiBlob` explicitly omit cookies.
  `lib/session.tsx:SessionProvider` manages server-selection/UI state, not login
  sessions. `components/apps/TerminalApp.tsx` opens a WebSocket and sends terminal
  input independently of the HTTP client.

## Smallest bounded implementation

1. Add a transactional version-10 step in `internal/db/migrate.go`, preserving
   previous migration behavior. Record version 10 in the same transaction as its
   new tables; adjust the existing final record path accordingly. Add only:
   - `users(id TEXT PRIMARY KEY, kind TEXT NOT NULL, created_at BIGINT NOT NULL,
     disabled_at BIGINT NULL)`; constrain kind to local/hosted.
   - `external_identities(issuer TEXT, subject TEXT, user_id TEXT REFERENCES
     users(id), created_at BIGINT, PRIMARY KEY(issuer,subject))`; required fields
     are nonnull. Never identify or automatically link accounts by email.
   - `sessions(token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES
     users(id), created_at BIGINT NOT NULL, last_activity_at BIGINT NOT NULL,
     absolute_expires_at BIGINT NOT NULL, revoked_at BIGINT NULL)` plus a user-ID
     index for revocation. Use Unix seconds across both engines.
2. Add one `internal/auth` store using `database/sql`, existing drivers, and
   standard-library randomness/hash/encoding. Generate 32 random bytes per opaque
   session token; store only its SHA-256 hex digest, never log the raw token or
   return it in JSON. Transactionally create an external identity and user; the
   unique issuer/subject constraint resolves concurrent first-login attempts.
   Accept only an already-verified issuer/subject from a future OIDC adapter;
   expose no endpoint accepting caller-asserted identities.
3. Provide idempotent local-owner creation with reserved ID `local-owner` only
   for explicitly validated local mode. Keep `Identity.Name=desktop` and current
   execution grants/digests unchanged; add a separate `UserID` field when wiring
   persistence. Neither create a hosted mapping from Basic usernames nor rewrite
   existing execution owners. Legacy mode remains untouched.
4. Implement create, read-valid, record-activity, revoke, and revoke-user methods
   with an injected clock. Reject disabled users, revoked sessions, idle age
   **>=600 seconds**, and time **>=absolute_expires_at**. Absolute lifetime comes
   from a validated positive configuration duration, captured at issuance;
   activity never extends it. Conditional activity updates must also require an
   unexpired/unrevoked session and enabled user, preventing revival and races.

## HTTP/UI integration boundary

Next implementation slice (2026-12-02): reusable, unwired HTTP session and OIDC
boundaries while hosted startup remains rejected. Add a version-11 table for
one-use login transactions, keyed by hashes of independent state/browser tokens;
encrypt nonce/verifier/start-time with the existing credential cipher. Consume
atomically before exchanging a code, with a five-minute expiry. No raw OAuth
tokens persist. Bind browser state using a Secure/HttpOnly/SameSite=Lax `__Host-`
cookie. Begin login only through same-origin POST; callback uses a fixed path and
fixed post-login redirect. Revoke an existing NCS session when replacing it.

Use maintained coreos/go-oidc and golang.org/x/oauth2 for verification/exchange;
the repository has no existing OIDC library. Require HTTPS endpoints, bounded
outbound requests, nonce/state/PKCE binding, issuer/audience/signature/expiry,
fresh auth_time, and verified-email UserInfo with matching subject. The provider's
fresh-OTP behavior must remain tested separately: auth_time alone is not evidence
of the authentication method. No main.go activation belongs in this slice.

Next integration adds authenticated session inspection, CSRF-protected activity
and logout routes, and an HttpOnly, Secure, same-origin cookie with an explicit
SameSite policy. Do not enable session issuance until a verified login exists.
Session middleware checks validity on every request without refreshing activity.
Change cookie handling in both client helpers only for the session-enabled web
runtime; preserve desktop token behavior.

Activity means recent trusted user input in a visible UI (keyboard, pointer,
scroll, terminal input), sent through a throttled activity endpoint with no
client timestamp. Background fetches, status/metrics polling, WebSocket output,
ping/pong, visibility changes and reconnects never refresh it. This expresses UI
intent, not proof against a compromised client. Expiry/logout must close active
session-bound sockets; checking only the handshake is insufficient. Native local
token access is not automatically converted into an idle-expiring browser session.

## Decisions and acceptance

Safe now: additive schema/store code and disposable-database tests, stable local
mapping, expiry semantics, unchanged hosted gate. Operator decisions before
activation: absolute lifetime/default, OIDC issuer/client/callback and admission
policy, cookie origin/proxy policy, local lock/re-auth UX, and explicit legacy-data
assignment workflow. No automatic resource claim belongs in P2.

Owner decisions confirmed 2026-12-02: idle logout closes interactive access; only
explicitly detached and authorized jobs may continue. Do not automatically detach
an interactive command, infer durable permission, or promise rollback of a command
already dispatched. First release has no self-service lost-email recovery; verified
manual recovery is deferred, not an email-based automatic account-linking shortcut.

Run the same store tests with temporary SQLite (existing `db.OpenConfig` enables
foreign keys) and a disposable PostgreSQL database: fresh migration, populated
v9 upgrade with old rows unchanged, repeat migration, transactional rollback,
foreign-key/unique constraints, concurrent identity creation, raw-token absence,
restart persistence, exact 599/600-second boundary, absolute expiry despite
activity, polling without renewal, revocation/disable races, and local owner
stability. Extend existing principal/execution tests to prove `desktop` grants
still work. PostgreSQL tests must require an explicit disposable test DSN and
never fall back to production connection settings.
