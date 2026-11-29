# Contributing to NoCode Server

Help make everyday Linux operations clearer, safer and easier to manage. Focused fixes, reproducible bug reports, documentation improvements and thoughtful feature proposals are welcome.

## Before you start

- Read the [project overview](README.md), [architecture](docs/architecture.md) and [roadmap](docs/roadmap.md).
- Follow the [Code of Conduct](CODE_OF_CONDUCT.md).
- Report vulnerabilities privately through [SECURITY.md](SECURITY.md).
- Discuss substantial architecture or product changes in an issue before implementation.

Planned modules such as AI control, CLI/MCP and optional agents are not existing features. Keep their implementation out of unrelated fixes.

## Development environment

| Work | Prerequisites |
| --- | --- |
| Docker web runtime | Git, Docker + Compose, Make, OpenSSL |
| Web source and checks | Node.js/npm compatible with `apps/web/package.json` and its lockfile |
| Go source and checks | Toolchain matching `apps/server/go.mod` (currently declares Go 1.27.4) |
| Interactive Docker development | LazyDocker, in addition to the Docker prerequisites |
| Desktop | Rust/Cargo and platform-specific Tauri prerequisites, plus web and Go toolchains |

Use the committed manifests as the authority for toolchain/dependency requirements. Do not silently downgrade versions to make a local environment pass.

```bash
git clone https://github.com/nikrai007/nocodeserver.git
cd nocodeserver
make setup-env
```

Review `.env`, replace the example database password and choose unused ports. Default web/API ports are `3000/8080`. See [getting started](docs/getting-started.md) for the access boundary and first connection.

| Command | Purpose |
| --- | --- |
| `make start` | Build and run the web stack in the background |
| `make dev` | Start the development stack and LazyDocker; exit removes containers while preserving the database volume |
| `make desktop-dev` | Run Tauri with the shared UI, local Go backend and SQLite |
| `make help` | List supported Makefile targets |

## Architecture rules

| Layer | Keep here |
| --- | --- |
| `apps/web/` | Presentation, user interactions and runtime-aware API clients |
| `apps/server/` | SSH/SFTP, credentials, HTTP/WebSocket handlers, metrics and storage |
| `apps/desktop/` | Native shell, local backend lifecycle and packaging |

Keep SSH and credential decryption in Go. Use runtime helpers instead of hard-coding API origins. Resolve host operations through stored server IDs, and test that one host's files, credentials and metrics cannot leak into another host's context.

Read any directory-specific `AGENTS.md` before changing files in its scope.

## Change workflow

1. Create a focused branch from `main`, such as `fix/terminal-reconnect` or `docs/first-connection`.
2. Implement the change and update its documentation together.
3. Run checks appropriate to the affected behavior.
4. Review the diff for accidental files, sensitive data and unrelated edits.
5. Open a pull request explaining the problem, resulting behavior and verification.

Use conventional commit subjects such as `fix: preserve host selection after reconnect` or `docs: clarify desktop storage`. Keep subjects concise and never put secrets in commit messages.

## Verification

```bash
make test
make lint
make format-check
make build
```

`make test` runs web and Go tests plus release-helper checks, and runs Rust checks when Cargo is available. For desktop lifecycle/authentication changes, also run `make desktop-e2e`. Source formatting can be applied with `make format`.

For UI changes, exercise the relevant cases in [manual-qa.md](docs/manual-qa.md), including empty, loading, failure, disconnected and permission-denied states. Avoid tests that merely repeat implementation details.

For documentation-only changes, check links, commands, feature claims and rendered Markdown. Include clean screenshots when they clarify behavior. There is no need to claim unrelated application tests passed.

If a check cannot run, record the command and reason. Do not describe unexecuted checks as passing. Inspect actual repository automation before relying on hooks or CI.

## Pull request expectations

Describe:

- **Problem and outcome:** what a user encounters and how the change improves it.
- **Scope:** relevant components, compatibility and migration impact.
- **Validation:** checks actually run, manual scenarios and any blocked validation.
- **Risk:** security boundaries, failure behavior and rollback considerations when relevant.

Keep the PR focused. Supply before/after screenshots for meaningful interface changes and exclude private infrastructure details. Use a repository PR template when one is available.

## Style and privacy

Use `gofmt` for Go and the repository's Prettier/ESLint configuration for TypeScript. Prefer existing UI components, clear errors and small package interfaces. Keep tokens, keys and plaintext credentials out of logs and error messages.

Use fictional values such as `203.0.113.10`, `web-01.example.test` and `deploy` in examples. Never commit `.env`, database exports, private keys, access tokens, customer data or private host details.

## Attribution

Retain upstream license and copyright notices when incorporating third-party material. Update [credits](docs/credits.md) for meaningful new references or technologies; a credit link does not replace required license notices.

Questions: [GitHub Issues](https://github.com/nikrai007/nocodeserver/issues) or [porteliq@yahoo.com](mailto:porteliq@yahoo.com).
