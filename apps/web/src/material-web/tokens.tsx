"use client";

import "./material-web.css";

let loadPromise: Promise<void> | null = null;

export async function loadMaterialWeb() {
  if (typeof window === "undefined") return;
  if (loadPromise) return loadPromise;

  loadPromise = Promise.all([
    import("@material/web/button/filled-button.js"),
    import("@material/web/button/filled-tonal-button.js"),
    import("@material/web/iconbutton/icon-button.js"),
    import("@material/web/list/list.js"),
    import("@material/web/list/list-item.js"),
    import("@material/web/divider/divider.js"),
    import("@material/web/elevation/elevation.js"),
    import("@material/web/tabs/tabs.js"),
    import("@material/web/tabs/primary-tab.js"),
    import("@material/web/textfield/outlined-text-field.js"),
    import("@material/web/typography/md-typescale-styles.js"),
  ])
    .then(async () => {
      const typescale = await import("@material/web/typography/md-typescale-styles.js");
      const styleSheet = typescale.styles?.styleSheet;
      if (styleSheet && !document.adoptedStyleSheets.includes(styleSheet)) {
        document.adoptedStyleSheets = [...document.adoptedStyleSheets, styleSheet];
      }
    })
    .catch(() => {
      loadPromise = null;
    });

  return loadPromise;
}
