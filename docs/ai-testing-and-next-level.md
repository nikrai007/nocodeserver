# NCS AI verification and next-level architecture

Date: 2026-12-01. Scope: current AI integration verification followed by personal/hosted account-isolation evaluation. No OTP or multi-user migration has been implemented in this pass. No commits or external repository updates.

## Release verdict

**Not ready to claim fully working end-to-end.** Source/frontend verification passes; deployed AI remains blocked by backend authentication/activation configuration. Full Auto does not exist. The current feature called diagnostics proposes fixed read-only actions and requires approval; it is not Auto.

## Evidence and changes

- Frontend suite: 51 files, 326 tests passing (includes Assist retries, context consent, target disconnects, saved settings, new profile switching and model discovery regressions, existing browser/widget/theme tests).
- TypeScript: passes. Production Next build: passes.
- ESLint: no errors; existing warnings in AboutApp, FilesSidebar and Dock. Targeted AI lint passes after correcting a new unused test argument.
- Actual localhost:3100 UI: NCS AI opens chat, AI settings opens Settings. Provider profile selector, Fetch models and Chat model selector are deployed and visible. Reload settings still returns the activation error; form and composer disabled. No real provider request can be completed through this UI in this state.
- Live window at narrow side-panel width is clipped horizontally. This is a remaining responsive desktop/window-layout issue; theme and responsiveness across all layouts have NOT been fully UI-certified.
- Source fixes: malformed chat-context JSON tag repaired; invalid chat profile IDs rejected; switching model aborts the prior load and ignores older load responses; stale model choices cleared when credentials change; retry mock separates profile discovery from chat requests.
- AI availability now defaults on (explicit NOCODE_AI_ENABLED=0 remains an administrator override). Authentication is still required. Missing secure access and explicit administrator disablement now produce different backend messages. Existing .env files with 0 are not changed automatically.
- Multiple provider/model profiles use encrypted credentials in ai_profiles in the existing database (schema version 9). Legacy default configuration remains supported. A chat binds profile ID + revision; switching does not mutate another chat's saved default. Current UX requires New chat before switching model after messages.
- Fetch models accepts API base URLs and full chat-completion URLs; credentials travel in a POST body to NCS, then Authorization header to provider. Provider listing uses HTTPS, approved-host restrictions, public DNS validation and no redirects. Manual ID remains a fallback.
- Diagnostics and App Studio still use legacy default provider; they do not yet have independent profile selection. This is an explicit integration gap.
- Added Go regression tests for gateway rejection/verified principal and chat profile/context parsing; **not executed** because Go is unavailable.

## Concrete blockers

1. Docker API socket access denied in this session; cannot inspect/recreate the live backend or apply deployment changes.
2. Go toolchain absent; cannot compile, gofmt or run backend tests. Frontend success does not validate Go.
3. Earlier direct Kira models request failed at transport level (URLError), not a provider authentication verdict. No claim that supplied credentials/model work or fail.
4. No target-server execution smoke test performed. No destructive test commands executed.

## Deployment path to validate (single-owner only)

`deploy/docker/docker-compose.ai-secure.yml` is a standalone alternative, not an override to merge with the usual Compose file. It preserves the existing Compose project/database volume. Only its authenticated Go entry point is published on loopback port 3100; the web container stays internal. A real Basic-auth challenge protects this single-owner development path. It is **not** the requested future OTP login or a multi-user solution. Do not publish this configuration as a hosted multi-user platform.

Required deployment environment: existing database/encryption settings, NOCODE_AI_ENABLED=1, approved provider hostname(s), NOCODE_WEB_AUTH_USER and NOCODE_WEB_AUTH_PASSWORD (at least 16 characters; separate from AI provider key). Keep these outside source. Existing explicit allowlists override defaults, so include kiraai.vn for the requested test. Do not set TRUSTED_PROXY=1 merely to bypass authentication. Do not run volume deletion or rotate the existing database encryption key.

Before deploying: run `go test ./...` and `go vet ./...` in apps/server using the project's Go version, review/fix any failures, then validate the selected Compose configuration without printing resolved secrets. Recreate web and server together using the standalone file and the existing environment file. Do not expose a second unauthenticated API port.

## Remaining release test sequence

1. Authenticate; AI settings should be editable without manual feature activation. Verify unauthenticated API/WebSocket requests are rejected.
2. Save designated Kira profile, Fetch models, select intended model; Test saved connection. Verify persisted key never returned by GET or browser storage.
3. Assist: real response, stream, cancel, retry, error, refresh; do not send server contents for generic smoke tests.
4. Add a second profile; switch via New chat; verify profile/revision separation, delete selected profile/recover to default, reload and persistence, stale revisions/conflicting saves.
5. Server context: choose server, save/reload notes, explicit sharing, disconnect blocking. Verify no cross-target context reuse.
6. Approved diagnostics: disposable target + explicit policy; approve/deny/cancel/expiry/restart recovery and audit. Full Auto needs its own implementation and test suite first.
7. App Studio: default-provider draft, schema preview, explicit installation, reopen widget, rejected invalid output. Browser: supported embeds, blocked embed fallback, URL validation.
8. UI: light/dark and all registered themes; desktop/narrow windows, keyboard navigation, focus, long errors, dropdowns and scrolling. Current narrow-window clipping must be resolved before responsive acceptance.
9. Restart containers and verify DB migration, profiles, widgets, notes and audit preservation. Check actual filesystem and Docker log retention; no secrets in captured events.

## Logging: confirmed implementation versus planned controls

Operational logs already use one shared Go logger. NOCODE_LOG_PATH unset means stderr/container logging; it does not imply immediate deletion. Docker controls retention for that sink. If set, a rotating file is used; NOCODE_LOG_MAX_MB defaults 10 and NOCODE_LOG_BACKUPS defaults 3. A persistent container volume is necessary for file survival across recreation; an arbitrary container path is not automatically a host folder.

Execution plans/events are in the same database. Chat messages currently remain in component memory and clear when the window closes; they are not durable chat history. Provider-side retention is outside NCS control.

A log-path UI is NOT implemented. Future admin/personal-owner Settings > Logs should expose sink, approved directory, retention, current effective path and restart requirement if relevant. Hosted ordinary users should only access their own redacted activity, never arbitrary host filesystem paths. Distinguish operational log rotation from database audit retention and chat-history retention.

## Next phase: required architecture changes

| Priority | Area | Required change / acceptance criterion |
|---|---|---|
| P0 | Identity integration boundary | Integrate the externally built OTP identity service through verified issuer/signature/audience/expiry or a private trusted gateway. Use stable subject/user ID; never trust a client-supplied user ID or an arbitrary header. No parallel password login for the future hosted product. |
| P0 | Account model | Add users, sessions, roles and ownership columns in the SAME database. Distinguish session lifetime from persistent account settings. Desktop creates a local owner identity through the same application interfaces. |
| P0 | Legacy data migration | Assign existing server/config/profile/note/widget records to an explicitly established installation owner. Never let the first arbitrary public visitor claim existing data. Backup and migration rollback plan required. |
| P0 | Resource authorization | Scope every server, file, terminal, metrics, download, archive, notes, profile, widget and job operation by authenticated owner. Apply checks to list AND get/update/delete/stream paths. Encryption alone is not authorization. |
| P0 | SSH / live-session isolation | Partition connection pools, terminal sessions, subscriptions, caches and background jobs by owner + target. Revalidate ownership on reconnect and execution. Logout/revocation terminates access as policy requires. |
| P0 | AI user/platform separation | Personal provider credentials per user; separate platform-owned default provider policy and budgets. Give users explicit personal/default choices. Extend profile selection to diagnostics and Studio. Never expose the shared platform provider key. |
| P0 | Admin authorization | Server-side roles for default provider, SMTP, policy, logs and quotas. A different URL is navigation, not authorization. Avoid giving admins implicit access to private user credentials/history. |
| P0 | Security acceptance | Two-user negative tests: change IDs in REST/WebSocket/file URLs/job approvals; neither user can see or operate another's resources. Session expiry/revocation, CSRF/origin rules, SSRF and secret-redaction tests. |
| P1 | Logs and history | Implement admin logging panel plus separate user history preference. Owner-scoped audit records, export/delete/retention policies, redaction and quotas. |
| P1 | Isolation of preferences | Theme, wallpaper, favorites/groups, server context, widget catalog and selected models account-scoped; no shared browser storage leaking between logins. |
| P1 | Hosted resource limits | Per-user provider concurrency, token/cost budget, connection/session count, upload/storage limits, background work limits and cancellation. Existing global AI semaphore is not a user quota. |
| P1 | Desktop distribution | Reuse services with a local identity adapter; secure key storage, loopback token, signed/notarized Mac distribution, Windows signing/update lifecycle, SQLite migrations and packaging tests. DMG/EXE compatibility must be tested independently. |
| Separate | Full Auto | Define allowed tool set, target/folder scope, execution grants, risky-operation confirmation, cancellation/timeouts, durable job state/audit, and recovery before enabling Auto. Fixed read-only diagnostics are not an implementation substitute. |

Recommended implementation order: identity contract and migration → resource/connection ownership → per-user AI + admin defaults → settings/logs/history + quotas → two-user security tests → desktop packaging validation. Do not launch hosted multi-user access before the P0 acceptance checks pass.

## Redeploy recheck, 2026-12-01

Actual UI now shows the new missing-authentication message, confirming the backend changes are deployed. This is not a missing image rebuild: no authenticated entry point is configured. Provider save, Fetch models and Send remain disabled. Docker socket remains permission-denied and Go unavailable. No live provider chat verdict is possible.

Design review used the UI/UX guidance for responsive overflow, readable labels, semantic tokens and interaction states. Narrow maximized Settings wastes width on its fixed sidebar; chat empty-state content is compressed/clipped. Correct these with container-responsive Settings navigation, nonshrinking conversation contents, bounded controls and consistent spacing. Keep existing NCS theme tokens and desktop identity. These new fixes require redeployment before live visual acceptance.

Theme-navigation smoke checks on the deployed UI: NCS OS light/dark rendered; Aura and Material Web rendered AI chat and AI settings with the shared controls. Switching themes remounted Settings to its original AI section (observed). Restored NCS OS dark and reset the temporary viewport override afterward. These are rendering/navigation checks, not provider or accessibility certification. The 1440×900 DOM viewport was confirmed; native screenshot framing did not expand to that full viewport, so it is not desktop-wide screenshot evidence.

Implemented responsive fixes: Settings uses a named inline-size container and switches its sidebar to a compact top navigation below 560px app width; chat message/empty-state items do not shrink, conversation has a usable minimum height; form/select widths and text wrapping are bounded; minimum button height and reduced-motion handling added. All colors continue using existing semantic NCS tokens. Source changes are not yet visually verified in the deployed container.

Also stopped auto-scrolling a brand-new empty conversation to the bottom: the effect now runs only when messages exist, so the welcome heading stays reachable at the top.

## Authenticated startup helper

The ordinary Compose topology does not configure the authenticated gateway; rebuilding it cannot resolve the secure-access prerequisite. `deploy/docker/start-ai.py` makes the existing standalone gateway deployment explicit, prompts locally for NCS login credentials, validates Compose, and recreates web/server without deleting volumes. It requires the existing deployment environment file to preserve database/encryption settings. Credentials are passed through the subprocess environment, never CLI arguments or a generated source file. Re-running the helper requires login input again; ordinary container restarts retain their configured environment. This remains a single-owner deployment, not OTP/multi-user authentication.

Helper validation: 3 Python tests pass using mocked Docker calls (not a live deployment). Covers unchanged existing environment file, no credentials in command arguments, rejection of invalid login, and no deployment after Compose validation failure. It builds before stopping the old web container, then frees its published port so the gateway can bind the same port. There is a short web interruption during the transition; a failed transition may require retrying deployment. Docker access is still denied, so no actual deployment or live AI success is claimed.
