# Hosted core app visibility (AT-09)

The existing authenticated `/api/preferences` document includes `hiddenApps`, a
required array on PUT and an array on GET. It is scoped to the verified account's
workspace, not a server ID. Allowed IDs are `browser`, `studio`, `servers`,
`dashboard`, `files`, `terminal`, `editor`, `applications`, `domains`, `databases`,
and `settings`. Unknown IDs, duplicates, non-string entries, null, and missing
PUT fields are rejected. Visibility never removes or changes app permissions.

Existing v15 database documents without this field read as `hiddenApps: []`.
Reads preserve the stored document and revision; the next successful conditional
PUT persists the normalized document. Unknown fields remain invalid. This uses
the existing owner-keyed JSON row, session/Origin/expected-user checks, 64 KiB
body limit, and revision conflict handling; no schema migration is required.
Legacy local per-server hidden-app storage remains unchanged.

Backend regression checks cover SQLite and optional disposable PostgreSQL reads
of the old document shape, unchanged revision/storage on read, CAS updates,
cross-owner defaults, strict PUT shape, and unknown legacy fields. Added checks
have not been run by this worker; lead verification remains required. Full AT-09
acceptance also requires the hosted UI hide, reload, restore, and second-account
flow, including safe handling of preference fetch/save failures.
