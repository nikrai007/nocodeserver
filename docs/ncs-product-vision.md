# NCS product vision: personal and hosted workspaces

Recorded: 1 December 2026
> Expanded specification: [NCS Product Requirements & Architecture Specification](ncs-platform-spec/NCS-Product-Architecture-Specification.md). The expanded version records the subsequently confirmed 10-minute idle/fresh-OTP policy, hosted-only PWA, signup/sign-in and independent authenticator database. Use its decision register for current requirements.

Status: agreed product direction; future implementation reference, not a claim of delivered features.

## Immediate priority

Fix and validate the existing NCS functionality first. Discuss existing issues before starting the next architectural phase. Saving this document does not authorize implementing OTP, multi-user tenancy, admin panels or desktop packaging now. Do not treat future architecture as a prerequisite for every current bug fix.

## Product purpose

NCS gives people a desktop-like interface for managing their servers without remembering terminal commands or repeatedly switching to an external AI chat. Keep the existing NCS product and UI identity. Reusable WaveTerm functionality may be incorporated into NCS, but NCS must remain consolidated and must not depend on a separate donor checkout at runtime.

## Deployment modes

| Mode | Intended experience |
| --- | --- |
| Personal installation | A person installs NCS on their own system, configures their servers and AI providers, and uses their own environment. |
| Hosted platform | The platform owner hosts one NCS installation. Each person signs in and accesses only their own environment and resources. |
| Future packaged applications | Support a path to DMG/EXE and potentially APK or other application formats. Browser/Electron choices must not be treated as permanent product restrictions. Packaging, platform integration and testing remain separate work. |

## Identity and persistence

- Hosted users sign in with email and OTP. The OTP authentication layer is planned separately; it is not yet part of the agreed current repair scope.
- Persistent configuration belongs to a stable user/account ID, not merely a browser tab or short-lived session.
- Sessions determine current access. Logout, session expiry, container restart or normal rebuild/redeploy must not erase saved user configuration.
- Users must not repeatedly enter setup details after normal redeployment.
- The exact personal-installation onboarding/authentication mechanism remains to be designed. Do not assume personal installations must use the hosted OTP service.

## Each user's environment

Servers and connection credentials, personal AI providers/models, server-specific context, preferences, favorites/groups, and installed widgets/apps should be associated with their owner. If durable chat history is introduced, it also needs explicit ownership and retention controls.

A person may access only the servers and resources they own or are explicitly authorized to access. Another person's login must not reveal the previous user's configuration through the backend, browser storage, cached data, open windows or live subscriptions.

Encryption is required for stored credentials, but encryption alone does not establish isolation. Every resource query, write, file operation, SSH/terminal session, background job and live update needs authenticated ownership/authorization enforcement.

## AI configuration and chat experience

- The AI feature should normally be available without an obscure installation enablement step. No configured provider should lead to a clear setup action. Availability does not bypass authentication or execution permissions.
- Personal provider credentials are entered in NCS Settings, not collected in coding-agent conversations.
- Users may add multiple provider/model profiles with endpoint and API key configuration. Fetch available models where the provider supports discovery; retain a manual model-ID fallback.
- The NCS AI toolbar entry opens chat. Configuration remains in Settings.
- Chat provides model/profile selection and a target selector for general guidance or a particular server.
- The platform owner may optionally supply a default/free provider. Users retain the freedom to add their own providers. Platform credentials must never be exposed to users.
- Optional message attachments and persistent server notes are distinct. Context sharing should be explicit and understandable; server notes should be saved per owner and server.
- NCS product guidance belongs in backend-managed Markdown context files, including the established NCS AI context directory. Do not confuse product guidance with user notes or secrets.

## AI modes and execution

No AI model is installed on target servers. NCS connects to external providers and assists the person managing the server.

Assist gives explanations, commands and guidance for the user to review and run. Future agent/Auto/computer-use functionality must obey explicit target, folder and action permissions, including full access only when actually granted. Execution must be cancellable and auditable, with appropriate approval controls.

Fixed, approved read-only diagnostics must not be labeled as full Auto. Future computer use, AI-created widgets/apps, themes and wallpapers are possible extensions; their availability must not be assumed from this vision document.

## Platform administrator

Admin-only capabilities include platform-default AI configuration, SMTP and other platform settings, access policies, quotas, and operational logging controls.

An admin entry point may be separate, potentially through an identity-provider route such as Authentik. This is a navigation/integration option, not a finalized dependency. A separate URL does not grant authority: the backend must verify the administrator role. Do not assume administrators should automatically see users' private credentials or conversations.

## Storage and logging

- Keep one consolidated NCS codebase and a single application database; avoid introducing separate databases for each new feature.
- Preserve database contents and encryption keys during upgrades and redeployment.
- Distinguish operational logs, execution/audit records and optional chat history. Their retention and access requirements differ.
- Personal owners/platform administrators should be able to configure applicable log destination/path and retention. Ordinary hosted users must not choose arbitrary platform filesystem paths.
- User-facing activity views must be scoped to that user. Never log API keys, passwords or other credentials.
- Container output is not necessarily temporary, and an arbitrary file inside a container is not necessarily persistent. The actual deployment must explicitly define persistence and retention.

## UX and implementation principles

Use the existing NCS theme system across NCS OS, Aura, Material Web, and light/dark variants. Avoid putting provider setup, target selection, server notes, message attachments and platform administration into one overloaded panel. Verify window sizing, scrolling, labels, spacing and functionality in the real UI; distinguish automated checks from live verification.

Existing functionality must not regress. Adopt shared core services with deployment-specific identity/platform adapters where appropriate, rather than maintaining unrelated web and desktop products.

## Temporary implementation versus final product

The Basic-auth gateway/startup helper discussed during current repairs is a temporary single-owner deployment arrangement. It is not the final email/OTP login, user-isolation architecture, or admin system. Requests from a deployment agent for login credentials or a provider key are not the intended end-user product flow. Enter secrets through appropriate local setup or product controls, not project documents or source code.

The vision above is not fully implemented. Current test/deployment findings are recorded separately in ai-testing-and-next-level.md; check current code and runtime before making implementation-status claims.

## Later phase: evaluate before implementation

1. Verified identity contract and stable user model.
2. Safe migration of existing installation data to an explicit owner.
3. Ownership enforcement across database access, SSH pools, files, terminals, live updates and jobs.
4. Personal AI profiles versus platform defaults, plus backend-enforced admin roles.
5. Persistent preferences, logging/history controls and per-user resource limits.
6. Two-user isolation and session-revocation tests before public multi-user rollout.
7. Desktop packaging and platform-specific security/update tests.

Return to this roadmap after the existing functionality is repaired and validated. Scope each phase explicitly before implementing it.
