# NCS Documentation Map

Two doc trees exist. They are complementary — this file is the bridge so neither drifts silently.

## 1. `NoCode Server/docs/` — consolidated, canonical

Pick this tree first. It is written to be read end-to-end by a person or an AI agent.

| Doc | Use it for |
| --- | --- |
| `README.md` | orientation, reading order, golden rule |
| `01-tech-stack-guidebook.md` | languages, frameworks, versions, package layers |
| `02-architecture-guidebook.md` | runtime modes, data flow, security model, diagrams |
| `03-code-and-theme-conventions.md` | code style, theme tokens, testing gates, React lint traps |
| `04-enhancement-backlog.md` | what is deliberately not built, with status updates |
| `05-upgrade-change-log.md` | before → after record |
| `06-folder-storage-and-logs.md` | where data and logs live |
| `07-credits-and-inspiration.md` | upstream attribution |
| `08-application-deployment-architecture.md` | deployment reality vs target design |
| `09-files-explorer-favorites.md` | Files explorer behavior |
| `10-desktop-editor-and-file-handlers.md` | editor, app catalog, open-with |
| `11-material-web-appearance.md` | Material Web appearance |
| `12-ui-ux-visual-audit.html` | rendered visual audit |
| `13-port-manager-and-reverse-proxy.md` | **Port Manager, managed services, routes, TLS** |
| `14-ai-assist-diagnostics-and-studio.md` | **all AI surfaces** |
| `15-api-data-model-and-configuration.md` | **routes, tables, env vars** |

## 2. `docs/` (this directory) — implementation history

These are working notes written during development. They record intent, decisions and verification at a point in time. They are useful for *why*, but the consolidated tree is more likely to be *currently* right.

| File | Keep because |
| --- | --- |
| `architecture.md` | original architecture scan and diagram conventions |
| `getting-started.md` | install/run instructions |
| `roadmap.md` | planned direction |
| `releases.md`, `microsoft-store-msix.md` | packaging and release mechanics |
| `manual-qa.md`, `product-audit.md` | QA checklists and audit findings |
| `desktop.md`, `desktop-security.md`, `desktop-storage.md` | Tauri shell details |
| `credits.md` | upstream attribution |
| `readme-presentation.md` | README presentation notes |
| `ai-assist-context.md`, `ai-phase-status.md`, `ai-phase1.md`…`ai-phase4-5.md` | AI phase intent, scope limits, verification ledger |
| `ai-provider-profiles.md` | profile/discovery decisions and blockers |
| `ai-testing-and-next-level.md` | latest AI verification ledger + known blockers |
| `ai-ui-correction.md` | AI UI fixes |
| `ncs-product-vision.md` | product direction |
| `ncs-platform-spec/NCS-Product-Architecture-Specification.md` (+ `.docx`, `assets/`) | full PRD/architecture spec and its build script |
| `workloads-validation/*.png` | Port Manager UI evidence screenshots |

## 3. Sync rules

1. **Behaviour change** → update the consolidated doc that owns it (see the map in `NoCode Server/docs/03-code-and-theme-conventions.md` §9), then add or amend the phase note here if one exists.
2. **New API route, table or env var** → `NoCode Server/docs/15-api-data-model-and-configuration.md` is mandatory.
3. **Verification claim** → record the command and the actual result. Distinguish "authored a test" from "ran a test". This repo's phase notes consistently separate source evidence from executed evidence; keep that discipline.
4. **Never** restate a version number, table count or route list in two places unless both are updated in the same change. Prefer a link.
5. `MRD/` is historical. Do not add to it or cite it as current.

## 4. Current snapshot (2026-12-02)

- Active code: `apps/web` (Next.js 16.4.6 / React 19.3.1), `apps/server` (Go 1.27.4), `apps/desktop` (Tauri 2).
- Schema migration level: **9**.
- Verified: `go vet ./...` clean, `go test ./...` **13 packages** pass, `npm test` 51 files / 326 tests pass, `tsc --noEmit` clean, `npm run lint` 0 errors (4 pre-existing warnings: 2 × `no-img-element` in `AboutApp.tsx`, unused `APP_META` in `FilesSidebar.tsx`, ref-in-cleanup in `Dock.tsx`).
- `gofmt -l` reports `internal/api/web_gateway.go` and `cmd/server/execution.go`; both are **pre-existing** formatting debt (the `HEAD` versions are already unformatted).
- Auth model changed 2026-12-02: verified identity now travels in the request context (`api.RequestIdentity`), set by the desktop token middleware or `WithWebGateway`. A forged `X-NCS-Operator` header no longer authorizes anything. See `NoCode Server/docs/14-…` §5.2.
- Deployed container on `127.0.0.1:3100` answers `401` at the Basic-Auth gateway; the UI behind it was **not** re-verified after the latest source edits.
