import { hostedAuthEnabled } from "@/src/lib/hosted-auth";

export const PREFERENCE_CHANGE = "ncs-owner-preferences-change";
export const APPEARANCE_KEYS = ["nocodeserver-theme", "nocodeserver-appearance", "nocodeserver-shell", "nocodeserver-dock-autohide", "nocodeserver-dock-order", "nocodeserver-wallpaper", "nocodeserver-wallpaper-light", "nocodeserver-hidden-apps"] as const;
let owner: string | null = null;
let appearance: Record<string, string> = {};
const resets = new Set<() => void>();

export function onPreferenceOwnerReset(reset: () => void) { resets.add(reset); }
export function preferenceKey(key: string) {
  if (!hostedAuthEnabled()) return key;
  return owner ? `ncs-owner:${encodeURIComponent(owner)}:${key}` : null;
}
export function activatePreferenceOwner(next: string | null) {
  owner = next;
  appearance = {};
  resets.forEach(reset => reset());
}
export function hydrateAppearance(values: Record<string, string>) { appearance = { ...values }; }

export const preferenceStorage = {
  getItem(key: string): string | null {
    const scoped = preferenceKey(key);
    if (!scoped) return null;
    if (hostedAuthEnabled() && (APPEARANCE_KEYS as readonly string[]).includes(key)) return appearance[key] ?? null;
    return localStorage.getItem(scoped);
  },
  setItem(key: string, value: string) {
    const scoped = preferenceKey(key);
    if (!scoped) return;
    if (hostedAuthEnabled() && (APPEARANCE_KEYS as readonly string[]).includes(key)) {
      appearance[key] = value;
      window.dispatchEvent(new Event(PREFERENCE_CHANGE));
    } else localStorage.setItem(scoped, value);
  },
  removeItem(key: string) {
    const scoped = preferenceKey(key);
    if (scoped) localStorage.removeItem(scoped);
  },
};
