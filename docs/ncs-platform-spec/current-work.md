# Current platform work — 2026-12-03

## Latest lead-reported checkpoint — verified contact support and governed account mutations

This section supersedes every older inventory and pending statement below. It
records local/disposable verification, not production deployment or approval.

- **Verified contact support implemented.** Identity boundary is still
  issuer+subject; email is a contact attribute only and never links or merges
  accounts. Migration 18 adds `users.contact_email`, `contact_name`,
  `contact_email_verified_at`, `contact_updated_at` with no backfill. OIDC
  `Exchange` now returns provider-verified `email`/`name`; the contact snapshot
  is captured only when `email_verified` is true, an empty provider email keeps
  the prior snapshot, timestamps change only when the values differ, and the
  verified timestamp refreshes on every verified login carrying email.
- **Support contact read is bounded and audited.** `GET /api/support/users/{id}/contact`
  is exact-ID only, requires the `support` role (a platform admin does not
  inherit it), returns `{id,email,name,emailVerifiedAt,updatedAt}` only — never
  keys, files, chat, terminal, sessions or roles — and writes
  `support.contact-read` in the same transaction; an audit failure returns 503
  with no data. Status reads keep `support.status-read`.
- **Platform-admin account mutations implemented.** POST-only
  `/api/admin/users/{id}/disable`, `/enable`, `/revoke-sessions`; the
  platform_admin role is rechecked per request, origin is enforced by the session
  middleware, and disable revokes sessions in the same serializable transaction.
  Self-disable is refused, and disabling must leave at least one enabled
  administrator. Every mutation writes `disable-user`/`enable-user`/
  `revoke-sessions` audit with the acting administrator ID (the CLI records
  `local-operator`). `GET /api/admin/policy` returns the effective session
  idle/absolute policy and log destination/retention without exposing paths.
- **Operator CLI**: `ncs-admin --action disable-user|enable-user|revoke-sessions
  --user-id ID` with the existing dry-run/`--apply` contract. Session-policy and
  log-retention settings remain environment configuration (`NCS_SESSION_*`,
  `NOCODE_LOG_PATH`, `NOCODE_LOG_MAX_MB`, `NOCODE_LOG_BACKUPS`); no duplicate
  settings UI was added.
- **Tests**: `db/contact_migration_test.go` (fresh/idempotent/rollback),
  `TestVerifiedContactSnapshot`, `TestSupportContactRead`, updated
  `TestLoginHTTP` asserting the persisted verified contact,
  `TestAccountStatusOperations` (dry-run, idempotency, revocation, actor audit,
  self/last-admin refusal, injected audit failure rollback),
  `TestAdminHTTPAccountMutations`, and router-level
  `TestHostedSupportRouteEndToEnd` (contact path, non-exact 404, support-only
  mutation denial, full mutation sequence, policy 200, zero owner runtimes).
  Lead ran `go build ./...`, `go vet ./...`, full `go test ./...` against SQLite
  and the disposable PostgreSQL DSN, and `go test -race` on
  `internal/auth ./internal/api ./internal/db ./cmd/server ./cmd/ncs-admin`:
  all pass. Web: 62 files / 401 tests and `tsc --noEmit` pass.
- **AI scope wording made explicit**: lifetime request allotments are not a token
  or monetary budget. There is no monetary/token spending cap, no provider-usage
  reconciliation, and no billing/Auto/P8 work in this release.
- Not done here: pre-v18 accounts show no contact until their next verified
  login (no backfill by design).

### Part 2 local E2E results (same day, rebuilt v18 artifacts)

Run locally against the schema-18 SQLite fixture behind the test TLS proxy
(`https://localhost:3443` web/API, `https://localhost:3444` authenticator
fixture). This is disposable local evidence, not a deployment claim.

- **Passed — verified login captures contact**: fresh OTP login wrote
  `contact_email=demo@example.test`, `contact_email_verified_at` and
  `contact_updated_at` on the hosted user; issuer stayed
  `https://localhost:3444`.
- **Passed — support read from Settings**: "Show verified contact" returned the
  email and captured date, and `admin_audit` recorded `support.contact-read`
  and `support.status-read` with the acting user as `actor`; direct
  `GET /api/support/users/{id}/contact` returned 200 JSON. Removing the
  `support` role made contact/status 403 while `/api/admin/policy` stayed 200.
- **Passed — admin disable from the web UI**: clicking Disable on a
  non-admin account wrote `disable-user` with `{"actor":"<admin id>"}`,
  revoked that account's sessions in the same request (`sessionsRevoked:1`,
  zero rows left), bounced the victim's open tab to sign-in, and made every
  victim API (session, servers, preferences, file transfer) return 401 —
  including a hand-inserted session row for the disabled user, which the
  session layer still rejects. Enable recorded `enable-user`; the revoked
  cookie stayed 401 afterwards.
- **Passed — role revocation is distinct from disable**: deleting a
  `platform_admin` role row left the session valid (`/api/auth/session` 200)
  but dropped every admin route to 403 immediately; re-inserting the role
  restored access without a new login.
- **Passed — v18 backup/restore drill** (SQLite fixture; PG v17→v18 was
  already covered earlier): `.backup` produced an integrity-clean schema-18
  copy with identical row counts for users, roles, sessions, audit, servers,
  credentials, external identities and preferences, and the v18 server booted
  on that restored file — `/readyz` 200, pre-existing session and
  `/api/admin/policy` both 200.
- **Passed — local TLS**: self-signed test cert chain verifies, TLS 1.2 and
  1.3 handshakes succeed on both 3443/3444, TLS 1.0 is refused, and plaintext
  HTTP on the TLS ports is refused.
- **Passed — local fake SMTP**: the sibling Authenticator's real-PostgreSQL +
  capture-SMTP OTP lifecycle test passes against the disposable `auth_test`
  database (`AUTH_TEST_DATABASE_URL=…127.0.0.1:55439/auth_test`), proving OTP
  send/verify and OIDC discovery locally without external mail.
- **Passed — native packaging prerequisites**: `cargo check` for
  `apps/desktop/src-tauri` succeeds after cross-building the darwin/arm64 Go
  sidecar with `prepare-sidecar.sh` naming; unsigned bundle/signing remain
  open.
- **Gates rerun after the E2E pass**: full `go test ./...` is green once the
  disposable Go container has `bzip2`/`xz`/`zip` installed — without them
  `internal/filesystem` archive tests fail on a missing CLI, an environment
  gap, not a code defect. Web stays at 62 files / 401 tests with `tsc --noEmit`
  clean, and `git diff --check` is clean.
- **Passed — narrow layout fix**: below 768px windows open maximized and the
  Servers finder becomes a single full-width pane (list → detail with a back
  button); the decorative brand watermark is hidden so it no longer collides
  with the dock. Browser-verified at 360/390/402px (no horizontal overflow,
  full-width panes) and 1280px (unchanged 248px sidebar split). Unit
  regressions cover maximize-on-narrow and the pane switch.
- **Passed — PWA in desktop Chromium**: stopping the origin served the worker's
  503 "Connection required" page with no cached workspace; restarting reloaded
  the same signed-in cookie without re-login; logout returned 204, killed the
  cookie server-side and dropped the tab to sign-in; switching accounts in the
  same profile showed no cross-account state and left the previous token at
  401; BFCache back-navigation reported `pageshow.persisted=true`, revalidated,
  and in a second pass a session revoked while the page sat in BFCache resumed
  to the sign-in page with no private content.
- **Passed — logging policy matches enforcement**: the admin policy endpoint
  now reports the policy `Configure` applied (via `logging.ActivePolicy`), not
  a fresh env read, so a later env change cannot desync report from writer.
  Focused tests assert container-vs-file reporting and that the reported
  `MaxMB`/`Backups` equal the enforced rotation (2 MB / 1 archive observed by
  filling the log). Live fixture confirms `file` + 10/3 against
  `NOCODE_LOG_PATH` and a `0600` single file.
- **Recorded — provider suspension bound (AT-18)**: NCS never re-contacts the
  identity provider after login. Measured on the live fixture: session valid at
  599s idle, 401 at 601s idle, 401 past the absolute expiry, and activity could
  not revive an expired session. Bound = `min(absolute, last activity + idle)`
  = at most 3600s in the fixture (600s idle default). This meets AT-18 only by
  the local bound; provider-side suspension propagation remains a separate,
  deliberately unbuilt identity-platform gap.
- **Not run**: installed-PWA on real mobile hardware (device-specific),
  public-deployment TLS/SMTP and published-image verification (out of scope
  locally).

### Pending work checklist (after this part)

1. Device-level PWA install/standalone/OS-kill acceptance on real mobile
   hardware.
2. Remaining release blockers: real TLS/SMTP, published immutable images,
   installed-PWA device audit, native signing, deployed log/retention
   inspection, provider suspension propagation.
3. Optional follow-ups, not scheduled: policy-write UI (deliberately absent —
   env config is the source of truth) and provider-usage/cost reconciliation
   (out of scope; request allotments are not money or tokens).

Earlier SSH target-policy, support-route, hosted composition, restore-drill and
browser evidence below remains valid for the code it was run against.

## Earlier lead-reported checkpoint — SSH policy delta verified; support route boundary tested

This section supersedes every older inventory and pending statement below. It
records local/disposable verification, not production deployment or approval.

- **SSH target policy final delta is reviewed and verified.** The delta changed
  only `internal/ssh/target_policy.go` and `target_policy_test.go` after the
  previous snapshot: intrinsic IPv4 `0.0.0.0/8` + `240.0.0.0/4` denial and IPv6
  transition-range denial (NAT64 `64:ff9b::/96`, `64:ff9b:1::/48`; 6to4
  `2002::/16`; Teredo `2001::/32`), evaluated before deny/allow. Lead re-ran
  `go build`, `go vet`, `go test -race ./internal/ssh ./internal/servers ./internal/api ./internal/auth ./cmd/server ./internal/db`
  and full `go test ./...`: all PASS. Web stayed at 62 files / 388 tests + tsc.
- **Independent audit of every hosted dial path** found no bypass: create,
  update, explicit test, draft test, connect, reconnect, terminal, SFTP/filesystem
  transfer, archive and metrics all resolve `sshx.Config` from `loadAuth`/the two
  explicit literals and converge on the single policy-checking `dialTCP`;
  pinned diagnostics use the same boundary. Known-hosts identity stays the
  original hostname while the socket goes to the validated numeric address.
- **New regression tests added by lead** (they failed to exist and would have let
  a refactor silently drop the policy):
  `TestTargetPolicyPoolTestCannotBypass` (Pool.Test path),
  `TestTargetPolicyDialRejectsCanceledContextBeforeAnyAnswer`,
  `TestTargetPolicyFallsBackToSecondApprovedAnswer`,
  `TestTargetPolicyResolverFailureDenies`,
  `TestTargetPolicyRequiresExplicitHostTrust`, plus a create/update/connect
  sentinel assertion in `owned_test.go` proving a loopback target is denied with
  zero sockets. All pass under `-race`.
- **Support route now has router-level end-to-end coverage** through the real
  `HostedRouter`: ordinary-user 403, platform-admin-without-support 403, exact-ID
  200 shape, `no-store`, HEAD 200, OPTIONS 405 + `Allow`, non-exact paths 404
  (including bare `/api/support`, `.` and `..` IDs), revoke effective next
  request, and `len(owners)==0` (no owner runtime allocation). Handler-level
  audit-failure and grant-rollback tests already existed.
- **Live browser verification on the rebuilt images**: v17 Go server binary plus
  the web image rebuilt with `NEXT_PUBLIC_NCS_AUTH_MODE=oidc` served the hosted UI
  through the disposable TLS proxy. Synthetic user completed OTP login, Settings
  rendered the support panel only when hosted, lookup displayed `{id, status,
  created}` for the exact ID, wrote the `support.status-read` audit row, showed
  the generic unavailable message for an unknown ID, and returned the generic
  denial after the support grant was revoked. The earlier web image had been
  built without the `oidc` build arg, which is why the panel was absent before;
  the compose file passes that arg and is now confirmed to work.
- Hosted preference persistence, owner-global core-app visibility, and P4
  platform AI eligibility/encrypted config/lifetime request allotments/operator
  controls remain as previously verified. Request allotments are not monetary or
  token spending caps.
- P6 production web image and fresh-OTP browser login/worker registration/empty
  CacheStorage remain the latest browser evidence. Installed-PWA offline/BFCache/
  account-switch acceptance is still distinct and open.
- Deployment artifacts re-verified with synthetic values: both
  `docker-compose.hosted.yml` and `docker-compose.hosted-images.yml` render,
  `validate_hosted_images.py` passes, and the rendered `hosted-nginx.conf.template`
  passes `nginx -t`.
- **Current-schema restore drill passed at v17** in disposable PostgreSQL:
  fresh empty database migrated to 17; fixture with owned server/encrypted
  credential, personal AI config, preferences incl. `hiddenApps`, platform AI key
  and grant counters, platform-admin + support roles, audit and live session was
  dumped with `pg_dump -Fc` and restored into a second empty database; every field
  decrypted/compared correctly and re-migration stayed idempotent. Scratch-only
  probe was never copied into the repo. This is not proof of an installer upgrade
  from an older release, intentional migration-failure recovery, or an operator
  backup schedule.
- Contact capture/access, real public TLS/SMTP, published immutable images,
  current-schema restore/key-retention drills, native signing and P8 Auto/billing
  remain open. No production service, database, key, commit or deployment changed.

See [remaining acceptance](remaining-acceptance.md) for scenario-level limits.

## Earlier verified checkpoint — hosted composition and browser flow (historical)

At this historical checkpoint, source enabled explicit
`NCS_MODE=hosted` only with validated OIDC/session configuration and mandatory
operator-managed SSH known_hosts. Legacy single-operator and desktop paths remain
separate. No production database, running service, commit, push or deployment was changed.

- Main composes bounded per-owner runtimes from verified sessions, with active
  HTTP/WebSocket references, archive-job eviction protection, cleanup, and
  session/login-record pruning. Mixed legacy authentication is rejected.
- Login admission ignores invalid methods/origins; callbacks do not consume the
  begin-login quota. Exact trusted proxy CIDRs allow only a validated single
  X-Real-IP from the configured socket peer. Default admission remains deliberately
  bounded (10/client/minute, 120/global/minute, 16 concurrent); this is not a
  distributed or million-user capacity claim.
- SSH uses existing x/crypto known_hosts verification for every hosted stored,
  draft and test dial. Tests prove unknown/changed keys fail before password auth.
- Version 14 adds explicit platform-admin roles and transactional operator audit.
  `ncs-admin` defaults to dry-run; explicit legacy IDs only, no email-based linking,
  automatic claiming or ciphertext changes. Read-only users/audit HTTP routes
  recheck role on every request and expose no resource details or raw summaries.
- Opt-in hosted UI restores sessions, hides/revalidates inactive tabs, handles401,
  trusted-input activity, logout and token-free cross-tab messages. API/blob/AI/
  downloads use HTTPS same-origin cookies; frontend requests abort on unmount.
  A read-only Settings admin panel is capability-gated and pagination-bounded.
- Lead backend checks passed: race tests for api/auth/archive/ssh/servers/db and
  server/admin commands; full `go test ./...`; `go vet ./...`, using SQLite and
  explicit disposable PostgreSQL. Added admin HTTP checks also passed with race.
- Lead frontend: 56 files / 348 tests passed; TypeScript no-emit passed. Hosted
  production compilation passed after permitting existing Google font downloads.
  The scratch build symlinked dependencies, so standalone tracing emitted outside-
  root warnings: this is compilation evidence, not a tested distributable image.
- Lead independent authenticator: all16 tests passed, including real disposable
  PostgreSQL/fake SMTP OTP/OIDC and socket-level proxy-spoofing checks. Exact edge
  IP trust strips untrusted forwarding input; no real emails were sent.
- Real browser proof on isolated HTTPS origins passed: NCS POST login → actual
  authenticator → synthetic email OTP → verified Go callback → workspace →
  Settings logout. Re-login with the old authenticator cookie required fresh OTP.
  JavaScript saw no cookies, localStorage/sessionStorage were empty in this flow.
  At320px sign-in had no horizontal overflow; screenshot visually inspected.
- Isolated hosted Compose and image definitions added. `compose config --quiet`
  with dummy configuration and `nginx -t` in installed nginx1.30.5-alpine passed.
  Images, public TLS/SMTP and deployment/restore have not yet been certified.

Current follow-up: long HTTP stream cancellation on session expiry is under
review; account-scoped persisted preferences/core app visibility are still missing.
P4 platform policy/default quotas/support, P5 restore/image acceptance, P6 PWA,
P7 native packaging and P8 advanced execution remain incomplete. Do not call the
whole handoff or public multi-user rollout complete.

## Earlier verified checkpoint (historical)

The entries below are chronological; this checkpoint supersedes older pending
items. Hosted startup is still rejected. None of this work has been deployed,
committed, or applied to a production database.

- Authenticator-to-NCS protocol proof passed against actual BetterAuth, disposable
  PostgreSQL and captured SMTP: an old identity cookie required a new OTP; the Go
  adapter verified the resulting ID token/UserInfo, rejected code replay, and
  established a secure NCS session. This used an explicit test-only loopback
  transport mapping. HTTPS trust validation is separately covered by TLS fixture
  tests; public SMTP, proxy deployment and full browser navigation remain untested.
- Implemented OIDC verification and one-use, encrypted login transactions (v11),
  browser-bound login/callback handlers, secure cookies, same-origin mutation and
  WebSocket checks, session inspection/activity/logout, configurable idle timeout,
  and session rotation. These handlers compose successfully in tests but are not
  mounted in `cmd/server/main.go`.
- Implemented owner-scoped server/credential stores (v12) and AI defaults,
  profiles, widgets and server notes (v13). Existing encrypted records retain their
  IDs/content and remain unassigned. Scoped stores reject other owners and NULL
  legacy ownership. Legacy constructors remain for the current single-operator
  runtime; they are not suitable for a hosted request.
- Scoped services reauthorize SSH access before returning cached managers and
  before captured diagnostic runners dispatch. Session-bound terminals revalidate
  session and ownership before input and while silent; passive output never
  renews sessions. These checks activate only when the session middleware and
  scoped services are composed. The current runtime still uses legacy services.
- Lead ran race checks on auth, DB, AI, servers, SSH and terminal packages with
  SQLite and disposable PostgreSQL; full `go test ./...` and `go vet ./...` passed.
  `govulncheck` reported the existing WebSocket v1.5.3 issue
  [GO-2026-6278](https://pkg.go.dev/vuln/GO-2026-6278); pinned its documented fixed
  upstream revision and reran checks. Final scan: **No vulnerabilities found**.
- All three built-in workers resumed successfully, then two subsequent tasks
  again failed with a workspace-level credit error (no model-specific quota was
  identified). Lead completed their partial AI/store/migration and SSH changes,
  fixed downgrade fixtures, added missing tests and reviewed the results.
- A final independent review found login-cookie cancellation by invalid callbacks
  and an in-flight SSH dial revocation race. Invalid/foreign callbacks now preserve
  another valid login's cookie; bound provider denial consumes only its own login.
  SSH manager generations invalidate late dial results, with ownership checked
  again before command dispatch. Cookie-jar and real loopback SSH handshake-gate
  regressions passed along with the full Go suite and vet.
- Explicit local mode now initializes its stable local owner after successful
  migration, without SMTP or browser-session configuration. Authenticated local
  requests carry that user ID separately from the unchanged `desktop` execution
  principal. Legacy mode does not silently gain a user mapping.
- `api.NewOwnedAPI` composes session validation, exact owner matching, scoped
  server/AI stores, SSH, metrics, filesystem, archives and terminals. It remains
  unwired in main; no unbounded per-user runtime registry was introduced. Two-user
  HTTP tests passed on SQLite and PostgreSQL for CRUD, file/metrics/domain/terminal
  routes, archive controls, both transfer directions and credential protection;
  a local TCP sentinel confirmed zero foreign-resource SSH dials. Execution stays
  unavailable in this factory.
- File transfer now authorizes both targets in the shared filesystem method
  before opening either transport. Non-detached archive jobs validate their
  initiating login and ownership and cancel on invalidation. Runtime cleanup
  cancels archives and permanently closes its pool, including retained managers.
  This does not promise rollback of already-dispatched remote filesystem work.

Owner decisions: only explicitly detached and authorized jobs may continue after
idle logout; other interactive access closes. No self-service lost-email recovery
in the first release; verified manual recovery is deferred.

Still required: bounded per-user runtime routing and main/startup integration,
frontend login/activity/private-state clearing, remaining background-job policies
and end-to-end live transport isolation/load testing,
explicit admin bootstrap and legacy ownership assignment, and later platform
phases. Login admission/rate limits and scheduled expired-record retention cleanup
also need runtime wiring; the transaction store's Prune method alone is not a
scheduled cleanup service. Do not describe the whole P2/P3 or hosted system as complete. Per-terminal
polling currently costs O(active sockets) database reads; high-concurrency rollout
needs shared revocation notifications and load testing. Existing SSH connection
APIs do not cancel blocked connection attempts; general host-key verification is
also still a hosted-readiness gap.

## Scope

First bounded implementation: carry verified single-owner gateway/local identity in request context and consume it in approved diagnostic execution. This is a foundation change, not hosted accounts, OTP, resource isolation or a public release. Retain Next.js, Go, Tauri and existing SQLite/PostgreSQL storage.

Existing uncommitted Port Manager, security, deployment and documentation work belongs to the owner and must be preserved. No schema/data migration, deployment, commit or push is part of this patch. Owner confirmed a code backup; database/key backup and restore have not been verified.

## Worker assignments

- Backend: private context key, minimal identity accessor, gateway/local integration, execution consumer and spoofing regression tests. Isolated scratch copy; lead reviews every hunk.
- Frontend: bounded report on workspace persistence and current AI/UI boundaries. Previous broad audit ended with gateway timeout.
- Delivery: bounded report on runtime routing and storage/migration boundaries. Previous broad audit ended with gateway timeout.

## Acceptance

Verified gateway identity cannot be replaced by a caller-supplied operator header. Local identity is established only after token validation. Preserve existing desktop header-only execution restriction, explicit trusted-proxy opt-in, owner names and policy target checks. Preserve API and WebSocket routes and gateway behavior. No new dependency.

## Baseline evidence (lead-run, before this patch)

- Frontend: 51 test files, 326 tests passed; TypeScript no-emit check passed.
- Backend: Go 1.27.4 container, `go test ./...` and `go vet ./...` passed after supplying required archive tools (bzip2, xz, zip/unzip). Initial minimal-image run failed tar.bz2 because bzip2 was absent.
- Deployment helper: 3 Python tests passed.
- Live unauthenticated gateway: HTTP 401. PostgreSQL container reported healthy.
- These do not establish live provider, desktop packaging, PostgreSQL migration/restore, fresh OTP or multi-user isolation acceptance.

## Pending

NCS relying-party/session integration, resource isolation, recovery policy and remote-job idle policy remain dependencies for later phases. The independent authenticator and protocol-level fresh-OTP proof are implemented below; this does not complete NCS login or hosted acceptance. Owner clarified that a new email/SMTP OTP authenticator should be built outside NCS_Dev with independent storage and a loosely coupled integration, rather than connecting an existing identity service now.

## Audit review outcomes

Both short audit retries completed. Delivery's proposed blank-owner migration was rejected: legacy resources require explicit owner mapping, and identity/isolation design must precede enforcement. Execution audit deletion/cascade changes are not justified by this task. Its claim that a Next.js rewrite target is runtime-switchable is unverified; do not document that guarantee. Desktop defaults to SQLite but an explicit PostgreSQL override exists, so “cannot use compose DB” is too broad.

Frontend report inspected the Settings wrapper, not AISettings itself. Lead verified `apps/web/src/components/ai/AISettings.tsx` has provider-profile selection and profile APIs. Appearance and wallpaper hooks use browser localStorage; this is not account-scoped hosted persistence. No frontend code change is justified solely by the limited audit. General SSH host verification and hosted user/resource isolation remain separate known gaps.

## Completed foundation patch

All three retry/implementation runs exited 0 and were monitored through completion. Backend worker added private-context verified identity, gateway/local middleware wiring, and an execution accessor with tests. Lead reviewed all seven changed/new Go files, restored the existing 128-byte gateway principal limit, and added boundary and desktop query-token execution rejection tests. Existing trusted-proxy opt-in and policy target checks remain intact.

Lead ran `go test ./...` and `go vet ./...` in Go 1.27.4 with required archive tools: both passed. Reviewed source was applied using a patch; `diff -qr apps/server <tested-scratch>/apps/server` produced no differences, and `git diff --check` passed. No deployment, DB migration, commit or push. Runtime desktop/terminal/provider smoke testing was not performed for this patch.

A subsequent external-worker authenticator design invocation was rejected by automatic approval review because private handoff/source egress to the model destination was not sufficiently authorized. It was not retried or bypassed. Local authenticator design remains possible; further external delegation of that private context needs explicit approval.

## Independent authenticator and mode guard — 2026-12-02

Created independent `Authenticator/` alongside `NoCode Server/`, outside NCS_Dev. Later external workers received only generic standalone requirements and empty directories (no private NCS source/handoff); those runs were approved. Backend and QA supplied code; stalled external UI generation was stopped and a separate recovery agent implemented UI. Lead corrected configuration contract, raw-error logging, migration safety, identity-client classification, and added real protocol tests.

Authenticator: Node ESM, pinned Better Auth 1.7.29 + OAuth provider, PostgreSQL, Nodemailer. Email OTP login has hashed codes, expiry, attempt and resend limits, SMTP, session/logout, light/dark accessible page. Operator-only public OIDC client provisioning preserves exact redirects and PKCE. No direct NCS database access. Default consent flow implemented with signed details validation; public release not approved.

Lead tests: 11 passing (including real disposable PostgreSQL/fake SMTP integration), OTP concurrent reuse/replay/expiry, signout/origin, verified-email account, rate limit, OIDC fresh-login redirect, fresh OTP continuation, S256 code exchange, JWT signature/issuer/audience/nonce/auth_time, UserInfo subject binding, authorization-code replay, client provisioning idempotency/conflicts, signed consent details/approval and tampered-parameter rejection. Public client registration denied. Npm audit: zero known vulnerabilities at install. Browser: real send/invalid OTP flow, cooldown/focus, 320px light/dark, no overflow or browser storage; successful OIDC browser callback not yet certified.

NCS explicit mode guard implemented before storage startup; unset legacy mode remains unchanged. Explicit local requires existing local token and loopback policy; explicit hosted fails closed until NCS OIDC/session/ownership integration exists. Lead ran new 24-case mode tests within full `go test ./...` plus `go vet ./...`, all passed. No production deployment/migration or commit occurred.

## P2 persistence foundation — 2026-12-02

The migration worker left an additive version-10 migration and SQLite regressions.
Both subsequent built-in worker runs ended with "Your workspace is out of credits";
they are stopped, not being monitored as active or counted as finished. Lead
reviewed the migration, added a disposable PostgreSQL check, and implemented the
remaining bounded persistence store locally. No worker retry loop is running.

Implemented `internal/auth`: SHA-256-hashed random bearer sessions, explicit
absolute lifetime, 600-second idle expiry, reads without renewal, conditional
activity updates, session/user revocation, and disabled-user checks. Tokens are
not exposed by any HTTP endpoint. Identity mapping uses verified issuer/subject
only, handles concurrent first logins transactionally without orphaned users,
and provides an explicit stable local owner without claiming legacy resources.
All timestamps use Unix seconds; no new dependency.

Lead verification in Go 1.27.4: `go test -race ./internal/auth ./internal/db -count=1`,
`go test ./...`, and `go vet ./...` passed. The first two commands used an explicit
disposable PostgreSQL DSN as well as SQLite. Coverage includes fresh/idempotent
migration, preserved v9 data, constraints, SQLite transactional rollback,
PostgreSQL upgrade, token hashing, persistent lookup from a new store instance,
599/600-second boundary, absolute expiry despite activity, revocation races,
disabled users, local ID collisions, and concurrent identity resolution.

This completes the bounded persistence task, not P2 end-to-end. No runtime calls
the store yet. NCS OIDC callback verification, cookie/CSRF middleware, UI activity,
session-bound socket teardown, configurable idle policy, explicit admin bootstrap,
legacy ownership workflow, and P3 isolation remain unimplemented. Hosted mode
remains blocked. Production databases and running services were not changed.
