"use client";
import { useEffect, useRef, useState } from "react";
import { aiFetch } from "@/src/lib/ai";
import styles from "./ai.module.css";
export type NotesSelection = { include: boolean; revision: string };
type Notes = { notes: string; revision: string };
export function ServerNotes({
  serverId,
  serverName,
  busy,
  selection,
  onSelect,
}: {
  serverId: string;
  serverName: string;
  busy: boolean;
  selection: NotesSelection;
  onSelect: (value: NotesSelection) => void;
}) {
  const [saved, setSaved] = useState<Notes>({ notes: "", revision: "" });
  const [draft, setDraft] = useState("");
  const [loaded, setLoaded] = useState(false);
  const [working, setWorking] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const controller = useRef<AbortController | null>(null);
  const path = `server-notes?serverId=${encodeURIComponent(serverId)}`;
  useEffect(() => {
    const abort = new AbortController();
    aiFetch(path, { signal: abort.signal })
      .then((r) => r.json())
      .then((value: Notes) => {
        if (!abort.signal.aborted) {
          setSaved(value);
          setDraft(value.notes);
          setLoaded(true);
        }
      })
      .catch(() => {
        if (!abort.signal.aborted)
          setError("Saved notes could not be loaded. Retry when AI access is available.");
      });
    return () => {
      abort.abort();
      controller.current?.abort();
    };
  }, [path]);
  const dirty = draft !== saved.notes;
  async function update(save: boolean) {
    if (working || busy) return;
    const abort = new AbortController();
    controller.current = abort;
    setWorking(true);
    setError("");
    setMessage("");
    onSelect({ include: false, revision: "" });
    try {
      const response = await aiFetch(
        path,
        save
          ? {
              method: "PUT",
              signal: abort.signal,
              body: JSON.stringify({ notes: draft, revision: saved.revision }),
            }
          : { signal: abort.signal },
      );
      const value: Notes = await response.json();
      if (abort.signal.aborted) return;
      setSaved(value);
      setDraft(value.notes);
      setLoaded(true);
      setMessage(
        save
          ? "Notes saved for this server. Sharing is off until you select it below."
          : "Saved notes reloaded.",
      );
    } catch (err) {
      if (!abort.signal.aborted)
        setError(err instanceof Error ? err.message : "Unable to save notes");
    } finally {
      if (!abort.signal.aborted) setWorking(false);
    }
  }
  return (
    <details className={styles.context}>
      <summary>
        Server notes · {serverName}
        {selection.include ? " · included in this chat" : ""}
      </summary>
      <p className={styles.muted}>
        Saved only for this server in NCS. Other authorized operators of this installation can read
        them. Describe its purpose, OS, applications and paths—never passwords or keys.
      </p>
      <label>
        Saved server notes
        <textarea
          aria-label="Saved server notes"
          rows={3}
          value={draft}
          disabled={!loaded || working || busy}
          onChange={(e) => {
            setDraft(e.target.value);
            onSelect({ include: false, revision: "" });
          }}
          maxLength={8000}
        />
      </label>
      {error && <p role="alert">{error}</p>}
      {message && <p role="status">{message}</p>}
      <div className={styles.actions}>
        <button
          type="button"
          disabled={
            !loaded || working || busy || !dirty || new TextEncoder().encode(draft).length > 8000
          }
          onClick={() => void update(true)}
        >
          Save server notes
        </button>
        <button type="button" disabled={working || busy} onClick={() => void update(false)}>
          Reload server notes
        </button>
      </div>
      <label>
        <input
          type="checkbox"
          checked={selection.include}
          disabled={!loaded || dirty || !saved.notes || working || busy}
          onChange={(e) => onSelect({ include: e.target.checked, revision: saved.revision })}
        />{" "}
        Include saved server notes with my messages
      </label>
      <p className={styles.muted}>
        Saving does not send notes to AI. Selecting this option sends saved notes to your provider
        with each message. Start a new chat to remove previously shared context.
      </p>
    </details>
  );
}
