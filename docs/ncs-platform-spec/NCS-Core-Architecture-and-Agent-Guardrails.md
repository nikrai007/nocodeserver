# NCS — Core Architecture & Agent Implementation Guardrails

Version 1.0 • 1 December 2026 • Companion to the Product Requirements & Architecture Specification

**Read both documents.** The product specification defines the owner's destination. This companion describes internal boundaries, verified server transports, required changes and safe implementation behavior. Existing code, proposed code and unresolved decisions are labeled separately. Documentation is context, not automatic permission to implement every phase.

## 01. Scope, authority and present status

The owner is manually taking a physical backup of NCS_Dev. Backup completion and restore integrity are NOT verified by this document. Before invasive migration, confirm the backup location/completion and capture a recoverable database snapshot plus encryption-key backup; a source-folder copy alone may omit Docker database volumes and external identity data. Never print backup secrets.

Nothing may be committed to Git without relevant tests passing AND the owner's explicit approval. Approval to edit, rebuild or test is not commit approval. Push, merge and publishing also require explicit authorization. Preserve other agents' uncommitted work. Do not use reset/clean, discard files or delete volumes to make a build pass.

Previous documentation was completed, but its diagrams were mostly service/product flows. This companion supplies the deeper layers requested. It does not claim that authentication, isolation or security gaps have been implemented. The current manual backup is acknowledged, not performed or replaced here.

## 02. Separate authenticator: repository and service boundary

The authenticator must live OUTSIDE the NCS application repository and NCS_Dev tree, in its own independently versioned project. Do not create an authenticator application under apps/server, apps/web or a feature directory. An illustrative location is a separate Authenticator workspace elsewhere on the owner's machine; its actual path/repository has not been provided and must not be invented or moved automatically.

NCS contains only its client-side integration contract: login redirect/callback endpoints, identity validation adapter, internal account mapping and NCS session handling. The authenticator owns signup UI, email OTP, SMTP, identity lifecycle and its separate database. It can be replaced through a compatible protocol plus verified account migration. No NCS SQL joins or direct writes into the authenticator database.

Deployment manifests may reference an external authenticator URL/image and document registration. Referencing a service is not permission to vendor its source into NCS. Inspect the owner's existing authenticator before selecting an alternative; implement its OIDC/fresh-OTP contract there only after the external workspace is explicitly authorized.

```mermaid
flowchart TD
 A["NCS repository: UI and application services"] --> B["OIDC client adapter"]
 B --> C["External authenticator project"]
 C --> D["Identity database and SMTP"]
 A --> E["One NCS database"]
 B --> F["Internal user and session"]
```

## 03. Detailed NCS request architecture — proposed target

```mermaid
flowchart TD
 A["Desktop shells: NCS OS, Aura, Material Web"] --> B["Apps and shared API client"]
 B --> C["HTTP or WebSocket entry"]
 C --> D["Identity adapter and session validation"]
 D --> E["Owner and capability authorization"]
 E --> F["Application services"]
 F --> G["Owner-scoped repositories"]
 F --> H["Owner-scoped SSH connection layer"]
 F --> I["AI provider and job adapters"]
 G --> J["SQLite or PostgreSQL"]
```

Frontend shell: existing Desktop/AuraDesktop/MaterialWebDesktop, TopBar/Dock/app launchers and WindowManager preserve current identities and interactions. App components call shared API/runtime helpers rather than inventing separate backends. Existing Next.js web routing and native runtime configuration select the appropriate backend transport.

Entry layer: validate request size/type, origin and CSRF where applicable; authenticate the local token or hosted session before resolving a principal. Hosted WebSocket authorization must occur before upgrading, and expiry must also be enforced after the handshake. CORS headers alone do not secure a WebSocket.

Service layer: consume a verified principal; validate the requested resource belongs to that principal; apply operation capability; then call an owner-aware repository or a connection adapter. Reconnection/background work must not escape the ownership checks performed on the initial request. DTOs returned to the UI must omit credentials and internal sensitive errors.

Proposed conceptual interfaces: ResolvePrincipal(request), GetOwnedServer(context, principal, serverID), EnsureOwnedConnection(principal, serverID), ListOwnedProfiles(principal), CheckGrant(principal, target, action). These are design contracts, not current exported symbols. Choose exact Go interfaces after inspecting call sites; do not add request-scoped globals.

## 04. Verified source map and implementation gaps

| Source path relative to NCS repository | Observed responsibility | Enhancement boundary |
| --- | --- | --- |
| apps/web/src/components/window/ | Window state, visibility, movement and app mounting | Preserve IDs, focus and payload contracts; isolate persisted user state at account change. |
| apps/web/src/lib/api/files.ts | File read/write/create/mkdir and related HTTP calls | Keep payload/API compatibility; backend resolves ownership, never trusts owner from UI. |
| apps/server/internal/api/http.go | Routes for servers/files/metrics/actions and terminal | Add common principal/authorization middleware without bypass endpoints. |
| apps/server/internal/servers/service.go | Server records, connection lifecycle and credential decryption | Fetch owned record before decrypting or connecting. |
| apps/server/internal/ssh/pool.go | Managers cached by server ID; Loader accepts ID | Current pool is not principal-aware. Add enforceable ownership at use/load/reconnect and appropriate pool keying. |
| apps/server/internal/ssh/client.go | SSH dial using configured auth | Current general HostKeyCallback returns nil; no server identity verification in that path. |
| apps/server/internal/filesystem/service.go | SFTP list/read/create/write/mkdir | Preserve real filesystem semantics; add authorized-target boundary. |
| apps/server/internal/filesystem/ops.go | Selected operations use remote SSH commands | Preserve escaping/error handling; no arbitrary shell construction from unchecked user input. |
| apps/server/internal/terminal/handler.go | WebSocket, SSH session, PTY, streams and resize | Current CheckOrigin returns true; validate actual origin enforcement and ownership before hosted rollout. |
| apps/server/internal/metrics/ | SSH-backed monitoring and service/workload operations | Partition polling/cache/subscriptions and enforce operation permissions. |
| apps/server/internal/ai/ and execution/ | Assist, profiles, notes, widgets and restricted execution | Separate profile ownership/defaults; fixed diagnostics are not full Auto. |
| apps/server/internal/db/ | SQLite/PostgreSQL configuration, schema and migration | Add tested ownership migration; preserve current resource IDs and encrypted content. |

Evidence comes from current source inspection, not executing target-server commands. General SSH host-key acceptance is a concrete gap, not a theoretical warning. The diagnostic executor has a separate connection path: do not generalize its protections to every SSH operation. Introduce host verification through an explicit trust-on-first-use/pinned-host-key design with changed-key blocking and tested onboarding; do not silently break existing users or claim this is already fixed.

## 05. NCS-to-server connectivity — verified transport split

```mermaid
flowchart TD
 A["Browser or desktop UI"] --> B["NCS Go backend"]
 B --> C["Server record and SSH credentials"]
 C --> D["SSH client and connection manager"]
 D --> E["SFTP subsystem: ordinary files"]
 D --> F["SSH PTY: interactive terminal"]
 D --> G["SSH exec: monitoring and selected actions"]
 E --> H["Remote server filesystem"]
 F --> I["Remote shell and processes"]
 G --> I
```

The browser does not directly SSH to the Linux server. NCS's backend holds the server connection and returns results to the UI. Stored NCS records/configuration live in the NCS database; file contents created in File Explorer live on the selected remote server. The user's remote SSH account and remote OS permissions determine what that connection can do; a GUI does not create additional root privileges.

SSH provides the transport for multiple channels. SFTP operations do not require generating a shell command for every file click. Other filesystem operations and monitoring may use command execution. Document each operation using its actual implementation rather than claiming either “everything is terminal commands” or “no commands are used.”

Hosted flow adds owner/session/grant checks around these existing adapters. Personal desktop uses the same adapters behind local-owner authentication. Do not change wire protocols merely to add a login page.

## 06. File create and save — end-to-end sequence

```mermaid
flowchart TD
 A["File Explorer or TextEditor action"] --> B["files.ts: createFile or writeFile"]
 B --> C["POST create or POST write API"]
 C --> D["Proposed: session and owned target check"]
 D --> E["Filesystem Create or Write"]
 E --> F["Pool.Ensure then sftp.NewClient"]
 F --> G["Remote OpenFile and Write"]
 G --> H["Return result; update UI state"]
```

Observed frontend: TextEditor uses readFile/writeFile from the shared API module. writeFile posts to /api/files/write; createFile posts to /api/files/create. The HTTP router also accepts PUT for writing. Backend filesystem methods clean paths, reject inappropriate root-path operations, and use an SFTP client built on the pooled SSH connection.

Create uses O_WRONLY | O_CREATE | O_EXCL: an existing file is not silently replaced. Write uses O_WRONLY | O_CREATE | O_TRUNC and writes content; it currently limits input size to 32 MiB. This implementation is not an atomic temp-file-and-rename save. Do not claim rollback or crash-safe overwrite. Any later atomic-save enhancement must preserve permissions, ownership, symlink semantics, encoding/newlines and remote filesystem compatibility.

Regression checks: empty/new file, existing-file collision, UTF-8 and CRLF preservation, permission denied, missing parent, interrupted transfer, oversized content and reconnect. Use a disposable directory on an explicitly authorized test server. Keep user-facing save errors precise without returning secrets.

## 07. Terminal and monitoring lifecycles

```mermaid
flowchart TD
 A["Terminal UI"] --> B["WebSocket with selected server ID"]
 B --> C["Proposed: validate owner, origin and session"]
 C --> D["SSH pool: get owned client"]
 D --> E["NewSession and RequestPty"]
 E --> F["Start remote shell"]
 F --> G["Bidirectional input and output; resize"]
 G --> H["Disconnect or expiry: close browser access"]
```

The current terminal handler upgrades the WebSocket, obtains a pooled SSH client, creates a session, requests xterm-256color PTY, attaches stdin/stdout/stderr and starts a shell. Binary frames carry terminal input; resize control messages adjust the PTY. Audit authorization/origin checks before the upgrade in the hosted design. A bare serverId query must not confer access.

Monitoring/actions call the SSH command runner; passive polling is not intentional user activity for the idle policy. Separate command authorization from read-only metric collection. Partition state by user/target; one user's disconnect must not tear down another user's unrelated connection.

On expiry or logout, reject new API work and end live browser access. A remote process may survive losing its shell, and cancellation may fail or arrive after a side effect. Never promise that session revocation reverses deployment. The owner's pending choice about detached jobs remains open; no silent decision is made here.

## 08. AI assistance and execution boundary

```mermaid
flowchart TD
 A["Chat: owned profile and target"] --> B["NCS validates session and ownership"]
 B --> C["Load encrypted key and approved context"]
 C --> D["External provider HTTPS stream"]
 D --> E["Assist answer to user; no execution"]
 B --> F["Separate execution proposal"]
 F --> G["Grant, approval and target checks"]
 G --> H["Restricted executor and durable audit"]
```

This split is deliberate: an external model response must not directly access the SSH pool. The execution service revalidates the target, grant, operation and current state before each permitted action. A malicious instruction in a remote log or generated widget is not authorization. Provider profile revision and user-selected context must stay bound to the initiating conversation.

User-owned provider configuration and platform-default provider configuration are different scopes. Database credentials, SSH credentials and AI provider keys must not be mixed. Platform default keys are never sent to the browser. Neither model fetching nor connection testing may expose secrets in URLs/logs.

For future Auto, use a separate phase with scoped tools, cancellation semantics, quotas, durable jobs and an approved detached-job policy. Keep Auto accurately marked unavailable until that implementation is tested. Do not relabel approved diagnostics as Auto.

## 09. User workspace, core catalog and platform administration

```mermaid
flowchart TD
 A["Verified principal"] --> B["Load owned workspace"]
 B --> C["Core app catalog"]
 B --> D["User preferences: hidden and enabled"]
 B --> E["User widgets and app instances"]
 C --> F["Merged per-user launcher"]
 D --> F
 E --> F
 A --> G["Verified admin role"]
 G --> H["Platform defaults and policy"]
```

Core workspace is not another ordinary user's editable folder. Treat it as system-owned app definitions/capabilities plus platform policy. The user workspace is a view assembled from core definitions, that user's visibility preferences and that user's installed apps/widgets/resources. Hiding a core app changes one preference; it must not remove the binary, route or app definition for everyone.

When an account changes, reset in-memory server selection, windows, subscriptions and draft context before loading the next workspace. Persisted preferences need stable user keys, not only an unscoped browser localStorage key. Preserve window-manager behavior for the same account while preventing cross-account restoration of private content.

Admin rights are backend-verified capabilities. Support staff may have scoped contact/status access without credential/file access. A separate admin URL alone is not authorization. Disabling a server operation for a user must remain effective even if they manually call its endpoint.

## 10. Deployment wiring and operational runbooks

| Deployment | App entry and backend | Identity / storage |
| --- | --- | --- |
| Personal installer | Native shell loads UI and launches protected loopback Go backend | Local principal, SQLite app-data file; no SMTP dependency |
| Personal source | Explicit local preset, UI/API correctly connected | Explicit storage choice; same local-owner services |
| Hosted source | Build web/Go, start behind HTTPS edge with same-origin API routing | External authenticator, NCS PostgreSQL, independent identity DB |
| Hosted images | Pull pinned published images; inject runtime values/secrets; persistent volumes | Identical hosted contracts, no source checkout required |
| Hosted PWA | Installed browser client reaches owner's HTTPS NCS | Same external login and owned workspace; no backend installed on phone |

A production guide must separate prepared source from executable deployment instructions. Current NCS Compose is not evidence that a public image registry release or OIDC integration exists. Do not invent registry tags, domain names, callback URLs or external authenticator credentials.

Preflight sequence: inspect existing ports/project/env source; verify backups; verify image/source versions; confirm canonical NCS and auth URLs; register exact callbacks; test SMTP/OTP; provision database and secrets; validate effective config without printing secrets; apply migrations; start services; verify readiness; run login + isolation + server-transport tests; then approve public rollout.

Upgrade sequence: build/pull before interruption; back up actual database volumes and encryption material; review migration compatibility; recreate affected services retaining data/config; verify existing account and file/terminal behavior; record rollback method. Roll back code only when schema-compatible, otherwise use a coordinated tested restore. Never use down -v as a repair. Make persisted config reusable so normal rebuilds do not repeatedly ask for credentials.

Network boundary: only intended HTTPS edge is public; database and internal Go/web service ports stay private. External SMTP and AI provider egress use their configured credentials; target-server SSH requires separate network policy. Preserve local host ports reserved by other projects. Unauthenticated image deployments must not masquerade as private multi-user platforms.

## 11. Non-regression guardrails — mandatory for every contributor

1. Preserve the desktop's layout, branding, toolbar, dock/rail, window stacking, drag/resize, minimize/maximize, focus, close/reopen behavior and app payload contracts. Security-driven changes require a documented reason, migration and regression proof, not silent redesign.
2. Preserve all three NCS themes and light/dark modes. Use existing semantic tokens. No arbitrary new palette, oversized decorative cards, gradients or generic marketing UI in operational panels.
3. Preserve server CRUD/connect/disconnect, file browsing/create/edit/save/download/upload, terminal input/resize, monitoring, settings, favorites and core app discovery unless a separately approved change requires otherwise.
4. Keep local desktop startup independent of hosted SMTP/OIDC. Keep hosted authentication enforced. Do not solve one mode by disabling protections in the other.
5. Add ownership around existing operations without changing their semantics accidentally. Verify both SQLite and PostgreSQL migrations. No hidden data reset, ID regeneration, encryption-key rotation or per-feature database proliferation.
6. Preserve reviewed upstream licenses/provenance. No runtime dependency on the WaveTerm donor folder. Do not import a whole dependency tree without reviewing scope.
7. No secrets in source, prompts, screenshots, logs, URL query strings or browser persistence. Existing local-token transport must be reviewed for appropriate channel use.
8. Record exact tests and evidence. Missing Docker/Go/provider/UI access is a blocker, not a pass. Stop the blocked portion and continue independent work without bypassing safeguards.
9. Test-first acceptance of a release means relevant automated checks plus actual runtime smoke tests; it does not require duplicative tests that only mirror trivial implementation details.
10. No Git commit before relevant tests pass AND explicit owner approval. No push/merge/publication without authorization. Backup existence does not waive these rules.

Capture before/after evidence for the same viewport/theme with non-sensitive test data. Include small app windows, not only maximized screenshots. Confirm keyboard access, visible focus, form errors, loading/cancel/retry and model/target selection. Never describe a mock screenshot as runtime verification.

## 12. Contributor roles and skill policy

These are responsibility descriptions, not instructions to spawn agents automatically. The lead allocates work only under the user's authorized workflow. A single agent can perform multiple roles, but each required review outcome must be recorded.

| Role | Deliverable and review responsibility |
| --- | --- |
| Senior lead architect | Mode matrix, trust boundaries, interface contracts, phase sequencing and architecture decisions; prevents unnecessary rewrites. |
| Identity/security engineer | External auth contract, fresh OTP evidence, session/origin/CSRF controls, principal mapping, role enforcement and host-key gap resolution. |
| Go/backend engineer | Owner-scoped services/repos/pools, transport-compatible APIs, cancellation and precise errors. |
| Database/migration engineer | SQLite/PostgreSQL parity, legacy-owner backfill, backup/restore and safe upgrade path. |
| UI/UX designer | NCS-native layout, semantic theme tokens, narrow-window behavior, accessibility and honest states. |
| UI quality reviewer | Remove generic AI-looking decoration, excessive padding, misleading labels and inconsistent controls; validate actual usability. |
| Desktop/PWA engineer | Local sidecar lifecycle, native data preservation, mobile session/cache behavior and packaging acceptance. |
| Deployment engineer | Persistent runtime configuration, private topology, reproducible deployment and tested recovery. |
| Senior QA lead | Regression matrix, two-user negative tests, actual Assist/provider and target-server verification, evidence ledger. |
| Documentation/release steward | Keep both specs and phase ledger synchronized; provenance and owner approval recorded before commit. |

Read actual available skill instructions before using a skill. Use UI/UX design guidance where installed. Treat “unslop” as a quality objective unless an actual skill package is discovered and read; never invent its contents or claim it was applied. The requested “Ponytail” skill is not identified in the available catalog; ask the owner for its exact name/link before treating it as a required executable workflow. Do not assume it means Tailwind or another tool. Architecture responsibilities remain required even without a named architect skill.

## 13. Implementation task cards and release gates

Read the product specification first, then this companion, then the active phase's source and ledger. Do not ask a smaller model to implement the entire platform from one prompt. Use bounded cards with: outcome, allowed files, dependencies, current/proposed behavior, migration impact, tests, forbidden changes, evidence and rollback.

Recommended first cards after current repairs: inventory owned-resource entry points; define Principal/local adapter; prototype the external OIDC/fresh-OTP contract; migration design and dry-run; add hosted session enforcement; isolate repository/service access; isolate SSH/live state; then user catalog/default AI/admin UI. Do not release publicly between “login works” and “resource isolation works.”

Add these checks to the main acceptance matrix: untrusted SSH host/changed host key; SFTP create collision and partial write errors; WebSocket foreign Origin; cross-user terminal attach/download; reconnect after account switch; inactive monitoring must not extend session; hidden core app restores; native launch without auth service; source/image upgrade preserves database/key/config; same UI baseline across all themes.

Before a commit request, produce a concrete review packet: phase scope, changed files, tests with results, before/after UI evidence, migration/rollback notes, residual blockers and exact proposed commit scope. Ask for owner approval only after that packet exists. An automated check passing is not owner approval.

## 14. Questions and agent-start instruction

Still unresolved: policy for already-started remote jobs when the user idles out; lost-email recovery policy; compatibility of the separate authenticator; exact external authenticator repository/path; exact “Ponytail” skill identity. These must not be invented. Resolve each before the affected implementation phase, not by blocking unrelated documentation/repairs.

Copy this instruction with both Markdown documents:

“Read the NCS Product Requirements & Architecture Specification and Core Architecture & Agent Implementation Guardrails as project context. Inspect the actual repository and applicable AGENTS.md. First report current implementation versus requirements and propose one bounded next task. Do not implement the whole roadmap automatically. Preserve existing desktop/core behavior, keep the authenticator in its separately authorized external project, and do not commit/push without testing and my explicit approval. My physical NCS_Dev backup is being handled manually; do not assume it is a verified database backup. Identify unavailable skills and blockers honestly.”

This handoff supplements agent context; it does not guarantee that another tool permanently remembers it. Put both files in that agent's project context and reference their paths in each phase instruction. Maintain a small current-phase ledger so future sessions do not repeat old work.
