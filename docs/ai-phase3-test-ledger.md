> Consolidated into the main nocodeserver checkout on 2026-12-01. Execution uses migration 7; migration 6 remains server notes. Historical staging/test notes below describe pre-consolidation work and do not constitute current backend verification.

# Phase 3 implementation / test ledger

Updated 2026-11-30. PASSED means executed; WRITTEN means test source exists but was not run; PENDING means verification is still required. Source is staged in `NCS_Dev/nocodeserver-phase3`; the active redeploy checkout was not edited by this phase.

| Area | Evidence / required check | Status |
|---|---|---|
| Frontend regression | Full suite: 45 files, 293 tests | PASSED |
| Final typecheck | `npx tsc --noEmit`, including target identity display | PASSED |
| Final UI lint / approval tests | Targeted ESLint passed; DiagnosticsPanel 2/2 tests passed after final changes | PASSED |
| Offline font-fixture build | Next compilation, types and static generation completed; local mocked Google font response | PASSED for compilation only |
| Standalone deployment packaging | Snapshot dependency symlink caused 27 outside-root files to be excluded; clean dependency install/build required | PENDING; this build output is not deployable |
| Fixed catalog | `TestCatalogRejectsArbitraryCommands` | WRITTEN; Go unavailable |
| Owner scope / concurrent approval | `TestOneApprovalExecutesOnceAndScopesOwner` | WRITTEN; Go unavailable |
| Target/provider change / expiry | `TestApprovalRejectsChangedTargetProviderAndExpiry` | WRITTEN; Go unavailable |
| Encryption / audit / restart | `TestEncryptedOutputAuditAndRecovery` | WRITTEN; Go unavailable |
| Pending cancellation | `TestCancelPendingNeverRuns` | WRITTEN; Go unavailable |
| Explicit grants / host trust | `TestPolicyRequiresExplicitGrantAndPin`; diagnostic SSH tests | WRITTEN; Go unavailable |
| SQLite schema / insert / owner query / CAS | Python in-memory smoke using actual migration DDL and Store INSERT, including host/port/username fields | PASSED; SQL-only, not Go integration |
| Production build, normal fonts | Google Fonts DNS resolution failed | BLOCKED by network |
| Go formatting / compilation / race tests | Run gofmt on changed Go files, `go test ./...`, then relevant race tests | PENDING; no Go/gofmt or usable Docker socket |
| PostgreSQL | Apply migration 6 to disposable copy; verify existing records and encrypted output round trip | PENDING |
| Active cancel / shutdown / timeout | Controlled SSH server; interactive terminal must stay connected; truthful final state | PENDING |
| Host-key mismatch / reconnect | Wrong pin must fail; replaced pooled connection must invalidate review | PENDING |
| Limits / retention | Exercise output caps, concurrency saturation, hourly output/metadata cleanup and failures | PENDING |
| Proxy identity | Spoofed headers/direct backend denied; cross-principal list/get/approve/cancel denied | PENDING |
| UI on deployed app | Review/check/approve, server switch, reopen recent job, cancel, refresh failure and escaped output | PENDING |
| Live provider / Linux diagnostic | Disposable target after backend gates, with explicitly supplied provider credentials | PENDING; not executed |
| General Auto / mutations / widgets / computer use | Outside this narrowly scoped foundation | NOT IMPLEMENTED |

## After the current Phase 1/2 redeploy

1. Check web/backend health, preserved DB volume/key, existing server connections, Files navigation, editor, terminal and dashboard.
2. Check provider configuration save/test/delete, revision conflicts, stream cancellation, partial response retry and selected-context opt-in. Use credentials only through the intended settings flow.
3. Verify AI default-off and authenticated enablement; missing/invalid auth and disallowed origin/endpoint must fail. Confirm shared logs do not contain API keys, prompts or terminal content.
4. Current main checkout redeploy does not include staged Phase 3. Do not expect diagnostic routes/UI or migration 6 until source integration and a subsequent verified build.

## Before integrating / enabling Phase 3

Review the source delta against the then-current main checkout, preserving concurrent work. Install dependencies normally; exclude the snapshot node_modules symlink and build output. Run backend formatting/tests and SQLite/PostgreSQL migration checks, then authenticated UI and controlled SSH integration tests. Keep execution disabled until these gates pass. No production readiness claim is made by frontend tests alone.
