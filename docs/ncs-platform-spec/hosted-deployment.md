# Isolated hosted deployment template

For a host without source code, use the separate
[image-only installation](hosted-image-only.md). This document describes the
source-build template; do not combine the two compose files.

This is an **unbuilt, undeployed template**, not a production-readiness statement.
Lead validation passed nginx configuration syntax using `nginx:1.30.5-alpine`
and `docker compose config --quiet` with dummy environment values. Source review
confirmed the sibling build context, Docker COPY paths, `npm run migrate`, and
`node scripts/register-client.mjs` against the actual files/package scripts.
These checks do not establish image build success, live TLS/SMTP, proxy routing,
or production readiness. No redundant Python configuration mirror was added.
No existing production project, database, port, or environment file was changed.
Do not combine this compose file with another compose file. Review the release's
hosted startup gate and remaining acceptance work before starting it. The existing
single-operator deployment remains independent.

The standalone file is `deploy/docker/docker-compose.hosted.yml`, project
`ncs-hosted-preview`. Its images, networks and volumes have separate names. Only
the edge publishes TCP 443. API, Next.js, both PostgreSQL servers and the independent
authenticator publish no host ports. NCS and the authenticator have distinct
credentials, databases and volumes; they never query each other's database.

The authenticator image builds **sibling `Authenticator/` source**, not an NCS
copy. Its production default stays loopback; this container explicitly selects
`AUTH_LISTEN_HOST=0.0.0.0` on unpublished Docker networking. The deployment
Dockerfile copies only its manifests, source, public files and client-registration
script. The sibling `.dockerignore` excludes environment files, dependencies,
Git metadata, tests, temporary files, logs and private-key formats. Review the
remaining context before building; do not keep secrets under unrelated filenames.

## Network and proxy contract

Two distinct DNS hostnames and valid trusted TLS certificates are required.
Use ordinary DNS names without schemes, ports, paths, whitespace or template
syntax for `NCS_HOSTNAME` and `AUTH_HOSTNAME`. Both public DNS records point to the
chosen edge. Internal Docker aliases route the same HTTPS names back through
the edge, preserving issuer verification and TLS hostname validation.

Nginx routes NCS `/api/`, `/ws/`, `/healthz` and `/readyz` directly to Go; remaining NCS paths
go to Next.js. The authenticator hostname routes only to the independent service.
There is no Basic-auth gateway. Unknown virtual hosts reject TLS/HTTP requests.
Public `GET`/`HEAD /healthz` is process liveness; `/readyz` checks NCS database
connectivity with a two-second maximum and returns only 200 or 503 status data.
It neither allocates an owner runtime nor renews sessions. Database readiness
does not certify migrations, identity-provider/SMTP health, or remote SSH access.
The proxy preserves Origin and cookies, forwards WebSocket upgrades, overwrites
`X-Real-IP` and `X-Forwarded-For` with the socket peer, fixes `Host` and
`X-Forwarded-Proto`, and removes `Forwarded` and legacy NCS identity headers.

NCS trusts **only the edge's exact static IPv4 /32** through
`NCS_TRUSTED_PROXY_CIDRS`; it must reject missing/malformed `X-Real-IP` from that
peer. Other peers cannot assert client identity. The default private subnet is
`172.30.90.0/24`, edge `172.30.90.2`; choose an unused subnet and matching static
IP if these conflict. Never broaden trust to the entire Docker subnet. Do not
put another unreviewed proxy ahead of this edge: otherwise its address becomes
the apparent client address.

NCS login admission is a single-instance bounded policy: ten attempts per client
per minute, 120 globally per minute, sixteen concurrent login requests. It is not
a distributed or million-user limit. The independent authenticator now accepts
`AUTH_TRUSTED_PROXY_IPS`, set by compose to the edge's exact IP. It requires one
valid `X-Real-IP` from trusted peers, rejects duplicates/missing values, strips
alternative forwarding inputs, and supplies only its normalized `x-client-ip`
to Better Auth. Untrusted peers retain their socket address. The new boundary
and spoofing tests await lead execution; this acceptance blocker remains until
those checks and real edge rate-limit tests pass. Do not trust arbitrary headers.

Proxy access/error logs are disabled because upstream failures may otherwise
record callback codes in URLs. Application diagnostics remain available. Add
operational monitoring only with token/query redaction verified. Certificate
renewal, public SMTP deliverability, proxy syntax/startup, browser OTP navigation,
WebSocket idle closure, restore drills and load testing are still acceptance work.

## Operator-supplied configuration

Keep a mode-0600 environment file outside both repositories. It is consumed
explicitly by compose; do not reuse the legacy deployment's environment file.
Never paste expanded `docker compose config`, container environment inspection,
private keys or passwords into logs or tickets.

Required values:

- `NGINX_IMAGE`: reviewed official nginx version pinned by digest; no implicit
  latest tag is supplied. Nginx is the added edge component because the existing
  Basic gateway has no HTTPS virtual-host termination.
- `NCS_RELEASE`: unique release tag; `NCS_HTTPS_BIND`: explicit host bind IP.
- `NCS_HOSTNAME`, distinct `AUTH_HOSTNAME`, and `NCS_OIDC_CLIENT_ID`.
- `NCS_TLS_DIRECTORY`: absolute directory containing `ncs.crt`, `ncs.key`,
  `auth.crt`, `auth.key`; mounted read-only. Certificate files include their chains.
- `NCS_KNOWN_HOSTS_FILE`: existing absolute operator-verified SSH trust file,
  mounted read-only and readable by UID 65532. Verify host fingerprints using an
  independent trusted channel; an unverified `ssh-keyscan` result is not trust.
  Empty files deny all hosts. Known-host entries support nondefault ports and
  hashed names through the existing SSH library. Restart/recreate owner runtimes
  after approved trust changes; already-captured callbacks are immutable.
- Independent `NCS_DB_PASSWORD`, `AUTH_DB_PASSWORD`, `AUTH_SECRET` and
  `NOCODE_CREDENTIAL_ENCRYPTION_KEY` (64 hex characters). Keep the encryption key
  with protected backups; changing it makes existing encrypted credentials unreadable.
- `AUTH_DATABASE_URL`: authenticator-only PostgreSQL DSN targeting
  `auth-db:5432/authenticator`, user `authenticator`, matching `AUTH_DB_PASSWORD`.
  URL-encode password characters in the DSN. Never point this at NCS's database.
- `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`, `SMTP_USER`, `SMTP_PASSWORD`; production
  TLS/STARTTLS verification remains enabled and `AUTH_DEV=false`.
- `NCS_SESSION_ABSOLUTE_SECONDS`: explicit positive duration;
  `NCS_SESSION_IDLE_SECONDS` defaults to 600; `NCS_HOSTED_MAX_OWNERS` is 1–4096.
  These values are also what the read-only `GET /api/admin/policy` reports.
- `NOCODE_LOG_PATH` (optional): log to an operator-managed file instead of the
  container stream; `NOCODE_LOG_MAX_MB` (1–1024, default 10) and
  `NOCODE_LOG_BACKUPS` (0–20, default 3) bound rotation. Policy reporting exposes
  only `container`/`file` plus these numbers, never the path. Compose does not
  create or mount this file; provide and retain it yourself if enabled.
- `NCS_SSH_ALLOW_CIDRS`, `NCS_SSH_DENY_CIDRS`, `NCS_SSH_ALLOWED_PORTS`:
  required explicit SSH target policy, described below. Neither compose template
  supplies target networks or ports by default.
- `NOCODE_AI_ALLOWED_HOSTS`: explicit approved provider host policy for platform
  AI. Both hosted compose files pass it through with an empty default; blank
  prevents saving/enabling a platform provider. Supply the approved hostnames
  before configuring platform AI; no third-party provider is implicitly approved
  for this feature. This setting neither grants account eligibility nor initiates
  a provider request.

Compose derives the exact callback `https://NCS_HOSTNAME/api/auth/callback` and
issuer `https://AUTH_HOSTNAME/api/auth`. The web build bakes in
`NEXT_PUBLIC_NCS_AUTH_MODE=oidc`; changing runtime environment alone does not
change a built Next.js bundle. Existing web builds default to no hosted flag.

## Hosted SSH target inventory

Before startup, inventory the servers users are permitted to manage and the
infrastructure they must not reach. Supply comma-separated approved network CIDRs
in `NCS_SSH_ALLOW_CIDRS`, protected infrastructure CIDRs in
`NCS_SSH_DENY_CIDRS`, and individual permitted port numbers in
`NCS_SSH_ALLOWED_PORTS`. All three settings are mandatory. The Go startup policy
validates their contents; the image-only static validator checks their presence,
not their network semantics.
CIDRs must be canonical network ranges with host bits zero; IPv4-mapped IPv6
CIDRs are rejected. Ports must be unique decimal integers from 1 through 65535,
without leading zeros or range notation.

An allow entry of `0.0.0.0/0` or `::/0` is rejected. Private networks are allowed
only when explicitly included in the approved inventory. Loopback, link-local,
multicast and unspecified destinations remain prohibited even if an allow entry
covers them. Denies override allows; a deny `/0` is valid for deliberate deny-all.
Every resolved DNS address must pass both policies, not just the first answer.
The deny inventory must cover this deployment's host and
container infrastructure, databases, authenticator, management services and other
protected networks. Include relevant IPv4 and IPv6 ranges; do not treat the
intrinsic exclusions as a substitute for that inventory.

For notation only, the documentation networks `192.0.2.0/24` and `2001:db8::/32`
illustrate CIDR entries; `198.51.100.10/32` illustrates a single-host deny entry,
and `22,2222` illustrates a port list. These are explanatory examples, **not
executable defaults or a protected-infrastructure inventory**. Replace them with
independently reviewed targets and exclusions for the installation. No target is
automatically admitted because its hostname or SSH key appears in `known_hosts`.
Network policy and verified host-key trust are both required.

Do not broaden a policy to work around a failed connection. Review requested
targets against the inventory and change the external deployment configuration
deliberately; then recreate the server so it captures the updated policy. Neither
template makes provider requests or remote SSH connections merely by declaring
these settings.

## Explicit preparation and first start

Commands below are operator steps, **not executed by this change**. Run from the
NCS repository root after approval and required backups. Inspect TCP 443 before
assigning it (`lsof -nP -iTCP:443 -sTCP:LISTEN`); do not stop another listener.
Confirm the isolated subnet and volume names before creating anything.

```sh
HOSTED_ENV=/secure/ncs-hosted.env
hosted() {
  docker compose --env-file "$HOSTED_ENV" -p ncs-hosted-preview \
    -f deploy/docker/docker-compose.hosted.yml "$@"
}
hosted config --quiet
hosted build
hosted up -d ncs-db auth-db
hosted run --rm --no-deps authenticator npm run migrate
```

Provision the public OIDC client using the independent service's existing
operator command. Export the nonsecret client ID and exact callback first;
leave consent required unless its documented separate approval is granted.

```sh
hosted run --rm --no-deps -e OIDC_CLIENT_ID -e OIDC_REDIRECT_URI \
  authenticator node scripts/register-client.mjs
```

Bring up edge/authenticator, verify HTTPS discovery and SMTP on restricted
operator access, then explicitly start NCS. **Starting Go runs schema migrations**;
there is no separate NCS migration-only command in this template.

```sh
hosted up -d edge authenticator
hosted up -d server web
```

Dependency ordering is not a readiness guarantee: issuer discovery must succeed
before Go can serve. Do not remove authentication checks to bypass readiness
failures. Keep public access restricted until fresh OTP, callback, user isolation,
known/unknown/changed SSH host keys, browser/private-state cleanup and idle/logout
tests pass through the actual deployed HTTPS edge.

## Administrator and legacy ownership

No user becomes administrator automatically. After the intended person completes
verified login, independently verify their exact internal NCS user ID. Set
`NCS_ADMIN_DSN` privately to this project's NCS database DSN (container hostname
`ncs-db`). The bundled CLI does not infer a user by email and does not migrate.

```sh
hosted run --rm --no-deps -e NCS_ADMIN_DSN --entrypoint /ncs-admin server \
  --postgres-url-env NCS_ADMIN_DSN --action bootstrap-admin --user-id VERIFIED_INTERNAL_ID
# Review the dry-run result, then repeat that exact command with --apply.
```

Legacy records remain unassigned. For a backed-up, deliberately imported NCS
database, use `--action assign-legacy --user-id VERIFIED_INTERNAL_ID` with explicit
repeatable `--server-id`, `--profile-id`, `--widget-id`, and only if intended
`--copy-default-config`. Dry-run first, review each resource, then add `--apply`.
Never bulk-claim everything for the first login. No self-service lost-email
recovery is included. Only explicitly authorized detached jobs may outlive idle
logout; this deployment does not enable AI execution or infer detached permission.

## Account status and support contact

A platform administrator can disable, re-enable or revoke sessions for one exact
account from Settings → Administration (POST-only API under
`/api/admin/users/{id}/…`) or with the same `ncs-admin` binary. Every request
rechecks the `platform_admin` role, origin is enforced, and disable revokes that
account's sessions in the same transaction. Self-disable is refused and disabling
must leave at least one enabled administrator. Every change writes an
`admin_audit` row with the acting administrator ID (CLI actions record
`local-operator`); these rows contain IDs only, never contact details or secrets.

```sh
hosted run --rm --no-deps -e NCS_ADMIN_DSN --entrypoint /ncs-admin server \
  --postgres-url-env NCS_ADMIN_DSN --action disable-user --user-id VERIFIED_INTERNAL_ID
# Review the dry-run result, then repeat that exact command with --apply.
```

Support staff hold a separate explicit `support` grant (never inherited from
`platform_admin`). Their UI reads account status and, via
`GET /api/support/users/{id}/contact`, the provider-verified contact snapshot:
email, name, verification time and snapshot update time only. The snapshot is
captured from the OIDC provider's verified `email`/`name` claims on each login —
identity is still issuer+subject, email never links or merges accounts, and an
empty provider email preserves the prior snapshot. Accounts created before
schema 18 have no contact until their next verified login; there is intentionally
no backfill. Both reads are audited (`support.status-read`,
`support.contact-read`) and fail closed if the audit write fails. Support never
sees SSH credentials, provider keys, files, chat, terminal or sessions.
`GET /api/admin/policy` returns the effective session idle/absolute values and the
redacted log destination/retention described above; change policy through the
environment file and recreate the server, not from the UI.

## Backups and rollback

Before any upgrade/import, stop new writes and back up **both** databases, the
NCS icon volume, encryption key, independent authenticator secret, verified
known-hosts file, TLS material, release image digests and deployment configuration.
For an already-running isolated project, PostgreSQL dumps can be taken explicitly:

```sh
hosted exec -T ncs-db pg_dump -U ncs_hosted -d ncs_hosted -Fc > "$BACKUP_DIR/ncs.dump"
hosted exec -T auth-db pg_dump -U authenticator -d authenticator -Fc > "$BACKUP_DIR/auth.dump"
docker cp "$(hosted ps -q server):/icons" "$BACKUP_DIR/icons"
```

`BACKUP_DIR` must be an existing access-restricted backup location. Verify restore
to disposable databases before approving migration. Back up secrets through the
operator's protected secret mechanism, never through printed environment output.

Rollback means stop the isolated hosted services, retain their volumes, and
restore the matching pre-upgrade databases/icons plus encryption/auth secrets
under the previous reviewed images/configuration. Do not run an older binary
against a newer schema without an explicit compatibility review. Do not use
`down -v`, delete volume data, change existing production container names, or point
the old single-operator stack at the new hosted databases. A failed preview can
remain stopped while the independent existing production stack continues.
