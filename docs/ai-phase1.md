> Historical Phase 1 record. Phase 2 changes configuration revisions, context contracts and log rotation; see `ai-phase2.md` for current behaviour.

# NCS AI Phase 1 — architecture and scope

Implementation decision, 2026-11-30. NCS remains the product and sole build root.

- Reuse a reduced, attributed Wave Chat Completions wire model inside NCS. No Wave runtime, symlink, database, cloud service or package dependency.
- NCS-owned Provider interface, encrypted configuration store and HTTP boundary. One provider profile initially: OpenAI-compatible Chat Completions (full endpoint URL + explicit model).
- Additive migration in the existing active PostgreSQL OR SQLite database. No second connection/database engine for AI. Conversation stays in window memory initially; no implicit persistent history.
- Assist only: no tools, SSH execution, filesystem access, builder or computer-use dependencies. Reject Auto on the backend. Context is user-entered, explicitly shared text, not automatic server collection.
- All backend operational events use the existing Go logger. Optional NOCODE_LOG_PATH redirects this same logger (including existing server events) into one file. No AI-specific logs or prompt/key logging. Infrastructure container logs remain deployment concerns. File retention/rotation is an operator responsibility in phase 1.
- Feature opt-in: NOCODE_AI_ENABLED=1. Desktop must retain its authentication token; web requires an authenticated reverse proxy and explicit NOCODE_AI_TRUSTED_PROXY=1. This is a single-operator foundation, not tenant isolation. Do not expose the Go port publicly behind the proxy.
- Approved provider hosts: NOCODE_AI_ALLOWED_HOSTS comma-separated exact host[:port], default api.openai.com. HTTPS required; private/special addresses and redirects rejected. No custom local endpoints in this phase.
- API secrets encrypted with existing credential cipher; never returned in GET, persisted in browser, logged, or sent as context. Endpoint changes require a new key to avoid redirecting a saved credential.
- HTTP: GET/PUT/DELETE /api/ai/config; POST /api/ai/test; POST /api/ai/chat. SSE delta/done/error; bounded request/output, timeout, cancellation and concurrency limit. Test uses a tiny completion and may incur provider charges.
- Preserve existing unrelated UI work. No service restarts or production database migration during implementation. Validate against temporary databases and mock providers.

Phase 2 should improve Assist (context adapters, provider profiles, accessible panel UX, history with retention), not enable Auto implicitly. Auto requires a separate reviewed execution/security milestone.

## Implementation and deployment notes

- Entry points exist in macOS TopBar, Aura rail and Material Web header. A lazy-loaded NCS window contains basic connection settings, manual context opt-in, streaming text/code cards, Copy, Stop, New chat and Open Terminal. Open Terminal does not inject or execute a command. No target is implied by this first-phase chat.
- Phase 1 encompasses the integration proof and a basic UI for that proof. Phase 2 is completion/hardening of Assist, especially typed server-context adapters and persistence policy; avoid rebuilding the same connection UI or accidentally enabling Auto.
- `NOCODE_AI_ALLOWED_ORIGINS` is an optional comma-separated exact-origin list for web deployments where the public frontend and backend Host differ. Same-host web requests are accepted; desktop remains protected by existing local-token middleware. Existing frontend API origin/desktop bootstrap is reused.
- Use a full Chat Completions endpoint; no provider/model compatibility is claimed without testing. This phase sends `max_completion_tokens`, text messages and streaming requests. Protocol variants need explicit adapters.
- In production, configure proxy authentication before asserting `NOCODE_AI_TRUSTED_PROXY=1`, block direct access to the Go port, disable proxy buffering for SSE and allow the configured response timeout. Do not use that flag as a replacement for authentication.
- No provider credentials were entered, no paid provider requests made, no live server operations performed, and no running service restarted by this change. Migration applies on the next backend startup, not during this implementation.
- Single backend log path defaults to existing stderr/container sink. With `NOCODE_LOG_PATH`, existing Go logs and AI metadata share one mode-0600 file; do not place it in a public web directory. No frontend, database-engine or container-log collection was introduced.
- Existing uncommitted shell/theme/About work was retained; only small AI entry-point additions touch those shells.

## Validation status

- Frontend: 43 test files / 281 tests passed; `tsc --noEmit` and targeted ESLint passed.
- Backend tests added for migration idempotency, same-DB encrypted storage, existing-record preservation, secret-safe responses, Assist-only enforcement, origin blocking, stream boundaries/cancellation and provider error sanitization.
- Backend tests and gofmt blocked: Go toolchain absent; go.dev DNS failed; Docker socket access denied. Must run before release. PostgreSQL migration/live provider integration not verified. Do not call this production-ready until backend verification is completed.

### Additional integration finding

The existing desktop auth HTTP header contained spaces (`X-NoCode Server-Local-Token`), which is not a valid HTTP field name. Phase 1 corrects it consistently in frontend runtime config, Go API and Tauri backend to `X-NCS-Local-Token`. Ship/rebuild these components together. Query/subprotocol handling is unchanged. A frontend Headers-construction regression test covers the new header. Desktop native compilation remains unverified.

Frontend production build also passed. Docker Compose now forwards AI flags (disabled by default) and the common log path. Server runtime image includes Wave license/NOTICE under /licenses/waveterm. Desktop packaging must preserve the same notices before distribution.

- Independent SQLite SQL smoke check passed using an in-memory database: new table creation/idempotency, the exact store upsert SQL, deletion and existing-server preservation. This validates SQL only, not Go code or PostgreSQL.
- Added backend authentication-middleware and shared-log-sink regression tests (not executed due to the same toolchain blocker).

Final frontend verification after responsive entry-point and request-timeout adjustments: targeted AI tests (5) passed, targeted ESLint passed, production build including TypeScript passed. Earlier full suite: 43 files / 281 tests. Final diff whitespace check passed. Go/Docker availability rechecked last and remained blocked; no live release performed.
