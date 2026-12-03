"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { apiRequest, ApiError } from "@/src/lib/api/client";

type Config = { revision: string; enabled: boolean; endpoint: string; model: string; configured: boolean };
type Grant = { revision: string; eligible: boolean; requestLimit: number; requestsUsed: number };
type Props = { users: { id: string; disabledAt?: number | null }[]; onForbidden: () => void };
const button = "rounded-md border px-3 py-2 text-sm focus-visible:ring-2 focus-visible:ring-current disabled:opacity-60";
const input = "block w-full rounded-md border bg-transparent px-3 py-2 text-sm focus-visible:ring-2 focus-visible:ring-current";

export function PlatformAIAdminPanel({ users, onForbidden }: Props) {
  const [config, setConfig] = useState<Config | null>(null);
  const [apiKey, setAPIKey] = useState("");
  const [configBusy, setConfigBusy] = useState(false);
  const [configError, setConfigError] = useState("");
  const [configSaved, setConfigSaved] = useState(false);
  const [userID, setUserID] = useState("");
  const [grant, setGrant] = useState<Grant | null>(null);
  const [limit, setLimit] = useState("");
  const [grantBusy, setGrantBusy] = useState(false);
  const [grantError, setGrantError] = useState("");
  const [grantSaved, setGrantSaved] = useState(false);
  const configRequest = useRef<AbortController | null>(null);
  const grantRequest = useRef<AbortController | null>(null);

  const failureMessage = useCallback((failure: unknown) => {
    if (failure instanceof ApiError && (failure.status === 401 || failure.status === 403)) {
      configRequest.current?.abort(); grantRequest.current?.abort();
      setAPIKey(""); setConfig(null); setGrant(null); onForbidden(); return "";
    }
    return failure instanceof ApiError && failure.status === 409
      ? "Settings changed. Reload before saving again."
      : "Unable to complete this request. Check the settings and try again.";
  }, [onForbidden]);

  const loadConfig = useCallback(async () => {
    configRequest.current?.abort();
    const controller = new AbortController(); configRequest.current = controller;
    setConfigBusy(true); setConfigError(""); setConfigSaved(false); setAPIKey("");
    try {
      const value = await apiRequest<Config>("/api/admin/ai/platform", { signal: controller.signal });
      if (!controller.signal.aborted) setConfig(value);
    } catch (failure) { if (!controller.signal.aborted) setConfigError(failureMessage(failure)); }
    finally { if (!controller.signal.aborted) setConfigBusy(false); }
  }, [failureMessage]);

  const loadGrant = useCallback(async (id: string) => {
    grantRequest.current?.abort(); setGrant(null); setGrantError(""); setGrantSaved(false);
    if (!id) { setGrantBusy(false); return; }
    const controller = new AbortController(); grantRequest.current = controller; setGrantBusy(true);
    try {
      const value = await apiRequest<Grant>(`/api/admin/ai/eligibility/${encodeURIComponent(id)}`, { signal: controller.signal });
      if (!controller.signal.aborted) { setGrant(value); setLimit(String(value.requestLimit)); }
    } catch (failure) { if (!controller.signal.aborted) setGrantError(failureMessage(failure)); }
    finally { if (!controller.signal.aborted) setGrantBusy(false); }
  }, [failureMessage]);

  useEffect(() => { void loadConfig(); return () => { configRequest.current?.abort(); grantRequest.current?.abort(); }; }, [loadConfig]);

  async function saveConfig() {
    if (!config || configBusy) return;
    const controller = new AbortController(); configRequest.current = controller;
    const body = JSON.stringify({ revision: config.revision, enabled: config.enabled, endpoint: config.endpoint, model: config.model, apiKey });
    setAPIKey(""); setConfigBusy(true); setConfigError(""); setConfigSaved(false);
    try {
      const value = await apiRequest<Config>("/api/admin/ai/platform", { method: "PUT", body, signal: controller.signal });
      if (!controller.signal.aborted) { setConfig(value); setConfigSaved(true); }
    } catch (failure) { if (!controller.signal.aborted) setConfigError(failureMessage(failure)); }
    finally { if (!controller.signal.aborted) setConfigBusy(false); }
  }

  async function saveGrant() {
    if (!grant || !userID || grantBusy) return;
    const requestLimit = Number(limit);
    if (!limit.trim() || !Number.isSafeInteger(requestLimit) || requestLimit < grant.requestsUsed) {
      setGrantError("Enter a whole-number lifetime limit at least as large as requests already used."); return;
    }
    const controller = new AbortController(); grantRequest.current = controller;
    setGrantBusy(true); setGrantError(""); setGrantSaved(false);
    try {
      const value = await apiRequest<Grant>(`/api/admin/ai/eligibility/${encodeURIComponent(userID)}`, {
        method: "PUT", signal: controller.signal, body: JSON.stringify({ revision: grant.revision, eligible: grant.eligible, requestLimit }),
      });
      if (!controller.signal.aborted) { setGrant(value); setLimit(String(value.requestLimit)); setGrantSaved(true); }
    } catch (failure) { if (!controller.signal.aborted) setGrantError(failureMessage(failure)); }
    finally { if (!controller.signal.aborted) setGrantBusy(false); }
  }

  return <section aria-label="Platform AI controls" className="space-y-5 border-t pt-4">
    <div className="space-y-3">
      <h5 className="font-medium">Platform AI provider</h5>
      <p className="text-sm ncs-muted">Users must be eligible and explicitly select this provider. Personal providers remain separate.</p>
      {config && <fieldset disabled={configBusy} className="space-y-3">
        <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={config.enabled} onChange={event => setConfig({ ...config, enabled: event.target.checked })} />Enable platform AI</label>
        <label className="block text-sm">Provider endpoint<input className={input} type="url" value={config.endpoint} onChange={event => setConfig({ ...config, endpoint: event.target.value })} /></label>
        <label className="block text-sm">Platform model<input className={input} value={config.model} onChange={event => setConfig({ ...config, model: event.target.value })} /></label>
        <label className="block text-sm">New platform API key<input className={input} type="password" autoComplete="new-password" value={apiKey} maxLength={8192} onChange={event => setAPIKey(event.target.value)} /></label>
        <p className="text-sm ncs-muted">{config.configured ? "A key is stored. Leave blank to keep it; the stored key is never displayed." : "No key is stored. Add a key before enabling this provider."}</p>
        <button type="button" className={button} onClick={() => void saveConfig()}>Save platform provider</button>
      </fieldset>}
      <button type="button" className={button} disabled={configBusy} onClick={() => void loadConfig()}>Reload platform settings</button>
      {configBusy && <p role="status">Loading or saving platform settings…</p>}
      {configError && <p role="alert" className="text-sm">{configError}</p>}
      {configSaved && <p role="status" className="text-sm">Platform provider saved.</p>}
    </div>
    <div className="space-y-3">
      <h5 className="font-medium">Account eligibility and request allotment</h5>
      <p className="text-sm ncs-muted">Limits count lifetime requests, including failed requests. They do not reset and are not token or cost budgets.</p>
      <label className="block text-sm">Account for platform AI<select className={input} value={userID} onChange={event => { const id = event.target.value; setUserID(id); void loadGrant(id); }}>
        <option value="">Select an account</option>{users.filter(user => user.disabledAt == null).map(user => <option key={user.id} value={user.id}>{user.id}</option>)}
      </select></label>
      {grant && <fieldset disabled={grantBusy} className="space-y-3">
        <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={grant.eligible} onChange={event => setGrant({ ...grant, eligible: event.target.checked })} />Eligible for platform AI</label>
        <p className="text-sm">Requests already used: <output aria-label="Requests already used">{grant.requestsUsed}</output></p>
        <label className="block text-sm">Lifetime request limit<input className={input} type="number" min={grant.requestsUsed} max={Number.MAX_SAFE_INTEGER} step={1} value={limit} onChange={event => setLimit(event.target.value)} /></label>
        <button type="button" className={button} onClick={() => void saveGrant()}>Save account eligibility</button>
      </fieldset>}
      {userID && <button type="button" className={button} disabled={grantBusy} onClick={() => void loadGrant(userID)}>Reload account eligibility</button>}
      {grantBusy && <p role="status">Loading or saving account eligibility…</p>}
      {grantError && <p role="alert" className="text-sm">{grantError}</p>}
      {grantSaved && <p role="status" className="text-sm">Account eligibility saved.</p>}
    </div>
  </section>;
}
