# NCS AI chat and Settings correction

Scope: toolbar entry is NCS AI and always opens chat. Provider configuration belongs only to Settings > AI. All AI surfaces use existing application theme tokens across NCS OS, Aura and Material Web, light/dark. Disabled backend states must explain that setup is unavailable without dumping deployment flags into chat. Authentication gates are preserved; a provider key does not enable an unauthenticated deployment.

Settings saves/removals notify open chats to abort stale responses, clear old history and reload the saved revision. No keys in browser persistence, logs, or notifications. Existing server-bound context and manual command review remain intact. Phase 3 staged work is not part of this correction.

Verification results will be appended after component tests and browser checks. Real provider calls require a configured provider and are not covered by UI-only verification.

## Implemented

- Toolbar keeps the Sparkles icon, now labeled `NCS AI`; window title matches.
- `AIAssistApp` contains chat/context/composer only. Setup links open the existing Settings window directly at its AI section, including when Settings was already open.
- `AISettings` owns endpoint/model/key, save, saved-provider test, discard, disconnect and reload. Unavailable configuration disables editing/saving; no credential requests are made by chat.
- Saved/deleted provider changes emit a key-free in-memory event; open chats stop stale streams, reset context-sharing consent/history, and fetch the active revision. Late stream chunks cannot repopulate the reset chat.
- AI CSS uses `--app-*`, `--toggle-*` and `--finder-accent`, which the existing appearance system supplies/overrides. Removed hardcoded teal/red and desktop-background colors. Conversation scrolls independently; context expansion is bounded; Settings owns its scroll area.
- Existing disabled-backend messages are translated into user-facing setup guidance, including responses from the currently deployed old backend. Auth/origin restrictions remain enforced. No backend flag, actual environment file or credentials were changed.

## Verification

- Full frontend suite: 46 files / 298 tests passed before the final Settings navigation test was added.
- Final targeted suite: 3 files / 16 tests passed, including chat, provider Settings and General-to-AI navigation.
- TypeScript, targeted ESLint and `git diff --check` passed.
- Normal `npm run build` passed (no temporary font mock supplied for this correction).
- Browser at http://localhost:3100/: reproduced the old `Connect with AI` entry, inline configuration and disabled-backend error. This is the existing Docker build, not the new source.
- New-source live visual verification is BLOCKED: starting a separate Next preview on checked-free 127.0.0.1:3101 fails with `listen EPERM`. No workaround bypassing that permission was attempted. Updated Docker deployment is required before claiming visual verification.
- No live provider call, server command, commit or deployment performed. No Phase 3 snapshot integration.

## Post-redeploy UI checks

1. Rebuild/redeploy the web service from the main `nocodeserver` checkout, preserving backend data and credentials. Toolbar must read NCS AI and open chat without endpoint/model/key fields.
2. Chat AI settings link and Settings > AI must reach the same configuration panel. General theme/wallpaper controls must remain accessible; reopening AI settings should not create duplicate Settings windows.
3. Check NCS OS, Aura, Material Web in light and dark, plus supported glass variants: text/input contrast, mode buttons, keyboard focus, resize, context expansion and pinned composer. Token wiring is implemented; these visual combinations remain unverified.
4. With disabled backend: readable setup message, disabled key/save/send controls, no raw environment/proxy instructions in chat. A provider key alone cannot enable AI. Administrator must configure secure AI enablement using the existing deployment requirements.
5. Once authenticated AI access is enabled: enter credentials only in Settings, save/test, chat, stop/retry; change/remove provider while chat is open and confirm history/context consent resets with no stale response. No password or key should appear in messages or browser persistence.

When later reconciling the isolated Phase 3 snapshot, preserve this Settings/chat split and theme-token styling; do not overwrite these corrected components with the older snapshot copies.

## Assist context follow-up

Implement chat-header target selection, persistent encrypted server notes in the existing DB, and embedded administrator-authored Markdown product context under `apps/server/internal/ai/NCS AI context`. Saved server notes are installation-wide (same trusted operator model as server/provider configuration), not per-user private notes. Saving is separate from opt-in sharing. Temporary selected text is not persisted. Migration 6 is now reserved for server notes; the isolated diagnostic snapshot must be rebased to a later migration before integration. Deployment is currently blocked by Docker socket permissions.
