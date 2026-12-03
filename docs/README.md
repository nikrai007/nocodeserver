# NoCode Server documentation

Operator guides, architecture and contribution references for the web and desktop runtimes.

## Two doc trees

- **`NoCode Server/docs/`** (one level above this repository) is the **consolidated, canonical** set: tech stack, architecture, conventions, and per-feature guides including Port Manager, AI surfaces, and the full API/data/config reference. Start there for a complete picture.
- **`docs/`** (this directory) holds implementation history, phase ledgers and release mechanics.

See **[DOCUMENTATION-MAP.md](DOCUMENTATION-MAP.md)** for the full cross-reference and the sync rules.

## Start here

| Audience | Recommended path |
| --- | --- |
| First-time operator | [Getting started](getting-started.md) → [Security policy](../SECURITY.md) → [Product tour](../README.md#product-tour) |
| Contributor | [Contributing](../CONTRIBUTING.md) → [Architecture](architecture.md) → [Manual QA](manual-qa.md) |
| Desktop developer | [Desktop integration](desktop.md) → [Storage](desktop-storage.md) → [Threat model](desktop-security.md) |
| Release maintainer | [Release engineering](releases.md) → [Microsoft Store packaging](microsoft-store-msix.md) |
| Product evaluator | [Current capabilities](../README.md#capabilities) → [Roadmap](roadmap.md) → [Ecosystem references](credits.md) |

## Documentation status

The root README describes the current product surface and clearly separates planned capabilities. The roadmap is directional, with no implied delivery dates.

[product-audit.md](product-audit.md) is a **historical, pre-change Phase 5 audit**. Its findings are context, not a list of confirmed current defects. [manual-qa.md](manual-qa.md) is a verification checklist; unchecked items are not evidence of passing tests. Some older phase documents describe earlier UI states. When a behavior differs, verify it against the current source and running build before changing user-facing claims.

## Product screenshots

The README uses actual web application captures taken on 29 November 2026:

| Asset | View |
| --- | --- |
| [monitor-overview.jpg](images/monitor-overview.jpg) | System Monitor overview with live resource graphs |
| [files-workspace.jpg](images/files-workspace.jpg) | Files browsing a Linux root directory |

The captures show interface behavior, not benchmarks or support guarantees. For new screenshots, use a clean workspace and exclude credentials, private file contents, host addresses and customer data. Do not present mockups as shipped functionality.

## Keeping docs accurate

Update the relevant guide in the same change as product behavior. Verify commands against the Makefile and configuration files, use repository-relative links, and keep implemented features separate from proposals. Preserve upstream licenses and attribution when incorporating third-party material.

[Back to project overview](../README.md)
