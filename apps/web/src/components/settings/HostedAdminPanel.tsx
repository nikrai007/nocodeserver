"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { hostedAuthEnabled } from "@/src/lib/hosted-auth";
import { PlatformAIAdminPanel } from "./PlatformAIAdminPanel";

type User = { id: string; createdAt: number; disabledAt?: number | null; platformAdmin: boolean };
type AuditEvent = { id: string; action: string; targetUserId?: string | null; createdAt: number };
type UserPage = { users: User[]; nextCursor?: string };
type Action = "disable" | "enable" | "revoke-sessions";
type ActionResult = { action: string; userId: string; alreadyDisabled?: boolean; alreadyEnabled?: boolean; sessionsRevoked: number; applied: boolean };
const buttonClass = "rounded-md border px-3 py-2 text-sm focus-visible:ring-2 focus-visible:ring-current disabled:opacity-60";
const cellClass = "px-3 py-2 text-left align-top";
function date(value: number) { return new Date(value * 1000).toLocaleString(); }
// Same exact-ID rules as the support lookup: never put a path-like ID in a URL.
function exactId(id: string) {
  return !!id && id !== "." && id !== ".." && id === id.trim() && !id.includes("/") && !/[\u0000-\u001f\u007f-\u009f]/.test(id) && new TextEncoder().encode(id).length <= 255;
}

export function HostedAdminPanel() {
  return hostedAuthEnabled() ? <AdminPanel /> : null;
}

function AdminPanel() {
  const [users, setUsers] = useState<User[]>([]);
  const [events, setEvents] = useState<AuditEvent[]>([]);
  const [allowed, setAllowed] = useState(false);
  const [busy, setBusy] = useState(true);
  const [mutationBusy, setMutationBusy] = useState(false);
  const [error, setError] = useState(false);
  const [actionError, setActionError] = useState(false);
  const [cursor, setCursor] = useState<string>();
  const [pages, setPages] = useState(0);
  const [showPlatformAI, setShowPlatformAI] = useState(false);
  const abort = useRef<AbortController | null>(null);
  const actionAbort = useRef<AbortController | null>(null);
  const loading = useRef(false);
  const seen = useRef(new Set<string>());
  const deny = useCallback(() => {
    abort.current?.abort(); actionAbort.current?.abort(); loading.current = false;
    setAllowed(false); setUsers([]); setEvents([]); setCursor(undefined); setPages(0); setError(false); setShowPlatformAI(false);
    setMutationBusy(false); setActionError(false);
  }, []);

  async function load(after?: string) {
    if (loading.current) return;
    loading.current = true;
    const controller = new AbortController();
    abort.current = controller;
    setBusy(true); setError(false);
    try {
      const page = await apiRequest<UserPage>(`/api/admin/users?limit=50${after ? `&after=${encodeURIComponent(after)}` : ""}`, { signal: controller.signal });
      if (controller.signal.aborted) return;
      if (!after) {
        const audit = await apiRequest<{ events: AuditEvent[] }>("/api/admin/audit?limit=50", { signal: controller.signal });
        if (controller.signal.aborted) return;
        setEvents(audit.events.slice(0, 50));
        seen.current.clear();
      }
      if (after) seen.current.add(after);
      // ponytail: cap this read-only view at 250 rows; add server-side search if operators need more.
      setUsers(previous => {
        const combined = after ? [...previous, ...page.users.slice(0, 50)] : page.users.slice(0, 50);
        return combined.filter((user, index) => combined.findIndex(other => other.id === user.id) === index).slice(0, 250);
      });
      setCursor(typeof page.nextCursor === "string" && page.nextCursor.length <= 255 && !seen.current.has(page.nextCursor) ? page.nextCursor : undefined);
      setPages(previous => after ? previous + 1 : 1);
      setAllowed(true);
    } catch (failure) {
      if (controller.signal.aborted) return;
      if (failure instanceof ApiError && (failure.status === 403 || failure.status === 401)) {
        deny();
      } else setError(true);
    } finally {
      if (abort.current === controller) loading.current = false;
      if (!controller.signal.aborted) setBusy(false);
    }
  }

  function refresh() {
    setCursor(undefined); setPages(0); seen.current.clear(); setActionError(false);
    void load();
  }

  async function mutate(user: User, action: Action) {
    if (busy || mutationBusy) return;
    setActionError(false);
    if (!exactId(user.id)) { setActionError(true); return; }
    actionAbort.current?.abort();
    const controller = new AbortController();
    actionAbort.current = controller;
    setMutationBusy(true);
    try {
      const result = await apiRequest<ActionResult>(`/api/admin/users/${encodeURIComponent(user.id)}/${action}`, { method: "POST", signal: controller.signal });
      if (controller.signal.aborted) return;
      if (!result || result.userId !== user.id) throw new Error("Invalid action response");
      refresh();
    } catch (failure) {
      if (controller.signal.aborted) return;
      if (failure instanceof ApiError && (failure.status === 403 || failure.status === 401)) deny();
      else setActionError(true);
    } finally {
      if (!controller.signal.aborted) setMutationBusy(false);
    }
  }

  useEffect(() => {
    void load();
    return () => { abort.current?.abort(); actionAbort.current?.abort(); loading.current = false; };
  }, []);

  if (!allowed && !error) return null;
  return <section className="ncs-card mt-6 max-w-2xl space-y-3 rounded-[14px] p-4" aria-label="Platform administration">
    <h4 className="font-medium ncs-title">Platform administration</h4>
    <p className="text-sm ncs-muted">Account status, operator audit and platform AI policy. Account identifiers do not grant access to server resources.</p>
    {error && <div role="alert" className="space-y-2 text-sm"><p>Administrative data is unavailable. Try again.</p><button type="button" className={buttonClass} disabled={busy} onClick={() => void load()}>Retry</button></div>}
    {actionError && <div role="alert" className="space-y-2 text-sm"><p>Account action could not be confirmed. Reload accounts and try again.</p><button type="button" className={buttonClass} disabled={busy || mutationBusy} onClick={refresh}>Reload accounts</button></div>}
    {allowed && <>
      <button type="button" className={buttonClass} aria-expanded={showPlatformAI} onClick={() => setShowPlatformAI(value => !value)}>{showPlatformAI ? "Close platform AI controls" : "Manage platform AI"}</button>
      {showPlatformAI && <PlatformAIAdminPanel users={users} onForbidden={deny} />}
      <div className="overflow-x-auto" tabIndex={0} role="region" aria-label="Account status table">
        <table className="w-full text-sm"><caption className="text-left font-medium">Accounts</caption>
          <thead><tr>{["Account ID", "Created", "Status", "Role", "Actions"].map(label => <th key={label} scope="col" className={cellClass}>{label}</th>)}</tr></thead>
          <tbody>{users.map(user => <tr key={user.id}><td className={`${cellClass} break-all`}>{user.id}</td><td className={cellClass}>{date(user.createdAt)}</td><td className={cellClass}>{user.disabledAt != null ? "Disabled" : "Active"}</td><td className={cellClass}>{user.platformAdmin ? "Administrator" : "User"}</td>
            <td className={cellClass}><div className="flex flex-wrap gap-2">
              {user.disabledAt == null
                ? <button type="button" className={buttonClass} disabled={busy || mutationBusy} aria-label={`Disable ${user.id}`} onClick={() => void mutate(user, "disable")}>Disable</button>
                : <button type="button" className={buttonClass} disabled={busy || mutationBusy} aria-label={`Enable ${user.id}`} onClick={() => void mutate(user, "enable")}>Enable</button>}
              <button type="button" className={buttonClass} disabled={busy || mutationBusy} aria-label={`Revoke sessions for ${user.id}`} onClick={() => void mutate(user, "revoke-sessions")}>Revoke sessions</button>
            </div></td></tr>)}</tbody>
        </table>
        {!users.length && <p className="text-sm ncs-muted">No accounts found.</p>}
      </div>
      {cursor && pages < 5 && <button type="button" className={buttonClass} disabled={busy} onClick={() => void load(cursor)}>Load more accounts</button>}
      {cursor && pages >= 5 && <p className="text-sm ncs-muted">Showing up to 250 accounts. Reopen Settings to refresh.</p>}
      <div className="overflow-x-auto" tabIndex={0} role="region" aria-label="Operator audit table">
        <table className="w-full text-sm"><caption className="text-left font-medium">Recent operator audit (up to 50 events)</caption>
          <thead><tr>{["Time", "Action", "Target account ID"].map(label => <th key={label} scope="col" className={cellClass}>{label}</th>)}</tr></thead>
          <tbody>{events.map(event => <tr key={event.id}><td className={cellClass}>{date(event.createdAt)}</td><td className={`${cellClass} break-all`}>{event.action}</td><td className={`${cellClass} break-all`}>{event.targetUserId || "—"}</td></tr>)}</tbody>
        </table>
        {!events.length && <p className="text-sm ncs-muted">No operator events recorded.</p>}
      </div>
    </>}
    {(busy || mutationBusy) && <p role="status" className="text-sm ncs-muted">{mutationBusy ? "Applying account action…" : "Loading administrative data…"}</p>}
  </section>;
}
