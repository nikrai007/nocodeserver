# Deployment mode startup contract

This phase adds startup validation, before encryption-key lookup, database opening,
migrations, or HTTP serving. It does not implement hosted authentication or change
the existing single-operator deployment.

| Configuration | Result |
| --- | --- |
| `NCS_MODE` and `NCS_AUTH_MODE` unset/blank | Existing deployment behavior is preserved. |
| Auth mode set without deployment mode | Startup fails; authentication intent must not be silently ignored. |
| `NCS_MODE=local`, auth unset/blank or `local` | Requires a nonblank `NOCODE_LOCAL_AUTH_TOKEN`, no enabled `NOCODE_ALLOW_NON_LOOPBACK`, and an unset or loopback `NOCODE_LISTEN_HOST`. |
| `NCS_MODE=hosted`, auth unset/blank or `oidc` | Startup always fails: hosted OIDC/session authentication and ownership enforcement are not implemented. |
| Unknown deployment mode or contradictory/unknown auth mode | Startup fails. |

Mode values are trimmed and case-insensitive. Local mode uses the existing token
middleware and desktop loopback binding: a token already activates `DesktopMode`,
so `NOCODE_DESKTOP=1` is not additionally required. An explicitly nonloopback host
is rejected even though the legacy listener would silently replace it. Tokens must
be securely generated and provisioned by the launcher; this guard checks presence,
not entropy. Existing token transport and origin rules remain in force.

Hosted remains unavailable even if OIDC environment variables or the existing
Basic-auth web gateway are configured. Neither is evidence of integrated hosted
identity, sessions, and resource ownership. There is no fallback to anonymous or
single-operator access after selecting hosted mode.

Storage remains independent: `NOCODE_STORAGE`, `NOCODE_DATABASE_PATH`, and existing
Postgres settings retain their current meaning. No schema or runtime configuration
is changed by validation. Leaving both new variables unset retains the current
deployment's security assumptions; it does not certify those assumptions as safe
for multi-user hosted operation.

Runnable regression check from `apps/server`: `go test ./internal/api -run TestValidateDeploymentMode`.
