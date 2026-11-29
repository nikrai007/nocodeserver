"use client";

import { useId, type CSSProperties, type ReactNode } from "react";

export type MacIconProps = { className?: string; style?: CSSProperties; cpuUsage?: number };

function uid(prefix: string, raw: string) {
  return `${prefix}-${raw.replace(/[^a-zA-Z0-9]/g, "")}`;
}

/** Shared macOS plate. Pass `fill` for a flat vector tile; `from`/`to` for a shaded plate. */
export function MacIconPlate({
  className,
  from,
  to,
  fill,
  children,
}: {
  className?: string;
  from?: string;
  to?: string;
  fill?: string;
  children: ReactNode;
}) {
  const raw = useId();
  const plate = uid("plate", raw);
  const sheen = uid("sheen", raw);
  const flat = Boolean(fill);

  return (
    <span className={`ncs-mac-app-icon ${className ?? ""}`} aria-hidden>
      <svg
        viewBox="0 0 128 128"
        className="block size-full"
        focusable="false"
        shapeRendering="geometricPrecision"
      >
        {flat ? null : (
          <defs>
            <linearGradient id={plate} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={from} />
              <stop offset="100%" stopColor={to} />
            </linearGradient>
            <linearGradient id={sheen} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="#ffffff" stopOpacity="0.3" />
              <stop offset="22%" stopColor="#ffffff" stopOpacity="0.06" />
              <stop offset="55%" stopColor="#ffffff" stopOpacity="0" />
              <stop offset="100%" stopColor="#000000" stopOpacity="0.22" />
            </linearGradient>
          </defs>
        )}
        <rect width="128" height="128" fill={flat ? fill : `url(#${plate})`} />
        {flat ? null : (
          <rect width="128" height="128" fill={`url(#${sheen})`} pointerEvents="none" />
        )}
        {children}
      </svg>
    </span>
  );
}

/** Server metrics dashboard: dark glass well + live area chart (Activity Monitor language). */
export function DashboardMacIcon({ className }: MacIconProps) {
  const raw = useId();
  const green = uid("g", raw);
  const orange = uid("o", raw);
  const blue = uid("b", raw);
  const well = uid("well", raw);
  const clip = uid("clip", raw);

  return (
    <MacIconPlate className={className} from="#4a4a50" to="#1c1c1f">
      <defs>
        <linearGradient id={green} x1="0" y1="1" x2="0" y2="0">
          <stop offset="0%" stopColor="#3D6A48" />
          <stop offset="100%" stopColor="#7E9A86" />
        </linearGradient>
        <linearGradient id={orange} x1="0" y1="1" x2="0" y2="0">
          <stop offset="0%" stopColor="#8A5A3A" />
          <stop offset="100%" stopColor="#C4A07A" />
        </linearGradient>
        <linearGradient id={blue} x1="0" y1="1" x2="0" y2="0">
          <stop offset="0%" stopColor="#3A5A72" />
          <stop offset="100%" stopColor="#7A9BB0" />
        </linearGradient>
        <linearGradient id={well} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#0a0a0c" />
          <stop offset="100%" stopColor="#16161a" />
        </linearGradient>
        <clipPath id={clip}>
          <rect x="16" y="24" width="96" height="80" rx="18" />
        </clipPath>
      </defs>

      <rect x="16" y="24" width="96" height="80" rx="18" fill={`url(#${well})`} />
      <rect
        x="16"
        y="24"
        width="96"
        height="80"
        rx="18"
        fill="none"
        stroke="rgba(0,0,0,0.45)"
        strokeWidth="2"
      />
      <rect x="17" y="25" width="94" height="18" rx="16" fill="rgba(255,255,255,0.06)" />

      <g clipPath={`url(#${clip})`}>
        <g opacity="0.2" stroke="#aeaeb2" strokeWidth="1">
          <path d="M26 44h76M26 58h76M26 72h76" />
        </g>
        <path
          d="M24 96 C36 80 42 72 52 70 C64 67 70 86 82 78 C92 71 98 58 104 54 L104 96 Z"
          fill={`url(#${blue})`}
          opacity="0.7"
        />
        <path
          d="M24 96 C32 88 40 64 52 60 C66 54 72 80 84 72 C94 66 100 50 104 48 L104 96 Z"
          fill={`url(#${green})`}
          opacity="0.9"
        />
        <path
          d="M24 96 C30 90 38 84 46 82 C58 78 64 90 74 86 C86 80 96 66 104 64 L104 96 Z"
          fill={`url(#${orange})`}
          opacity="0.55"
        />
        <path
          d="M24 70 C36 54 42 46 52 44 C64 41 70 60 82 52 C92 45 98 32 104 28"
          fill="none"
          stroke="#c8d4cc"
          strokeWidth="2.6"
          strokeLinecap="round"
        />
        <circle cx="104" cy="28" r="3.6" fill="#C4A07A" />
      </g>
    </MacIconPlate>
  );
}

/** Files: graphite plate, warm-white folder with remote-drive pages peeking out. */
export function FilesMacIcon({ className }: MacIconProps) {
  const raw = useId();
  const plate = uid("files-plate", raw);
  const sheen = uid("files-sheen", raw);
  const gloss = uid("files-gloss", raw);
  const front = uid("files-front", raw);
  const pageA = uid("files-page-a", raw);
  const pageB = uid("files-page-b", raw);
  return (
    <span className={`ncs-mac-app-icon ${className ?? ""}`} aria-hidden>
      <svg viewBox="0 0 128 128" className="block size-full" focusable="false">
        <defs>
          <linearGradient id={plate} x1="0" y1="0" x2="0.3" y2="1">
            <stop offset="0%" stopColor="#3B444E" />
            <stop offset="58%" stopColor="#1E242B" />
            <stop offset="100%" stopColor="#0B0E12" />
          </linearGradient>
          <linearGradient id={sheen} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.16" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0.26" />
          </linearGradient>
          <linearGradient id={front} x1="0" y1="0" x2="0.2" y2="1">
            <stop offset="0%" stopColor="#FBF7F0" />
            <stop offset="55%" stopColor="#DED5C7" />
            <stop offset="100%" stopColor="#AEA294" />
          </linearGradient>
          <linearGradient id={pageA} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#8FB3C9" />
            <stop offset="100%" stopColor="#5C7F95" />
          </linearGradient>
          <linearGradient id={pageB} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#B7ABA0" />
            <stop offset="100%" stopColor="#8A8077" />
          </linearGradient>
          <linearGradient id={gloss} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.5" />
            <stop offset="100%" stopColor="#ffffff" stopOpacity="0" />
          </linearGradient>
        </defs>
        <rect width="128" height="128" fill={`url(#${plate})`} />
        <rect width="128" height="128" fill={`url(#${sheen})`} />
        <rect
          x="1.25"
          y="1.25"
          width="125.5"
          height="125.5"
          rx="26"
          fill="none"
          stroke="#F7F7F4"
          strokeOpacity="0.1"
          strokeWidth="1.5"
        />
        <rect
          className="ncs-folder-paper ncs-folder-paper-b"
          x="44"
          y="40"
          width="44"
          height="30"
          rx="5"
          fill={`url(#${pageB})`}
        />
        <rect
          className="ncs-folder-paper ncs-folder-paper-a"
          x="38"
          y="44"
          width="46"
          height="30"
          rx="5"
          fill={`url(#${pageA})`}
        />
        <path
          className="ncs-folder-tab"
          d="M28 56V45c0-4.4 3.6-8 8-8h18.4c2.6 0 5 1.2 6.6 3.3L65 45h27c4.4 0 8 3.6 8 8v3H28Z"
          fill={`url(#${front})`}
          fillOpacity="0.55"
        />
        <path
          d="M28 56h72v5H28Z"
          fill="#000000"
          fillOpacity="0.18"
          pointerEvents="none"
        />
        <path
          className="ncs-folder-front"
          d="M28 55h72c4.4 0 8 3.6 8 8v26c0 5.5-4.5 10-10 10H38c-5.5 0-10-4.5-10-10V63c0-4.4 3.6-8 8-8Z"
          fill={`url(#${front})`}
        />
        <path
          d="M28 55h72c4.4 0 8 3.6 8 8v2H20v-2c0-4.4 3.6-8 8-8Z"
          fill={`url(#${gloss})`}
          pointerEvents="none"
        />
        <g stroke="#1B1F24" strokeOpacity="0.28" strokeWidth="3.4" strokeLinecap="round">
          <path d="M38 80h26" />
          <path d="M38 90h16" />
        </g>
        <circle cx="86" cy="85" r="6" fill="#1B1F24" fillOpacity="0.24" />
        <path
          d="M30 68h68v1.5H30Z"
          fill="#FFFFFF"
          fillOpacity="0.4"
          pointerEvents="none"
        />
      </svg>
    </span>
  );
}

/** Terminal: graphite plate with a recessed shell screen; the prompt types on hover. */
export function TerminalMacIcon({ className }: MacIconProps) {
  const raw = useId();
  const plate = uid("term-plate", raw);
  const sheen = uid("term-sheen", raw);
  const glass = uid("term-glass", raw);
  const chrome = uid("term-chrome", raw);
  const caret = uid("term-caret", raw);
  const ink = "#F3F6F4";
  return (
    <span className={`ncs-mac-app-icon ${className ?? ""}`} aria-hidden>
      <svg viewBox="0 0 128 128" className="block size-full" focusable="false">
        <defs>
          <linearGradient id={plate} x1="0" y1="0" x2="0.3" y2="1">
            <stop offset="0%" stopColor="#3B444E" />
            <stop offset="58%" stopColor="#1E242B" />
            <stop offset="100%" stopColor="#0B0E12" />
          </linearGradient>
          <linearGradient id={sheen} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.16" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0.26" />
          </linearGradient>
          <linearGradient id={glass} x1="0" y1="0" x2="0.35" y2="1">
            <stop offset="0%" stopColor="#16241F" />
            <stop offset="52%" stopColor="#0A1310" />
            <stop offset="100%" stopColor="#050807" />
          </linearGradient>
          <linearGradient id={chrome} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.1" />
            <stop offset="100%" stopColor="#ffffff" stopOpacity="0.02" />
          </linearGradient>
          <linearGradient id={caret} x1="0" y1="0" x2="0.6" y2="1">
            <stop offset="0%" stopColor="#9BF2C4" />
            <stop offset="100%" stopColor="#4EDC93" />
          </linearGradient>
        </defs>
        <rect width="128" height="128" fill={`url(#${plate})`} />
        <rect width="128" height="128" fill={`url(#${sheen})`} />
        <rect
          x="1.25"
          y="1.25"
          width="125.5"
          height="125.5"
          rx="26"
          fill="none"
          stroke="#F7F7F4"
          strokeOpacity="0.1"
          strokeWidth="1.5"
        />
        <rect x="17" y="24" width="94" height="80" rx="12" fill="#04060A" fillOpacity="0.55" />
        <rect x="20" y="27" width="88" height="74" rx="9.5" fill={`url(#${glass})`} />
        <path
          d="M20 36.5h88"
          stroke="#F7F7F4"
          strokeOpacity="0.12"
          strokeWidth="1.4"
        />
        <g fill="#F7F7F4" fillOpacity="0.28">
          <circle cx="27.5" cy="32" r="2" />
          <circle cx="34" cy="32" r="2" />
          <circle cx="40.5" cy="32" r="2" />
        </g>
        <path
          className="ncs-term-prompt"
          d="M29 48.5l9.5 7.5-9.5 7.5"
          fill="none"
          stroke={`url(#${caret})`}
          strokeWidth="5.2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <rect
          className="ncs-term-underscore"
          x="45"
          y="58"
          width="17"
          height="4.6"
          rx="2.3"
          fill={ink}
          fillOpacity="0.82"
        />
        <rect
          className="ncs-term-ch ncs-term-ch-1"
          x="45"
          y="58"
          width="5"
          height="4.6"
          rx="1.4"
          fill={ink}
        />
        <rect
          className="ncs-term-ch ncs-term-ch-2"
          x="53"
          y="58"
          width="4"
          height="4.6"
          rx="1.4"
          fill={ink}
        />
        <rect
          className="ncs-term-ch ncs-term-ch-3"
          x="60"
          y="58"
          width="7"
          height="4.6"
          rx="1.4"
          fill={ink}
        />
        <rect className="ncs-term-cursor" x="72.5" y="55" width="5" height="10.6" rx="1.6" fill={`url(#${caret})`} />
        <g fill="#F7F7F4" fillOpacity="0.16">
          <rect x="29" y="78" width="31" height="4" rx="2" />
          <rect x="29" y="86.5" width="19" height="4" rx="2" />
        </g>
        <rect
          x="20"
          y="27"
          width="88"
          height="26"
          rx="9.5"
          fill={`url(#${chrome})`}
          pointerEvents="none"
        />
      </svg>
    </span>
  );
}

/** System Monitor: graphite plate with a load gauge that fills on hover. */
export function MonitorMacIcon({ className, cpuUsage = 0 }: MacIconProps) {
  const raw = useId();
  const plate = uid("monitor-plate", raw);
  const sheen = uid("monitor-sheen", raw);
  const arc = uid("monitor-arc", raw);
  const load = Math.max(0, Math.min(100, cpuUsage));
  const sweep = 0.3 + (load / 100) * 0.46;
  const circumference = 2 * Math.PI * 39;
  return (
    <span className={`ncs-mac-app-icon ncs-monitor ${className ?? ""}`} aria-hidden>
      <svg viewBox="0 0 128 128" className="block size-full" focusable="false">
        <defs>
          <linearGradient id={plate} x1="0" y1="0" x2="0.3" y2="1">
            <stop offset="0%" stopColor="#3A424C" />
            <stop offset="58%" stopColor="#1D2229" />
            <stop offset="100%" stopColor="#080A0D" />
          </linearGradient>
          <linearGradient id={sheen} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.15" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0.26" />
          </linearGradient>
          <linearGradient id={arc} x1="0" y1="1" x2="1" y2="0">
            <stop offset="0%" stopColor="#3FBF7F" />
            <stop offset="55%" stopColor="#7BE0A8" />
            <stop offset="100%" stopColor="#D8F6E3" />
          </linearGradient>
        </defs>
        <rect width="128" height="128" fill={`url(#${plate})`} />
        <rect width="128" height="128" fill={`url(#${sheen})`} />
        <rect
          x="1.25"
          y="1.25"
          width="125.5"
          height="125.5"
          rx="26"
          fill="none"
          stroke="#F7F7F4"
          strokeOpacity="0.1"
          strokeWidth="1.5"
        />
        <g transform="rotate(-90 64 64)">
          <circle
            cx="64"
            cy="64"
            r="39"
            fill="none"
            stroke="#F7F7F4"
            strokeOpacity="0.22"
            strokeWidth="9"
          />
          <circle
            className="ncs-monitor-arc"
            cx="64"
            cy="64"
            r="39"
            fill="none"
            stroke={`url(#${arc})`}
            strokeWidth="9"
            strokeLinecap="round"
            strokeDasharray={`${circumference * sweep} ${circumference}`}
          />
        </g>
        <circle cx="64" cy="64" r="17" fill="#0B0F13" fillOpacity="0.55" />
        <circle cx="64" cy="64" r="17" fill="none" stroke="#F7F7F4" strokeOpacity="0.32" strokeWidth="2" />
        <circle cx="64" cy="64" r="6" fill="#EAFBF1" />
      </svg>
    </span>
  );
}

const GEAR_PATH =
  "M54.44 19.01 L73.56 19.01 L86.16 35.63 L68.39 28.27 L89.05 25.42 L102.58 38.95 " +
  "L99.73 59.61 L92.37 41.84 L108.99 54.44 L108.99 73.56 L92.37 86.16 L99.73 68.39 " +
  "L102.58 89.05 L89.05 102.58 L68.39 99.73 L86.16 92.37 L73.56 108.99 L54.44 108.99 " +
  "L41.84 92.37 L59.61 99.73 L38.95 102.58 L25.42 89.05 L28.27 68.39 L35.63 86.16 " +
  "L19.01 73.56 L19.01 54.44 L35.63 41.84 L28.27 59.61 L25.42 38.95 L38.95 25.42 " +
  "L59.61 28.27 L41.84 35.63 Z";

/** Settings: graphite plate, machined gear that turns on hover. Drawn here, not fetched. */
export function SettingsMacIcon({ className }: MacIconProps) {
  const raw = useId();
  const plate = uid("settings-plate", raw);
  const sheen = uid("settings-sheen", raw);
  const metal = uid("settings-metal", raw);
  return (
    <span className={`ncs-mac-app-icon ${className ?? ""}`} aria-hidden>
      <svg viewBox="0 0 128 128" className="block size-full" focusable="false">
        <defs>
          <linearGradient id={plate} x1="0" y1="0" x2="0.3" y2="1">
            <stop offset="0%" stopColor="#3C434D" />
            <stop offset="58%" stopColor="#1E232A" />
            <stop offset="100%" stopColor="#090B0E" />
          </linearGradient>
          <linearGradient id={sheen} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.16" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0.26" />
          </linearGradient>
          <linearGradient id={metal} x1="0" y1="0" x2="0.4" y2="1">
            <stop offset="0%" stopColor="#FFFFFF" />
            <stop offset="60%" stopColor="#EDE7DE" />
            <stop offset="100%" stopColor="#BEB5A9" />
          </linearGradient>
        </defs>
        <rect width="128" height="128" fill={`url(#${plate})`} />
        <rect width="128" height="128" fill={`url(#${sheen})`} />
        <rect
          x="1.25"
          y="1.25"
          width="125.5"
          height="125.5"
          rx="26"
          fill="none"
          stroke="#F7F7F4"
          strokeOpacity="0.1"
          strokeWidth="1.5"
        />
        <path
          className="ncs-settings-gear"
          d={GEAR_PATH}
          fill={`url(#${metal})`}
          stroke="#000000"
          strokeOpacity="0.18"
          strokeWidth="1.5"
        />
        <circle cx="64" cy="64" r="15" fill="#1B2026" />
        <circle cx="64" cy="64" r="9.5" fill="#0C0F13" />
        <circle
          cx="64"
          cy="64"
          r="15"
          fill="none"
          stroke="#F7F7F4"
          strokeOpacity="0.12"
          strokeWidth="1.2"
        />
      </svg>
    </span>
  );
}

/** Editor: graphite squircle with an NCS “N” monogram; the caret foot blinks on hover. */
export function EditorMacIcon({ className }: MacIconProps) {
  const raw = useId();
  const plate = uid("editor-plate", raw);
  const sheen = uid("editor-sheen", raw);
  const ink = uid("editor-ink", raw);
  const taupe = uid("editor-taupe", raw);
  const glow = uid("editor-glow", raw);
  return (
    <span className={`ncs-mac-app-icon ${className ?? ""}`} aria-hidden>
      <svg viewBox="0 0 128 128" className="block size-full" focusable="false">
        <defs>
          <linearGradient id={plate} x1="0" y1="0" x2="0.26" y2="1">
            <stop offset="0%" stopColor="#4A4F59" />
            <stop offset="52%" stopColor="#23272F" />
            <stop offset="100%" stopColor="#0D0F13" />
          </linearGradient>
          <linearGradient id={sheen} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.2" />
            <stop offset="36%" stopColor="#ffffff" stopOpacity="0.03" />
            <stop offset="76%" stopColor="#000000" stopOpacity="0.1" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0.3" />
          </linearGradient>
          <linearGradient id={ink} x1="0" y1="0" x2="0.45" y2="1">
            <stop offset="0%" stopColor="#FFFFFF" />
            <stop offset="58%" stopColor="#F1ECE3" />
            <stop offset="100%" stopColor="#C6BFB5" />
          </linearGradient>
          <linearGradient id={taupe} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#A69F96" />
            <stop offset="100%" stopColor="#6C665F" />
          </linearGradient>
          <radialGradient id={glow} cx="0.3" cy="0.04" r="0.68">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.17" />
            <stop offset="100%" stopColor="#ffffff" stopOpacity="0" />
          </radialGradient>
        </defs>
        <rect width="128" height="128" fill={`url(#${plate})`} />
        <rect width="128" height="128" fill={`url(#${sheen})`} />
        <rect width="128" height="128" fill={`url(#${glow})`} />
        <rect
          x="1.25"
          y="1.25"
          width="125.5"
          height="125.5"
          rx="26"
          fill="none"
          stroke="#F7F7F4"
          strokeOpacity="0.1"
          strokeWidth="1.5"
        />
        <rect x="33" y="32" width="12" height="64" rx="6" fill={`url(#${ink})`} />
        <path
          className="ncs-editor-diagonal"
          d="M39 32 83 96"
          stroke={`url(#${ink})`}
          strokeWidth="12"
          fill="none"
        />
        <g className="ncs-editor-stem-r">
          <rect x="83" y="32" width="12" height="42" rx="6" fill={`url(#${taupe})`} />
          <rect
            className="ncs-editor-caret"
            x="83"
            y="74"
            width="12"
            height="22"
            rx="5.5"
            fill="#FFFFFF"
          />
        </g>
        <rect
          x="33"
          y="103"
          width="26"
          height="3"
          rx="1.5"
          fill="#F7F7F4"
          opacity="0.18"
        />
      </svg>
    </span>
  );
}

/** Applications: graphite squircle, NCS app grid with the N mark in the lead tile. */
export function ApplicationsMacIcon({ className }: MacIconProps) {
  const raw = useId();
  const plate = uid("apps-plate", raw);
  const sheen = uid("apps-sheen", raw);
  const tile = uid("apps-tile", raw);
  const lead = uid("apps-lead", raw);
  return (
    <span className={`ncs-mac-app-icon ${className ?? ""}`} aria-hidden>
      <svg viewBox="0 0 128 128" className="block size-full" focusable="false">
        <defs>
          <linearGradient id={plate} x1="0" y1="0" x2="0.26" y2="1">
            <stop offset="0%" stopColor="#454A53" />
            <stop offset="54%" stopColor="#212429" />
            <stop offset="100%" stopColor="#0D0F13" />
          </linearGradient>
          <linearGradient id={sheen} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.2" />
            <stop offset="36%" stopColor="#ffffff" stopOpacity="0.03" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0.28" />
          </linearGradient>
          <linearGradient id={tile} x1="0" y1="0" x2="0.4" y2="1">
            <stop offset="0%" stopColor="#B4ADA3" />
            <stop offset="100%" stopColor="#7C766E" />
          </linearGradient>
          <linearGradient id={lead} x1="0" y1="0" x2="0.45" y2="1">
            <stop offset="0%" stopColor="#FFFFFF" />
            <stop offset="100%" stopColor="#DCD5CB" />
          </linearGradient>
        </defs>
        <rect width="128" height="128" fill={`url(#${plate})`} />
        <rect width="128" height="128" fill={`url(#${sheen})`} />
        <rect
          x="1.25"
          y="1.25"
          width="125.5"
          height="125.5"
          rx="26"
          fill="none"
          stroke="#F7F7F4"
          strokeOpacity="0.1"
          strokeWidth="1.5"
        />
        <g fill={`url(#${tile})`}>
          <rect
            className="ncs-apps-tile ncs-apps-tile-1"
            x="74"
            y="28"
            width="26"
            height="26"
            rx="7.5"
          />
          <rect
            className="ncs-apps-tile ncs-apps-tile-2"
            x="28"
            y="74"
            width="26"
            height="26"
            rx="7.5"
          />
          <rect
            className="ncs-apps-tile ncs-apps-tile-3"
            x="74"
            y="74"
            width="26"
            height="26"
            rx="7.5"
          />
        </g>
        <rect
          className="ncs-apps-lead"
          x="28"
          y="28"
          width="26"
          height="26"
          rx="7.5"
          fill={`url(#${lead})`}
        />
        <path
          className="ncs-apps-mark"
          d="M35 47V35h3.2l5.6 7.4V35H47v12h-3.2l-5.6-7.4V47Z"
          fill="#22252C"
        />
      </svg>
    </span>
  );
}

/** Domains: ocean plate with a wireframe globe. */
export function DomainsMacIcon({ className }: MacIconProps) {
  return (
    <MacIconPlate className={className} from="#3E7EA8" to="#1C4058">
      <circle cx="64" cy="64" r="34" fill="none" stroke="#EAF3FA" strokeWidth="5" />
      <ellipse
        cx="64"
        cy="64"
        rx="15"
        ry="34"
        fill="none"
        stroke="#EAF3FA"
        strokeOpacity="0.85"
        strokeWidth="4"
      />
      <g stroke="#EAF3FA" strokeOpacity="0.75" strokeWidth="4" strokeLinecap="round">
        <path d="M32 64h64" />
        <path d="M37 47h54" />
        <path d="M37 81h54" />
      </g>
    </MacIconPlate>
  );
}

/** Databases: slate-teal plate with stacked storage cylinders. */
export function DatabasesMacIcon({ className }: MacIconProps) {
  return (
    <MacIconPlate className={className} from="#4C7C74" to="#1E3A36">
      <g fill="none" stroke="#EAF5F2" strokeWidth="5" strokeLinejoin="round">
        <ellipse cx="64" cy="41" rx="26" ry="9.5" />
        <path d="M38 41v20c0 5.2 11.6 9.5 26 9.5s26-4.3 26-9.5V41" />
        <path d="M38 61v21c0 5.2 11.6 9.5 26 9.5s26-4.3 26-9.5V61" />
        <path d="M38 61c0 5.2 11.6 9.5 26 9.5s26-4.3 26-9.5" strokeOpacity="0.7" />
      </g>
    </MacIconPlate>
  );
}

/** Info: dark frosted plate + white circled i that lifts on hover. */
export function InfoMacIcon({ className }: MacIconProps) {
  return (
    <span className={`ncs-mac-app-icon ncs-info-icon ${className ?? ""}`} aria-hidden>
      <svg
        viewBox="0 0 128 128"
        className="block size-full"
        focusable="false"
        shapeRendering="geometricPrecision"
      >
        <circle
          className="ncs-info-ripple"
          cx="64"
          cy="64"
          r="46"
          fill="none"
          stroke="#ffffff"
          strokeWidth="3"
        />
        <circle
          className="ncs-info-ring"
          cx="64"
          cy="64"
          r="38"
          fill="none"
          stroke="#ffffff"
          strokeWidth="8"
        />
        <circle className="ncs-info-dot" cx="64" cy="44" r="7" fill="#ffffff" />
        <rect
          className="ncs-info-stem"
          x="57"
          y="56"
          width="14"
          height="34"
          rx="7"
          fill="#ffffff"
        />
      </svg>
    </span>
  );
}
