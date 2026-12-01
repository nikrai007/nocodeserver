/**
 * Text ink for the About window, expressed as white alpha over the window surface.
 * These numbers are asserted against WCAG AA in `about-theme.test.ts`; changing one
 * without re-checking contrast fails the suite instead of shipping invisible text.
 */
export const ABOUT_SURFACE = "#1C1C1E";

/** Darkest and lightest points of the stone plate that sits under the owner text. */
export const ABOUT_STONE_RANGE = ["#0C0E11", "#22252A"] as const;

export const ABOUT_INK = {
  title: 1,
  body: 0.78,
  muted: 0.68,
  faint: 0.58,
} as const;

export type AboutInk = keyof typeof ABOUT_INK;

export function ink(level: AboutInk) {
  return `var(--ncs-about-${level}, rgba(255,255,255,${ABOUT_INK[level]}))`;
}

/** The light app icon; the dark-ink wordmark art is unreadable on this window. */
export const APP_ICON = "/brand/nocodeserver-icon-v2.png";
