# Image-only hosted installation

This is the source-free delivery path for AT-24. It does not establish AT-24
acceptance: registry publication, a fresh-host installation, public TLS/SMTP and
the browser ownership/expiry checks still need verification. Locally built
verification images are not published release artifacts.

Use `deploy/docker/docker-compose.hosted-images.yml` as a **standalone** file,
project `ncs-hosted-images`. Do not merge it with the source-build or legacy
compose files. Its project-scoped volumes and networks are separate from
`ncs-hosted-preview` and `nocodeserver`. No image build, source checkout, sibling
Authenticator directory, Node.js or Go installation is needed on the destination.
Docker with the Compose plugin is required; Python 3 runs the optional static
configuration check below.

## Release files and image requirements

The release publisher supplies these three configuration files alongside a
verified image-digest manifest:

- `docker-compose.hosted-images.yml`
- `hosted-nginx.conf.template` (the same reviewed template as the source install)
- `validate_hosted_images.py`

The operator installs them in a dedicated directory such as `/opt/ncs-hosted/`.
Verify their release checksums before use. The manifest must identify compatible
images for the host architecture; do not substitute a legacy web/server image.

Set these variables to full registry references ending in `@sha256:<digest>`:

| Variable | Required image contents |
| --- | --- |
| `NCS_WEB_IMAGE` | Hosted Next.js build with `NEXT_PUBLIC_NCS_AUTH_MODE=oidc` baked in |
| `NCS_SERVER_IMAGE` | Hosted Go server plus `/ncs-admin`, built with the hosted server Dockerfile |
| `AUTH_IMAGE` | Independent authenticator, its migrations and `scripts/register-client.mjs` |
| `NGINX_IMAGE` | Reviewed nginx image supporting the shipped TLS/template configuration |
| `POSTGRES_IMAGE` | Reviewed PostgreSQL 19 image; both independent databases use this image |

No registry or release digest is invented by this guide. Obtain actual published,
reviewed image references from the release publisher. Authenticate to a private
registry through the operator's normal credential mechanism. A runtime environment
variable cannot convert a legacy Next.js bundle into a hosted build.

## Fresh-host preparation

Keep a separate mode-0600 environment file, for example `/secure/ncs-hosted.env`.
Use the [hosted deployment configuration contract](hosted-deployment.md#operator-supplied-configuration)
for DNS, TLS, SMTP, identity registration and independent credentials. Image-only
installation replaces `NCS_RELEASE` with the five image references above and adds
`NCS_NGINX_TEMPLATE=/opt/ncs-hosted/hosted-nginx.conf.template`.

Also provide the three required SSH inventory settings
`NCS_SSH_ALLOW_CIDRS`, `NCS_SSH_DENY_CIDRS` and `NCS_SSH_ALLOWED_PORTS`.
There are no target defaults. Follow the
[hosted SSH target inventory](hosted-deployment.md#hosted-ssh-target-inventory)
instructions; private access requires explicit approval and protected
infrastructure requires an explicit deny inventory. A verified host key alone
does not authorize a target network.

Supply `NCS_TLS_DIRECTORY` containing the four certificate/key files named in the
template and `NCS_KNOWN_HOSTS_FILE` with independently verified SSH host keys.
All three host configuration mounts must be existing absolute paths; they are
mounted read-only. These files are operator configuration, not source directories.
Do not put repositories or unrelated private files inside the TLS directory.

Every password, encryption key, authenticator secret and SMTP credential comes
from this external operator configuration. The compose file contains no secret
fallbacks. Preserve `NOCODE_CREDENTIAL_ENCRYPTION_KEY` and `AUTH_SECRET` across
restarts and restores. Neither service reads the other service's database.

Before allocating ports, inspect TCP 443 (`lsof -nP -iTCP:443 -sTCP:LISTEN`) and
choose the explicit `NCS_HTTPS_BIND`; do not stop an existing listener. Check the
private Docker subnet does not conflict with another deployment. NCS and the
authenticator trust only the configured edge IP, not the whole subnet. Backend
ports remain unpublished. Keep access restricted during commissioning.
The image-only defaults are subnet `172.30.91.0/24` and edge `172.30.91.2`,
separate from the source template's defaults; override both together if needed.

## Render, pull and initialize

The following are operator instructions; this change did not execute them.
Run from the directory containing the release configuration files:

```sh
cd /opt/ncs-hosted
HOSTED_ENV=/secure/ncs-hosted.env
hosted() {
  docker compose --env-file "$HOSTED_ENV" -p ncs-hosted-images \
    -f docker-compose.hosted-images.yml "$@"
}
hosted config --quiet
hosted config --format json | python3 validate_hosted_images.py
hosted pull
hosted up -d ncs-db auth-db
hosted run --rm --no-deps authenticator npm run migrate
```

The validator consumes expanded configuration through stdin and prints only a
pass/fail message. It rejects build/develop/source dependencies, unexpected host
binds, non-digest images, backend port publishing and missing credentials. Do not
save or paste the rendered JSON: it contains expanded secrets. This check does
not contact registries, start containers, inspect image contents or prove runtime
readiness. Use `set -o pipefail` in shells that support it so a compose failure
also fails the pipeline.

Export the registered nonsecret `OIDC_CLIENT_ID` matching `NCS_OIDC_CLIENT_ID`
and exact `OIDC_REDIRECT_URI=https://NCS_HOSTNAME/api/auth/callback`, replacing
`NCS_HOSTNAME` with the actual configured host. Provision through the image's
operator command, then start the services:

```sh
hosted run --rm --no-deps -e OIDC_CLIENT_ID -e OIDC_REDIRECT_URI \
  authenticator node scripts/register-client.mjs
hosted up -d edge authenticator
# Verify HTTPS discovery and SMTP before starting NCS.
hosted up -d server web
```

Starting Go applies NCS schema migrations. Do not point a fresh project at an
existing production database or mount its existing volumes. For an intentional
import/upgrade, first complete the documented backup and disposable restore drill.
Dependency ordering does not replace readiness checks or validate issuer TLS.

After verified login, use the image-bundled `/ncs-admin` command for explicit
administrator bootstrap and deliberate legacy assignment, following the
[administrator instructions](hosted-deployment.md#administrator-and-legacy-ownership).
Use this guide's `hosted` function/project and a separately protected NCS-only
admin DSN. The command defaults to dry-run and never chooses the first login as
administrator. No source checkout is needed for these operations.

## Acceptance and upgrades

Before admitting users, verify fresh OTP even with an existing identity cookie;
callback replay rejection; two-user server, credential, AI and file isolation;
known/unknown/changed SSH keys; stale-tab account switching; terminal/HTTP-stream
closure on logout/idle expiry; and admin denial for ordinary users. Run these
through the actual HTTPS edge, not direct backend ports. Review the current
handoff's remaining host-network and load limits before public release.

Record image digests, release-file checksums and configuration alongside protected
backups. Follow the [backup and rollback procedure](hosted-deployment.md#backups-and-rollback)
using the image-only project name. Upgrades change the reviewed image references,
pull images and recreate this isolated stack after backup/compatibility review;
they do not build software on the host. Rollback must restore matching database,
icons and secrets where schema compatibility requires it. Never use `down -v`
as a rollback procedure.
