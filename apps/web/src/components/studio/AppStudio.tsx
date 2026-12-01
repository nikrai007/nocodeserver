"use client";
import { useEffect, useRef, useState } from "react";
import { aiFetch, type AIConfig } from "@/src/lib/ai";
import {
  exampleWidget,
  parseWidget,
  type InstalledWidget,
  type WidgetSpec,
} from "@/src/lib/widget-spec";
import { useWindowManager } from "@/src/components/window/window-context";
import { WidgetView } from "./WidgetView";
import styles from "@/src/components/ai/ai.module.css";
export function AppStudio() {
  const { openWindow } = useWindowManager();
  const [raw, setRaw] = useState(JSON.stringify(exampleWidget, null, 2));
  const [preview, setPreview] = useState<WidgetSpec | null>(null);
  const [prompt, setPrompt] = useState("");
  const [items, setItems] = useState<InstalledWidget[]>([]);
  const [editing, setEditing] = useState<InstalledWidget | null>(null);
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const request = useRef<AbortController | null>(null);
  useEffect(() => {
    const abort = new AbortController();
    void aiFetch("widgets", { signal: abort.signal })
      .then((r) => r.json())
      .then((data) => {
        if (!abort.signal.aborted) setItems(data.widgets || []);
      })
      .catch((err) => {
        if (!abort.signal.aborted)
          setError(err instanceof Error ? err.message : "Unable to load widgets");
      });
    return () => {
      abort.abort();
      request.current?.abort();
    };
  }, []);
  function edit(item: InstalledWidget | null) {
    setEditing(item);
    setRaw(JSON.stringify(item?.spec || exampleWidget, null, 2));
    setPreview(null);
    setRemoving(false);
    setError("");
    setNotice("");
  }
  function validate() {
    try {
      const spec = parseWidget(raw);
      setPreview(spec);
      setError("");
      setNotice("Preview ready. Review before installing.");
    } catch (err) {
      setPreview(null);
      setError(err instanceof Error ? err.message : "Invalid widget");
    }
  }
  async function perform(action: "draft" | "save" | "remove" | "reload") {
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    const abort = new AbortController();
    request.current = abort;
    try {
      if (action === "draft") {
        const config: AIConfig = await (await aiFetch("config", { signal: abort.signal })).json();
        if (!config.configured) throw new Error("Configure your provider in Settings → AI first.");
        const data = await (
          await aiFetch("widgets/draft", {
            method: "POST",
            signal: abort.signal,
            body: JSON.stringify({ prompt, configRevision: config.revision }),
          })
        ).json();
        const spec = parseWidget(JSON.stringify(data.spec));
        setRaw(JSON.stringify(spec, null, 2));
        setPreview(spec);
        setNotice("AI draft ready. Review it, then install explicitly.");
      } else if (action === "save") {
        if (!preview) throw new Error("Preview your widget before installing.");
        const spec = parseWidget(raw);
        const item: InstalledWidget = await (
          await aiFetch(editing ? `widgets/${editing.id}` : "widgets", {
            method: editing ? "PUT" : "POST",
            signal: abort.signal,
            body: JSON.stringify({ spec, revision: editing?.revision || "" }),
          })
        ).json();
        setEditing(item);
        setItems((current) => [item, ...current.filter((i) => i.id !== item.id)]);
        setRemoving(false);
        setNotice("Widget installed. Open it below or from Apps.");
        window.dispatchEvent(new Event("ncs-widgets-changed"));
      } else if (action === "remove" && editing) {
        await aiFetch(`widgets/${editing.id}`, {
          method: "DELETE",
          signal: abort.signal,
          body: JSON.stringify({ revision: editing.revision }),
        });
        setItems((current) => current.filter((i) => i.id !== editing.id));
        edit(null);
        setNotice("Widget removed. Already-open views keep their snapshot until closed.");
        window.dispatchEvent(new Event("ncs-widgets-changed"));
      } else if (action === "reload") {
        const data = await (await aiFetch("widgets", { signal: abort.signal })).json();
        setItems(data.widgets || []);
        edit(null);
        setNotice("Installed widgets reloaded. Select one to edit its latest version.");
      }
    } catch (err) {
      setError(
        abort.signal.aborted
          ? "Request stopped. Reload installed widgets before retrying a save or removal."
          : err instanceof Error
            ? err.message
            : "App Studio request failed",
      );
    } finally {
      setBusy(false);
      request.current = null;
    }
  }
  return (
    <section className={`${styles.app} ${styles.settingsPage}`} aria-label="App Studio">
      <div className={styles.toolbar}>
        <div>
          <h2 className={styles.heading}>App Studio</h2>
          <p className={styles.muted}>
            Describe → preview → install. Widgets cannot run commands or access server data.
          </p>
        </div>
        <button
          type="button"
          onClick={() =>
            openWindow("settings", {
              settingsSection: "ai",
              settingsRequestId: crypto.randomUUID(),
            })
          }
        >
          AI settings
        </button>
      </div>
      {error && (
        <p role="alert" className={styles.notice}>
          {error}
        </p>
      )}
      {notice && (
        <p role="status" className={styles.notice}>
          {notice}
        </p>
      )}
      <label>
        Describe your widget
        <textarea
          aria-label="Widget request"
          value={prompt}
          disabled={busy}
          rows={2}
          maxLength={4000}
          onChange={(e) => setPrompt(e.target.value)}
          placeholder="Make a deployment checklist with links to our documentation"
        />
      </label>
      <p className={styles.muted}>
        Only this description is sent to your saved provider. Drafting may incur provider charges.
        No server context or credentials are sent.
      </p>
      <div className={styles.actions}>
        <button
          type="button"
          disabled={busy || !prompt.trim()}
          onClick={() => void perform("draft")}
        >
          Draft with AI
        </button>
        <button type="button" disabled={busy} onClick={() => edit(null)}>
          New from template
        </button>
        {busy && (
          <button type="button" onClick={() => request.current?.abort()}>
            Stop
          </button>
        )}
      </div>
      <details>
        <summary>Installed widgets ({items.length})</summary>
        <div className={styles.actions}>
          {items.map((item) => (
            <button type="button" key={item.id} disabled={busy} onClick={() => edit(item)}>
              {item.spec.name}
            </button>
          ))}
          <button type="button" disabled={busy} onClick={() => void perform("reload")}>
            Reload installed widgets
          </button>
        </div>
      </details>
      <label>
        Widget JSON
        <textarea
          aria-label="Widget JSON"
          value={raw}
          rows={9}
          disabled={busy}
          maxLength={32000}
          onChange={(e) => {
            setRaw(e.target.value);
            setPreview(null);
            setRemoving(false);
          }}
          spellCheck={false}
        />
      </label>
      <div className={styles.actions}>
        <button type="button" disabled={busy} onClick={validate}>
          Preview widget
        </button>
        <button type="button" disabled={busy || !preview} onClick={() => void perform("save")}>
          {editing ? "Update installed widget" : "Install widget"}
        </button>
        {editing && (
          <>
            <button
              type="button"
              onClick={() =>
                openWindow("widget", { widgetId: editing.id, widgetName: editing.spec.name })
              }
            >
              Open installed widget
            </button>
            <button type="button" disabled={busy} onClick={() => setRemoving(!removing)}>
              Remove widget…
            </button>
          </>
        )}
      </div>
      {removing && (
        <div className={styles.notice}>
          <p>
            Remove this installed widget for all operators? Save a copy of the JSON first if you
            want to keep it.
          </p>
          <button type="button" disabled={busy} onClick={() => void perform("remove")}>
            Confirm removal
          </button>
        </div>
      )}
      {preview && <WidgetView key={JSON.stringify(preview)} spec={preview} />}
      <p className={styles.muted}>
        Installed definitions are encrypted in the NCS database and shared with authorized
        operators. No HTML, scripts, package builds or background network requests are supported.
      </p>
    </section>
  );
}
