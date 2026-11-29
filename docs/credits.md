# Credits and ecosystem references

Open-source server tooling benefits from shared ideas and clear attribution. This page acknowledges the technologies used by NoCode Server and records relevant projects reviewed for its documentation and future product direction.

## Server-management references

| Project | Relevant work | Area worth studying |
| --- | --- | --- |
| [Cockpit](https://github.com/cockpit-project/cockpit) | A web-based graphical administration interface for servers | Task-oriented administration and a clear relationship between system state and operator actions |
| [Termix](https://github.com/Termix-SSH/Termix) | Self-hosted server management with remote-access, terminal and file-management capabilities | Host organization and keeping remote-work tools within a coherent workspace |
| [1Panel](https://github.com/1Panel-dev/1Panel) | A web-based Linux management panel with application and container workflows | Organizing application, website and infrastructure lifecycle tasks |
| [Netdata](https://github.com/netdata/netdata) | Infrastructure observability and real-time performance visibility | Resource dashboards, diagnostic context and making monitoring actionable |

These are ecosystem references, **not bundled integrations or a claim of historical code derivation**. They have different architectures, deployment models and licenses. Listing a project does not imply affiliation, endorsement, feature parity or that NoCode Server uses its code. The table records documentation research reviewed on 29 November 2026; upstream capabilities may evolve.

Thank you to their maintainers and contributors for advancing accessible infrastructure tooling.

## Technology acknowledgments

| Technology | Role in NoCode Server |
| --- | --- |
| [Next.js](https://github.com/vercel/next.js) and [React](https://github.com/facebook/react) | Shared web and desktop interface |
| [Tauri](https://github.com/tauri-apps/tauri) | Native desktop shell and application lifecycle |
| [Go](https://go.dev/) and [golang.org/x/crypto/ssh](https://pkg.go.dev/golang.org/x/crypto/ssh) | Backend services and SSH transport |
| [xterm.js](https://github.com/xtermjs/xterm.js) | Browser terminal rendering |
| [pkg/sftp](https://github.com/pkg/sftp) | SFTP filesystem operations |
| [Gorilla WebSocket](https://github.com/gorilla/websocket) | WebSocket transport |
| [pgx](https://github.com/jackc/pgx) and [PostgreSQL](https://www.postgresql.org/) | Web-runtime persistence |
| [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) and [SQLite](https://www.sqlite.org/) | Local desktop persistence |
| [Lucide](https://github.com/lucide-icons/lucide) | Interface icons |
| [Docker Compose](https://github.com/docker/compose) | Multi-service web deployment |

This is a readable overview, not an exhaustive software bill of materials. Exact dependency versions are defined in the relevant package manifests and lockfiles under `apps/`. Each dependency retains its own license.

## Project identity and assets

NoCode Server is maintained by **Nikhil Kumar / Porteliq Ventures**. Product branding is maintained in [`branding/`](../branding/). The current README screenshots are captures of the running NoCode Server web application; they are not screenshots of the reference projects above.

## Attribution policy

When incorporating code, documentation or assets from another project, record the source, retain required copyright/license notices and check compatibility before merging. A reference link does not replace a license obligation. This documentation update does not remove or supersede existing notices.

For corrections or missing attribution, contact [porteliq@yahoo.com](mailto:porteliq@yahoo.com).

[Project overview](../README.md) · [Apache-2.0 license](../LICENSE)
