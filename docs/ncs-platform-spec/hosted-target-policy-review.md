# Hosted SSH target policy review — 2026-12-03

Initial review performed without network probes, environment/keys reads,
builds or tests. The architecture explicitly permits legitimate private targets
but requires protection of the hosting service's own infrastructure.

## Finding and complete dial inventory

Hosted owner authorization and operator-managed `known_hosts` exist. Host/port
validation is syntactic (`servers/validate.go`): any parsed IP is accepted and
ports 1–65535 are allowed. There is no destination network policy. Known-host
verification occurs after TCP connection and SSH banner/key exchange: it stops
password authentication to an untrusted SSH key, not network probing or access
to protected addresses. This is not a generic HTTP metadata-fetch primitive, but
host-key protection alone is insufficient isolation of the service's network.

| Caller | Actual connection path |
| --- | --- |
| `servers.Service.Create` and `Update` | `testAndUpdate` → `s.dial` → `liveDial` → `sshx.Dial` |
| `Service.Test` | `loadAuth` → `s.dial` → `liveDial` → `sshx.Dial` |
| `Service.TestDraft` | supplied host/port; optionally saved owned credentials → `s.dial` → `liveDial` → `sshx.Dial` |
| `Service.Connect`; terminal, metrics, filesystem, archive pooled use | `Pool.Ensure`/manager operations → `Manager.Ensure` → `sshx.Dial`, including reconnect |
| `Pool.Test` | loader → `sshx.Dial` directly |
| `Pool.DiagnosticSession` returned runner | captured config/auth → `runDiagnostic` → **direct `net.Dialer.DialContext`**, then `ssh.NewClientConn`; bypasses `sshx.Dial` |

`sshx.Dial` currently calls `ssh.Dial` with the hostname, letting that dial resolve
DNS. Diagnostic connections retain pinned fingerprints and ownership checks, but
need the same destination guard. Hosted advanced execution is currently disabled;
the diagnostic transport should still be covered before future activation.

## Smallest proposed explicit policy

Require hosted startup to parse an immutable `NCS_SSH_ALLOW_CIDRS` (comma-separated
canonical CIDRs, nonempty, no `/0`) and `NCS_SSH_DENY_CIDRS` (nonempty operator
inventory of protected deployment/network ranges). Deny takes precedence; every
resolved address must be allowed and not denied. No automatic public-network or
RFC1918 allowance. Private targets work only through explicit allow ranges.
Operators must include NCS/Authenticator/database/container-management networks,
host-management interfaces and provider-specific metadata/service addresses in
the deny inventory, including any globally routed addresses. Application code
cannot reliably discover that inventory. Require operator-supplied SSH port list
`NCS_SSH_ALLOWED_PORTS` (integers 1–65535, nonempty); do not assume all targets use 22.

Always reject unspecified, loopback, multicast, link-local and zoned IPv6 targets,
even if allowlisted. Normalize IPv4-mapped IPv6 before CIDR comparisons. Explicit
deny inventory covers metadata addresses outside link-local ranges; avoid claiming
that a hardcoded `169.254.169.254` exception covers all clouds.

Capture the policy in hosted `sshx.Config` alongside existing host-key trust and
propagate through `NewServiceWithHostKeyCallback` (or its minimal options extension),
`loadAuth`, `testAndUpdate` and `TestDraft`. Add one shared raw TCP dial helper used
by both `client.go` and `diagnostic.go`. Resolve once with a bounded context,
validate **all** answers before any dial, then dial an approved numeric address
directly. Preserve the original hostname/port for `known_hosts` verification via
`ssh.NewClientConn`; do not replace trust identity with the chosen numeric IP.
Bound DNS/TCP/SSH handshake duration and close raw sockets on every failure.

Reuse stdlib `net`, `net/netip`, context deadlines, and existing SSH handshake
code. `ai/provider.go:publicDial` already demonstrates resolve/check/pinned-IP
dialing; its private-address ban is intentionally unsuitable for SSH, so do not
reuse its policy wholesale or introduce a general network-policy framework.
Legacy local behavior remains unchanged unless explicitly opted in. Policy edits
require runtime restart, which disposes cached connections; no live-edit promise.

## Existing evidence and missing checks

Existing checks: `servers/host_keys_test.go` covers trust propagation through
stored/draft paths; `ssh/known_hosts_test.go` checks unknown/changed keys before
password authentication; `pool_authorization_test.go`, `manager_revocation_test.go`
and `diagnostic_test.go` cover cached access, reconnect revocation and pinned
diagnostics. They do **not** prove destination isolation.

Required focused checks: invalid/empty policy startup; private allowed versus
protected denied; deny precedence; mapped IPv6/loopback/link-local rejection;
mixed safe/unsafe DNS answers with zero dials; rebinding resistance; port policy;
all config creators; diagnostic bypass regression; hostname trust preserved after
numeric dialing; canceled/failed handshake socket cleanup; unchanged local mode.
Use fake resolution/dial hooks and disposable local SSH fixtures, never production
targets. Deployment egress firewall rules remain a necessary independent boundary.

## Implementation checkpoint

The approved shared SSH slice now implements `NewTargetPolicy`, immutable config
propagation through stored/create/update/draft tests and pooled reconnects, and
the shared checked TCP dial for normal SSH and pinned diagnostics. Hosted factory
and startup validation are wired: `api.NewOwnedAPI` rejects a nil policy, and
`resolveHostedConfig` parses the three required env inventories before any owner
runtime exists. Existing local callers retain nil-policy behavior.
SSH policy connections require explicit host trust and bound DNS/TCP/handshake
to 12 seconds. Diagnostic connections restore the parent operation deadline after
handshake. No dependency, live configuration, production service or key changed.

New focused tests cover parsing, deny precedence, mapped/special addresses,
explicit private targets, mixed-DNS rejection before any dial, numeric pinning,
original hostname passed to host-key verification, diagnostic bypass prevention,
canceled-handshake cleanup and propagation through create/update/stored/draft
paths.

### Final delta review — 2026-12-03

The last two files changed after the previous tested snapshot were reviewed and
tested:

- `internal/ssh/target_policy.go`: intrinsic denial of IPv4 `0.0.0.0/8` and
  `240.0.0.0/4`, plus IPv6 transition-range denial (`64:ff9b::/96`,
  `64:ff9b:1::/48`, `2002::/16`, `2001::/32` — NAT64, 6to4 and Teredo), applied
  before deny/allow evaluation so an allowlisted transition prefix cannot embed
  a forbidden IPv4 destination. Mapped IPv4 is unmapped before these checks.
- `internal/ssh/target_policy_test.go`: table now covers `0.1.2.3`,
  `240.1.2.3`, mapped `::ffff:0.1.2.3`/`::ffff:240.1.2.3` and the four
  transition prefixes, and asserts they are rejected even under an allowlist
  that includes `0.0.0.0/1,128.0.0.0/1,::/1,8000::/1`.

Lead-run evidence after the delta:

- `go build ./...`, `go vet ./...`: PASS.
- `go test -race ./internal/ssh ./internal/servers ./internal/api ./internal/auth ./cmd/server ./internal/db`: PASS.
- Full `go test ./...`: PASS (disposable Go 1.27.4 container, scratch source
  copy; PostgreSQL fixtures only against the synthetic `auth_test` DSN).
- New regression: `TestOwnedAPIIsolationAndConcurrency` now also asserts
  `NewOwnedAPI(..., nil)` is rejected.
- Web `npm test`: 62 files / 388 tests PASS; `npx tsc --noEmit`: PASS.
- `docker compose config` render for both `docker-compose.hosted.yml` and
  `docker-compose.hosted-images.yml` with synthetic allow/deny/ports values:
  PASS; `validate_hosted_images.py` PASS; rendered `hosted-nginx.conf.template`
  passes `nginx -t` with synthetic certificates.

Caller inventory rechecked: hosted-reachable dials all flow through
`sshx.Dial` → `dialTCP` (pooled managers, reconnect, stored/draft tests) or
`runDiagnostic` → `dialTCP` (pinned diagnostics). `Config.TargetPolicy` is set in
`loadAuth`, `testAndUpdate`, `test_draft.go` and propagated into `Manager.cfg`,
so pooled reconnects keep the policy. Diagnostic connections still verify the
pinned fingerprint and ownership before executing. Not a substitute for
deployment egress firewalls; those remain required.
