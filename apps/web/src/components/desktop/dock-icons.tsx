"use client";

import type { ComponentType, CSSProperties } from "react";
import {
  ApplicationsMacIcon,
  DatabasesMacIcon,
  DomainsMacIcon,
  EditorMacIcon,
  FilesMacIcon,
  InfoMacIcon,
  MonitorMacIcon,
  SettingsMacIcon,
  TerminalMacIcon,
} from "@/src/components/desktop/mac-icons";
import type { DockAppId } from "@/src/data/apps";
import { useOptionalServer } from "@/src/lib/api/server-context";

type IconProps = { className?: string; style?: CSSProperties };

export function ServersGlyph({ className }: IconProps) {
  return (
    <span className={`ncs-mac-app-icon ${className ?? ""}`} aria-hidden>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img
        src="/brand/nocodeserver-mark-v3.png"
        alt=""
        draggable={false}
        className="block size-full scale-110 object-contain drop-shadow-[0_2px_5px_rgba(0,0,0,0.3)]"
      />
    </span>
  );
}

export function DashboardGlyph({ className }: IconProps) {
  const ctx = useOptionalServer();
  const online = ctx?.server?.status === "online";
  const cpuUsage = online && typeof ctx?.server?.cpuUsage === "number" ? ctx.server.cpuUsage : 0;
  return <MonitorMacIcon className={className} cpuUsage={cpuUsage} />;
}

export function FilesGlyph({ className }: IconProps) {
  return <FilesMacIcon className={className} />;
}

export function TerminalGlyph({ className }: IconProps) {
  return <TerminalMacIcon className={className} />;
}

export function EditorGlyph({ className }: IconProps) {
  return <EditorMacIcon className={className} />;
}

export function ApplicationsGlyph({ className }: IconProps) {
  return <ApplicationsMacIcon className={className} />;
}

export function DomainsGlyph({ className }: IconProps) {
  return <DomainsMacIcon className={className} />;
}

export function DatabasesGlyph({ className }: IconProps) {
  return <DatabasesMacIcon className={className} />;
}

export function SettingsGlyph({ className }: IconProps) {
  return <SettingsMacIcon className={className} />;
}

export function InfoGlyph({ className }: IconProps) {
  return <InfoMacIcon className={className} />;
}

export const DOCK_GLYPHS: Record<DockAppId | "info", ComponentType<IconProps>> = {
  servers: ServersGlyph,
  dashboard: DashboardGlyph,
  files: FilesGlyph,
  terminal: TerminalGlyph,
  editor: EditorGlyph,
  applications: ApplicationsGlyph,
  domains: DomainsGlyph,
  databases: DatabasesGlyph,
  settings: SettingsGlyph,
  info: InfoGlyph,
};
