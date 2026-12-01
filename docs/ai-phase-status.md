# NCS AI phase consolidation

Scope: consolidate the documented Phase 1 Assist foundation, Phase 2 hardening/context UX and Phase 3 approved Linux diagnostics into this main checkout. Preserve latest Settings split, theme tokens, server notes and Markdown knowledge. Phase 3 remains disabled until backend/security checks pass. Auto, computer use and App Studio are future backlog, not completed phases.

Integration plan: copy only new diagnostic source/test files; merge main wiring and handler dispatch; retain migration 6 for server notes and use migration 7 for execution. Do not copy sibling dependencies or generated build outputs. A Docker build already in progress may omit edits made after its build-context snapshot: rebuild again after implementation completes.

## Final development state — 2026-12-01

| Scope | Source status | Verification |
|---|---|---|
| Phase 1: external Assist, encrypted provider, shared logging | Main checkout | Frontend checked; backend release gate pending |
| Phase 2: context selection, retry/cancel, settings separation, theme tokens | Main checkout | Full frontend regression passed |
| Follow-up: chat-header target, encrypted per-server notes, Markdown NCS knowledge | Main checkout; migration 6 | UI/unit tests and SQLite SQL smoke passed; Go tests pending |
| Phase 3: fixed approved Linux diagnostics, job state/audit, pinned isolated SSH transport | Consolidated into main; migration 7 | UI tests passed; backend/SSH tests written, not executed |
| Phase 4: Browser web preview | Main checkout | Frontend tests/build passed; live preview pending |
| Phase 5: declarative App Studio/widgets | Main checkout; migration 8 | Frontend tests/build passed; backend and provider verification pending |
| Full Auto, computer use, full-code app builder, native browser engine, wallpaper generation | Future backlog, not implemented | No completion claim |

There is no source/runtime dependency on `nocodeserver-phase3` or WaveTerm. The old snapshot remains historical only; build this main checkout. Shared encrypted database and common logger are retained. Phase 3 is default-off, single-backend only, with explicit operator/server grants and independently verified host-key pins. Do not enable it before backend tests and controlled SSH integration pass.

Validation: 48 frontend test files / 304 tests passed; TypeScript, targeted ESLint and the consolidated production frontend build passed. Combined SQLite DDL/insert/CAS smoke passed with server notes and execution tables together, preserving existing server records. A fake-runner active-cancellation regression test was added to the Go suite but cannot run here. Go/gofmt unavailable and Docker socket permission denied were rechecked this turn. PostgreSQL, native packaging and live-provider execution remain unverified.

Browser on localhost:3100 showed the deployed earlier UI correction: NCS AI opens chat; AI settings opens Settings > AI. Dark styling uses app colors. It still showed the older Chat target/context labels and disabled installation state, so the latest context and diagnostic integration is NOT yet verified live. Smaller windows now allow outer scrolling to prevent controls being clipped; final theme/resize matrix is pending the new build.

Rebuild both web and server from the completed main source, using the existing deployment environment, ports and DB volume/key. A build started before these edits will need a subsequent rebuild. Preserve data; no `down -v`. Runtime AI activation still needs actual authenticated access, not only a provider key or trusted-proxy assertion. No server actions or paid provider calls were performed.

Phase 4/5 update: see ai-phase4-5.md for exact implemented scope and limits. Current frontend suite is 51 files / 323 tests; earlier counts above refer to Phase 1–3 consolidation.
