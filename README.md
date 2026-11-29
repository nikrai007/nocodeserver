<div align="center">

<img src="branding/nocodeserver-icon-1024.png" alt="NoCode Server" width="100" />

# NoCode Server

### Your Linux infrastructure. One visual workspace.

Connect over SSH. Explore files. Watch performance. Work across servers.

[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-2563eb?style=flat-square)](LICENSE)
[![Connection: SSH + SFTP](https://img.shields.io/badge/Connection-SSH_%2B_SFTP-0f766e?style=flat-square)](#architecture)
[![Runtime: Web + Desktop](https://img.shields.io/badge/Runtime-Web_%2B_Desktop-7c3aed?style=flat-square)](#choose-your-runtime)

[Get started](#quick-start) · [Product tour](#product-tour) · [Documentation](docs/README.md) · [Roadmap](docs/roadmap.md) · [Contribute](CONTRIBUTING.md)

</div>

![NoCode Server showing live CPU, memory, disk and network monitoring in its desktop workspace](docs/images/monitor-current.jpg)

<p align="center"><sub>Actual running web application · System Monitor · November 2026</sub></p>

**NoCode Server is a self-hosted, agentless control plane for Linux servers.** It brings SSH terminals, SFTP file management, live metrics and service operations into a desktop-style interface, available in a browser or through a Tauri desktop shell.

The target host keeps its existing operating system and tools. A Go backend manages SSH connections and encrypted credentials; the frontend provides a familiar workspace with windows, a dock and server-aware applications.

> **Project status:** Core server-management workflows are implemented. Natural-language control, app-level accounts, RBAC and deployment automation are planned. See [capabilities](#capabilities) and the [security boundary](#security-boundary) before evaluating a deployment.

## Why NoCode Server

| Design choice | What it means for your workflow |
| --- | --- |
| **Agentless by default** | Connect through SSH/SFTP without installing a NoCode Server agent on each target. |
| **A workspace for multiple hosts** | Keep server connections, files, terminal tabs and performance views together. |
| **Visual operations with terminal access** | Use familiar file and service controls, with a real shell when you need one. |
| **Self-hosted control plane** | Run the application on infrastructure you control, or use the local desktop runtime. |
| **Shared web and desktop foundation** | One Next.js interface and Go backend, with runtime-specific storage and local API protection. |

## Product tour

### 01 — Connect your infrastructure

Add a Linux host with its name, address, SSH port, username and authentication method. Test the connection, connect, then open the tools you need. Server identity follows each operation through a backend-owned `serverId`.

### 02 — See what is happening

System Monitor brings CPU, memory, disk and network usage into one overview, with dedicated resource, process and service views. Inspect resource pressure before opening a terminal or changing a service.

The hero screenshot above shows the current live monitoring workspace. Readings are illustrative snapshots of a running instance, not performance benchmarks.

### 03 — Work with remote files visually

![NoCode Server Files showing a remote Linux root directory with folder icons, favorites and navigation controls](docs/images/files-current.jpg)

Browse with icon or list views, use favorites, manage transfers, preview files and work with archives. Cross-server copy lets you move work between connected hosts without switching to separate SFTP applications.

### 04 — Drop into a real terminal

Open a terminal from the dock or from a folder in Files. xterm.js connects through a WebSocket-to-SSH PTY bridge, with server-scoped tabs, resizing and reconnect handling. Commands run with the permissions of the configured SSH account.

![NoCode Server terminal connected to a Linux server with live system information](docs/images/terminal-current.jpg)

## Interface showcase

<table>
  <tr>
    <td width="50%">
      <img src="docs/images/apps-current.jpg" alt="NoCode Server Applications launcher with server tools and desktop dock" />
      <br /><sub><b>Applications</b> — server tools in a desktop-style launcher.</sub>
    </td>
    <td width="50%">
      <img src="docs/images/folder-actions-current.jpg" alt="NoCode Server file context menu with terminal, desktop and favorites actions" />
      <br /><sub><b>File actions</b> — open a terminal, pin folders and manage remote content.</sub>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/images/monitor-current.jpg" alt="NoCode Server System Monitor displaying CPU, memory, disk and network charts" />
      <br /><sub><b>System Monitor</b> — live health and performance at a glance.</sub>
    </td>
    <td width="50%">
      <img src="docs/images/info-current-v2.png" alt="NoCode Server About screen with the compact Porteliq Ventures brand mark and project information" />
      <br /><sub><b>Project information</b> — product identity, ownership and source links.</sub>
    </td>
  </tr>
</table>

## Capabilities

| Area | Available in the current implementation | Boundary |
| --- | --- | --- |
| Server inventory | Add, edit, test, connect, disconnect and remove host records; multiple connections | Removing a record does not remove the remote server. |
| Monitoring | CPU, memory, disk, network, uptime, load, processes and systemd services | Metrics depend on remote command availability and permissions. |
| Terminal | Interactive SSH PTY, tabs, resize, reconnect, open from folder | Password and unencrypted private-key authentication; passphrase-protected keys are not supported yet. |
| Files | SFTP browsing, upload/download queues, rename, folders, copy/cut/paste, previews and cross-server copy | Uses the remote account's filesystem permissions. |
| Archives | Compress/extract ZIP, TAR variants and 7z | Corresponding utilities must exist on the target. |
| Text editing | Read and edit supported remote text files | 512 KiB limit; no sudo escalation. |
| Services and processes | Start/stop/restart systemd services and terminate eligible processes | Actions affect real workloads and require suitable host permissions. |
| Desktop shell | Tauri runtime, local Go sidecar, SQLite storage, update integration | Installer availability and signing depend on the published release. |
| AI, deployments, domains, databases, CLI/MCP | **Planned** | These are roadmap items, not shipped integrations. |

## Architecture

```mermaid
flowchart TD
    Browser["Browser · Next.js"] -->|HTTP / WebSocket| API["Go control plane"]
    Desktop["Desktop · Tauri + Next.js"] -->|Local authenticated API| API
    API --> Store["Encrypted credentials · PostgreSQL or SQLite"]
    API --> Pool["Per-server SSH connection pool"]
    Pool --> Terminal["PTY terminal"]
    Pool --> Files["SFTP files"]
    Pool --> Metrics["Metrics and service commands"]
    Terminal --> Hosts["Target Linux servers"]
    Files --> Hosts
    Metrics --> Hosts
```

**Credential flow:** credentials enter through create/update requests, are encrypted by Go with AES-256-GCM, and are stored as ciphertext. Subsequent operations identify the saved host by `serverId`; stored SSH secrets are not returned by list/get APIs. Decryption happens inside the backend for SSH authentication.

See the [architecture guide](docs/architecture.md), [desktop threat model](docs/desktop-security.md) and [storage design](docs/desktop-storage.md).

## Choose your runtime

| | Web / self-hosted | Desktop |
| --- | --- | --- |
| Interface | Browser + Next.js | Tauri WebView + shared Next.js UI |
| Backend | Go process, commonly deployed with Compose | Local Go child process |
| Storage | PostgreSQL | SQLite in the OS app-data directory |
| Credential encryption key | Operator-managed environment configuration | OS keychain preferred |
| Access boundary | Operator-protected UI **and** API | Loopback bind + per-launch local API token |
| Start here | [Getting started](docs/getting-started.md) | [Desktop guide](docs/desktop.md) |

Desktop packaging is implemented. Check [Releases](https://github.com/nikrai007/nocodeserver/releases) for actual published artifacts; source build instructions are available if no installer is listed.

## Quick start

Requires Git, Docker with Compose, Make and OpenSSL. Run on a trusted machine/network; the web API does not yet provide end-user authentication.

```bash
git clone https://github.com/nikrai007/nocodeserver.git
cd nocodeserver
make setup-env
```

Review `.env`, set your own `POSTGRES_PASSWORD`, and preserve the generated `NOCODE_CREDENTIAL_ENCRYPTION_KEY`. The checked-in defaults use `WEB_PORT=3000` and `HTTP_PORT=8080`; choose unused ports if needed. The screenshots were captured from a local instance using `3100` for the web UI.

```bash
make start
```

Open **http://localhost:3000** with the default configuration, then **add a server → test its SSH connection → connect → open Files, Terminal or System Monitor**.

The Compose configuration publishes both web and API ports. Keep both restricted to trusted access; protecting only the frontend does not protect the API. Full prerequisites, configuration and troubleshooting: [Getting started](docs/getting-started.md).

## Security boundary

The current web runtime is intended for a **trusted operator environment**. It does not yet include application login, MFA, SSO or RBAC. Anyone who can reach an unprotected API can manage stored servers. SSH host-key verification/pinning is also not implemented in the current SSH dialer.

Desktop adds a loopback-only API and a per-launch token. Credential encryption protects stored secrets, but does not replace API access control, SSH server identity verification or operating-system security.

Read [SECURITY.md](SECURITY.md) for the current trust model and private vulnerability-reporting instructions. Enterprise access controls and auditability are explicit [roadmap priorities](docs/roadmap.md).

## Roadmap

| Direction | Planned capabilities |
| --- | --- |
| Trust and access | App authentication, MFA/passkeys, RBAC/SSO, idle lock, host-key verification and audit trails |
| Assisted operations | Model-agnostic natural-language control, action previews, explicit approvals and incident summaries |
| Fleet workflows | Paired-server views, resumable transfers, folder synchronization and coordinated operations |
| Application lifecycle | Deployments, app catalogs, domains/TLS/DNS, database workflows, backups and restores |
| Extensibility | CLI/MCP, optional connectivity agent, alerts, session tooling and mobile ergonomics |

These are planned directions, not release commitments. The [roadmap](docs/roadmap.md) explains scope and completion criteria.

## Documentation

| I want to… | Read |
| --- | --- |
| Install and connect my first host | [Getting started](docs/getting-started.md) |
| Understand components and request flow | [Architecture](docs/architecture.md) |
| Build or run the desktop app | [Desktop integration](docs/desktop.md) |
| Understand credentials and local API protection | [Security policy](SECURITY.md) · [Desktop security](docs/desktop-security.md) |
| Back up desktop application data | [Desktop storage](docs/desktop-storage.md) |
| Build and distribute installers | [Release engineering](docs/releases.md) |
| Verify a change | [Manual QA](docs/manual-qa.md) · [Contributing](CONTRIBUTING.md) |
| Explore future direction and ecosystem references | [Roadmap](docs/roadmap.md) · [Credits](docs/credits.md) |

## Development

| Path | Responsibility |
| --- | --- |
| `apps/web/` | Shared Next.js interface, desktop workspace, Files and xterm.js terminal |
| `apps/server/` | Go API, SSH/SFTP, metrics, credential encryption and database adapters |
| `apps/desktop/` | Tauri shell, backend lifecycle, packaging and updater integration |
| `deploy/docker/` | Web deployment and development Compose definitions |
| `docs/` | Operator guides, architecture, release documentation and product captures |
| `branding/` | Canonical product identity and icon assets |

```bash
make test          # Web, Go and release-helper tests; Rust checks when available
make lint          # ESLint and go vet
make format-check  # Source formatting checks
make build         # Web and Go builds
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for prerequisites, development modes and review expectations. These are verification commands, not a claim that every platform has been tested or that CI is configured.

## Credits and ecosystem references

We acknowledge the maintainers of [Cockpit](https://github.com/cockpit-project/cockpit), [Termix](https://github.com/Termix-SSH/Termix), [1Panel](https://github.com/1Panel-dev/1Panel) and [Netdata](https://github.com/netdata/netdata) for their work in graphical administration, remote access, server workflows and infrastructure visibility.

The [credits guide](docs/credits.md) maps each reference to its relevant area and separately acknowledges the technologies used by this project. References do not imply affiliation, endorsement, integration or code reuse.

## Community and license

Built by **Nikhil Kumar · Porteliq Ventures**.

- **Bugs and feature requests:** [GitHub Issues](https://github.com/nikrai007/nocodeserver/issues)
- **Contributions:** [Contributing guide](CONTRIBUTING.md) and [Code of Conduct](CODE_OF_CONDUCT.md)
- **Security and project contact:** [porteliq@yahoo.com](mailto:porteliq@yahoo.com)
- **License:** [Apache License 2.0](LICENSE)

<p align="center"><sub>Your servers. Your data. Your workspace.</sub></p>
