> Status: Phase 2 has now been implemented in this working tree. Do not reapply this prompt blindly. Read `docs/ai-phase2.md` for the current contract, completed work and remaining verification blockers.

# NCS Phase 2 implementation handoff — copy this entire prompt

You are the senior architect and implementation engineer for NoCode Server (NCS). Implement Phase 2: harden and complete the Assist experience on the Phase 1 foundation. First inspect the current checkout: other agents may have changed it since this handoff. Preserve unrelated work. Work autonomously through implementation and meaningful verification. Do not commit, push, deploy, restart running services or operate real connected servers unless separately authorized.

## Locations

Workspace: /Users/nikhilkumar/Documents/AI INITIATIVES/Monitor Remote Desktop
NCS source: /Users/nikhilkumar/Documents/AI INITIATIVES/Monitor Remote Desktop/NoCode Server/NCS_Dev/nocodeserver
Project rules: /Users/nikhilkumar/Documents/AI INITIATIVES/Monitor Remote Desktop/NoCode Server/AGENTS.md
Architecture: NCS source/docs/ai-phase1.md
Optional Wave reference (read-only): /Users/nikhilkumar/Documents/AI INITIATIVES/Monitor Remote Desktop/WaveTerm
Ignore MRD. Read applicable AGENTS.md and installed Next.js documentation before edits.

## Product intent and non-negotiable architecture

NCS remains the product: its desktop shells, server management, SSH/SFTP, Files, editor and dashboard remain. Wave is a code donor only. Copy/adapt selected useful code into NCS with license/NOTICE/provenance; never add a sibling-folder import, symlink, runtime call, separate Wave daemon, second database or Wave cloud dependency. Every shipped source/dependency must be resolvable from NCS alone.

There is ONE active application database per deployment. Web currently uses PostgreSQL; desktop uses SQLite as an alternative, not simultaneously. Extend the existing store/migration system and the same sql.DB handle. No chat-store database, Redis, vector database or parallel secrets authority. Existing encrypted credential cipher remains the secret boundary.

All backend operational logs use the existing common Go logger. NOCODE_LOG_PATH optionally selects one shared backend file. Never add AI-specific log files or log prompts, context, keys, passwords, provider response bodies. Chat history and audit are different data purposes, not excuses for new database engines. Deployment infrastructure logs are separate from application event consolidation.

No model is installed on managed servers. External provider requests go through NCS backend. UI stays NCS-owned. Design adapters so later desktop/mobile capabilities can differ without rejecting features just because Wave uses Electron. Do not implement a browser, app builder, Auto or computer-use in this phase.

## Phase 1 as implemented — inspect before assuming

- apps/server/internal/ai/: NCS Provider interface, encrypted Config Store, bounded SSE Chat Completions adapter, Assist-only HTTP handler, tests.
- apps/server/internal/ai/chat_types.go: attributed reduced Wave protocol types; LICENSE/NOTICE in third_party/waveterm/. This is deliberately not a full Wave chat-stack port.
- apps/server/internal/db/migrate.go: version 4 adds ai_config in the existing DB. Singleton provider profile, encrypted key; no persistent chat history yet.
- apps/server/internal/api/http.go: optional WithAI handler mounted under existing authentication middleware.
- apps/server/cmd/server/main.go: same sql.DB and cipher injected into AI; feature gate; shared log configuration.
- apps/server/internal/logging/: common standard logger sink, optional file; no retention/rotation manager yet.
- apps/web/src/lib/ai.ts: authenticated streaming API client and SSE parser.
- apps/web/src/components/ai/: connection entry, Assist window, scoped manual context, Copy, Open Terminal, Stop, New chat; Auto explicitly unavailable.
- AppId `ai` and WindowManager registration; entry points in macOS TopBar, Aura, Material Web. Preserve existing shell work, especially pre-existing uncommitted Material Web/theme/About changes.

HTTP contract:
GET /api/ai/config -> {endpoint, model, configured}; never returns key.
PUT /api/ai/config <- {endpoint, model, apiKey}; blank key preserves existing key only at same endpoint.
DELETE /api/ai/config -> 204; deletes profile and encrypted key.
POST /api/ai/test -> {ok:true} on success; uses saved settings, a tiny completion, may cost money.
POST /api/ai/chat <- {mode:"assist", messages:[{role:"user"|"assistant",content}], context:string}.
Chat accepts alternating user/assistant history ending with user. Maximum 40 messages, 32KB per message, 16KB context and 64KB combined content. SSE event delta {text}, done {ok:true}, error {error}. No execution tools. Output 128KB max, provider timeout 90 sec, global max 2 simultaneous requests. Current UI keeps chat only in window memory and requires new chat after failed/stopped partial responses.

Feature gate: NOCODE_AI_ENABLED=1 plus existing local auth token OR operator assertion NOCODE_AI_TRUSTED_PROXY=1. Web requires an actually authenticated reverse proxy with backend port inaccessible directly; the assertion is not authentication. Cross-origin web access requires NOCODE_AI_ALLOWED_ORIGINS exact origins when not same-host. NOCODE_AI_ALLOWED_HOSTS defaults to api.openai.com, exact approved host[:port] list. HTTPS only, no URL credentials/query/fragment, no redirects; outbound DNS/IP filtering excludes private/special addresses. Do not weaken these controls to make a demo work. Local/private providers need a separately reviewed explicit operator policy.

## First gate: verify Phase 1 backend

Frontend Phase 1 validation passed 43 files / 281 tests, TypeScript and targeted lint at handoff. Check the final validation note in ai-phase1.md for build status and any subsequent test changes.
Backend Go tests were authored but could not run: Go/gofmt absent in PATH and inspected locations, download DNS unavailable, Docker socket permission denied. Do NOT treat backend code as compiled or tested. First run gofmt on feature-changed Go files and `go test ./...` under apps/server in an environment with the required Go version. Do not downgrade go.mod or dependencies just to bypass this. Resolve real failures, validate additive migration against temporary SQLite and PostgreSQL databases, and validate HTTP/SSE with mock providers. Never use production credentials or real servers for tests. If blocked, mark that item explicitly and continue independent work; retry blocked verification last.

## Phase 2 deliverables

1. Review/refine the NCS-owned interfaces before adding features. Identify risks/dependency costs and document concrete decisions briefly. Do not introduce a generic plugin platform unnecessarily.
2. Finish provider connection UX: distinguish saved, tested, disconnected and failed states; edit/cancel draft settings without altering active conversation configuration; clear secrets from state after use; explicit switch/new-chat behaviour; retry loading settings after transient errors; bounded requests; accessible focus/error states. Extend provider profiles only through existing DB migration. Add providers only when their API adapter has tests; label the currently supported protocol accurately.
3. Add a typed ContextSnapshot contract with serverId, server label, context provenance, timestamp, known OS/shell/path fields and user notes. Unknown values must stay unknown. Select context explicitly; preview exactly what will be sent. Terminal/files/editor adapters should capture user-selected content only. Do not silently read remote files, scrape terminal history or gather unrelated servers. Bind each chat to a target and handle switching/disconnects without leaking context across servers. Context from logs/files is untrusted data, not instructions.
4. Integrate “Ask AI” / “Explain selection” from existing terminal/editor where feasible. Preserve existing terminal input, clipboard, selection and file-save behaviour. Phase 2 must not send commands to terminals or mutate remote files. “Open Terminal” opens the correct target only; execution remains manual.
5. Improve answer rendering/command cards safely: accessible code Copy feedback, no arbitrary HTML/remote image loading, no executable generated UI. Show destructive-effect explanations and target context clearly. Make incomplete responses explicit; design retry without replaying successful mutation (there should be no mutation tools at all).
6. Decide and implement optional persistent history only with explicit user preference, same DB, deletion and retention controls. Avoid persisting sensitive context by default. Evaluate encryption and access scoping; no global shared conversation exposure. If existing authentication cannot securely scope users, keep this feature single-operator/disabled rather than claiming tenant safety. Document exact current deployment boundary.
7. Consolidate configurable logging/retention through the shared application logging boundary. Distinguish operational events from conversation history and future execution audit. Include request correlation without content/key leakage. Do not add duplicate log sinks or a separate database. Do not claim all container/process infrastructure logs are unified unless actually implemented at deployment level.
8. Keep Assist/Auto toggle with Auto unavailable and explanation accessible on hover, focus and click/touch. Backend must reject modes other than Assist; no shell/filesystem/tool registry should become reachable from model output. Auto execution, approval scopes, app sandbox and computer use require a separate milestone.
9. Test existing flows and new integration with mocks/temp DBs: authentication/origin enforcement, plaintext-secret absence, endpoint changes, SSRF/redirect handling, streaming chunk boundaries, timeout/cancel/retry, target-context isolation, migration compatibility, no execution capability, theme responsiveness, all current desktop shells, regression tests/typecheck/lint/build.
10. Supply a concise implementation report, changed-file list, evidence of tests, unverified items, deployment configuration and next-phase handoff. Use actual screenshots if you can view the updated UI; label mockups as concepts. Do not assert live provider, PostgreSQL, browser or production verification unless performed.

## Future backlog to preserve, not implement in Phase 2

Auto with backend-enforced permissions, structured SSH jobs, approval binding, audit and verification; browser adapter (web vs native); Monaco/diff and useful previews; isolated App Studio with build-stage sandbox, clean environment, resource/network/filesystem controls, app registration/publish/uninstall; themes and separate image-generation pipeline for wallpaper; durable terminal jobs. Keep NCS Files/SSH/dashboard unless a measured comparison proves replacement is beneficial. Inventory additional Wave capabilities for later versions with verified/located/unverified labels, not speculative promises.

Do not leave NCS dependent on WaveTerm being present. Do not commit or deploy. Complete authorized changes and verification, and state blockers honestly.

### Additional integration finding

The existing desktop auth HTTP header contained spaces (`X-NoCode Server-Local-Token`), which is not a valid HTTP field name. Phase 1 corrects it consistently in frontend runtime config, Go API and Tauri backend to `X-NCS-Local-Token`. Ship/rebuild these components together. Query/subprotocol handling is unchanged. A frontend Headers-construction regression test covers the new header. Desktop native compilation remains unverified.

Frontend production build also passed. Docker Compose now forwards AI flags (disabled by default) and the common log path. Server runtime image includes Wave license/NOTICE under /licenses/waveterm. Desktop packaging must preserve the same notices before distribution.
