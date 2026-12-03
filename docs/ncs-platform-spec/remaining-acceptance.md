# Remaining acceptance ledger — 2026-12-03

This maps the handoff's AT-01–24 to bounded evidence, not release certification.
“Partial” means implemented portions have checks; the full scenario remains open.
Older `current-work.md` entries describe earlier checkpoints and are not the final
runtime inventory. No production deployment, production migration, or commit is
claimed here.

Latest lead-reported checkpoint: migration 18 adds the provider-verified contact
snapshot and audited support contact reads; platform-admin disable/enable/
revoke-sessions mutations, self/last-admin guards, acting-admin audit and the
read-only policy endpoint are implemented. Lead ran `go build ./...`,
`go vet ./...`, full `go test ./...` (SQLite + disposable PostgreSQL) and
targeted `-race` suites: all pass. Web: 62 files / 401 tests and
`tsc --noEmit` pass, including the support-contact and admin-action panels.
Full browser E2E on rebuilt v18 images is deferred. Prior SSH target-policy,
support-route, restore-drill and P6 image/browser evidence remains valid for the
code it was run against.

| Acceptance | Current evidence | Remaining acceptance |
| --- | --- | --- |
| AT-01 personal offline | Local mode remains independent of hosted OTP. | Packaged offline launch and honest remote-connectivity UX on supported OSes. |
| AT-02 local source | Mode checks and stable local-owner persistence have unit coverage; legacy execution owner preserved. | Fresh source-preset smoke test confirming DB path and actual listener exposure. |
| AT-03 hosted signup | Independent Authenticator OTP/OIDC bridge and transactional identity mapping tested; callback replay/concurrent identity checks. | Public SMTP delivery and deployed HTTPS signup end to end. |
| AT-04 invalid/replayed auth | OTP expiry/replay/attempt checks, one-use login transactions and callback failures tested. | Deployed safe error/retry UX across browsers. |
| AT-05 idle polling | Controllable-clock 599/600-second session boundary; passive reads do not renew; sockets revalidate. | Full deployed monitoring/browser idle scenario. |
| AT-06 fresh OTP | Actual isolated Authenticator/NCS bridge requires fresh OTP despite provider cookie. | Public provider/browser release flow. |
| AT-07 tabs | Activity/logout boundary and owner-scoped messages tested; stale-account responses cannot expire a new owner. | Extended multi-tab/browser timing checks under actual proxy. |
| AT-08 ID substitution | Owned stores/API, cached SSH authorization, dual-server filesystem checks and session-bound streams have regression coverage. Hosted create/update/connect now assert a loopback destination is denied by policy with zero sockets. | Complete deployed route/resource abuse matrix, including real disposable remote targets. |
| AT-09 core visibility | Owner-global hosted `hiddenApps` extends preference CAS; old v15 rows normalize without rewriting; local per-connection storage preserved. Frontend tests cover hide, account remount, Bob unchanged and restore. | Browser hide/logout/login/restore flow remains to be recorded. See [contract](core-app-visibility.md). |
| AT-10 widgets | Owner-scoped widget routing/storage and private runtime separation exist. | Full preview/install/reopen and cross-owner invoke/delete browser matrix. |
| AT-11 AI profiles | Encrypted owner-scoped profiles, selected revisions and stale-write checks implemented/tested. | Two real provider/model workflow and network-level secret inspection. |
| AT-12 default AI | Personal defaults remain separate. Encrypted platform config, eligibility, revision checks, lifetime request allotments, operator controls and user selector implemented; backend/race and web checks passed. | Real-provider operator/user acceptance and explicit financial/token cost limits remain. A lifetime request allotment is **not** a token or monetary spending cap: there is no token/monetary budget, no provider-usage reconciliation, and no billing/Auto/P8 work in this release. |
| AT-13 context changes | Target/profile context guards exist; hosted advanced execution remains unavailable. | Full disconnect/context/consent UI acceptance; do not infer execution support. |
| AT-14 model listing | Manual model path and safe provider errors implemented. | Provider failure/unsupported-model browser matrix and upstream error inspection. |
| AT-15 administration | Admin role boundary and operator controls implemented. Migration 17 adds explicit support grants/revokes and audited exact-account status reads; migration 18 adds the provider-verified contact snapshot (issuer+subject identity unchanged; email never links accounts) and audited `support.contact-read` contact-only reads. Router-level test covers ordinary-user denial, platform-admin-without-support denial, exact-ID status/contact 200, HEAD, OPTIONS 405, non-exact 404 (incl. bare `/api/support`, `.`, `..`), revoke freshness and zero owner-runtime allocation. Platform-admin POST-only `disable`/`enable`/`revoke-sessions` recheck the role per request, are origin-checked, revoke sessions in the disable transaction, refuse self-disable and last-admin disable, and audit the acting administrator ID; dry-run `GET /api/admin/policy` reports effective session idle/absolute and redacted log destination/retention. Live browser on the v17 server displayed status/audit and denied after revoke. Full browser E2E of contact read and admin mutations on rebuilt v18 images is deferred. | Remaining user/session/platform policy UI controls beyond the read-only policy snapshot and deployment-wide log/retention verification remain incomplete. Legacy pre-v18 accounts show no contact until their next verified login (no backfill by design). |
| AT-16 persistence | SQLite/Postgres preferences tests. **v17 drill passed**: fresh empty PostgreSQL database migrated to schema 17; synthetic fixture seeded (hosted identity, owned server + encrypted credential, personal AI config, v15 preferences with `hiddenApps`, v16 platform AI key + grant with consumed usage, platform-admin role, support role + audit, live session); `pg_dump -Fc` → `pg_restore` into a separate empty database; verification confirmed identity not duplicated, ownership, credential decrypt, personal AI revision, preferences+hiddenApps intact, platform key decrypt, grant limit/used counters, both roles, audit rows and live session binding, plus idempotent re-migration. Migration 18 also has fresh/idempotent/injected-failure-rollback tests. | Installer upgrade from a deployed older release (incl. v17→v18), intentional migration-failure recovery, operator key-retention and scheduled-backup drills. |
| AT-17 provider outage | Session policy independent of new provider exchanges; login failures have safe handling. | Deployed outage drill and documented operator recovery. |
| AT-18 provider suspension | NCS disabled-user/session revocation implemented and tested (disable revokes sessions in the same transaction; disabled identities cannot remap or issue sessions); local absolute lifetime bounds sessions. **Exact gap (not silently complete):** NCS validates a session only against its own `sessions` row plus the local `users.disabled_at` flag; it never re-contacts the identity provider after login (no refresh-token use, no userinfo/introspection poll, no back-channel logout). A user suspended/revoked at the provider therefore keeps NCS access until the local bound expires: idle logout after `NCS_SESSION_IDLE_SECONDS` (default 600 s, sliding, never extended by reads), or the fixed `NCS_SESSION_ABSOLUTE_SECONDS` cap from login (config requires it; the fixture uses 3600 s). Worst case with activity is the absolute cap; without activity it is the idle window. Documented bound = `min(absolute, last activity + idle)`, with absolute ≤ configured value. Against AT-18's "ends access within documented limit" the contract is met only by this *local* bound, not by provider propagation. | Provider suspension propagation/revalidation integration. Closing it would need a signed back-channel logout or periodic introspection — a deliberate identity-platform change out of this release's scope, and it must not be added silently. No such polling exists today. |
| AT-19 PWA isolation | Hosted-only manifest/icons, network-only worker, public offline fallback, private-subtree teardown and synchronous pagehide concealment implemented. Production web image built; browser fresh OTP succeeded, exact worker registered, CacheStorage keys empty. **Desktop-Chromium audit passed on the v18 stack:** stopping the origin showed the worker's 503 "Connection required" page with no cached workspace, and restarting it reloaded the same signed-in cookie without re-login; logout returned 204 and killed the cookie server-side (old token 401, tab fell to sign-in); switching cookie from one account to another showed no cross-account state and the old token stayed 401; back/forward navigation hit BFCache (`pageshow.persisted=true`) and revalidated, and revoking the session while the page sat in BFCache made the resume render the sign-in page with no private content. | Installed-PWA on real mobile hardware (add-to-home, standalone launch, OS-level process kill) still deferred as device-specific. An unrelated existing root worker is deliberately not replaced; registration can be unavailable and must not be reported as a successful install. |
| AT-20 responsive themes | Targeted narrow Authenticator light/dark and NCS theme/browser checks. Shared window manager refits ordinary windows on viewport changes and preserves maximize restore bounds; regression tests added. **Narrow fix verified in-browser on the v18 stack:** below 768 px windows now open maximized (no floating desktop frame), the Servers finder is a single full-width pane with a list→detail back button (no clipped split pane), the decorative brand watermark no longer collides with the dock, and there is no horizontal overflow at 360/390/402 px while the 1280 px desktop split view is unchanged; unit regressions cover the maximize-on-narrow and pane-switch behavior. | Remaining: all three NCS themes at narrow widths, focus/contrast/scrolling acceptance, and the supported device/window matrix. |
| AT-21 logs | Generic auth/provider failures; tokens not returned in JSON; backend secret storage; admin/support audit rows contain only actor/action/target IDs. `GET /api/admin/policy` exposes log destination (`container`/`file`) and `NOCODE_LOG_MAX_MB`/`NOCODE_LOG_BACKUPS` without paths. Focused policy/rotation tests assert the reported policy equals enforced behavior (container vs file destination, and archive count/size match configured retention); see AT-21 logging note in `current-work.md`. | Deployment-wide logs/events/credential URL inspection and retention verification against a running hosted stack. |
| AT-22 recovery | Transactional migration tests; historical disposable v14 PostgreSQL dump/restore with decryption verified; subsequent preference/platform/support migration checks passed. **New v17 backup/restore drill passed** with preferences, platform grants and support role/audit included (see AT-16). | Intentional migration-failure recovery, deployed backup schedule and operator key-retention operational drill. |
| AT-23 idle jobs | Session-bound terminal/stream/job guards and teardown regressions; only explicitly authorized detached work may continue. | Real disposable remote-job expiry/logout drill across each supported operation. |
| AT-24 image-only host | Server/web verification images built; both compose files render with required allow/deny/ports and approved-host values; nginx template passes syntax check. | Authenticator image result, published immutable images, fresh host without source, TLS/SMTP and complete auth/ownership smoke test. |

Primary evidence locations: `apps/server/internal/auth/*_test.go`,
`internal/api/owned_test.go`, owned server/AI tests, terminal/filesystem lifecycle
tests, DB migration tests, and web hosted-auth/preferences tests. Deployment
instructions are in [hosted-deployment.md](hosted-deployment.md). Ancillary
preferences remain browser account-scoped rather than server-persisted; hosted
custom wallpaper is disabled. Public TLS/SMTP, load testing, native packaging and
installed PWA acceptance remain release blockers; current bounded caches and
single-instance rate limits are not a scale certification.

## Phase boundaries and next work

- **P4:** Support is implemented at the backend: migration 17 permits explicit
  `support` grants alongside `platform_admin`; role-checked exact-ID status reads
  are audited. Migration 18 adds the provider-verified contact snapshot and an
  audited exact-ID contact read (email/name/verified/updated only). Identity is
  still issuer+subject; email never links accounts. Platform AI
  eligibility/request allotments are a bounded implemented slice, not complete
  cost policy: there is no token or monetary budget and no provider-usage
  reconciliation. Support must not inherit access to SSH credentials, provider
  keys, files, chat or sockets.
- **P5:** Runtime and image definitions exist, including hosted startup and
  source/image deployment instructions. Immutable publishing, a fresh image-only
  host, real TLS/SMTP, full current-schema restore and key-retention drills remain
  acceptance work. Do not treat stale `current-work.md` statements that hosted
  routing is absent as the current implementation inventory.
- **P6:** The PWA intentionally has no offline workspace cache. Static public
  assets retain normal HTTP caching; loss of connectivity does not manufacture a
  signed-out server state. Device install/resume/theme acceptance remains open.
- **P7:** Tauri configuration and macOS/Windows/Linux packaging helpers already
  exist. Signing/notarization, supported-host first launch, offline personal mode,
  update/keychain behavior and preserved-data upgrade acceptance remain; a second
  packaging framework is not needed.
- **P8:** Unrestricted Auto, richer execution/apps and billing are outside the
  initial hosted release. Existing restricted diagnostics are not full Auto.
  Keep the separate future threat-model/policy gate; do not label P8 as a missing
  initial-release feature or enable it to satisfy a completion checklist.

The bounded support slice is implemented in migration 17
(`internal/auth/support.go`, explicit `ncs-admin` grant/revoke) with a
router-level end-to-end test (`internal/api/support_route_test.go`). Migration 18
adds verified-contact capture at the identity boundary (`VerifiedIdentity`,
provider `email_verified` enforced) and the audited contact read; platform-admin
account mutations and the read-only policy snapshot are implemented alongside.
Contact data is contact-only: it never links identities by email or grants
support access to owned resources. Next acceptance for this area is a browser E2E
on rebuilt v18 images (contact display, admin disable/enable/revoke driven from the
Settings UI) and a v17→v18 restore/upgrade drill.
