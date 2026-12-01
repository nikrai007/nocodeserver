"use client";

import { createElement, type ComponentType } from "react";
import type { LucideIcon } from "lucide-react";
import { Eye, Sparkles, Globe, Blocks, LayoutPanelTop } from "lucide-react";
import { DOCK_GLYPHS } from "@/src/components/desktop/dock-icons";
import type { AppId } from "@/src/data/apps";

export type AppIconProps = {
  size?: number;
  className?: string;
  strokeWidth?: number;
};

function lucideGlyph(Icon: LucideIcon) {
  const Glyph = ({ size = 18, className, strokeWidth }: AppIconProps) =>
    createElement(Icon, { size, className, strokeWidth, "aria-hidden": true });
  Glyph.displayName = `AppIcon(${Icon.displayName ?? "lucide"})`;
  return Glyph;
}

/** Renders the same macOS-style app mark the dock uses, sized for lists and grids. */
function markGlyph(Mark: ComponentType<{ className?: string }>, name: string) {
  const Glyph = ({ size = 18, className }: AppIconProps) =>
    createElement(
      "span",
      {
        className,
        "aria-hidden": true,
        style: {
          display: "inline-block",
          width: size,
          height: size,
          flex: "none",
          lineHeight: 0,
        },
      },
      createElement(Mark),
    );
  Glyph.displayName = name;
  return Glyph;
}

export const APP_ICONS: Record<AppId, ComponentType<AppIconProps>> = {
  servers: markGlyph(DOCK_GLYPHS.servers, "ServersGlyph"),
  dashboard: markGlyph(DOCK_GLYPHS.dashboard, "DashboardGlyph"),
  files: markGlyph(DOCK_GLYPHS.files, "FilesGlyph"),
  terminal: markGlyph(DOCK_GLYPHS.terminal, "TerminalGlyph"),
  editor: markGlyph(DOCK_GLYPHS.editor, "EditorGlyph"),
  applications: markGlyph(DOCK_GLYPHS.applications, "ApplicationsGlyph"),
  domains: markGlyph(DOCK_GLYPHS.domains, "DomainsGlyph"),
  databases: markGlyph(DOCK_GLYPHS.databases, "DatabasesGlyph"),
  settings: markGlyph(DOCK_GLYPHS.settings, "SettingsGlyph"),
  about: markGlyph(DOCK_GLYPHS.info, "InfoGlyph"),
  viewer: lucideGlyph(Eye),
  ai: lucideGlyph(Sparkles),
  browser: lucideGlyph(Globe),
  studio: lucideGlyph(Blocks),
  widget: lucideGlyph(LayoutPanelTop),
};
