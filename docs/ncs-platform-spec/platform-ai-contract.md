# Platform AI admission — bounded P4 implementation

Platform configuration is separate from personal `ai_user_config` and profiles.
Migration v16 adds empty platform configuration/grant tables; it enables nothing,
assigns no users and seeds no provider. Operators must explicitly set an approved
HTTPS endpoint, model, key, eligibility and total request allotment. Platform
configuration requires explicit `NOCODE_AI_ALLOWED_HOSTS`. Keys are encrypted by
the existing cipher, never included in safe response DTOs or audit summaries.

Only explicit `profileId: "platform"` on chat/test selects platform credentials.
Requests must carry the current configuration revision; personal configuration
has no platform fallback. Model discovery rejects platform selection, and widget
drafts/execution continue to accept only their existing personal configuration.
Hosted advanced execution remains unavailable. No real provider calls were made
while implementing this change.

Allotments are cumulative lifetime request limits, not calendar windows or token
or cost budgets. A single SQL conditional update reserves one request against
the verified owned handler's user before provider dispatch or SSE headers. The
predicate checks active hosted user, current eligibility, remaining allotment,
enabled configuration and the exact loaded credential revision. Database errors
deny dispatch. Admission is the authorization boundary: disabling configuration
after admission does not cancel an already admitted provider request.

Provider errors, interrupted streams and cancellations are not refunded because
upstream work may already have incurred cost. Configuration changes, revocation,
restart and handler eviction never reset usage. Operators replenish by raising
the total; they cannot lower it below usage. Existing input/output bounds remain,
but precise monetary/token accounting and public paid-provider budget approval
are separate work.

Admin config/grant writes recheck the active platform-admin role in a serializable
transaction and commit a redacted audit entry with the mutation. CAS revisions
prevent stale administrative edits. Grants never supply identity to a request.
The companion HTTP implementation enforces session, Origin and expected-user
checks; requests cannot assert their own eligibility or consumed usage.

Added checks cover SQLite and optional disposable PostgreSQL last-credit races,
restart persistence, stale loaded revision, eligibility/user/admin revocation,
personal separation, encrypted/no-GET/no-audit keys, no refund after chat/test
failure, excluded paths, audit rollback and v16 migration rollback/preservation.
This worker has not run builds or tests; lead verification is required.

Hosted AI Settings and the chat model selector now offer an explicit Platform AI
choice. Selecting it loads only the safe availability endpoint, never personal
configuration or a key. Settings hides edit/discovery controls and labels tests
as consuming a request. Chat sends the explicit platform ID and revision, then
refreshes the request count. Exhaustion, unavailable/failed refresh, or a changed
provider blocks further sends; a changed provider requires a fresh chat instead
of silently reusing old context. Local selectors retain their existing behavior.
New UI checks use an HTTPS test origin and await lead execution.
