# Security policy

NoCode Server stores credentials and can perform operations on connected Linux hosts. Its security boundary includes the control machine, HTTP/WebSocket API, credential store and SSH connection to each target.

## Supported versions

Security fixes are accepted against the default branch. There is no separate long-term support release or guaranteed security response SLA at this time.

## Report a vulnerability privately

Email **[porteliq@yahoo.com](mailto:porteliq@yahoo.com)**. Do not open a public issue, pull request or discussion with an unpatched vulnerability or sensitive details.

Include the affected commit/version, runtime (web or desktop), prerequisites, a minimal sanitized reproduction, expected versus actual behavior and potential impact. Use fictional hosts and accounts in examples. Do not attach passwords, private keys, tokens, database credentials, `.env` files or decrypted secrets.

The maintainer will coordinate reproduction, remediation and disclosure. This policy does not promise a response deadline or a bug bounty.

## Current trust boundaries

| Surface | Current behavior | Operator responsibility |
| --- | --- | --- |
| Web API | No built-in end-user login, SSO or RBAC | Restrict both UI and API to trusted operators. Protect WebSocket/media/download paths too. |
| Compose networking | Publishes web and API ports without loopback-only host binding | Review network exposure; do not assume a localhost URL makes the service local-only. |
| Desktop API | Loopback binding and a per-launch token | Protect the OS account and local machine. Same-user malware can access process memory. |
| SSH server identity | The current dialer's host-key callback accepts the presented key | Host-key verification is a known gap; do not treat encryption as verified server identity. |
| Remote operations | Execute with the configured SSH user's permissions | Use appropriately scoped accounts and review destructive actions. |
| Browser origins | Web mode reflects request origins; desktop has an allowlist | Origin handling does not replace authentication or authorization. |

The current web runtime is a trusted-operator control plane, not a multi-tenant service. Public exposure without an external access boundary is outside that model. Enterprise authentication, permissions and auditability are [planned](docs/roadmap.md).

## Credential handling

SSH passwords and private keys are encrypted with **AES-256-GCM** before storage. Web deployments use PostgreSQL; the default desktop runtime uses SQLite.

- The UI submits credentials on create/update requests.
- The backend encrypts credentials and returns public server fields only from list/get APIs.
- Subsequent operations resolve the target by the stored `serverId`.
- SSH authentication and decryption remain in Go, not in frontend code.
- Stored SSH secrets and desktop API tokens must not be persisted in browser `localStorage` or logs.
- Remote files, terminals and metrics must remain scoped to the correct server.

Web deployments load `NOCODE_CREDENTIAL_ENCRYPTION_KEY` from operator-managed configuration. Generate a 32-byte key represented as 64 hex characters with `openssl rand -hex 32`, or use `make setup-env` for a new environment. Never commit the real key. Preserve the existing key with its database; replacing it does not re-encrypt existing credentials.

Desktop prefers the OS keychain under `com.nocodeserver.desktop`. See [desktop storage](docs/desktop-storage.md) for backup and recovery details and [desktop security](docs/desktop-security.md) for token transport, origins and residual risks.

## Limits of encryption

At-rest encryption does not prevent an authorized or exposed API from using stored credentials. A compromised backend process or OS account can access decrypted material. Backups need protection, and the database and encryption key should not be distributed together without an appropriate access boundary.

## Security-sensitive contributions

Changes to authentication, origin handling, SSH identity, path/archive handling, command execution, credential storage or cross-server routing need explicit threat and failure-case analysis. Add meaningful tests for the security property being changed and document any migration or compatibility impact.

Never rely on unverified CI or hook claims. Contributors must run relevant checks and verify the repository's configured safeguards. Preserve all third-party license and copyright notices.

[Architecture](docs/architecture.md) · [Desktop threat model](docs/desktop-security.md) · [Contributing](CONTRIBUTING.md)
