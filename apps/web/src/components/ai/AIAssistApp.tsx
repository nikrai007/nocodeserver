"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { aiFetch, loadAIConfig, consumeAIStream, type AIConfig, type AIMessage } from "@/src/lib/ai";
import { hostedAuthEnabled } from "@/src/lib/hosted-auth";
import { contextBytes, MAX_CONTEXT_BYTES, type ContextSnapshot } from "@/src/lib/ai-context";
import { useWindowManager, type WindowPayload } from "@/src/components/window/window-context";
import { useSession } from "@/src/lib/session";
import { isSampleServer } from "@/src/lib/sample-servers";
import styles from "./ai.module.css";
import { DiagnosticsPanel } from "./DiagnosticsPanel";
import { ServerNotes, type NotesSelection } from "./ServerNotes";

const emptyConfig: AIConfig = {
  revision: "",
  endpoint: "https://api.openai.com/v1/chat/completions",
  model: "",
  configured: false,
};
type ConnectionState = "loading" | "disconnected" | "saved" | "tested" | "failed";

export function AIAssistApp({ payload }: { payload?: WindowPayload }) {
  const { openWindow } = useWindowManager();
  const { servers } = useSession();
  const [profiles, setProfiles] = useState<AIConfig[]>([]);
  const selectedProfile = useRef("");
  const [config, setConfig] = useState(emptyConfig);
  const [connectionState, setConnectionState] = useState<ConnectionState>("loading");
  const [loaded, setLoaded] = useState(false);
  const [messages, setMessages] = useState<AIMessage[]>([]);
  const [draft, setDraft] = useState("");
  const [serverId, setServerId] = useState(payload?.aiContext?.serverId || payload?.serverId || "");
  const [snapshot, setSnapshot] = useState<ContextSnapshot | null>(payload?.aiContext || null);
  const [text, setText] = useState(payload?.aiContext?.text || "");
  const [notes, setNotes] = useState("");
  const [diagnostics, setDiagnostics] = useState(false);
  const [savedNotes, setSavedNotes] = useState<NotesSelection>({ include: false, revision: "" });
  const [shareContext, setShareContext] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [retryMessages, setRetryMessages] = useState<AIMessage[] | null>(null);
  const controller = useRef<AbortController | null>(null);
  const generation = useRef(0);
  const tail = useRef<HTMLDivElement | null>(null);
  const [manualTime, setManualTime] = useState(() => new Date().toISOString());
  const server = servers.find((item) => item.id === serverId);
  const disconnected = Boolean(serverId) && (!server?.connected || isSampleServer(serverId));
  const context: ContextSnapshot = {
    version: 1,
    serverId,
    serverLabel: server?.name || snapshot?.serverLabel || "",
    source: snapshot?.source || "manual",
    capturedAt: snapshot?.capturedAt || manualTime,
    text,
    notes,
    ...(snapshot?.path ? { path: snapshot.path } : {}),
  };
  const contextTooLarge = contextBytes(context) > MAX_CONTEXT_BYTES;

  const applyConfig = useCallback((value: AIConfig) => {
    const active = { ...emptyConfig, ...value };
    setConfig(active);
    setLoaded(true);
    setConnectionState(value.configured ? "saved" : "disconnected");
  }, []);
  const loadGeneration = useRef(0);
  const load = useCallback(
    (signal: AbortSignal) => {
      const currentLoad = ++loadGeneration.current;
      return loadAIConfig(selectedProfile.current, signal)
        .then((value: AIConfig) => {
          if (!signal.aborted && currentLoad === loadGeneration.current) applyConfig(value);
        })
        .catch((err: unknown) => {
          if (!signal.aborted && currentLoad === loadGeneration.current) {
            setConfig({ ...emptyConfig, id: selectedProfile.current });
            setLoaded(false);
            setConnectionState("failed");
            setError(err instanceof Error ? err.message : "Unable to load AI settings");
          }
        });
    },
    [applyConfig],
  );
  useEffect(() => {
    const abort = new AbortController();
    void load(abort.signal);
    void aiFetch("profiles", { signal: abort.signal })
      .then((r) => r.json())
      .then((data) => {
        if (!abort.signal.aborted) setProfiles(Array.isArray(data.profiles) ? data.profiles : []);
      })
      .catch(() => {});
    return () => {
      abort.abort();
      controller.current?.abort();
    };
  }, [load]);
  useEffect(() => {
    let pending: AbortController | undefined;
    const changed = () => {
      void aiFetch("profiles")
        .then((r) => r.json())
        .then((data) => setProfiles(Array.isArray(data.profiles) ? data.profiles : []))
        .catch(() => {});
      generation.current++;
      controller.current?.abort();
      pending?.abort();
      setBusy(false);
      setMessages([]);
      setRetryMessages(null);
      setDraft("");
      setShareContext(false);
      setSavedNotes({ include: false, revision: "" });
      setText("");
      setNotes("");
      setSnapshot(null);
      setError("");
      setConfig(emptyConfig);
      setLoaded(false);
      setConnectionState("loading");
      setNotice("Provider settings changed. A new chat has started.");
      pending = new AbortController();
      void load(pending.signal);
    };
    window.addEventListener("ncs-ai-config-changed", changed);
    return () => {
      pending?.abort();
      window.removeEventListener("ncs-ai-config-changed", changed);
    };
  }, [load]);
  useEffect(() => {
    if (messages.length > 0) tail.current?.scrollIntoView?.({ block: "nearest" });
  }, [messages]);
  useEffect(() => {
    if (disconnected) controller.current?.abort();
  }, [disconnected]);

  function resetChat() {
    setMessages([]);
    setRetryMessages(null);
    setDraft("");
    setError("");
    setNotice("");
    setShareContext(false);
    setSavedNotes({ include: false, revision: "" });
    setText("");
    setNotes("");
    setSnapshot(null);
    setManualTime(new Date().toISOString());
  }
  async function reload() {
    resetChat();
    setBusy(true);
    setConnectionState("loading");
    const abort = new AbortController();
    controller.current = abort;
    await load(abort.signal);
    setBusy(false);
    controller.current = null;
  }
  async function send(retry = false) {
    if (busy || !config.configured || disconnected || (shareContext && contextTooLarge)) return;
    if (!retry && (!draft.trim() || retryMessages)) return;
    const requestGeneration = generation.current;
    const next: AIMessage[] = retry
      ? retryMessages!
      : [...messages, { role: "user", content: draft.trim() }];
    if (!next) return;
    setMessages([...next, { role: "assistant", content: "" }]);
    setDraft("");
    setBusy(true);
    setError("");
    setNotice("");
    setRetryMessages(null);
    const abort = new AbortController();
    controller.current = abort;
    try {
      const response = await aiFetch("chat", {
        method: "POST",
        signal: abort.signal,
        body: JSON.stringify({
          mode: "assist",
          profileId: config.id || "",
          includeServerNotes: savedNotes.include,
          serverNotesRevision: savedNotes.include ? savedNotes.revision : "",
          configRevision: config.revision,
          serverId,
          messages: next,
          ...(shareContext ? { snapshot: context } : {}),
        }),
      });
      await consumeAIStream(response, (delta) =>
        setMessages((current) => {
          if (generation.current !== requestGeneration) return current;
          const copy = [...current];
          const last = copy.at(-1)!;
          copy[copy.length - 1] = { ...last, content: last.content + delta };
          return copy;
        }),
      );
    } catch (err) {
      if (generation.current !== requestGeneration) return;
      setRetryMessages(next);
      setError(
        abort.signal.aborted
          ? "Response stopped. The answer below is incomplete."
          : (err instanceof Error ? err.message : "AI response failed") +
              " The answer may be incomplete.",
      );
    } finally {
      if (config.id === "platform" && generation.current === requestGeneration) {
        setConfig((current) => ({ ...current, configured: false, requestsRemaining: undefined }));
        if (!abort.signal.aborted) {
          try {
            const refreshed = await loadAIConfig("platform", abort.signal);
            if (generation.current === requestGeneration && !abort.signal.aborted) {
              if (refreshed.revision === config.revision) setConfig(refreshed);
              else setNotice("Platform provider changed. Reload to start a new chat before sharing more context.");
            }
          } catch {
            if (generation.current === requestGeneration) setNotice("Reload to verify platform availability before sending another request.");
          }
        }
      }
      if (generation.current === requestGeneration) {
        setBusy(false);
        controller.current = null;
      }
    }
  }

  return (
    <section className={styles.app} aria-label="NCS AI Assist">
      <div className={styles.toolbar}>
        <div>
          <strong>NCS AI</strong>
          <div className={styles.muted} aria-live="polite">
            {connectionState === "loading"
              ? "Connecting…"
              : connectionState === "failed"
                ? "Unavailable"
                : config.configured
                  ? config.model
                  : "Set up your provider in Settings"}
          </div>
        </div>
        <div className={styles.actions}>
          <button aria-pressed="true" type="button">
            Assist
          </button>
          <button
            type="button"
            aria-disabled="true"
            title="Not implemented — only approved read-only diagnostics are available"
            onClick={() =>
              setNotice("Auto is coming soon. Assist cannot execute commands or modify files.")
            }
          >
            Auto · Soon
          </button>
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
      </div>
      <div className={styles.targetBar}>
        <label>
          AI model
          <select
            aria-label="Chat model"
            value={config.id || ""}
            disabled={busy || messages.length > 0}
            onChange={async (e) => {
              controller.current?.abort();
              selectedProfile.current = e.target.value;
              resetChat();
              setDiagnostics(false);
              setConfig(emptyConfig);
              setLoaded(false);
              setConnectionState("loading");
              const abort = new AbortController();
              controller.current = abort;
              await load(abort.signal);
              if (controller.current === abort) controller.current = null;
            }}
          >
            <option value="">
              Default provider{config.id ? "" : config.model ? ` · ${config.model}` : ""}
            </option>
            {hostedAuthEnabled() && <option value="platform">Platform AI · administrator managed</option>}
            {profiles
              .filter((p) => p.id)
              .map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name || p.model} · {p.model}
                </option>
              ))}
          </select>
        </label>
        <label>
          Working on{" "}
          <select
            aria-label="Chat target"
            value={serverId}
            disabled={busy || messages.length > 0}
            onChange={(e) => {
              resetChat();
              setServerId(e.target.value);
            }}
          >
            <option value="">General guidance — no server</option>
            {serverId && !server && <option value={serverId}>Unavailable server</option>}
            {servers
              .filter((item) => !isSampleServer(item.id))
              .map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                  {item.connected ? "" : " (disconnected)"}
                </option>
              ))}
          </select>
        </label>
        {messages.length > 0 && (
          <span className={styles.muted}>Start a new chat to change server or model.</span>
        )}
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
      {disconnected && (
        <p role="status" className={styles.notice}>
          Target disconnected or unavailable. Reconnect this server before sending. Its previous
          context has not been moved to another server.
        </p>
      )}
      {!loaded && (
        <div className={styles.actions} style={{ padding: "8px 16px" }}>
          <button type="button" disabled={busy} onClick={() => void reload()}>
            {loaded ? "Reload connection & new chat" : "Retry loading connection"}
          </button>
        </div>
      )}
      {serverId && (
        <ServerNotes
          key={serverId}
          serverId={serverId}
          serverName={server?.name || "Unavailable server"}
          busy={busy}
          selection={savedNotes}
          onSelect={setSavedNotes}
        />
      )}
      <details className={styles.context} open={snapshot !== null}>
        <summary>
          Message attachments · {shareContext ? "included with next message" : "optional"}
        </summary>
        <p className={styles.muted}>
          Temporary text for this chat; not saved as server notes. Review and remove secrets.
          Captured: {context.capturedAt} · Source: {context.source}
        </p>
        <label>
          Selected or pasted text
          <textarea
            aria-label="Server context"
            rows={3}
            disabled={busy}
            value={text}
            onChange={(e) => setText(e.target.value)}
            maxLength={16000}
          />
        </label>
        <label>
          Notes for this message
          <textarea
            aria-label="Notes for this message"
            rows={2}
            disabled={busy}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            maxLength={8000}
            placeholder="Describe OS, shell, paths or your task — no passwords"
          />
        </label>
        <details>
          <summary>Preview exact shared context ({contextBytes(context)} / 16000 bytes)</summary>
          <pre className={styles.text}>{JSON.stringify(context, null, 2)}</pre>
        </details>
        {contextTooLarge && (
          <p role="alert">Context exceeds 16 KB. Remove some text before sharing.</p>
        )}
        <label>
          <input
            type="checkbox"
            checked={shareContext}
            disabled={busy}
            onChange={(e) => setShareContext(e.target.checked)}
          />{" "}
          Share this context with my AI provider
        </label>
      </details>
      {config.id === "platform" && (
        <p className={styles.notice} role="status">
          {config.requestsRemaining === undefined ? "Reload to verify your platform request allotment." : `${config.requestsRemaining} requests remaining in your lifetime allotment.`}
          {" "}Each admitted request counts even if stopped or failed. This is not a token or money balance. Platform AI supports chat only here; widget generation and diagnostics are unavailable.
        </p>
      )}
      {diagnostics && config.id !== "platform" && (
        <div className={styles.diagnostics}>
          <DiagnosticsPanel
            serverId={serverId}
            revision={config.revision}
            onClose={() => setDiagnostics(false)}
          />
        </div>
      )}
      <div className={styles.messages} aria-label="Conversation" aria-busy={busy}>
        {!messages.length && (
          <div className={styles.empty}>
            <h2>What would you like to do?</h2>
            <p>
              Choose General guidance or a server above. Get help with errors or plan a deployment.
              You review and run commands yourself.
            </p>
            {!config.configured && (
              <button
                type="button"
                onClick={() =>
                  openWindow("settings", {
                    settingsSection: "ai",
                    settingsRequestId: crypto.randomUUID(),
                  })
                }
              >
                Set up AI in Settings
              </button>
            )}
          </div>
        )}
        {messages.map((message, i) => (
          <article key={i} className={message.role === "user" ? styles.user : styles.assistant}>
            <strong>
              {message.role === "user" ? "You" : "NCS Assist"}
              {retryMessages && i === messages.length - 1 ? " · Incomplete" : ""}
            </strong>
            <MessageBody text={message.content || (busy ? "Thinking…" : "No complete response.")} />
          </article>
        ))}
        <div ref={tail} />
      </div>
      <form
        className={styles.composer}
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
      >
        <textarea
          aria-label="Message AI"
          placeholder="What would you like help with?"
          maxLength={32000}
          rows={2}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          disabled={busy || !config.configured || Boolean(retryMessages) || disconnected}
        />
        <div className={styles.actions}>
          <button
            type="submit"
            disabled={
              busy ||
              !config.configured ||
              !draft.trim() ||
              Boolean(retryMessages) ||
              disconnected ||
              (shareContext && contextTooLarge)
            }
          >
            Send
          </button>
          {busy && (
            <button type="button" onClick={() => controller.current?.abort()}>
              Stop
            </button>
          )}
          {retryMessages && (
            <button
              type="button"
              disabled={busy || !config.configured || disconnected || (shareContext && contextTooLarge)}
              onClick={() => void send(true)}
            >
              Retry answer
            </button>
          )}
          <button
            type="button"
            disabled={busy || !config.configured || !serverId || disconnected || Boolean(config.id)}
            onClick={() => setDiagnostics(true)}
          >
            Review diagnostics
          </button>
          <button type="button" disabled={busy} onClick={resetChat}>
            New chat
          </button>
          <button
            type="button"
            disabled={!serverId || disconnected}
            onClick={() =>
              openWindow("terminal", {
                serverId,
                serverName: server?.name,
                terminalRequestId: crypto.randomUUID(),
              })
            }
          >
            Open target Terminal
          </button>
        </div>
        <p className={styles.muted}>
          Assist cannot run commands. Review commands before use. Chats are cleared when this window
          closes.
        </p>
      </form>
    </section>
  );
}

function MessageBody({ text }: { text: string }) {
  const parts = text.split(/(```[\s\S]*?```)/g);
  return (
    <>
      {parts.map((part, i) =>
        part.startsWith("```") && part.endsWith("```") ? (
          <CodeCard
            key={i}
            code={part
              .slice(3, -3)
              .replace(/^[^\n]*\n/, "")
              .trimEnd()}
          />
        ) : (
          <p className={styles.text} key={i}>
            {part}
          </p>
        ),
      )}
    </>
  );
}
function CodeCard({ code }: { code: string }) {
  const [feedback, setFeedback] = useState("");
  return (
    <div className={styles.code}>
      <button
        type="button"
        onClick={async () => {
          try {
            if (!navigator.clipboard) throw new Error();
            await navigator.clipboard.writeText(code);
            setFeedback("Copied");
          } catch {
            setFeedback("Clipboard unavailable. Select and copy manually.");
          }
        }}
      >
        Copy
      </button>
      <span role="status" className={styles.muted}>
        {" "}
        {feedback}
      </span>
      <pre>
        <code>{code}</code>
      </pre>
    </div>
  );
}
