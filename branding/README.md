# NoCode Server branding

Canonical brand assets for NoCode Server (web + desktop).

| File | Purpose |
| ---- | ------- |
| `nocodeserver-logo.png` | Canonical source artwork on the brand tile |
| `nocodeserver-icon-1024.png` | Square 1024×1024 master for web and OS app icons (soft off-white background) |

App icons for macOS, Windows, and Linux use a soft off-white square background
so the dark mark stays visible on both light and dark Dock / taskbar / launcher
surfaces.

## Regenerating platform icons

From the repo root (after updating the master):

```bash
cd apps/desktop
npm run tauri -- icon ../../branding/nocodeserver-icon-1024.png
```

This refreshes `apps/desktop/src-tauri/icons/` (PNG / ICNS / ICO / store logos).

Web favicons and UI copies live under `apps/web/public/brand/` and `apps/web/app/favicon.ico`.
The web desktop uses a tightly cropped transparent mark; packaged OS icons keep
the soft off-white tile for predictable contrast across launchers.

The canonical tile uses a 1024×1024 `#f7f7f4` canvas with ≈8% visual padding.
After changing it, run `tauri icon` as above.
