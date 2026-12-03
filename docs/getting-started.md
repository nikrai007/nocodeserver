# Getting started

Run NoCode Server on a trusted machine, connect a Linux host over SSH, and manage it from the desktop workspace.

## 1. Choose a runtime

| Runtime | Requirements on the control machine |
| --- | --- |
| Web with Docker | Git, Docker Engine/Desktop with Compose, Make and OpenSSL |
| Desktop from source | Node/npm, the Go toolchain required by `apps/server/go.mod`, Rust/Cargo and the platform's Tauri build prerequisites |
| Packaged desktop | A compatible published installer; no separate Docker, PostgreSQL or language toolchain required to run it |

For installer availability, check [Releases](https://github.com/nikrai007/nocodeserver/releases). Packaging support in source does not mean every installer is published or signed. See [desktop.md](desktop.md) for build and platform details.

## 2. Prepare the web deployment

```bash
git clone https://github.com/nikrai007/nocodeserver.git
cd nocodeserver
make setup-env
```

`make setup-env` creates `.env` from `.env.example` when needed and generates an encryption key if the field is empty. Review the file before starting:

| Setting | Purpose | Action |
| --- | --- | --- |
| `WEB_PORT` | Browser-facing port; template default `3000` | Choose an available port. |
| `HTTP_PORT` | Published API port; template default `8080` | Restrict access along with the UI. |
| `POSTGRES_PASSWORD` | PostgreSQL authentication | Replace the example value. |
| `NOCODE_CREDENTIAL_ENCRYPTION_KEY` | AES key for stored SSH secrets | Preserve securely; do not regenerate for an existing database. |
| `NEXT_PUBLIC_API_BASE` | Optional explicit browser API origin | Leave unset for the normal same-origin Compose path. |

For the `3100/8181` layout used by the local demo, set `WEB_PORT=3100` and `HTTP_PORT=8181` in `.env`. Defaults in a fresh checkout remain `3000/8080`.

> **Single-operator secure variant:** `deploy/docker/docker-compose.ai-secure.yml` (started with `deploy/docker/start-ai.py --env-file .env`) publishes **only** `127.0.0.1:${WEB_PORT:-3100}`. The Go server then acts as an HTTP Basic-auth gateway in front of both the UI and the API, so there is no separate host API port. That is the layout currently running on this machine; `:8181` is not published there.

> **Access boundary:** The base Compose file publishes web and API ports without a loopback-only host binding. The web API has no end-user login/RBAC. Use a trusted, access-restricted environment and protect both endpoints; a login page in front of the frontend alone is insufficient. Read [SECURITY.md](../SECURITY.md) before deploying beyond your machine.

## 3. Start and inspect

```bash
make start
make docker-ps
```

`make start` builds the images and runs the web, Go API and PostgreSQL services in the background. Open `http://localhost:3000`, or the port you configured.

For logs:

```bash
make docker-logs
```

Do not publish raw logs without checking for secrets and private infrastructure details.

## 4. Connect a target host

The target needs a reachable SSH service and a valid Linux account. SFTP must be available for file operations. Metrics and specialized operations depend on the host's existing tools: `/proc`, filesystem utilities, systemd for services, and archive utilities for the formats you use. No NoCode Server agent is installed.

1. Open **Servers** and add a host.
2. Enter a recognizable name, address, SSH port, username and supported authentication method.
3. Save the record and test the connection.
4. Connect, then open **System Monitor**, **Files** or **Terminal**.
5. Check the selected host before making changes.

Use an account with only the permissions needed for your work. File editing does not add sudo privileges. Password and unencrypted private-key authentication are supported; passphrase-protected private keys are not supported yet. SSH host-key verification is a current limitation, detailed in the security policy.

## 5. Use the workspace

| Task | Where to start |
| --- | --- |
| Inspect resource usage | System Monitor → Overview or a dedicated resource section |
| Browse remote directories | Files → server and folder |
| Open an interactive shell | Terminal, or the folder action in Files |
| Move data between hosts | Files → cross-server copy with both hosts connected |
| Manage a service | System Monitor → Services; verify host and service before acting |

For a visual introduction, see the [product tour](../README.md#product-tour).

## Desktop development

With the source toolchains and Tauri prerequisites installed:

```bash
make setup-env
make desktop-dev
```

The default desktop backend uses SQLite and a loopback API with a per-launch token. PostgreSQL is optional for compatibility testing:

```bash
make desktop-db
NOCODE_STORAGE=postgres make desktop-dev
```

See [desktop integration](desktop.md), [desktop storage](desktop-storage.md) and [release engineering](releases.md).

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Web port already in use | Choose another `WEB_PORT`; check the API port as well. |
| UI cannot reach backend | Inspect service status/logs and API origin configuration. Compose uses `SERVER_INTERNAL_URL` for internal routing. |
| SSH authentication fails | Verify username and auth method; check whether the private key needs a passphrase. |
| Connection times out | Confirm hostname, SSH port, routing and firewall reachability from the **Go backend host**. |
| File operation is denied | Inspect the SSH account's permissions on the remote path. |
| Extraction fails | Check archive integrity, free space and the required target utility. |
| Services or metrics are unavailable | Confirm Linux/systemd/tool availability and account permissions. |
| Stored credentials cannot decrypt after migration | Restore the matching encryption key with the database; a new key cannot decrypt old ciphertext. |

## Data and maintenance

Back up the PostgreSQL data and protect the matching encryption key separately. For desktop backups, follow [desktop-storage.md](desktop-storage.md). Never commit `.env`, database copies, private keys or tokens. Application inventory backups and backups of workloads on managed servers are different responsibilities; automated remote-workload backups are planned.

[Documentation index](README.md) · [Security](../SECURITY.md) · [Contributing](../CONTRIBUTING.md)
