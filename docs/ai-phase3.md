> Consolidated into the main nocodeserver checkout on 2026-12-01. Execution uses migration 7; migration 6 remains server notes. Historical staging/test notes below describe pre-consolidation work and do not constitute current backend verification.

# Phase 3 — approved diagnostics execution foundation

Source is now integrated into the main NCS_Dev/nocodeserver checkout. The older snapshot is historical and must not be deployed or copied over main. No live server actions or provider calls are authorized by implementation tests.

Scope: AI proposes a small plan of fixed read-only Linux diagnostic capabilities. The user reviews exact rendered commands and approves once. No arbitrary shell strings, sudo, file mutation, service restart, deployment, user creation, or computer-use. This is limited execution, not unrestricted Auto.

Security boundaries:
- Feature disabled by default; Assist unchanged.
- Existing request authentication stays outermost. Desktop principal is a fixed local operator behind its local token; web principal comes only from a configured trusted authenticated reverse proxy. Proxy must strip/overwrite the identity header and block direct backend ingress.
- Explicit administrator grants map principals to server IDs. No self-grant API. Permissions are a deployment policy, not model output.
- Approval is bound to principal, server identity/config revision, provider revision and a server-generated plan ID/digest; expires after five minutes. One database compare-and-swap claims execution. Duplicate approvals never execute twice.
- Same application DB stores plan/job state and metadata audit. Plan objectives/outputs are not logged; result output is encrypted with the existing credential cipher. No Wave process or second database.
- Server connectivity and immutable connection identity checked again immediately before execution. The active pool supplies a captured connection identity and credentials; each action opens its own host-key-pinned SSH transport. Cancellation closes only this owned transport, not the interactive terminal. No credential-loader fallback or automatic target replacement is allowed.
- Bounded action count, duration, output, concurrency. Cancellation closes the SSH session and requests termination; it cannot guarantee termination of remote descendants. No automatic retries or rollback claims.
- On backend restart, running jobs become interrupted (not success), pending approvals expire; no auto-resume. Existing result ciphertext expires after hourly retention cleanup (output: one day; plan metadata: seven days; audit: thirty days); audit records remain metadata only with bounded retention.

Release gates: backend compilation/tests, PostgreSQL migration and simulated SSH integration must pass before enabling. Native/browser/live execution unverified unless explicitly recorded in the test ledger.

## Delivered source

- Backend: `internal/execution` owns the fixed catalog, administrator policy, durable plans, single-use approval, cancellation, recovery and retention. Migration 7 extends the existing application database.
- SSH: `internal/ssh/diagnostic.go` captures connected-target identity and opens an isolated transport requiring an administrator-supplied SHA256 host-key pin. The pre-existing interactive SSH host-key behavior was not changed; diagnostic trust must not be inferred from it.
- API: `internal/ai/execution.go` provides capabilities, plan creation/list/get, approve and cancel. `cmd/server/execution.go` wires identity, policy, provider revision and SSH runner.
- UI: `DiagnosticsPanel.tsx` adds objective entry, exact command and SSH target review, an explicit review checkbox, one-time approval, cancellation, polling, output and recent jobs. Target/provider changes invalidate the current review. Closing the panel does not cancel a job.
- Provider receives the diagnostic objective; job output is not automatically sent back. Commands come from a fixed server catalog, never directly from model-produced shell text.

## Enablement contract

Keep `NOCODE_AI_EXECUTION_ENABLED=0` until release gates pass. Existing AI enablement/authentication/endpoint policies still apply. To enable later, configure `NOCODE_AI_EXECUTION_POLICY` as JSON with `grants` (principal to server-ID arrays) and `hostKeys` (server ID to independently verified SHA256 host-key fingerprint). Local authenticated operator identity is `desktop`. Web identity requires `NOCODE_AI_EXECUTION_PRINCIPAL_HEADER` from an authenticated proxy that overwrites client values and prevents direct API access. The trusted-proxy flag does not implement authentication.

Limits: four actions, fifteen seconds per action, sixty seconds per job, two concurrent jobs, 32 KiB per-action and 64 KiB total captured output. Available diagnostics: system info, disk usage, memory usage, uptime and a narrowly validated systemd service status. Linux command paths/systemd availability must be checked on supported target distributions.

This implementation assumes one backend process; do not enable on multiple replicas without distributed job ownership/recovery design. It does not implement a general multi-tenant authorization system. Runtime policy changes require a backend restart. Cancellation closes transport; remote process termination is not guaranteed.

## Integration status

Source has been consolidated into the main checkout, preserving Settings > AI, theme tokens, server notes (migration 6), and Markdown knowledge. Execution tables use migration 7. No sibling dependency, Wave daemon or extra database is introduced. The historical snapshot is not the build source.

Frontend regression tests/types/lint pass. Backend compilation, gofmt, Go tests, PostgreSQL and controlled SSH integration remain pending because Go tooling and Docker access are unavailable in this session. Keep execution disabled until these gates pass. Consult ai-phase-status.md for current evidence; earlier test-ledger staging notes are historical.
