"use client";

import dynamic from "next/dynamic";

import { AboutApp } from "@/src/components/apps/AboutApp";
import { ApplicationsApp } from "@/src/components/apps/ApplicationsApp";
import { DashboardApp } from "@/src/components/apps/DashboardApp";
import { DatabasesApp } from "@/src/components/apps/DatabasesApp";
import { DomainsApp } from "@/src/components/apps/DomainsApp";
import { EditorApp } from "@/src/components/apps/EditorApp";
import { FileViewer } from "@/src/components/apps/files/viewers/FileViewer";
import { FilesApp } from "@/src/components/apps/FilesApp";
import { ServersApp } from "@/src/components/apps/ServersApp";
import { SettingsApp } from "@/src/components/apps/SettingsApp";
import { TerminalApp } from "@/src/components/apps/TerminalApp";
import { Window } from "@/src/components/window/Window";
import { WindowServerProvider } from "@/src/lib/window-server";
import { useWindowManager, type WindowPayload } from "@/src/components/window/window-context";
import type { AppId } from "@/src/data/apps";

const BrowserApp = dynamic(() =>
  import("@/src/components/apps/BrowserApp").then((m) => m.BrowserApp),
);
const AppStudio = dynamic(() =>
  import("@/src/components/studio/AppStudio").then((m) => m.AppStudio),
);
const WidgetApp = dynamic(() =>
  import("@/src/components/studio/WidgetApp").then((m) => m.WidgetApp),
);

const AIAssistApp = dynamic(() =>
  import("@/src/components/ai/AIAssistApp").then((m) => m.AIAssistApp),
);

export function WindowManager() {
  const { windows } = useWindowManager();

  return (
    <>
      {windows.map((item) => (
        <Window key={item.id} window={item}>
          <WindowServerProvider serverId={item.serverId}>
            <AppBody app={item.app} payload={item.payload} windowId={item.id} />
          </WindowServerProvider>
        </Window>
      ))}
    </>
  );
}

function AppBody({
  app,
  payload,
  windowId,
}: {
  app: AppId;
  payload?: WindowPayload;
  windowId: string;
}) {
  switch (app) {
    case "browser":
      return <BrowserApp />;
    case "studio":
      return <AppStudio />;
    case "widget":
      return <WidgetApp key={payload?.widgetId} id={payload?.widgetId} />;
    case "ai":
      return <AIAssistApp payload={payload} />;
    case "servers":
      return <ServersApp />;
    case "dashboard":
      return <DashboardApp />;
    case "files":
      return <FilesApp payload={payload} />;
    case "terminal":
      return <TerminalApp payload={payload} />;
    case "editor":
      return <EditorApp payload={payload} windowId={windowId} />;
    case "viewer":
      return <FileViewer payload={payload} windowId={windowId} />;
    case "applications":
      return <ApplicationsApp />;
    case "domains":
      return <DomainsApp />;
    case "databases":
      return <DatabasesApp />;
    case "settings":
      return (
        <SettingsApp key={payload?.settingsRequestId} initialSection={payload?.settingsSection} />
      );
    case "about":
      return <AboutApp />;
  }
}
