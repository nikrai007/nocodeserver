# Roadmap

NoCode Server's direction is to make Linux operations accessible through a visual workspace, then add assisted workflows with explicit control over consequential actions.

**Everything below is planned unless linked from the current [capability matrix](../README.md#capabilities) as implemented.** This is a direction document, not a schedule or a release commitment. Completion criteria describe proposed acceptance expectations.

## Trust and access

| Planned capability | Intended outcome | Completion criteria |
| --- | --- | --- |
| Application authentication | Protect access to the web control plane | HTTP, WebSocket, download and media paths enforce the same authenticated session boundary. |
| MFA, passkeys and SSO | Stronger identity workflows | Enrollment, recovery, revocation and failure paths are documented and tested. |
| Roles and permissions | Scope access by host and action | Authorization is enforced in the backend, including cross-server operations. |
| SSH host-key verification | Verify target server identity | First connection, changed keys and revoked trust have explicit handling. |
| Audit history | Understand who did what and where | Host, actor, action, time and outcome are recorded without exposing secrets. |
| Idle lock | Protect unattended sessions | Unlock and reconnect behavior is consistent across tools. |

## Assisted operations

| Planned capability | Intended outcome | Completion criteria |
| --- | --- | --- |
| Model-agnostic assistant | Ask for operations in natural language | Provider setup and data boundaries are explicit; tools use structured, validated arguments. |
| Action previews and approvals | Review consequential actions before execution | Preview identifies the host, operation and expected impact; cancellation is supported. |
| Incident and log summaries | Explain operational symptoms | Summaries reference observed data and distinguish facts from inference. |
| Guided UI workflows | Make multi-step operations understandable | Progress, failures and recovery remain visible to the operator. |

## Fleet workflows

- Paired-host views for side-by-side metrics and terminal work.
- Folder synchronization with conflict rules, checksums and dry-run previews.
- Resumable transfers with progress, cancellation and partial-failure handling.
- Coordinated multi-host operations and secure connectivity across restricted networks.
- Optional pull-based connectivity agent for hosts that cannot be reached directly; SSH remains the default path.

Cross-server copy already exists. Continuous synchronization and resumability are separate planned features.

## Application and infrastructure lifecycle

| Area | Planned scope |
| --- | --- |
| Deployments | Git/webhook triggers, Dockerfile/Compose workflows, app catalog, preview environments and health-checked rollback |
| Domains and TLS | Reverse-proxy configuration, certificate issuance/renewal and DNS integrations |
| Databases and backups | Database provisioning, SQL tooling, scheduled exports, retention and restore verification |
| Diagnostics | Memory pressure, disk usage, cache analysis and actionable operational checks |
| Notifications | Threshold alerts through configurable external channels |
| Host hardening | Firewall and SSH controls, Fail2ban, integrity/security reporting |

## Extensibility and experience

CLI and MCP interfaces, broader API tooling, richer command navigation, session recording/sharing, and mobile-friendly workflows are planned. Existing keyboard shortcuts should be preserved as the interface grows.

## Propose a feature

Open a [GitHub issue](https://github.com/nikrai007/nocodeserver/issues) describing the operator's problem, example workflow, target hosts and failure cases. For security-sensitive changes, explain the trust boundary and required permissions. Report vulnerabilities privately through [SECURITY.md](../SECURITY.md).

[Project overview](../README.md) · [Documentation](README.md)
