"use client";

import { TextEditor } from "@/src/components/apps/editor/TextEditor";
import { useWindowManager, type WindowPayload } from "@/src/components/window/window-context";

export function EditorApp({ payload, windowId }: { payload?: WindowPayload; windowId: string }) {
  const { closeWindow } = useWindowManager();
  return (
    <TextEditor
      filePath={payload?.filePath}
      fileName={payload?.fileName}
      windowId={windowId}
      onClose={() => closeWindow(windowId)}
    />
  );
}
