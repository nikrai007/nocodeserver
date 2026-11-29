# Brand assets

## Owner photo / logo

Place your photo or company mark here as `owner.png`:

```
apps/web/public/brand/owner.png
```

Recommended: square PNG, at least 256×256, simple background. It will be shown in
the About window's "Owned By" card. The app currently displays a text placeholder
("PV") until this file is added.

To use the file, set `OWNER_IMAGE = "/brand/owner.png"` in
`apps/web/src/components/apps/AboutApp.tsx` (the constant near the top), or ask the
assistant to wire it in. A cached rebuild (`make start`) is required to see it.

Other brand assets: `nocodeserver-icon.png`, `nocodeserver-logo.png`,
`nocodeserver-icon-v2.png`, `nocodeserver-mark-v3.png`.
