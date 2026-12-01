"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import CodeMirror, { EditorView, type Extension } from "@uiw/react-codemirror";
import { ApiError } from "@/src/lib/api/client";
import { readFile, writeFile } from "@/src/lib/api/files";
import { looksLikeText } from "@/src/lib/files/file-type";
import { useSelectedServer, useSession } from "@/src/lib/session";
import { useWindowServerId } from "@/src/lib/window-server";
import { setCloseGuard, useWindowManager } from "@/src/components/window/window-context";
import { SaveAsDialog } from "@/src/components/apps/editor/SaveAsDialog";
import {
  ViewerMessage,
  darkViewerButtonClass,
} from "@/src/components/apps/files/viewers/viewer-ui";
import {
  languageDescription,
  ncsEditorTheme,
  ncsHighlighting,
} from "@/src/components/apps/editor/editor-theme";

import { selectionContext } from "@/src/lib/ai-context";

type Loaded = { text: string; crlf: boolean; writable: boolean };

export function toDisk(text: string, crlf: boolean) {
  return crlf ? text.replace(/\r?\n/g, "\r\n") : text;
}

export function fromDisk(content: string): { text: string; crlf: boolean } {
  return { text: content.replace(/\r\n/g, "\n"), crlf: content.includes("\r\n") };
}

export function TextEditor({
  filePath,
  fileName,
  windowId,
  onClose,
}: {
  filePath?: string;
  fileName?: string;
  windowId: string;
  onClose: () => void;
}) {
  const scopedServer = useSelectedServer();
  const scopedServerId = useWindowServerId();
  const { servers } = useSession();
  // A document opened from the dock is not tied to a server, so fall back to the
  // active connection instead of leaving the editor unable to save.
  const fallbackServer = scopedServerId
    ? (servers.find((item) => item.id === scopedServerId) ?? null)
    : (scopedServer ?? servers.find((item) => item.connected === true) ?? null);
  const server = fallbackServer;
  const serverId = fallbackServer?.id || "";
  const { retitleWindow, openWindow } = useWindowManager();
  const editorRef = useRef<EditorView | null>(null);
  const [target, setTarget] = useState<{ path: string; name: string } | null>(
    filePath ? { path: filePath, name: fileName || filePath.split("/").pop() || filePath } : null,
  );
  const fileMode = target !== null;
  const activePath = target?.path;
  const name = target?.name || "Untitled";
  const [saveAsOpen, setSaveAsOpen] = useState(false);
  const [saveAsError, setSaveAsError] = useState<string | null>(null);
  // Path whose contents are already in memory; avoids re-reading a file we just wrote.
  const loadedPathRef = useRef<string | null>(null);

  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [refused, setRefused] = useState<{ title: string; detail: string } | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [value, setValue] = useState("");
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<{ ok: boolean; message: string } | null>(null);
  const [nonce, setNonce] = useState(0);
  const [language, setLanguage] = useState<{ name: string; extension: Extension | null }>({
    name: "",
    extension: null,
  });

  const ready = !fileMode || loaded !== null;
  const notConnected = fileMode && !serverId;
  const baseline = loaded?.text ?? "";
  const dirty = ready && value !== baseline;
  const writable = !fileMode || loaded?.writable !== false;

  const dirtyRef = useRef(false);
  useEffect(() => {
    dirtyRef.current = dirty;
  }, [dirty]);

  useEffect(() => {
    if (!activePath || !serverId) return;
    if (loadedPathRef.current === activePath) return;
    let cancelled = false;
    readFile(serverId, activePath)
      .then((result) => {
        if (cancelled) return;
        if (result.binary || !looksLikeText(result.content)) {
          setRefused({
            title: "This file can't be edited as text",
            detail: "It looks binary. Download it to work on it locally.",
          });
          return;
        }
        if (result.truncated) {
          setRefused({
            title: "This file is too large to edit here",
            detail: "Only the first 512 KB can be loaded. Use the Terminal or download it instead.",
          });
          return;
        }
        const { text, crlf } = fromDisk(result.content);
        loadedPathRef.current = activePath;
        setLoaded({ text, crlf, writable: result.writable !== false });
        setValue(text);
        setLoadError(null);
      })
      .catch((err) => {
        if (!cancelled) setLoadError(err instanceof ApiError ? err.message : "unable to read file");
      });
    return () => {
      cancelled = true;
    };
  }, [activePath, serverId, nonce]);

  useEffect(() => {
    const description = languageDescription(name);
    if (!description) return;
    let cancelled = false;
    description
      .load()
      .then((support) => {
        if (!cancelled) setLanguage({ name, extension: support.extension });
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [name]);

  useEffect(() => {
    setCloseGuard(
      windowId,
      () => !dirtyRef.current || window.confirm(`Discard unsaved changes to “${name}”?`),
    );
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      if (dirtyRef.current) event.preventDefault();
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => {
      setCloseGuard(windowId, null);
      window.removeEventListener("beforeunload", onBeforeUnload);
    };
  }, [windowId, name]);

  const saveAs = useCallback(
    async (destination: string) => {
      if (saving) return;
      setSaving(true);
      setSaveAsError(null);
      const snapshot = value;
      const crlf = loaded?.crlf ?? false;
      try {
        await writeFile(serverId, destination, toDisk(snapshot, crlf));
        const savedName = destination.split("/").filter(Boolean).pop() || destination;
        loadedPathRef.current = destination;
        setTarget({ path: destination, name: savedName });
        setLoaded({ text: snapshot, crlf, writable: true });
        setStatus({ ok: true, message: `Saved to ${destination}` });
        retitleWindow(windowId, savedName, {
          serverId,
          filePath: destination,
          fileName: savedName,
        });
        setSaveAsOpen(false);
      } catch (err) {
        setSaveAsError(err instanceof ApiError ? err.message : "save failed");
      } finally {
        setSaving(false);
      }
    },
    [loaded, retitleWindow, saving, serverId, value, windowId],
  );

  const save = useCallback(async () => {
    if (saving) return;
    if (!serverId) {
      setStatus({ ok: false, message: "Connect a server to save this document" });
      return;
    }
    if (!target) {
      setSaveAsError(null);
      setSaveAsOpen(true);
      return;
    }
    if (!loaded || !loaded.writable) return;
    if (value === loaded.text) return;
    setSaving(true);
    setStatus(null);
    const snapshot = value;
    try {
      await writeFile(serverId, target.path, toDisk(snapshot, loaded.crlf));
      setLoaded({ ...loaded, text: snapshot });
      setStatus({ ok: true, message: "Saved" });
    } catch (err) {
      const message = err instanceof ApiError ? err.message : "save failed";
      setStatus({ ok: false, message: `Not saved: ${message}` });
    } finally {
      setSaving(false);
    }
  }, [loaded, saving, serverId, target, value]);

  const saveAsDefaultName = target?.name || "untitled.txt";
  const languageExtension = language.name === name ? language.extension : null;
  const label = `Contents of ${name}`;
  const extensions = useMemo<Extension[]>(() => {
    const list: Extension[] = [
      ncsHighlighting,
      EditorView.contentAttributes.of({ "aria-label": label }),
    ];
    if (languageExtension) list.unshift(languageExtension);
    return list;
  }, [label, languageExtension]);

  function onKeyDownCapture(event: KeyboardEvent<HTMLDivElement>) {
    if ((event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === "s") {
      event.preventDefault();
      event.stopPropagation();
      void save();
    }
  }

  if (notConnected) {
    return (
      <ViewerMessage
        tone="danger"
        title="This window isn’t connected to a server"
        onClose={onClose}
      />
    );
  }
  if (loadError) {
    return (
      <ViewerMessage
        tone="danger"
        title={loadError}
        onRetry={() => {
          setLoadError(null);
          setNonce((n) => n + 1);
        }}
        onClose={onClose}
      />
    );
  }
  if (refused) {
    return <ViewerMessage title={refused.title} detail={refused.detail} onClose={onClose} />;
  }
  if (!ready) {
    return (
      <div className="flex h-full items-center justify-center text-sm text-white/50">
        Loading file…
      </div>
    );
  }

  const writableTarget = Boolean(target) && loaded?.writable !== false;
  const canSave = writableTarget || !target;

  return (
    <div className="ncs-app flex h-full flex-col" onKeyDownCapture={onKeyDownCapture}>
      <div className="ncs-toolbar flex items-center gap-2 border-b ncs-hairline px-3 py-2 text-[12px]">
        <span
          className="ncs-muted min-w-0 flex-1 truncate font-mono"
          title={activePath || undefined}
        >
          {activePath || name}
          {dirty ? (
            <span aria-label="Unsaved changes" className="ml-2 text-amber-300">
              ●
            </span>
          ) : null}
          {!fileMode ? <span className="ml-2 opacity-60">Not saved to a server</span> : null}
        </span>
        {status ? (
          <span role="status" className={status.ok ? "text-emerald-300" : "text-red-300"}>
            {status.message}
          </span>
        ) : null}
        <button
          type="button"
          className={darkViewerButtonClass}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => {
            try {
              const state = editorRef.current?.state;
              const text =
                state?.selection.ranges
                  .map((range) => state.doc.sliceString(range.from, range.to))
                  .filter(Boolean)
                  .join("\n") || "";
              const snapshot = selectionContext(
                "editor-selection",
                text,
                fileMode ? serverId : "",
                fileMode ? server?.name || "" : "",
                activePath,
              );
              openWindow("ai", {
                serverId: snapshot.serverId || undefined,
                serverName: snapshot.serverLabel,
                aiRequestId: crypto.randomUUID(),
                aiContext: snapshot,
              });
            } catch (error) {
              setStatus({
                ok: false,
                message: error instanceof Error ? error.message : "Unable to capture selection",
              });
            }
          }}
        >
          Ask AI about selection
        </button>
        {fileMode ? (
          <button
            type="button"
            className={darkViewerButtonClass}
            disabled={saving}
            onClick={() => {
              setSaveAsError(null);
              setSaveAsOpen(true);
            }}
          >
            Save As…
          </button>
        ) : null}
        <button
          type="button"
          className={darkViewerButtonClass}
          disabled={!canSave || (fileMode && !dirty) || saving}
          title={
            canSave
              ? !fileMode
                ? "Choose a folder on the server to save this document"
                : undefined
              : "Open a file from a server to save changes"
          }
          onClick={() => void save()}
        >
          {saving ? "Saving…" : "Save"}
        </button>
      </div>
      {!writable ? (
        <p
          role="alert"
          className="border-b border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[12px] text-amber-200"
        >
          Read-only: {server?.username ? `“${server.username}”` : "the SSH user"} can’t write this
          file. Saving with elevated permissions (sudo) isn’t supported; use the Terminal for this
          file.
        </p>
      ) : null}
      {saveAsOpen ? (
        <SaveAsDialog
          serverId={serverId}
          defaultName={saveAsDefaultName}
          saving={saving}
          error={saveAsError}
          onCancel={() => {
            if (!saving) setSaveAsOpen(false);
          }}
          onSave={(destination) => void saveAs(destination)}
        />
      ) : null}
      <div className="min-h-0 flex-1 overflow-hidden">
        <CodeMirror
          onCreateEditor={(view) => {
            editorRef.current = view;
          }}
          value={value}
          height="100%"
          theme={ncsEditorTheme}
          extensions={extensions}
          editable={writable}
          readOnly={!writable}
          basicSetup={{ tabSize: 2 }}
          placeholder={fileMode ? undefined : "Start typing…"}
          className="h-full"
          onChange={(next) => {
            setValue(next);
            setStatus(null);
          }}
        />
      </div>
    </div>
  );
}
