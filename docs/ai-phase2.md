# NCS AI Phase 2 — Assist hardening

Architecture decisions (2026-11-30), before implementation:

- Keep a single active provider profile and the existing application DB. Add a configuration revision so a chat cannot silently continue against changed credentials/model/endpoint. UI edits are drafts until Save; saving starts a new chat. Connection testing never saves draft values.
- Add a typed, explicit ContextSnapshot and bind each chat to a target server. Selection handoffs open a new independent AI window; never overwrite another server's conversation. No automatic terminal capture/file read, SSH execution, shell/cwd detection or assumed OS. Preview the exact shared context; consent starts off. Disconnected target chats cannot send new requests; in-flight requests are cancelled in the UI.
- Terminal uses xterm's getSelection; editor uses CodeMirror selection only. Open Terminal passes server identity, never commands or cwd (current terminal interprets cwd as a shell command).
- Persistent chat history stays disabled: current web deployment has no authenticated per-user identity/authorization store. Conversation and context stay in window memory. No global shared history table or new DB. Secure optional history is deferred until identity scoping exists; this is an explicit product/security decision, not a hidden implementation omission.
- One application logger, optional size-based rotation and bounded archive count in the same directory. Add random request correlation IDs, never prompt/context/key contents. This is operational logging, not conversation storage or execution audit.
- Keep Assist only. Add retry for interrupted answers without reusing partial assistant output. No mutation tools or Auto execution.
- Preserve existing shell/theme/About modifications and Phase 1 changes. No commits, service restarts, real-server actions or live credential use.

Verification gate: Go/gofmt unavailable in the current host; recheck at end. Backend/native/PostgreSQL verification must not be claimed without executing it.

## Implemented behaviour

- Active provider configuration and editable draft are separate. States distinguish loading, saved, tested, disconnected and failed. Cancel edits never updates the backend; retry loading clears the old conversation explicitly. Save/disconnect/test/chat use a revision to reject stale windows. Saving or reloading starts a new chat and turns context consent off.
- Database migration 5 adds `ai_config.revision` to the same DB, preserving encrypted keys and existing server records. No new DB or package dependency.
- ChatInput now accepts `configRevision`, `serverId`, optional typed `snapshot` plus messages/mode. Snapshot contains version, server ID/label, capture timestamp, source, selected text, notes and optional path/OS/shell. No OS/shell is inferred. Backend validates byte limits, provenance, timestamp, target match, connection state and current label. Context is reference data, not instructions. Legacy manual `context` remains accepted, but cannot be combined with snapshot.
- PUT config adds `configRevision` (empty only for a fresh/unconfigured profile). DELETE config and POST test require JSON `{configRevision}`. GET config includes `revision`. Deploy frontend/backend together; stale clients should reload rather than silently changing providers.
- xterm `getSelection()` and CodeMirror selected ranges feed independent AI windows. No full-buffer capture or new file read. User must review and opt in before sending selection. Switching target clears previous context; active conversation locks target until New chat.
- Disconnect cancels active chat in the UI and prevents further sends. Backend checks target availability before contacting provider. Already transmitted provider context cannot be recalled. General guidance can work without a server and has no implied target.
- Open target Terminal includes only server identity and a fresh request ID. It does not pass cwd or commands; terminal cwd currently triggers a `cd` command. A fresh request ID ensures an existing terminal active on another tab cannot silently receive the wrong target. An explicit unavailable target does not fall back to an unrelated connected server.
- Incomplete answers are labelled; Retry discards partial assistant output and resends the same user turn with the current reviewed context. No execution tools are involved. Code Copy reports success/failure. HTML and remote assets from AI responses remain inert text.
- Optional log file rotation: `NOCODE_LOG_MAX_MB` (default 10, range 1–1024), `NOCODE_LOG_BACKUPS` (default 3, range 0–20). One active mode-0600 file; archives `.1`…`.N` are in the same directory. Retention is size/count-based, not age-based. Empty log path keeps stderr; deployment log collection is not changed. Use one backend process per file (shared-file multiprocess rotation is not supported).
- AI requests have random `X-NCS-Request-ID` correlation IDs; stream failures include this ID. No prompt, key, context, host/path or provider response body is written to AI logs. Other existing service event formats are unchanged.
- Desktop bundle configuration now includes NCS-local Wave LICENSE/NOTICE/provenance resources. Packaging/native compilation remains a separate unverified gate.

## Deliberate exclusions

Persistent history is disabled until identity/authorization can scope it safely. One provider profile and one OpenAI-compatible protocol remain supported; native provider variants, private/local endpoints, model discovery and multi-profile UX were not advertised as implemented. Auto, browser, generated apps and computer use remain later milestones. Current release boundary is single-operator / single-backend behind existing desktop-token or authenticated-proxy controls; there is no new multi-tenant authentication system.

## Verification and release status

- Full frontend suite: **44 files / 291 tests passed**. Includes actual CodeMirror selection isolation, no file writes during handoff, draft-vs-active provider behaviour, consent, target binding/disconnect, partial-answer retry, configuration-load retry, UTF-8 size limits and separate handoff windows.
- Final affected Assist tests after React loading-callback refinement: **7 passed**. Targeted ESLint passed. Production `npm run build` passed, including TypeScript validation. `git diff --check` passed.
- Temporary in-memory SQLite SQL check passed for migration 4→5, preservation of encrypted configuration, generic column inspection and revised upsert. This is SQL-only, not a Go runtime test.
- Backend tests added/updated for config revisions, target/snapshot mismatch, disconnected targets, correlation IDs, UTF-8 limits, common log rotation and reduced retention. **Not executed:** Go/gofmt absent; go.dev DNS failed; Docker socket permission denied. These prerequisites were retried at the end and remained blocked. Run gofmt on feature-changed files and `go test ./...` under apps/server before release, then test PostgreSQL migration and mock-provider HTTP streaming/cancellation.
- New desktop license resource paths resolve inside NCS; native Tauri build/package verification not performed. Live provider and new-screen browser verification not performed. No real server operations, provider charges, deployment, service restart, commit or push.
- Existing unrelated shell/theme/About changes remain in the checkout. AI remains opt-in/default-off. Phase 2 source implementation is complete within the documented scope, but backend/release verification remains a blocking gate; this is not a production-ready declaration.

## Next milestone

First complete the blocked backend/native/deployment verification; do not bypass it by enabling Auto. Before execution features, establish user/target authorization, structured SSH jobs, bounded tool permissions, approvals, durable audit and cancellation semantics. Browser/App Studio remain separate capabilities. Persistent history needs explicit identity/retention design rather than an unscoped global chat table.
