# Assist mode: targets and context

## Product behavior

- NCS AI opens chat. The chat header contains Working on: General guidance / a saved server. Provider settings remain in Settings > AI. Starting a new chat allows target changes and prevents another server's history/context from carrying across.
- Server notes: an independent collapsed section for the selected server. Save stores encrypted text in the existing application database. Notes survive chat closure and redeploy with the database volume and encryption key preserved. Deleting the server deletes its notes. Saving empty text clears notes.
- Include saved server notes with my messages is off by default. Selecting it sends the saved version to the external provider with each message. Editing notes turns sharing off until saved; changed revisions cause a conflict rather than silent use of another version. Previously sent notes may still be present in the current conversation; start a new chat to remove that history.
- Notes are server-scoped but installation-wide under the existing trusted operator model. They are not a per-user private notebook. Do not store passwords, tokens, keys or sensitive logs.
- Message attachments are selected/pasted temporary text and optional message notes. They are reviewed and explicitly shared, not stored as server notes.
- NCS product knowledge is loaded automatically by the backend from the Markdown files below. It does not provide terminal/filesystem access or enable Auto. Assist remains suggestion-only.

## Markdown source

`apps/server/internal/ai/NCS AI context/`

Files are embedded into the Go backend and require a backend rebuild after changes. Optional `NOCODE_AI_CONTEXT_DIR` points to an administrator-controlled read-only directory for runtime loading. Supply its environment setting and mount through your deployment configuration; it is not a browser-selected path. Top-level Markdown only, deterministic filename order, at most 20 files and 32 KiB total, UTF-8, no symlink/non-regular files. Invalid or missing configured context fails the request before contacting the provider. Keep this directory writable only by trusted administrators.

## Storage and API

Migration 6 creates `ai_server_notes` in the existing PostgreSQL or SQLite database, with a cascading server foreign key, encrypted notes, and revision. No new database or log destination. `GET/PUT /api/ai/server-notes?serverId=…` uses the existing AI authentication/origin/enablement gates and validates server existence. Saving is permitted for a disconnected saved server, while chatting against a server still requires connection.

Chat accepts `includeServerNotes` and `serverNotesRevision`. Backend loads the selected server's encrypted notes itself and validates the revision; the client cannot substitute another server's saved notes. No notes, product-context bodies or credentials are added to operational logs.

## Deployment and activation

The requested deployment could not run in this session: Docker returned permission denied for `/Users/nikhilkumar/.orbstack/run/docker.sock`. Go/gofmt are also unavailable. Do not call this a deployed or verified backend release.

After backend checks pass, use the existing deployment environment (including WEB_PORT=3100, HTTP_PORT=8181 and the existing encryption key/database credentials) to rebuild/recreate **web and server only**, preserving the database volume. Do not use `down -v`. Do not invoke compose without the existing environment: default ports differ from this user's running installation.

AI activation requires BOTH `NOCODE_AI_ENABLED=1` and authenticated access: desktop token or an actually authenticated trusted web proxy. The proxy trust flag alone is not authentication. Current Docker config does not add that proxy. Keep the backend port inaccessible to untrusted clients. Do not bypass this gate to remove a disabled message. Once access is configured, save/test a provider in Settings > AI, then test Assist with a non-sensitive prompt. No provider key was supplied or live provider call made here.

## Validation and remaining gates

- Full frontend suite after target/context changes: 46 files / 299 tests passed.
- Production frontend build and TypeScript passed; targeted AI suite: 3 files / 14 tests passed.
- Additional server-note tests cover loading only the selected server, explicit sharing, saving with revision, editing disabling sharing and target switch isolation.
- SQLite smoke executed using actual migration DDL/UPSERT: idempotent schema, stale-write rejection, update and server deletion cascade passed. This is not Go/PostgreSQL integration.
- Go tests were written for bundled Markdown, invalid/oversized context, ordering/filtering, encrypted notes, server isolation, revision conflicts and cascade. Not executed: Go tooling and Docker permissions blocked.
- Required before release: gofmt, `go test ./...`, PostgreSQL migration, authenticated API tests, real-provider streaming and deployed UI checks.
- UI acceptance matrix: NCS OS/Aura/Material Web × light/dark, plus glass; chat-header target, Settings navigation, disconnected targets, per-server notes after reopening, consent reset, stale revisions, window resize and composer accessibility. Updated UI has not been visually verified because the new deployment is blocked.

## Phase 3 reconciliation

Diagnostics have now been consolidated into the main checkout using migration 7. Migration 6 remains server notes. Do not deploy or overlay the older `nocodeserver-phase3` snapshot. The integrated diagnostics feature remains default-off; full Auto is not implemented. See ai-phase-status.md.
