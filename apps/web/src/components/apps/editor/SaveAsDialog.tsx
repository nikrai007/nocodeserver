"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError } from "@/src/lib/api/client";
import {
  joinPath,
  listFiles,
  parentPath,
  type FileEntry,
  type FileList,
} from "@/src/lib/api/files";
import { listPreviewFiles } from "@/src/lib/preview-files";
import { isSampleServer } from "@/src/lib/sample-servers";
import { FolderIcon } from "@/src/components/apps/files/file-icons";

const buttonClass =
  "rounded-md bg-white/10 px-3 py-1.5 text-[13px] text-white outline-none hover:bg-white/15 focus-visible:ring-2 focus-visible:ring-sky-400 disabled:opacity-40 disabled:hover:bg-white/10";
const primaryButtonClass =
  "rounded-md bg-sky-500 px-3 py-1.5 text-[13px] font-medium text-white outline-none hover:bg-sky-400 focus-visible:ring-2 focus-visible:ring-sky-300 disabled:opacity-40 disabled:hover:bg-sky-500";

function browse(serverId: string, path: string): Promise<FileList> {
  return isSampleServer(serverId)
    ? Promise.resolve(listPreviewFiles(serverId, path))
    : listFiles(serverId, path);
}

/** Validates the user-typed file name: no slashes, not empty, not a dot entry. */
export function validateFileName(name: string) {
  const trimmed = name.trim();
  if (!trimmed) return "Enter a file name";
  if (trimmed === "." || trimmed === "..") return "“" + trimmed + "” is not a valid file name";
  if (trimmed.includes("/")) return "A file name can't contain “/”";
  return null;
}

/** Splits a typed destination into a directory and a file name, e.g. "/a/b.txt" -> ["/a", "b.txt"]. */
export function splitDestination(input: string, fallbackDir: string) {
  const trimmed = input.trim();
  if (!trimmed) return { dir: fallbackDir, name: "" };
  if (!trimmed.includes("/")) return { dir: fallbackDir, name: trimmed };
  const dir = trimmed.slice(0, trimmed.lastIndexOf("/")) || "/";
  return { dir, name: trimmed.slice(trimmed.lastIndexOf("/") + 1) };
}

export function SaveAsDialog({
  serverId,
  defaultName,
  onCancel,
  onSave,
  saving,
  error,
}: {
  serverId: string;
  defaultName: string;
  onCancel: () => void;
  onSave: (path: string) => void;
  saving: boolean;
  error: string | null;
}) {
  const [path, setPath] = useState("~");
  const [pathDraft, setPathDraft] = useState("~");
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [name, setName] = useState(defaultName);
  const [listError, setListError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const nameRef = useRef<HTMLInputElement>(null);

  const load = useCallback(
    (target: string) => {
      browse(serverId, target)
        .then((result) => {
          setPath(result.path);
          setPathDraft(result.path);
          setEntries(result.entries.filter((entry) => entry.type === "dir"));
          setListError(null);
        })
        .catch((err) => {
          setListError(err instanceof ApiError ? err.message : "Unable to open this folder");
        })
        .finally(() => setLoading(false));
    },
    [serverId],
  );

  useEffect(() => {
    load("~");
  }, [load]);

  function go(target: string) {
    setLoading(true);
    load(target);
  }

  useEffect(() => {
    nameRef.current?.focus();
    nameRef.current?.select();
  }, []);

  const nameError = validateFileName(name);
  const destination = nameError ? null : joinPath(path, name.trim());

  function submit() {
    if (!destination || saving) return;
    onSave(destination);
  }

  return (
    <div
      className="absolute inset-0 z-30 flex items-center justify-center bg-black/45 p-4"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onCancel();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Save As"
        className="ncs-glass-card flex w-[min(560px,100%)] flex-col overflow-hidden rounded-xl text-white shadow-2xl"
        onKeyDown={(event) => {
          if (event.key === "Escape") {
            event.stopPropagation();
            onCancel();
          }
        }}
      >
        <div className="border-b ncs-hairline px-4 py-3">
          <h2 className="text-[13px] font-semibold">Save As</h2>
          <p className="mt-0.5 text-[11px] ncs-muted">
            Choose a folder on the server, then confirm the file name.
          </p>
        </div>

        <form
          className="flex min-h-0 flex-1 flex-col"
          onSubmit={(event) => {
            event.preventDefault();
            submit();
          }}
        >
          <div className="flex items-center gap-1.5 border-b ncs-hairline px-3 py-2">
            <button
              type="button"
              className={buttonClass}
              aria-label="Go to parent folder"
              disabled={path === "/" || loading}
              onClick={() => go(parentPath(path))}
            >
              ↑
            </button>
            <button
              type="button"
              className={buttonClass}
              aria-label="Go to home folder"
              disabled={loading}
              onClick={() => go("~")}
            >
              Home
            </button>
            <input
              aria-label="Save location"
              className="ncs-input min-w-0 flex-1 rounded-md px-2 py-1 text-[12px] font-mono outline-none focus:ring-2 focus:ring-sky-400"
              value={pathDraft}
              onChange={(event) => setPathDraft(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter") {
                  event.preventDefault();
                  go(pathDraft.trim() || "/");
                }
              }}
            />
            <button
              type="button"
              className={buttonClass}
              disabled={loading}
              onClick={() => go(pathDraft.trim() || "/")}
            >
              Go
            </button>
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto px-2 py-1.5" aria-label="Folders">
            {listError ? (
              <p role="alert" className="px-2 py-4 text-[12px] text-amber-300">
                {listError}
              </p>
            ) : loading ? (
              <p className="px-2 py-4 text-[12px] ncs-muted">Loading folders…</p>
            ) : entries.length === 0 ? (
              <p className="px-2 py-4 text-[12px] ncs-muted">No subfolders here.</p>
            ) : (
              <ul className="flex flex-col">
                {entries.map((entry) => (
                  <li key={entry.path}>
                    <button
                      type="button"
                      className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[12px] hover:bg-white/10"
                      onClick={() => go(entry.path)}
                    >
                      <span className="flex size-4 items-center justify-center">
                        <FolderIcon size={16} />
                      </span>
                      <span className="truncate">{entry.name}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>

          <div className="border-t ncs-hairline px-3 py-2.5">
            <div className="flex items-center gap-2">
              <label htmlFor="save-as-name" className="text-[12px] ncs-muted">
                File name
              </label>
              <input
                id="save-as-name"
                ref={nameRef}
                className="ncs-input min-w-0 flex-1 rounded-md px-2 py-1 text-[12px] outline-none focus:ring-2 focus:ring-sky-400"
                value={name}
                onChange={(event) => setName(event.target.value)}
              />
            </div>
            {nameError ? (
              <p role="alert" className="mt-1.5 text-[11px] text-amber-300">
                {nameError}
              </p>
            ) : (
              <p className="mt-1.5 truncate font-mono text-[11px] ncs-muted">{destination}</p>
            )}
            {error ? (
              <p role="alert" className="mt-1.5 text-[11px] text-red-300">
                {error}
              </p>
            ) : null}
            <div className="mt-2.5 flex items-center justify-end gap-2">
              <button type="button" className={buttonClass} onClick={onCancel}>
                Cancel
              </button>
              <button
                type="submit"
                aria-label="Save file"
                className={primaryButtonClass}
                disabled={!destination || saving}
              >
                {saving ? "Saving…" : "Save"}
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  );
}
