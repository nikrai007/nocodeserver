"use client";

import { useRef, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import { APP_META } from "@/src/data/apps";
import { desktopBounds, WINDOW_MIN_HEIGHT, WINDOW_MIN_WIDTH } from "@/src/lib/desktop";
import { WindowHeader } from "@/src/components/window/WindowHeader";
import {
  WindowChromeProvider,
  type WindowChromeValue,
} from "@/src/components/window/window-chrome";
import { ServerIcon } from "@/src/components/servers/ServerIcon";
import { useTheme } from "@/src/lib/theme";
import { useSession } from "@/src/lib/session";
import { useWindowManager, type WindowState } from "@/src/components/window/window-context";
// Genie minimize/restore is paused for now.
// import {
//   animateWindowFromDock,
//   animateWindowToDock,
//   cancelGenie,
// } from "@/src/lib/dock-window-motion";

type ResizeEdge = "n" | "s" | "e" | "w" | "ne" | "nw" | "se" | "sw";

const EDGES: ResizeEdge[] = ["n", "s", "e", "w", "ne", "nw", "se", "sw"];

export function Window({ window: win, children }: { window: WindowState; children: ReactNode }) {
  const {
    focusedId,
    focusWindow,
    closeWindow,
    minimizeWindow,
    maximizeWindow,
    restoreWindow,
    updateWindowPosition,
    updateWindowSize,
  } = useWindowManager();
  const { theme } = useTheme();
  const nodeRef = useRef<HTMLElement>(null);
  const drag = useRef<{
    offsetX: number;
    offsetY: number;
  } | null>(null);
  const resize = useRef<{
    edge: ResizeEdge;
    startX: number;
    startY: number;
    x: number;
    y: number;
    width: number;
    height: number;
  } | null>(null);

  const focused = focusedId === win.id;
  const chrome = win.chrome ?? APP_META[win.app].chrome;
  const light = chrome === "light" && theme === "light";
  // Unified apps (Files) draw their own traffic lights and drag region.
  const unified = APP_META[win.app].unifiedTitlebar === true;
  const title = win.title;
  const { servers } = useSession();
  const bound = win.serverId ? servers.find((item) => item.id === win.serverId) : undefined;

  // Genie minimize/restore is paused; hide instantly for now.
  // import {
  //   animateWindowFromDock,
  //   animateWindowToDock,
  //   cancelGenie,
  // } from "@/src/lib/dock-window-motion";

  function onHeaderPointerDown(event: ReactPointerEvent<HTMLElement>) {
    if (event.button !== 0) return;
    focusWindow(win.id);
    if (win.maximized) return;

    const target = event.currentTarget;
    target.setPointerCapture(event.pointerId);
    drag.current = {
      offsetX: event.clientX - win.x,
      offsetY: event.clientY - win.y,
    };

    function onMove(moveEvent: PointerEvent) {
      if (!drag.current) return;
      updateWindowPosition(
        win.id,
        moveEvent.clientX - drag.current.offsetX,
        moveEvent.clientY - drag.current.offsetY,
      );
    }

    function onUp() {
      drag.current = null;
      target.releasePointerCapture(event.pointerId);
      target.removeEventListener("pointermove", onMove);
      target.removeEventListener("pointerup", onUp);
    }

    target.addEventListener("pointermove", onMove);
    target.addEventListener("pointerup", onUp);
  }

  function onResizePointerDown(event: ReactPointerEvent<HTMLDivElement>, edge: ResizeEdge) {
    if (event.button !== 0 || win.maximized) return;
    event.stopPropagation();
    focusWindow(win.id);
    const target = event.currentTarget;
    target.setPointerCapture(event.pointerId);
    resize.current = {
      edge,
      startX: event.clientX,
      startY: event.clientY,
      x: win.x,
      y: win.y,
      width: win.width,
      height: win.height,
    };

    function onMove(moveEvent: PointerEvent) {
      const current = resize.current;
      if (!current) return;
      const dx = moveEvent.clientX - current.startX;
      const dy = moveEvent.clientY - current.startY;
      const bounds = desktopBounds();
      const minWidth = Math.min(WINDOW_MIN_WIDTH, Math.max(1, bounds.width - 32));
      const minHeight = Math.min(WINDOW_MIN_HEIGHT, bounds.workHeight);
      let { x, y, width, height } = current;

      if (current.edge.includes("e")) width = current.width + dx;
      if (current.edge.includes("s")) height = current.height + dy;
      if (current.edge.includes("w")) {
        width = current.width - dx;
        x = current.x + dx;
        if (width < minWidth) {
          x = current.x + current.width - minWidth;
          width = minWidth;
        }
      }
      if (current.edge.includes("n")) {
        height = current.height - dy;
        y = current.y + dy;
        if (height < minHeight) {
          y = current.y + current.height - minHeight;
          height = minHeight;
        }
      }

      updateWindowSize(win.id, width, height, x, y);
    }

    function onUp() {
      resize.current = null;
      target.releasePointerCapture(event.pointerId);
      target.removeEventListener("pointermove", onMove);
      target.removeEventListener("pointerup", onUp);
    }

    target.addEventListener("pointermove", onMove);
    target.addEventListener("pointerup", onUp);
  }

  const controls: WindowChromeValue = {
    focused,
    maximized: win.maximized,
    onDragStart: onHeaderPointerDown,
    onMaximize: () => (win.maximized ? restoreWindow(win.id) : maximizeWindow(win.id)),
    onMinimize: () => minimizeWindow(win.id),
    onClose: () => closeWindow(win.id),
  };

  return (
    <article
      ref={nodeRef}
      role="dialog"
      aria-label={title}
      aria-modal="false"
      aria-hidden={win.minimized}
      className={`ncs-window-glass backdrop-filter absolute flex flex-col overflow-hidden ${
        win.maximized
          ? "inset-0 h-full w-full rounded-none border-0 shadow-none"
          : `rounded-[12px] border ${focused ? "ncs-window-focused" : ""}`
      }`}
      style={
        win.maximized
          ? {
              zIndex: win.zIndex,
              visibility: win.minimized ? "hidden" : "visible",
              opacity: win.minimized ? 0 : 1,
              pointerEvents: win.minimized ? "none" : undefined,
            }
          : {
              left: win.x,
              top: win.y,
              width: win.width,
              height: win.height,
              zIndex: win.zIndex,
              visibility: win.minimized ? "hidden" : "visible",
              opacity: win.minimized ? 0 : 1,
              pointerEvents: win.minimized ? "none" : undefined,
            }
      }
      onPointerDown={() => {
        if (!win.minimized) focusWindow(win.id);
      }}
    >
      {unified ? null : (
        <WindowHeader
          title={title}
          icon={
            bound ? (
              <ServerIcon
                iconId={bound.iconId}
                customIcon={bound.customIcon}
                serverId={bound.id}
                updatedAt={bound.updatedAt}
                size={16}
              />
            ) : null
          }
          focused={focused}
          chrome={light ? "light" : "dark"}
          maximized={win.maximized}
          onPointerDown={onHeaderPointerDown}
          onDoubleClick={controls.onMaximize}
          onMinimize={controls.onMinimize}
          onMaximize={controls.onMaximize}
          onClose={controls.onClose}
        />
      )}
      <WindowChromeProvider value={controls}>
        <div className="min-h-0 flex-1 overflow-auto">{children}</div>
      </WindowChromeProvider>
      {!win.maximized
        ? EDGES.map((edge) => (
            <div
              key={edge}
              role="separator"
              aria-label={`Resize ${title} ${edge}`}
              className={resizeHandleClass(edge)}
              onPointerDown={(event) => onResizePointerDown(event, edge)}
            >
              <span className="sr-only">{`Resize ${title} ${edge}`}</span>
            </div>
          ))
        : null}
    </article>
  );
}

function resizeHandleClass(edge: ResizeEdge) {
  const base = "absolute z-20";
  switch (edge) {
    case "n":
      return `${base} inset-x-3 top-0 h-1.5 cursor-n-resize`;
    case "s":
      return `${base} inset-x-3 bottom-0 h-1.5 cursor-s-resize`;
    case "e":
      return `${base} inset-y-3 right-0 w-1.5 cursor-e-resize`;
    case "w":
      return `${base} inset-y-3 left-0 w-1.5 cursor-w-resize`;
    case "ne":
      return `${base} right-0 top-0 size-3 cursor-ne-resize`;
    case "nw":
      return `${base} left-0 top-0 size-3 cursor-nw-resize`;
    case "se":
      return `${base} bottom-0 right-0 size-3 cursor-se-resize`;
    case "sw":
      return `${base} bottom-0 left-0 size-3 cursor-sw-resize`;
  }
}
