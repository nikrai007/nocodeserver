"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { aiFetch, loadAIConfig, type AIConfig } from "@/src/lib/ai";
import { hostedAuthEnabled } from "@/src/lib/hosted-auth";
import styles from "./ai.module.css";
const emptyConfig: AIConfig = {
  revision: "",
  endpoint: "https://api.openai.com/v1/chat/completions",
  model: "",
  configured: false,
};
type ConnectionState = "loading" | "disconnected" | "saved" | "tested" | "failed";
export function AISettings() {
  const [profileId, setProfileId] = useState("");
  const [profiles, setProfiles] = useState<AIConfig[]>([]);
  const [models, setModels] = useState<string[]>([]);
  const [config, setConfig] = useState(emptyConfig);
  const [connectionDraft, setConnectionDraft] = useState(emptyConfig);
  const [connectionState, setConnectionState] = useState<ConnectionState>("loading");
  const [key, setKey] = useState("");
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const controller = useRef<AbortController | null>(null);
  const settingsDirty =
    key !== "" ||
    connectionDraft.endpoint !== config.endpoint ||
    connectionDraft.model !== config.model ||
    connectionDraft.name !== config.name;
  const applyConfig = useCallback((value: AIConfig) => {
    const active = value.configured || value.id === "platform"
      ? { ...emptyConfig, ...value }
      : { ...emptyConfig, id: value.id, revision: value.revision };
    setConfig(active);
    setConnectionDraft(active);
    setLoaded(true);
    setConnectionState(value.configured ? "saved" : "disconnected");
  }, []);
  const load = useCallback(
    (signal: AbortSignal) => {
      return loadAIConfig(profileId, signal)
        .then((value: AIConfig) => {
          if (!signal.aborted) applyConfig(value);
        })
        .catch((err: unknown) => {
          if (!signal.aborted) {
            setLoaded(false);
            setConnectionState("failed");
            setError(err instanceof Error ? err.message : "Unable to load AI settings");
          }
        });
    },
    [applyConfig, profileId],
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
  async function fetchModels() {
    if (busy || !loaded || profileId === "platform") return;
    setBusy(true);
    setError("");
    setModels([]);
    const abort = new AbortController();
    controller.current = abort;
    try {
      const data = await (
        await aiFetch("models", {
          method: "POST",
          signal: abort.signal,
          body: JSON.stringify({
            endpoint: connectionDraft.endpoint,
            apiKey: key,
            profileId,
            configRevision: config.revision,
          }),
        })
      ).json();
      if (!abort.signal.aborted) {
        setModels(data.models || []);
        setNotice(
          data.models?.length
            ? `${data.models.length} models found. Select one below.`
            : "No models returned. You can enter a model ID manually.",
        );
      }
    } catch (err) {
      if (!abort.signal.aborted)
        setError(err instanceof Error ? err.message : "Unable to fetch models");
    } finally {
      setBusy(false);
      controller.current = null;
    }
  }
  function resetChat() {
    window.dispatchEvent(new Event("ncs-ai-config-changed"));
  }
  async function reload() {
    setError("");
    setNotice("");
    setKey("");
    setBusy(true);
    setConnectionState("loading");
    const abort = new AbortController();
    controller.current = abort;
    await load(abort.signal);
    setBusy(false);
    controller.current = null;
  }
  async function configure(action: "save" | "test" | "delete") {
    if (busy || !loaded) return;
    if (profileId === "platform" && action !== "test") return;
    const abort = new AbortController();
    controller.current = abort;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      if (action === "save") {
        const response = await aiFetch(
          profileId ? `config?profileId=${encodeURIComponent(profileId)}` : "config",
          {
            method: "PUT",
            signal: abort.signal,
            body: JSON.stringify({
              name: connectionDraft.name || connectionDraft.model,
              endpoint: connectionDraft.endpoint,
              model: connectionDraft.model,
              apiKey: key,
              configRevision: config.revision,
            }),
          },
        );
        const saved: AIConfig = await response.json();
        setProfileId(saved.id || "");
        setProfiles((current) => [...current.filter((p) => p.id !== saved.id), saved]);
        setConfig(saved);
        setConnectionDraft(saved);
        setKey("");
        resetChat();
        setConnectionState("saved");
        setNotice(
          "Provider saved. Open chats have been reset. Test connection to verify these settings.",
        );
      } else if (action === "delete") {
        await aiFetch(profileId ? `config?profileId=${encodeURIComponent(profileId)}` : "config", {
          method: "DELETE",
          signal: abort.signal,
          body: JSON.stringify({ configRevision: config.revision }),
        });
        setProfiles((current) => current.filter((p) => (p.id || "") !== profileId));
        setProfileId("");
        setConfig(emptyConfig);
        setConnectionDraft(emptyConfig);
        setKey("");
        resetChat();
        setConnectionState("disconnected");
        setNotice("Provider and stored key removed.");
      } else {
        await aiFetch("test", {
          method: "POST",
          signal: abort.signal,
          body: JSON.stringify({ configRevision: config.revision, profileId }),
        });
        setConnectionState("tested");
        setNotice("Saved provider connection verified.");
      }
    } catch (err) {
      setKey("");
      setConnectionState("failed");
      setError(
        abort.signal.aborted
          ? "Operation stopped. Reload connection to check its current state."
          : err instanceof Error
            ? err.message
            : "AI request failed",
      );
    } finally {
      if (profileId === "platform") {
        setConfig((current) => ({ ...current, configured: false, requestsRemaining: undefined }));
        if (!abort.signal.aborted) await load(abort.signal);
      }
      setBusy(false);
      controller.current = null;
    }
  }

  return (
    <section className={`${styles.app} ${styles.settingsPage}`} aria-label="AI settings">
      <h3 className={styles.heading}>AI settings</h3>
      <label>
        Provider profile
        <select
          aria-label="Provider profile"
          value={profileId}
          disabled={busy}
          onChange={(e) => {
            setProfileId(e.target.value);
            setConfig({ ...emptyConfig, id: e.target.value });
            setConnectionState("loading");
            setKey("");
            setModels([]);
            setError("");
            setNotice("");
            setLoaded(false);
          }}
        >
          <option value="">Default provider</option>
          {hostedAuthEnabled() && <option value="platform">Platform AI · administrator managed</option>}
          {profiles
            .filter((p) => p.id)
            .map((p) => (
              <option key={p.id} value={p.id}>
                {p.name || p.model}
              </option>
            ))}
          <option value="new">＋ Add provider / model</option>
        </select>
      </label>
      <p className={styles.muted}>
        Connect your provider here, then open NCS AI from the toolbar to chat. Your model runs with
        your provider, not on your server.
      </p>
      <p className={styles.muted} role="status">
        {connectionState === "tested"
          ? "Connection verified"
          : config.configured
            ? "Provider saved"
            : connectionState === "loading"
              ? "Loading settings…"
              : "No active provider"}
      </p>
      {error && (
        <div className={styles.notice} role="alert">
          {error}
        </div>
      )}
      {notice && (
        <p className={styles.notice} role="status">
          {notice}
        </p>
      )}
      {profileId === "platform" ? (
        <div className={styles.settings}>
          <p>Platform AI · {config.model || "No available model"}</p>
          <p role="status">{config.requestsRemaining === undefined ? "Reload settings to verify the remaining allotment." : `${config.requestsRemaining} requests remaining in your lifetime allotment.`}</p>
          {!config.configured && <p>Platform AI is unavailable or your allotment is exhausted. Ask your administrator or choose your own provider.</p>}
          <p>Chat and connection tests each consume one request, including failed or stopped requests. This is a request allotment, not a token or money balance. Model discovery, widget generation and diagnostics are unavailable with Platform AI.</p>
          <button type="button" disabled={busy || !loaded || !config.configured} onClick={() => void configure("test")}>Test platform connection · uses 1 request</button>
        </div>
      ) : <form
        className={styles.settings}
        onSubmit={(e) => {
          e.preventDefault();
          void configure("save");
        }}
      >
        <label>
          Profile name
          <input
            aria-label="Profile name"
            readOnly={profileId === ""}
            value={profileId === "" ? "Default provider" : connectionDraft.name || ""}
            maxLength={100}
            disabled={busy || !loaded}
            onChange={(e) => setConnectionDraft({ ...connectionDraft, name: e.target.value })}
            placeholder="e.g. Kira · DeepSeek"
          />
        </label>
        <label>
          Provider protocol
          <input value="OpenAI-compatible Chat Completions" readOnly />
        </label>
        <label>
          Endpoint URL or API base URL
          <input
            type="url"
            required
            maxLength={2048}
            disabled={busy || !loaded}
            value={connectionDraft.endpoint}
            onChange={(e) => {
              setModels([]);
              setConnectionDraft({ ...connectionDraft, endpoint: e.target.value });
            }}
          />
        </label>
        <button
          type="button"
          disabled={busy || !loaded || !connectionDraft.endpoint || (!key && !config.configured)}
          onClick={() => void fetchModels()}
        >
          Fetch models
        </button>
        {models.length > 0 && (
          <label>
            Available models
            <select
              aria-label="Available models"
              value={models.includes(connectionDraft.model) ? connectionDraft.model : ""}
              onChange={(e) => setConnectionDraft({ ...connectionDraft, model: e.target.value })}
              disabled={busy}
            >
              <option value="" disabled>
                Select a model
              </option>
              {models.map((model) => (
                <option key={model} value={model}>
                  {model}
                </option>
              ))}
            </select>
          </label>
        )}
        <label>
          Model ID
          <input
            required
            maxLength={200}
            disabled={busy || !loaded}
            placeholder="Enter a model supported by your provider"
            value={connectionDraft.model}
            onChange={(e) => setConnectionDraft({ ...connectionDraft, model: e.target.value })}
          />
        </label>
        <label>
          API key
          <input
            type="password"
            autoComplete="new-password"
            maxLength={8192}
            disabled={busy || !loaded}
            value={key}
            placeholder={
              config.configured
                ? "Leave blank to keep saved key (same endpoint only)"
                : "Stored encrypted by NCS"
            }
            onChange={(e) => {
              setKey(e.target.value);
              setModels([]);
            }}
          />
        </label>
        <p className={styles.muted}>
          Saving changes starts a new chat. Test connection uses saved settings and may incur a
          small API charge. Keys stay in encrypted NCS backend storage.
        </p>
        {settingsDirty && (
          <p className={styles.muted}>
            Unsaved settings — current chat still uses the saved provider.
          </p>
        )}
        <div className={styles.actions}>
          <button disabled={busy || !loaded} type="submit">
            Save provider
          </button>
          <button
            disabled={busy || !loaded || !config.configured || settingsDirty}
            type="button"
            onClick={() => void configure("test")}
          >
            Test saved connection
          </button>
          <button
            disabled={busy}
            type="button"
            onClick={() => {
              setConnectionDraft(config);
              setKey("");
              setNotice("Changes discarded.");
            }}
          >
            Cancel edits
          </button>
          <button
            disabled={busy || !loaded || !config.configured}
            type="button"
            onClick={() => void configure("delete")}
          >
            Disconnect & remove key
          </button>
        </div>
      </form>}
      <div className={styles.actions}>
        <button type="button" disabled={busy} onClick={() => void reload()}>
          Reload settings
        </button>
        {busy && (
          <button type="button" onClick={() => controller.current?.abort()}>
            Stop
          </button>
        )}
      </div>
    </section>
  );
}
