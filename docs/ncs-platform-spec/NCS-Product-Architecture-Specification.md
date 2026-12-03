# NCS — Product Requirements & Architecture Specification

Version 1.0 • 1 December 2026 • Planning and implementation handoff

**Purpose:** give a product owner, architect, developer or smaller coding model one consistent description of the NCS vision, decisions, flows, boundaries, phased work and proof required before release.

**Document status:** confirmed requirements plus explicitly labeled engineering recommendations. This is not a statement that the proposed platform already exists. Do not start all phases automatically. Repair the current product first, then implement one approved phase at a time.

## 01. Executive brief and confirmed decisions

Required companion: NCS-Core-Architecture-and-Agent-Guardrails.md supplies verified internal transport diagrams, the external authenticator project boundary, contributor roles and non-regression rules. Read both files before implementation. No Git commit is permitted until relevant tests pass and the owner explicitly approves; editing/testing permission is not commit permission. The owner is handling a manual backup, whose completion and restore integrity must not be assumed.

NCS lets people manage their servers through a desktop-like interface, with files, terminal, monitoring, applications and AI assistance in one place. The same product must serve personal desktop installations and a hosted multi-user service. A mobile PWA is a client of the hosted service, not a local server runtime.

| Decision | Required outcome |
| --- | --- |
| Personal DMG/EXE | Opens a local owner workspace without mandatory cloud sign-in or SMTP. User adds their own servers and AI provider. No bundled platform AI key. |
| Local source installation | Developer selects a personal/local configuration and runs the same application services. Local code checkout is not a different product. |
| Hosted from source | External sign-up/sign-in, verified email OTP, persistent user workspaces and server-side authorization. |
| Hosted from Docker images | Exactly the same hosted behavior. Runtime variables/secrets replace source-dependent configuration. |
| Mobile PWA | Connects to the owner's hosted NCS, uses its authentication, and shows the signed-in user's workspace. |
| Authenticator | Independent application and independently owned database. Initially email OTP + SMTP only. Future login methods stay outside NCS core. |
| Idle policy | Default 10 minutes, administrator-configurable. After expiry, require a newly completed OTP challenge; silent SSO must not restore access. |
| Applications | Core apps are part of NCS; users may hide/disable them for themselves. User-created apps/widgets belong only to that user's workspace. |
| Persistence | User preferences, providers, servers and installed widgets survive logout and normal upgrades. Sessions are temporary; accounts are not. |
| Architecture | One consolidated NCS repository and one NCS application database per installation. Authenticator storage is a separate service boundary, not a second NCS feature database. |

**Plain-language distinction:** an installation is a running copy of NCS; an account identifies a person; a workspace holds that person's resources; a session is one temporary authenticated visit.

## 02. Current code: what is verified, and what is not

Source inspection confirms the desktop launcher explicitly selects SQLite and places `nocodeserver.db` in the app-data directory. A developer override can select PostgreSQL. The Go backend otherwise defaults to PostgreSQL; source-code execution on a laptop does not automatically imply SQLite. The existing Docker Compose provides PostgreSQL. This confirms configuration intent, not the health of every installed binary.

| Evidence path relative to repository | Verified observation |
| --- | --- |
| apps/desktop/src-tauri/src/backend.rs | apply_storage_env selects SQLite and an app-data path by default; removes inherited PostgreSQL values in that mode. |
| apps/server/internal/db/db.go | Supports SQLite and PostgreSQL; unspecified storage mode defaults to PostgreSQL. |
| deploy/docker/docker-compose.yml | Web + Go backend + PostgreSQL topology, persistent database volume and selected runtime environment mappings. |
| apps/web/Dockerfile and next.config.ts | Next.js standalone web output; desktop static export path; internal rewrite target also participates in the web build configuration. |
| apps/server/internal/ai/ | Existing provider profiles, model discovery, Assist, notes, widgets and approved diagnostics code. This is not a hosted user-isolation guarantee. |
| docs/ai-testing-and-next-level.md | Previous verification ledger, known authentication blocker and unverified backend/live-provider checks. Recheck runtime before relying on old status. |

The prior frontend suite passed 326 tests; that historical result is not proof of OTP, tenant isolation, native packaging or real provider execution. Full Auto remains distinct from fixed approved read-only diagnostics. The temporary Basic-auth gateway/helper is a single-owner bridge, not the future authenticator.

**Do not confuse localhost with SQLite:** local Docker is still the Docker/PostgreSQL deployment; packaged personal desktop is SQLite by default.

## 03. Product boundaries and non-goals

In scope: stable account ownership, external login integration, personal-mode identity, runtime configuration, user-owned server/AI resources, core versus user app catalog, persistence, session expiry, admin controls, PWA access, packaging strategy and upgrade safety.

Not in the initial hosted release: organizations, shared team workspaces, billing, marketplace publishing, arbitrary generated JavaScript, unrestricted Auto, biometric login implementation, WhatsApp/SMS login implementation or replacing the existing NCS desktop identity. Preserve a path for these without building them prematurely.

No AI model is installed on target servers. Target operations use NCS's existing server-connectivity layer. Preserve the existing behavior of file/terminal services; verify their transport in source instead of assuming every GUI action is a shell command.

The user owns their own infrastructure in personal mode, but NCS still protects local backend access and stored credentials. No cloud login does not mean an unauthenticated API should be exposed to the LAN or internet.

## 04. Architecture and responsibility map

```mermaid
flowchart TD
  UI["Web and hosted PWA"] --> NCS["NCS backend: identity adapter and authorization"]
  UI --> AUTH["External authenticator: email OTP"]
  AUTH --> ADB["Authenticator database"]
  AUTH --> MAIL["SMTP delivery"]
  AUTH --> NCS
  NCS --> DB["One NCS application database"]
  NCS --> SSH["Owned server connections"]
  NCS --> AI["Approved external AI providers"]
```

| Component | Owns | Must not own |
| --- | --- | --- |
| NCS frontend | Desktop UI, settings forms, reviewed context, target/model selection | Provider keys in browser persistence; authorization decisions based only on hidden buttons |
| NCS identity adapter | Validating external identity and mapping to internal user; local owner identity | Sending OTP mail or reproducing the authenticator's login-method implementations |
| NCS backend | Ownership checks, server actions, provider calls, sessions, user settings, jobs, audit | Direct joins into authenticator database; trusting userId in a URL/body |
| Authenticator | Enrollment, email verification, OTP challenges, authentication sessions, identity lifecycle | NCS SSH passwords, AI keys, file contents or application-resource permissions |
| NCS database | Users, identity mapping, sessions, resources, settings, widgets, audit | OTP challenge secrets or copied identity-service credentials |
| Authenticator database | Identity-owned accounts, challenges and identity audit | NCS application tables |

Keep NCS frontend and API on the same public origin when possible. Terminate HTTPS at the deployment edge. Do not publish a second unprotected backend port. The identity service may be on another origin; its redirect/callback contract is explicit.

## 05. Flow A — personal DMG/EXE installation

```mermaid
flowchart TD
  A["Install and open NCS"] --> B["Initialize app data and local owner"]
  B --> C["Start protected local Go backend"]
  C --> D["Open desktop; SQLite available"]
  D --> E["Add own server and optional AI provider"]
  E --> F["Manage server; persist personal settings"]
  F --> G["Restart or upgrade: same local data"]
```

Sequence: installer launches the shell; migrations prepare the SQLite database; an internal local-owner principal is created idempotently; the shell authenticates its requests to the loopback backend; the desktop opens without hosted OTP. The user can connect a server without AI. AI opens chat and offers Settings when no provider exists.

Store the local credential-encryption key using the established platform mechanism, with an OS credential-store integration evaluated for release. Do not ship a shared encryption key in the installer. Database location and backup behavior must be documented. A new binary must reuse the existing data directory.

The desktop wrapper should reuse the current Tauri shell and Go backend before considering a replacement [S08]. Mac DMG and Windows installer output require platform build/signing/testing. Optional local app lock is a later decision, not a mandatory SMTP dependency.

## 06. Flow B — personal source-code installation

```mermaid
flowchart TD
  A["Download source"] --> B["Choose local-personal mode"]
  B --> C["Configure SQLite path and local protection"]
  C --> D["Run backend and UI"]
  D --> E["Local-owner desktop"]
  E --> F["Persist own servers, models and apps"]
```

Provide a documented local preset rather than asking developers to infer dozens of flags. Local-personal mode binds to loopback and supplies a protected UI/backend relationship. If the operator exposes it remotely or wants multiple users, they must use hosted mode. Do not infer security mode from the hostname, Docker presence or database engine.

Current backend defaults are PostgreSQL; the future local-source preset must explicitly select SQLite if that is the chosen experience. Developers may explicitly test PostgreSQL locally. Database selection and authentication selection are separate concerns.

## 07. Flow C — owner-hosted deployment from source

```mermaid
flowchart TD
  A["Owner checks out tagged source"] --> B["Supply runtime config and persistent storage"]
  B --> C["Connect external authenticator and SMTP"]
  C --> D["Build, migrate and start HTTPS service"]
  D --> E["Visitor signs up or signs in"]
  E --> F["Fresh OTP and verified NCS session"]
  F --> G["Only that user's workspace"]
```

Operator sequence: choose a tested release; provision the NCS PostgreSQL database; configure authenticator registration, issuer, callback and SMTP; supply NCS runtime values/secrets; validate configuration; back up existing state; apply migrations; start the frontend/backend behind HTTPS; run login and two-user isolation checks before public access.

Hosted mode without valid authentication settings must fail clearly at startup/readiness. It must not silently fall back to personal mode. Publish actionable administrator diagnostics without printing secrets to ordinary visitors.

## 08. Flow D — owner-hosted deployment from images

```mermaid
flowchart TD
  A["Pull pinned NCS images"] --> B["Set runtime variables and secret mounts"]
  B --> C["Attach existing database volume"]
  C --> D["Validate, migrate and start"]
  D --> E["Same hosted OTP flow"]
  E --> F["Same isolated user workspace"]
```

An image is the software package; an environment file or hosting panel supplies installation-specific settings at container creation. Do not bake SMTP passwords, provider keys or administrator passwords into image layers. Docker supports runtime environment and file-based secrets; secret-file support must also exist in NCS before documenting a `_FILE` variable as usable [S09, S10].

Source and image deployments must use the same hosted contracts. Publish tagged frontend/backend images, a versioned Compose template, a redacted environment example and an upgrade guide. The current Compose includes build directives and locally named images; a fully documented registry-only distribution is work to be delivered, not an existing promise.

Changing a runtime value normally means recreating affected containers, not rebuilding the image. A normal restart retains existing container configuration. Preserve volumes, encryption keys and the external identity mapping. Never solve an upgrade by deleting production volumes.

The frontend must not require secret values or provider URLs embedded in public bundles. Keep browser API calls same-origin; supply backend-side configuration at runtime. Audit Next.js build-time rewrite behavior before promising that every frontend variable is runtime-switchable.

## 09. Flow E — mobile PWA

```mermaid
flowchart TD
  A["Install hosted NCS PWA"] --> B["Open hosted service"]
  B --> C["Sign up or sign in with email OTP"]
  C --> D["Load owned workspace"]
  D --> E["NCS backend connects to user's server"]
  D --> F["Idle expiry: fresh OTP required"]
```

Confirmed scope: the PWA uses the owner's hosted service. It does not install Go, PostgreSQL or SQLite on the phone. Service-worker caching can improve shell loading; remote server actions still need connectivity [S11]. Do not cache authenticated API responses, terminal output, provider credentials or private files by default. Clear account-specific UI state on logout and account change.

Mobile acceptance covers responsive forms, keyboard/terminal usability, safe-area spacing, background/resume behavior and reconnect after expiry. Background polling and push events must not silently extend the user's session. A native APK is a separate future packaging decision.

## 10. Sign-up, sign-in and account creation

Sign-up and sign-in are separate visible actions in the authenticator. Keep the initial form short: display name and verified email are the recommended required fields; phone with country code is optional unless the owner explicitly requires it. A contact field must not be treated as verified unless its verification actually occurred. No postal address, identity document or demographic data is required for this product flow.

```mermaid
flowchart TD
  A["Visitor"] --> B{"New account?"}
  B -->|Yes| C["Name and email; optional phone"]
  B -->|No| D["Enter registered email"]
  C --> E["Send and verify email OTP"]
  D --> E
  E --> F["Authenticator returns verified identity"]
  F --> G["NCS finds or creates internal user once"]
  G --> H["Create session and open owned desktop"]
```

After successful enrollment, the authenticator stores the identity account. After a valid callback, NCS transactionally finds or creates its application user and default workspace. A unique identity mapping makes retries idempotent. An unverified registration must not obtain access to an NCS workspace.

For a duplicate sign-up, guide the person to sign-in without creating another workspace. Rate-limit OTP send/verify and avoid unnecessarily exposing whether arbitrary emails are registered. Failed/expired/replayed OTP must not create an authenticated session.

Email is both the initial login channel and a support contact. There is no NCS password to forget in this first release. Lost-email access needs a separate recovery policy; collecting an unverified phone must not become an account-takeover shortcut. Support access to contact details is role-scoped and audited; contacting users is not automatic consent for marketing.

## 11. Stitching the external authenticator to NCS

Recommendation: OpenID Connect Authorization Code flow with PKCE, using a maintained Go OIDC client and OAuth2 library [S01, S06, S07]. NCS is a relying application, not an OTP server. Register exact callback URLs and an NCS client with the authenticator. Keep any confidential client secret on the backend.

NCS starts a login transaction and records state/nonce/PKCE data. The authenticator performs the required email challenge and returns a short-lived code. NCS exchanges and validates the result, checks the expected issuer/audience/signature/expiry and the transaction binding, then maps `(issuer, subject)` to its stable internal user ID. It creates an opaque NCS session cookie; browser JavaScript does not persist identity tokens.

The user cannot supply their own ownerId to select another account. Never accept a redirect carrying only `authenticated=yes`. Email can change, so it is a contact attribute, not the permanent resource-owner key. Changing identity providers requires an explicit, verified account-mapping migration; do not merge accounts just because emails match.

Recommended NCS interface: resolve an authenticated request to a small Principal containing internal user ID, session ID and verified roles. Local mode resolves to a local owner through its protected local channel. All application services receive this same principal contract regardless of authentication mode.

Required external contract: issuer/discovery and key rotation; exact callbacks; verified email and stable subject; fresh challenge evidence; supported authentication-time claims; logout/revocation integration; account suspension behavior; scoped administrator role mapping. Feature-test this contract against the actual custom authenticator before integration.

## 12. Ten-minute idle expiry and fresh OTP

Confirmed policy: hosted idle timeout defaults to 600 seconds and is configurable by platform administration. After expiry, the next entry requires a new email OTP. An existing authenticator cookie must not silently sign the user back in.

NCS owns its application idle timer and enforces it server-side on APIs and WebSockets. The frontend may show a warning and update visual state, but a client countdown is not the security boundary. Track activity across tabs belonging to the same session. Recommended activity definition: intentional navigation, typing and explicit user actions; passive metrics polling, token refresh, SSE traffic or a background tab must not keep a session alive forever. A throttled user-activity signal may update the server timestamp, with rate limits and a separate absolute session lifetime.

On expiry: invalidate the NCS session; reject subsequent requests; terminate browser terminal/live subscriptions; clear sensitive client state; redirect to a fresh login transaction. Server data and installed widgets remain stored. On resume from a sleeping phone, check session validity before restoring private content.

Use provider reauthentication controls and verify fresh authentication time, but do not assume `prompt=login` alone proves a fresh email OTP. Acceptance must demonstrate a newly completed email challenge even when an old identity-provider session exists. The provider's method/evidence mapping must be tested; if it cannot guarantee this, it fails the chosen authenticator gate.

The owner has not yet decided what already-started remote deployments do on idle expiry. Proposed conservative default: close interactive access and stop dispatching new actions; allow explicitly detached jobs only under separate durable grants. Ending an SSH session cannot guarantee reversal of work already started on the remote OS. See decision Q1 before execution rollout. Session management guidance supports server-side expiry and protected session identifiers [S12]; the exact 10-minute policy is the owner's requirement.

## 13. Ownership and proposed data model

Use one NCS application database for all NCS features. Use the authenticator's independent database for identity-service concerns. No NCS SQL queries join its tables directly; integrate through the authentication protocol and verified lifecycle signals. Do not put a database per user or per feature into the first implementation.

| Proposed entity | Key fields / boundary |
| --- | --- |
| users | Internal UUID, status, display name, contact snapshot, timestamps |
| external_identities | issuer + subject unique; linked internal user; never auto-link on email alone |
| sessions | Hashed opaque ID, user ID, last user activity, expiry, revocation, last verified authentication time |
| servers | Owner ID, connection metadata, encrypted credentials and key version |
| ai_profiles | Owner ID, endpoint, model, encrypted key, revision |
| server_notes / favorites | Owner ID + owned server ID; structured scope and revision |
| user_preferences | Owner ID + setting key; theme, wallpaper and workspace preferences |
| core_app_catalog | Stable system-owned app IDs, capabilities and version |
| user_app_preferences | Owner ID + core app ID; hidden/disabled preference |
| user_widgets / user_apps | Owner ID, schema, revision, status and optional owned target |
| execution_jobs / grants | Owner, target, permitted actions/scope, expiry, status and audit references |
| audit_events | Actor, owner scope, target ID, operation/result and time; no secret payloads |
| platform_settings | Admin-owned defaults, quotas and configuration-source metadata |

These are conceptual names, not a migration to paste into production. Match existing table names, preserve IDs and choose indexes/constraints for both storage engines. Validate cross-resource owner relationships transactionally. Authorization must cover list, read, write, delete, exports, downloads, terminal attach, metrics, jobs and subscriptions.

PostgreSQL row-level security may be evaluated as defense in depth, but application ownership checks must work in SQLite too. Do not create a PostgreSQL-only isolation guarantee that disappears in personal/developer tests.

## 14. Core apps, user apps and widgets

Core applications remain in the product installation. The user can hide or disable their launcher entries, then restore them from Applications/Settings. Label this Hide/Disable, not Uninstall. Hide is a preference; platform permission restrictions are separate backend policy. Keep at least a discoverable Settings/Applications recovery path.

User-created widgets/apps belong to the user's account in hosted mode or local owner in personal mode. They persist across logout by default. Temporary windows, message attachments and unsaved drafts are session state. Do not delete user-installed applications just because the authentication session ends.

Widget flow: user selects model and target, writes a prompt, AI returns a bounded specification, NCS validates it, user previews it, user explicitly installs it, and an owner-scoped launcher entry appears. Subsequent edits create revisions; deletion affects only that user's item. Proposed sharing/publishing is out of scope.

Retain the existing schema-based widget approach first. Generated JavaScript/HTML with arbitrary server access is not a prerequisite. Future executable apps need a sandbox, capability grants and review. User prompts and remote file content are untrusted; they cannot grant an AI additional permissions.

## 15. AI, server context and platform defaults

Settings > AI manages multiple personal provider/model profiles, model discovery, manual fallback and connection testing. Chat opens from NCS AI and displays profile/model and Working on: General guidance or a selected owned server. Do not mix deployment-admin settings into this chat header.

If configured, a platform default provider is a separate admin-owned choice. Users cannot retrieve its key. Define per-user request/token/cost limits before offering a public default. Recommended precedence: explicit chat selection, then user preference, then permitted platform default, otherwise show Add provider. Changing selection must not overwrite other sessions' settings or silently send old sensitive context to another provider.

Server notes are persistent and owner/server scoped. Message attachments are temporary and explicitly shared. Backend product Markdown explains NCS capabilities and limitations. Do not include provider secrets or unrelated users' context. Use revisions to prevent stale provider configuration or context reuse.

Assist generates guidance without execution. Approved diagnostics are a separate restricted capability. Full Auto needs scoped grants, target identity/host-key checks, cancellation, limits, durable jobs and risk-specific approvals. Do not enable a button merely to satisfy a phase label.

Hosted SSH target access needs a policy distinct from AI endpoint access: users may legitimately manage private servers, while a public service must prevent connections into its own protected infrastructure/metadata endpoints. Define supported networking before advertising arbitrary private-network access. AI provider requests retain HTTPS, redirect and address-validation protections.

## 16. Admin, support, configuration and logs

Admin authorization is verified backend policy. A different admin URL is navigation only. Prefer the same external identity system with an administrator role; do not add a permanent second password system inside NCS. A bootstrap process must grant the first administrator explicitly, never make the first public signup an admin.

Admin controls: optional platform AI default, approved provider/target policies, user status, session policy, quotas, logging and deployment health. SMTP for login belongs to the authenticator. An NCS admin page may link to that service rather than duplicate its SMTP fields. Any future NCS notification mail is a separate explicit capability.

Support role recommendation: inspect minimum contact/status and redacted activity needed for assistance. No default access to AI keys, SSH credentials, private files, terminal streams or private chat. Elevated access, if later introduced, needs explicit policy and audit.

Separate operational logs, execution audit and optional chat history. Consolidate NCS operational logs into one sink; configure destination and retention at owner/admin level. Ordinary hosted users see only their activity. Container stdout retention is managed by deployment; file logs require a persistent mounted path. Use bounded rotation. A log-directory UI must validate approved paths and report whether restart is necessary.

Runtime configuration should be durable across ordinary redeployment and stored outside source control/images. Provider keys and SMTP/client secrets should use appropriate secret storage. A named Compose secret is not automatically an encrypted vault; protect its source file and deployment access too [S10]. Never ask users to paste secrets into a coding-agent handoff document.

## 17. Configuration contract and deployment guide outline

The following names are PROPOSED, not existing supported variables. Implement and test them before publishing executable commands. Existing NOCODE_* values need a documented compatibility/migration layer; do not break current installations by renaming them silently.

| Proposed setting | Scope and rule |
| --- | --- |
| NCS_MODE=local or hosted | Explicit installation mode; no insecure auto-detection |
| NCS_AUTH_MODE=local or oidc | Hosted requires oidc; local uses protected local-owner access |
| NCS_PUBLIC_URL | Canonical HTTPS URL for hosted callbacks/cookies |
| NCS_AUTH_ISSUER_URL / CLIENT_ID | External authenticator registration |
| NCS_AUTH_CLIENT_SECRET_FILE | Proposed confidential secret input; not a frontend variable |
| NCS_SESSION_IDLE_SECONDS=600 | Hosted default; admin-configurable |
| NCS_SESSION_ABSOLUTE_SECONDS | Proposed finite maximum session duration, value to be approved |
| NOCODE_STORAGE | Existing sqlite/postgres selection |
| NOCODE_DATABASE_PATH | Existing SQLite location; local only |
| DATABASE_URL or POSTGRES_* | Existing hosted database connection settings |
| NCS_DEFAULT_AI_* | Proposed optional platform provider endpoint/model/secret reference |
| NOCODE_LOG_PATH / MAX_MB / BACKUPS | Existing operational logging controls; verify actual effective values |

Reject contradictory modes rather than guessing. Authentication unavailable in hosted mode must fail closed; missing personal AI configuration must show setup guidance without blocking unrelated server management. Environment-seeded platform defaults must show their source and whether a field is editable. Recommended precedence: explicit deployment override > persisted admin value > documented safe default; user settings never override deployment security policy.

The operator guide must cover: personal setup, source-hosted setup, image-only setup, authenticator registration, SMTP verification, secret provisioning, database initialization, upgrades, backup/restore, issuer migration, TLS, readiness checks and troubleshooting. Provide redacted examples. No code checkout should be required on an image-only production host.

## 18. Open-source research and stack recommendation

Research date: 1 December 2026. Official repositories/docs were reviewed; no candidate was deployed or benchmarked in this documentation task. Do not interpret “recommended” as a proven universal best or claim all community features are free. Pin a tested release/commit only after the proof-of-concept gate.

| Layer / candidate | Recommendation and reason | Evidence / caution |
| --- | --- | --- |
| Existing React/Next.js + Go | Retain NCS frontend/backend; add identity/ownership boundaries rather than rewrite. | Verified project structure; preserve current UI and server behavior. |
| Existing Tauri + Go sidecar | Retain for personal desktop packaging. | Upstream Tauri supports web-fronted native apps [S08]; packaging and OS-key handling need tests. |
| SQLite / PostgreSQL | SQLite for personal desktop; PostgreSQL for hosted NCS. | Existing source supports both; retain portable business rules and migrations. |
| Custom external authenticator | First integration candidate if it meets the OIDC + fresh email OTP contract. | Source/URL not supplied for this review; capabilities unverified. Do not rebuild it inside NCS. |
| authentik | Strong fallback PoC candidate: self-hosted identity provider with email authenticator enrollment/validation and configurable SMTP. | OTP setup documentation and verified-email mapping matter [S02–S04]. Configure a passwordless login flow and prove fresh challenge; setup capability alone is not end-to-end proof. |
| coreos/go-oidc + golang.org/x/oauth2 | Reuse in the existing Go backend for identity validation and code exchange. | Maintained upstream APIs; Apache-2.0 for go-oidc. Test PKCE and claims rather than hand-writing JWT crypto [S06, S07]. |
| Keycloak | Alternative when broader enterprise federation needs justify its operational footprint. | Reviewed docs describe email verification links and authenticator OTP; do not assume desired email-only OTP is turnkey [S05]. |
| ZITADEL | Alternative requiring feature/version and license review. | Current licensing policy describes AGPL-3.0-only with exceptions; email OTP support must be checked in the chosen login/version [S13]. Not selected blindly. |
| WaveTerm | Selective donor for reviewed AI/terminal/browser/widget ideas and components. | Apache-2.0 repository [S14]; dependencies and desktop assumptions must be mapped. Incorporate into NCS with provenance; no sibling-folder runtime dependency. |
| PWA | Add manifest/service worker to existing hosted frontend; no second backend. | Cache public shell only initially; platform behavior requires device testing [S11]. |

Selection method: first prove mandatory flows, then compare maintenance/security posture, license obligations, integration cost, deployment resource usage, upgrade effort and UI fit. Stars or “most advanced” marketing do not establish fitness. Prefer integrating a maintained package/service over copying an entire identity-provider codebase. Fork only the pieces requiring customization and track upstream security updates.

Credits alone are not a substitute for license compliance. Preserve required notices and modification attribution; review enterprise directories and transitive components before redistribution. Record upstream URL, license, exact commit/tag, copied paths, modifications and update owner. Do not choose versions based on this document's research date alone.

## 19. Migration, rollback and release discipline

Before ownership changes: back up the existing NCS database and encryption material; inventory servers, providers, notes, widgets and jobs. Assign existing resources to an explicitly chosen installation owner. Never let a first unauthenticated visitor claim legacy data.

Use forward-compatible migration stages: add ownership fields, map/backfill approved records, validate relationships, then enforce non-null/unique constraints. Test both SQLite and PostgreSQL. Run the new app against a restored copy first. Preserve resource IDs and existing credentials. Do not run old code against a newer incompatible schema as a rollback shortcut.

Identity database and NCS database have separate backups and access credentials. Cross-service recovery must preserve external subject mapping. User contact updates and suspension/deletion signals need documented reconciliation and bounded revocation behavior. NCS sessions should not survive account suspension indefinitely.

Release artifacts: pinned images/installers, migration notes, environment example, source/license inventory, restore procedure and a test ledger. Separate “implemented”, “automated-tested”, “UI-tested”, “provider-tested” and “production-approved”. Do not convert a blocked check into a pass.

## 20. Phased implementation plan

Each phase has a bounded deliverable and exit gate. Do not combine unrelated redesigns, packaging work and backend isolation in one patch.

| Phase | Work package | Exit gate |
| --- | --- | --- |
| P0: stabilize current NCS | Resolve deployment/authentication setup, compile backend, real Assist provider tests, responsive UI regressions and accurate Auto labeling. | Existing functionality works in the chosen current mode; blocked checks explicitly tracked. |
| P1: freeze contracts and PoC | Mode matrix, external authenticator contract, fresh OTP PoC, user/contact schema and decisions Q1–Q3. | Sign-up, sign-in and idle reauthentication demonstrated with selected authenticator; stack decision recorded. |
| P2: identity foundation | Internal users, identity mapping, local-owner adapter, server-side sessions, explicit admin bootstrap and migration plan. | Local mode works without SMTP; hosted rejects invalid/expired callbacks; idempotent user creation. |
| P3: isolate every resource | Owner-scoped database/services, SSH pools, terminals, metrics, files, downloads, caches, jobs, preferences and widgets. | Two-user negative tests pass across all resource channels; no public multi-user rollout before this. |
| P4: user experience and admin | Personal/default AI separation, catalog visibility/restore, contact support role, platform policy and log controls. | Owner/admin/user capabilities demonstrated; default key never exposed; user preferences persist. |
| P5: runtime delivery | Source and registry-image guides, persistent config/secrets, migrations, backups, TLS and health/readiness. | Fresh install + upgrade + restore tested; no recurring credential prompts on ordinary redeploy. |
| P6: hosted PWA and UX | Installable hosted client, logout cache cleanup, mobile input/resume, all NCS themes. | Real mobile/browser acceptance; no cross-account cache leaks; offline state honest. |
| P7: native release | Tauri installers, platform-key handling, signing/notarization and data migration/update behavior. | Mac/Windows first launch and upgrade tests with preserved personal data. |
| P8: future execution/apps | Scoped Auto, durable jobs, sandboxed richer apps and later identity methods. | Separate threat model, policy decisions and execution acceptance; not advertised before delivery. |

Dependency rule: P0 precedes the platform rollout. P1 → P2 → P3 is the critical identity/isolation chain. P4/P5 build on those contracts. P6/P7 do not justify skipping P3. Advanced Auto remains separately gated.

## 21. Acceptance tests and definition of done

| ID | Scenario | Required result |
| --- | --- | --- |
| AT-01 | Open packaged personal app with no internet/SMTP | Local shell and existing local configuration load; remote operations clearly require connectivity. |
| AT-02 | Local source preset | Correct local owner and database path; backend not exposed publicly by accident. |
| AT-03 | Hosted signup with valid email OTP | One identity and one mapped NCS account/workspace; callback retries create no duplicates. |
| AT-04 | Expired, incorrect or replayed OTP/callback | No session; useful safe error; retry limits enforced. |
| AT-05 | Ten minutes of inactivity while monitoring polls | NCS expires session despite polling. Boundary test with a controllable clock. |
| AT-06 | Return after expiry with authenticator SSO cookie | A new email OTP is required; old assertion/session cannot restore access. |
| AT-07 | Active work across tabs | Intended activity updates shared session policy; logout invalidates all tabs of that session. |
| AT-08 | User A substitutes user B's IDs | Lists, reads, writes, downloads, terminal attach, metrics and job controls deny access without leaks. |
| AT-09 | Hide core app, logout, login, restore | Only A's preference changes; core code and B's launcher remain intact. |
| AT-10 | Create widget in A's workspace | Preview/install/reopen works; B cannot list, read, invoke or delete it. |
| AT-11 | Add two AI profiles and select models | Saved encrypted keys remain server-side; requests use selected profile/revision; stale updates rejected. |
| AT-12 | Platform default AI | Only eligible users can use it; quotas apply; no key retrieval or hidden cost bypass. |
| AT-13 | Disconnect target or change context | No cross-target/context reuse; consent respected; sending/execute state updates correctly. |
| AT-14 | Provider listing fails or unsupported | Manual model input available; errors do not expose upstream secrets. |
| AT-15 | Admin route visited by ordinary user | Backend denies platform writes even with hand-crafted API requests. |
| AT-16 | Container recreate / installer upgrade | Database, encryption keys, identity mappings and preferences preserved. |
| AT-17 | Authenticator outage | Existing policy honored; new login fails safely; no anonymous fallback. |
| AT-18 | User suspended at identity service | Revocation integration or bounded revalidation ends access within documented limit. |
| AT-19 | PWA logout then another user login | No old private files, cached pages, notes or terminal output visible. |
| AT-20 | Narrow windows and all three themes | No clipped controls; labels/focus/contrast/scrolling checked in light and dark. |
| AT-21 | Log/event inspection | No API keys, OTPs, passwords or credential-bearing URLs; retention works. |
| AT-22 | Backup restore / migration failure | Tested recovery path; no data deletion disguised as repair. |
| AT-23 | Idle during remote job | Behavior matches approved Q1; no unapproved new commands after session expiry. |
| AT-24 | Fresh image-only host without source | Published images + documented runtime settings suffice; correct auth and ownership behavior. |

For every phase record exact build/version, commands run, tests/results, UI evidence and blockers. Use disposable target servers and synthetic data for mutation tests. Never run destructive experiments against the owner's existing production servers.

## 22. Agent handoff: read and execute safely

Repository root: `/Users/nikhilkumar/Documents/AI INITIATIVES/Monitor Remote Desktop/NoCode Server/NCS_Dev/nocodeserver`.

Read applicable AGENTS.md files, this specification, current phase ledger and relevant source before editing. Ignore MRD. Preserve unrelated uncommitted changes. Do not commit/push without instruction. Do not change another service's ports; the known NCS host endpoints were 3100/8181, while 3000/8080 host ports belong to another project. Inspect current bindings instead of assuming they are free.

For a small model, use one task card at a time:

1. State the selected phase and one concrete user-visible outcome.
2. List the exact files/services and existing behavior to preserve.
3. Identify confirmed requirements versus recommendations and unresolved decisions.
4. Write migration/backward-compatibility notes before code.
5. Implement the smallest coherent change; reuse existing maintained components.
6. Run the matching acceptance tests and relevant regression suite.
7. Navigate the actual UI when the task affects UI; do not substitute screenshots of mockups for runtime proof.
8. Report changed files, test evidence, unresolved issues and next task. Stop on missing authorization, unknown secret ownership or a destructive migration rather than guessing.

Suggested boundaries: identity adapter; sessions/activity; resource repositories; SSH/live sessions; AI ownership/defaults; catalog/preferences; admin/logging; deployment; PWA; packaging. Use explicit interfaces between these tasks. Parallel work, if later authorized, requires file ownership and integration checks.

No real keys, passwords, customer contact details or SMTP secrets belong in examples. The API key supplied during earlier testing must not be copied into this document or fixtures.

## 23. Decision register and remaining questions

| ID | Status | Decision / default |
| --- | --- | --- |
| D1 | Confirmed | Personal packaged desktop: SQLite default, no mandatory cloud OTP. |
| D2 | Confirmed | Hosted source and image modes both use external authentication and isolated accounts. |
| D3 | Confirmed | Mobile PWA uses owner's hosted backend. |
| D4 | Confirmed | Hosted idle default 10 minutes; fresh email OTP after expiry; administrator configurable. |
| D5 | Confirmed | Authenticator is separate and has its own database; first integration uses SMTP email OTP only. |
| D6 | Confirmed | Visible signup/sign-in; persistent user environment; core app hide/restore versus user app deletion. |
| R1 | Recommended, not owner-mandated | Required display name + verified email; optional phone with explicit verification status. |
| R2 | Recommended | OIDC contract, Go client libraries, opaque backend sessions and existing Tauri shell. |
| R3 | Recommended | One private workspace per user initially; no organizations/sharing yet. |
| Q1 | Needs owner decision before execution rollout | When a deployment is running and user becomes idle: continue already-authorized background work, or attempt cancellation? Proposed: only explicitly detached/granted jobs continue. |
| Q2 | Needs technical validation in P1 | Does the separate authenticator expose OIDC and provably fresh email OTP? Ask for its repository/interface documentation, not secrets. |
| Q3 | Needs recovery-policy decision before public launch | If a user loses their email account, what identity proof permits changing the login email? Optional unverified phone alone is insufficient. |

These do not block producing this specification. They do block the corresponding production feature decisions. No requirement to build future social/biometric authentication now.

## 24. Sources and research notes

Official sources reviewed on 1 December 2026. Links support upstream capability statements; architecture choices, priorities and acceptance criteria are recommendations for NCS, not quotations from upstream projects. Recheck licensing and supported behavior at the pinned release.

- S01 — OpenID Connect Core: https://openid.net/specs/openid-connect-core-1_0.html
- S02 — authentik email authenticator setup: https://docs.goauthentik.io/add-secure-apps/flows-stages/stages/authenticator_email/
- S03 — authentik verified-email mapping: https://docs.goauthentik.io/add-secure-apps/providers/oauth2/verify-email-address/
- S04 — authentik repository/license: https://github.com/goauthentik/authentik and https://github.com/goauthentik/authentik/blob/main/LICENSE
- S05 — Keycloak administration guide: https://www.keycloak.org/docs/latest/server_admin/
- S06 — coreos/go-oidc: https://github.com/coreos/go-oidc
- S07 — Go OAuth2 package: https://pkg.go.dev/golang.org/x/oauth2
- S08 — Tauri: https://github.com/tauri-apps/tauri
- S09 — Docker environment configuration: https://docs.docker.com/compose/how-tos/environment-variables/set-environment-variables/
- S10 — Docker secrets: https://docs.docker.com/compose/how-tos/use-secrets/
- S11 — PWA service workers: https://web.dev/learn/pwa/service-workers
- S12 — OWASP session management: https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html
- S13 — ZITADEL license policy: https://github.com/zitadel/zitadel/blob/main/LICENSING.md
- S14 — WaveTerm: https://github.com/wavetermdev/waveterm

Research limitation: no performance benchmark, identity-provider installation, independent security audit or complete license-compliance audit was performed. The selected custom authenticator has not been inspected. Do not claim enterprise certification. The design targets enterprise-appropriate boundaries and must earn readiness through the listed tests.
