# Phase 4 Browser and Phase 5 App Studio

Confirmed direction: Browser integration and AI-generated widgets, not Agent/Auto execution. Source stays in main NCS. Use the existing window/catalog/theme system and the existing encrypted database.

Phase 4: URL bar, explicit URL history navigation/reload, sandboxed external web frame, open-in-browser fallback, no NCS auth token/SSH bridge/proxy. External sites may reject embedding or require normal browser cookies; never bypass their frame restrictions. Native browser engine remains an adapter extension, not a reason to reject the current web capability.

Phase 5: declarative JSON widget document (text, metric, checklist, links), AI drafting using saved provider, deterministic validation before preview and installation, explicit install/update/uninstall, saved gallery and separate widget windows. No generated JavaScript, HTML, CSS, npm build or server tools. Metrics are supplied/static values, not invented live telemetry; checklist state is per-window only. Specifications persist encrypted in the same DB, migration 8. Shared installed widgets are visible to authorized installation operators; no tenant-isolation claim. This is a complete constrained-widget workflow, not a general-purpose code app builder.

Donor review: Wave frontend/app/view/webview/webviewenv.ts requires Electron preload/partition/focus APIs plus RPC/block metadata. Wave frontend/app/view/vdom/vdom.tsx depends on Jotai, Wave models, function bindings and a larger element vocabulary. These runtime stacks are not copied; new NCS adapters and a deliberately smaller schema implement the selected capabilities. Existing Wave attribution remains unchanged; no new copied donor source in these phases.

Release verification must separate source/unit evidence from unperformed Go/PostgreSQL/live-provider/browser checks.

## Implemented source

- Apps catalog now includes Browser and App Studio; existing dock defaults unchanged. Installed widgets appear under Your widgets and launch as distinct `widget:<id>` windows.
- Browser address validation allows HTTP(S), rejects credential-bearing URLs, executable/file/data schemes, the current NCS origin and common loopback targets. It keeps up to 50 explicitly entered addresses in window memory, offers previous/next/reload and an external link with noopener/noreferrer. External frame has scripts/forms only: no same-origin, parent navigation, popup, download or native/SSH bridge permissions; no NCS credential injection. Internal link navigation is deliberately not represented as browser-address history because cross-origin frames cannot expose it.
- App Studio supports a local editable checklist template and provider-generated JSON drafts, validation/preview, explicit installation/update, optimistic revision conflicts, reload, removal confirmation and opening installed definitions. AI drafting sends only the typed prompt to the saved provider, using existing endpoint policy, two-request concurrency limit and a 90-second provider deadline.
- WidgetView renders text using React escaping, static metric values, local checklists and user-clicked HTTP(S) links. There is no generated code execution, iframe document generation, HTML injection, style injection, filesystem/terminal bridge or package-build step. This restricted renderer, rather than an arbitrary-code sandbox, is the security boundary.
- `ai_widgets` (migration 8) persists encrypted definitions/revisions in the existing DB. Installation/update/delete use existing AI/auth/origin gates; installation currently therefore requires secure AI access even for manual templates. Definitions are installation-wide for authorized operators; do not store secrets in widget content. Fifty installed definitions maximum; 32 KB/schema limits per definition. Existing open widget views keep their snapshot after edits/removal; reopen to fetch current version.
- No donor runtime/import, new database, new logging sink, daemon or third-party dependency was added. Existing NCS Markdown guidance documents Browser and App Studio accurately.

## Verification — 2026-12-01

- Full frontend suite: **51 files / 323 tests passed**. Includes browser sandbox/navigation/fallback, safe URL policy, widget validation/UTF-8 limits, escaped script text, preview-before-install, AI draft not auto-installing, and catalog regression.
- TypeScript and targeted ESLint passed. Normal production frontend build passed.
- SQLite SQL smoke using actual migration and mutation queries passed: idempotent DDL, insert, stale-revision rejection and valid update. It is not a Go or PostgreSQL integration test.
- Backend tests authored: `TestWidgetSchemaRejectsExecutableContent`, `TestWidgetStoreRevisionAndEncryption`. Go/gofmt still unavailable; backend compilation/tests not executed. Do not claim production readiness.
- Live new UI preview attempted on free 127.0.0.1:3101: `listen EPERM`. Updated-screen browser verification is blocked until Docker rebuild/deploy. Docker socket access was already denied in this session. No real provider calls, generated installs on the running instance, remote server commands or deployments performed.

## Required post-rebuild checks

1. Run gofmt and `go test ./...` with the project's declared Go version; test migration 8 after migrations 6/7 on disposable SQLite and PostgreSQL databases, preserving existing data.
2. Rebuild both web/server from main with existing environment, ports, DB volume and encryption key. Do not use `down -v`. Keep diagnostics off until its separate gates pass.
3. Apps → Browser: enter a benign public site, previous/next/reload; inspect allowed frame permissions. For a frame-blocked site verify external fallback. Check light/dark NCS OS/Aura/Material Web and small-window scrolling.
4. App Studio: preview template with AI disabled; secure access is required to save/list. With authenticated AI access and configured provider, draft a non-sensitive checklist, review, install, find in Apps, open distinct widgets, update, stale-save rejection, remove, refresh and verify persistence after restart.
5. Confirm no prompt/spec/key contents in operational logs, no plaintext specs in DB, no script/HTML execution, no automatic server operations, and no live-metric claims for static values.

## Explicit capability boundary

Full Electron-equivalent browser behavior/native webview integration, automatic telemetry bindings, arbitrary full-code applications, remote app deployments, browser computer-use, generated wallpaper and unrestricted Auto are not implemented by these two scoped phases. Do not present them as available. The current implementation is external web preview plus a complete constrained declarative-widget workflow; future executable apps require separately tested build/runtime isolation and permissions.
