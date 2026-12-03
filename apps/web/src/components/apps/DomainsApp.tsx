"use client";

import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  Cpu,
  FileCode2,
  Folder,
  Globe2,
  MemoryStick,
  HeartPulse,
  Play,
  Plus,
  RefreshCw,
  RotateCw,
  Search,
  ServerCog,
  ShieldCheck,
  ScrollText,
  SlidersHorizontal,
  Square,
  Trash2,
  X,
} from "lucide-react";
import { formatBytes, formatUptime } from "@/src/components/apps/monitor/format";
import {
  controlWorkload,
  checkWorkloadHealth,
  checkRouteTLS,
  createProxyRoute,
  deleteWorkload,
  deleteProxyRoute,
  getWorkloadLogs,
  getWorkloadActivity,
  getWorkloadRevisions,
  listWorkloads,
  runWorkload,
  rollbackWorkload,
  updateWorkload,
  type RunWorkloadInput,
  type ProxyRoute,
  type TLSCertificate,
  type WorkloadRevision,
  type Workload,
} from "@/src/lib/api/domains";
import { listFiles, parentPath, type FileEntry } from "@/src/lib/api/files";
import { listPreviewFiles } from "@/src/lib/preview-files";
import { isSampleServer } from "@/src/lib/sample-servers";
import { useSelectedServer, useSession } from "@/src/lib/session";
import type { Server } from "@/src/lib/servers";

type Filter = "all" | "running" | "stopped" | "managed";

export function DomainsApp() {
  const boundServer = useSelectedServer();
  const { selectedServer, servers } = useSession();
  const [serverOverride, setServerOverride] = useState<string | null>(null);
  const server =
    servers.find((item) => item.id === serverOverride) ||
    boundServer ||
    selectedServer ||
    servers.find((item) => item.connected) ||
    null;
  const explicitTarget = Boolean(serverOverride || boundServer || selectedServer);
  if (!server)
    return (
      <Empty
        title="No server selected"
        detail="Select a server to inspect its ports and services."
      />
    );
  if (server.connected === false)
    return (
      <Empty
        title="Server is disconnected"
        detail="Connect this server before managing its ports and services."
      />
    );
  return (
    <PortManager
      key={server.id}
      server={server}
      servers={servers}
      explicitTarget={explicitTarget}
      onServerChange={setServerOverride}
    />
  );
}

function PortManager({
  server,
  servers,
  explicitTarget,
  onServerChange,
}: {
  server: Server;
  servers: Server[];
  explicitTarget: boolean;
  onServerChange: (id: string) => void;
}) {
  const [items, setItems] = useState<Workload[]>([]);
  const [routes, setRoutes] = useState<ProxyRoute[]>([]);
  const [routesAvailable, setRoutesAvailable] = useState(true);
  const [view, setView] = useState<"ports" | "routes" | "fleet" | "history">("ports");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [observedAt, setObservedAt] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showRun, setShowRun] = useState(false);
  const [canManage, setCanManage] = useState(false);
  const [canManageRoutes, setCanManageRoutes] = useState(false);
  const readOnly = Boolean(isSampleServer(server.id) || !explicitTarget || !canManage);
  const serverId = server.id;

  const refresh = useCallback(
    async (quiet = false, signal?: AbortSignal) => {
      if (serverId) {
        try {
          const snapshot = await listWorkloads(serverId, { signal });
          if (signal?.aborted) return;
          const next = snapshot.workloads || [];
          setItems(next);
          setRoutes(snapshot.routes || []);
          setRoutesAvailable(snapshot.routesAvailable !== false);
          setCanManage(snapshot.capabilities?.canManage !== false);
          setCanManageRoutes(snapshot.capabilities?.canManageRoutes === true);
          setObservedAt(snapshot.observedAt);
          setSelectedId((id) => (id && next.some((item) => item.id === id) ? id : next[0]?.id || null));
          setError(null);
        } catch (reason) {
          if (signal?.aborted) return;
          setError(reason instanceof Error ? reason.message : "Unable to read ports and services");
        } finally {
          if (!quiet && !signal?.aborted) setLoading(false);
        }
      }
    },
    [serverId],
  );

  useEffect(() => {
    const controller = new AbortController();
    // eslint-disable-next-line react-hooks/set-state-in-effect -- initial remote snapshot load
    void refresh(true, controller.signal);
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") void refresh(true, controller.signal);
    }, 15_000);
    return () => {
      controller.abort();
      window.clearInterval(timer);
    };
  }, [refresh]);

  const visible = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return items.filter((item) => {
      if (filter === "running" && item.status !== "running") return false;
      if (filter === "stopped" && item.status !== "stopped") return false;
      if (filter === "managed" && !item.managed) return false;
      return (
        !needle ||
        [item.name, item.command, item.cwd, item.unit, item.port]
          .join(" ")
          .toLowerCase()
          .includes(needle)
      );
    });
  }, [filter, items, query]);
  const selected = items.find((item) => item.id === selectedId) || visible[0] || null;

  async function act(item: Workload, action: "start" | "stop" | "restart") {
    if (readOnly) {
      setError("Sample services are read-only. Connect a server to manage its processes.");
      return;
    }
    if (!window.confirm((action === "restart" ? "Redeploy " : action + " ") + item.name + "?"))
      return;
    setBusy(item.id + ":" + action);
    try {
      await controlWorkload(serverId, item, action);
      await refresh(true);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Workload action failed");
    } finally {
      setBusy(null);
    }
  }

  const running = items.filter((item) => item.status === "running").length;
  const managed = items.filter((item) => item.managed).length;
  const autoStart = items.filter((item) => item.autoStart).length;

  return (
    <div className="ncs-finder ncs-workloads relative flex h-full min-h-0 flex-col bg-[var(--finder-content)] text-[var(--finder-text)]">
      <header className="ncs-finder-toolbar flex shrink-0 items-center gap-3 px-4 py-3">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <h1 className="text-[15px] font-semibold tracking-tight">Port Manager</h1>
            <select
              aria-label="Target server"
              value={server.id}
              onChange={(event) => onServerChange(event.target.value)}
              className="ncs-finder-control h-6 max-w-[190px] rounded-[7px] px-2 text-[10px]"
            >
              {servers
                .filter((item) => item.connected)
                .map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name}
                  </option>
                ))}
            </select>
          </div>
          <p className="mt-0.5 text-[11px] ncs-finder-muted">
            Ports, services &amp; scripts
            {observedAt ? " · updated " + relativeTime(observedAt) : ""}
          </p>
        </div>
        <button
          type="button"
          onClick={() => void refresh()}
          disabled={loading}
          aria-label="Refresh ports and services"
          className="ncs-finder-control flex size-8 items-center justify-center rounded-[8px] outline-none focus-visible:ring-2 focus-visible:ring-[var(--finder-accent)] disabled:opacity-50"
        >
          <RefreshCw className={"size-3.5 " + (loading ? "animate-spin" : "")} />
        </button>
        <div className="ncs-finder-segment flex rounded-[8px] p-px">
          <button
            type="button"
            data-active={view === "ports"}
            onClick={() => setView("ports")}
            className="ncs-finder-segment-button rounded-[6px] px-2.5 py-1 text-[11px]"
          >
            Ports
          </button>
          <button
            type="button"
            data-active={view === "routes"}
            onClick={() => setView("routes")}
            className="ncs-finder-segment-button rounded-[6px] px-2.5 py-1 text-[11px]"
          >
            Routes {routes.length ? `· ${routes.length}` : ""}
          </button>
          <button
            type="button"
            data-active={view === "fleet"}
            onClick={() => setView("fleet")}
            className="ncs-finder-segment-button rounded-[6px] px-2.5 py-1 text-[11px]"
          >
            Fleet
          </button>
          <button
            type="button"
            data-active={view === "history"}
            onClick={() => setView("history")}
            className="ncs-finder-segment-button rounded-[6px] px-2.5 py-1 text-[11px]"
          >
            History
          </button>
        </div>
        <button
          type="button"
          onClick={() => setShowRun(true)}
          disabled={readOnly}
          title={readOnly ? "Select a connected server to create a service" : undefined}
          className="ncs-workloads-primary flex h-8 items-center gap-1.5 rounded-[8px] bg-[var(--finder-accent)] px-3 text-[12px] font-medium text-white outline-none hover:brightness-110 focus-visible:ring-2 focus-visible:ring-[var(--finder-accent)] disabled:cursor-not-allowed disabled:opacity-45"
        >
          <Plus className="size-3.5" /> New service
        </button>
      </header>

      <section
        aria-label="Port summary"
        className="grid shrink-0 grid-cols-4 border-b border-[var(--finder-hairline)]"
      >
        <Summary
          label="Listening"
          value={running}
          helper={items.length + " discovered"}
          icon={Activity}
          color="text-emerald-500"
        />
        <Summary
          label="Managed"
          value={managed}
          helper="start / stop / redeploy"
          icon={ServerCog}
          color="text-sky-500"
        />
        <Summary
          label="Exposed"
          value={
            items.filter((item) => item.exposure === "public" || item.exposure === "all interfaces")
              .length
          }
          helper="public or all interfaces"
          icon={Globe2}
          color="text-amber-500"
        />
        <Summary
          label="Conflicts"
          value={items.filter((item) => item.conflict).length}
          helper={autoStart + " auto-start enabled"}
          icon={AlertTriangle}
          color="text-rose-500"
        />
      </section>
      {error ? (
        <div
          role="alert"
          className="border-b border-rose-500/25 bg-rose-500/8 px-4 py-2 text-[11.5px] text-rose-600 dark:text-rose-300"
        >
          {error}
        </div>
      ) : null}

      {view === "history" ? (
        <HistoryPanel serverId={server.id} readOnly={readOnly} />
      ) : view === "fleet" ? (
        <FleetPanel servers={servers} />
      ) : view === "routes" ? (
        <RoutesPanel
          routes={routes}
          workloads={items}
          loading={loading}
          available={routesAvailable}
          serverId={server.id}
          canManage={canManageRoutes && !readOnly}
          onChanged={() => refresh()}
        />
      ) : (
        <>
          <div className="flex shrink-0 items-center gap-2 border-b border-[var(--finder-hairline)] px-4 py-2.5">
            <label className="relative min-w-[190px] flex-1">
              <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 ncs-finder-muted" />
              <input
                type="search"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder="Search port, service or folder"
                aria-label="Search ports and services"
                className="ncs-finder-search h-8 w-full rounded-[8px] pl-8 pr-3 text-[12px] outline-none"
              />
            </label>
            <div className="ncs-finder-segment flex rounded-[8px] p-px">
              {(["all", "running", "stopped", "managed"] as const).map((value) => (
                <button
                  key={value}
                  type="button"
                  data-active={filter === value}
                  onClick={() => setFilter(value)}
                  className="ncs-finder-segment-button rounded-[6px] px-2.5 py-1 text-[11px] capitalize"
                >
                  {value}
                </button>
              ))}
            </div>
          </div>

          <div className="ncs-workloads-body grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)_300px]">
            <div className="min-h-0 overflow-auto border-r border-[var(--finder-hairline)]">
              <table className="w-full min-w-[650px] table-fixed text-left text-[11.5px]">
                <thead className="ncs-finder-list-head sticky top-0 z-10">
                  <tr>
                    <th className="w-[27%] px-3 py-2 font-medium">Service</th>
                    <th className="w-[14%] px-3 py-2 font-medium">Port</th>
                    <th className="w-[26%] px-3 py-2 font-medium">Bind / exposure</th>
                    <th className="w-[13%] px-3 py-2 font-medium">Uptime</th>
                    <th className="w-[10%] px-3 py-2 font-medium">Boot</th>
                    <th className="w-[10%] px-3 py-2 text-right font-medium">Actions</th>
                  </tr>
                </thead>
                <tbody className="ncs-finder-rows">
                  {visible.map((item) => (
                    <Row
                      key={item.id}
                      item={item}
                      selected={selected?.id === item.id}
                      busy={busy?.startsWith(item.id) === true}
                      readOnly={readOnly}
                      onSelect={() => setSelectedId(item.id)}
                      onAct={(action) => void act(item, action)}
                    />
                  ))}
                </tbody>
              </table>
              {!loading && !visible.length ? (
                <EmptyInline hasItems={Boolean(items.length)} />
              ) : null}
            </div>
            <DetailPanel
              key={selected ? `${server.id}:${selected.id}` : `${server.id}:none`}
              item={selected}
              serverId={server.id}
              busy={busy}
              readOnly={readOnly}
              onAct={(action) => selected && void act(selected, action)}
              onDeleted={() => void refresh()}
              onUpdated={() => refresh()}
            />
          </div>
        </>
      )}
      {showRun ? (
        <RunSheet
          serverId={server.id}
          onClose={() => setShowRun(false)}
          onRun={async (input) => {
            await runWorkload(server.id, input);
            setShowRun(false);
            await refresh();
          }}
        />
      ) : null}
    </div>
  );
}

function HistoryPanel({ serverId, readOnly }: { serverId: string; readOnly: boolean }) {
  const [activity, setActivity] = useState("");
  const [revisions, setRevisions] = useState<WorkloadRevision[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    let active = true;
    void Promise.all([getWorkloadActivity(serverId), getWorkloadRevisions(serverId)])
      .then(([activityResult, revisionResult]) => {
        if (active) {
          setActivity(activityResult.activity);
          setRevisions(revisionResult.revisions);
        }
      })
      .catch((reason) => {
        if (active) setError(reason instanceof Error ? reason.message : "History unavailable");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [serverId]);
  return (
    <div className="min-h-0 flex-1 overflow-auto p-4">
      <h2 className="text-[14px] font-semibold">Service activity</h2>
      <p className="mt-0.5 text-[10.5px] ncs-finder-muted">
        Server-native lifecycle, restart and failure history for NCS-managed units.
      </p>
      {loading ? (
        <p className="py-16 text-center text-[11px] ncs-finder-muted">Loading history…</p>
      ) : null}
      {error ? <p className="mt-4 text-[11px] text-rose-500">{error}</p> : null}
      {!loading && !error ? (
        <div className="mt-4 grid min-h-0 grid-cols-[minmax(0,1fr)_300px] gap-3">
          <pre className="min-h-40 overflow-auto rounded-[10px] border border-[var(--finder-hairline)] bg-black/75 p-3 font-mono text-[10.5px] leading-5 text-slate-200 whitespace-pre-wrap">
            {activity || "No service activity has been recorded yet."}
          </pre>
          <section className="rounded-[10px] border border-[var(--finder-hairline)] p-3">
            <h3 className="text-[11.5px] font-semibold">Configuration revisions</h3>
            <p className="mt-0.5 text-[9.5px] ncs-finder-muted">
              Snapshots created before NCS overwrites a unit or policy.
            </p>
            <div className="mt-2 space-y-1.5">
              {revisions.map((revision) => (
                <div
                  key={`${revision.unit}:${revision.id}`}
                  className="rounded-[8px] bg-[var(--finder-nav-hover)] p-2"
                >
                  <p className="truncate font-mono text-[9.5px]" title={revision.unit}>
                    {revision.unit}
                  </p>
                  <div className="mt-1 flex items-center justify-between gap-2">
                    <span className="text-[9px] capitalize ncs-finder-muted">
                      {revision.kind} · {new Date(revision.createdAt * 1000).toLocaleString()}
                    </span>
                    <button
                      type="button"
                      disabled={readOnly}
                      onClick={async () => {
                        if (
                          !window.confirm(`Restore ${revision.kind} revision for ${revision.unit}?`)
                        )
                          return;
                        try {
                          await rollbackWorkload(serverId, revision.unit, revision.id);
                        } catch (reason) {
                          setError(reason instanceof Error ? reason.message : "Rollback failed");
                        }
                      }}
                      className="rounded-[6px] px-1.5 py-1 text-[9.5px] text-[var(--finder-accent)] hover:bg-[var(--finder-content)] disabled:opacity-40"
                    >
                      Restore
                    </button>
                  </div>
                </div>
              ))}
              {!revisions.length ? (
                <p className="py-5 text-center text-[10px] ncs-finder-muted">No revisions yet.</p>
              ) : null}
            </div>
          </section>
        </div>
      ) : null}
    </div>
  );
}

function FleetPanel({
  servers,
}: {
  servers: Array<{ id: string; name: string; connected?: boolean }>;
}) {
  const connected = useMemo(
    () => servers.filter((server) => server.connected !== false),
    [servers],
  );
  const [rows, setRows] = useState<
    Array<{
      id: string;
      name: string;
      ports: number;
      managed: number;
      routes: number;
      exposed: number;
      conflicts: number;
      error?: string;
    }>
  >([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const controller = new AbortController();
    void Promise.all(
      connected.map(async (server) => {
        try {
          const snapshot = await listWorkloads(server.id, { signal: controller.signal });
          return {
            id: server.id,
            name: server.name,
            ports: snapshot.workloads.filter((item) => item.status === "running").length,
            managed: snapshot.workloads.filter((item) => item.managed).length,
            routes: snapshot.routes.length,
            exposed: snapshot.workloads.filter(
              (item) => item.exposure === "public" || item.exposure === "all interfaces",
            ).length,
            conflicts: snapshot.workloads.filter((item) => item.conflict).length,
          };
        } catch (reason) {
          return {
            id: server.id,
            name: server.name,
            ports: 0,
            managed: 0,
            routes: 0,
            exposed: 0,
            conflicts: 0,
            error: reason instanceof Error ? reason.message : "Unavailable",
          };
        }
      }),
    ).then((next) => {
      if (!controller.signal.aborted) {
        setRows(next);
        setLoading(false);
      }
    });
    return () => controller.abort();
  }, [connected]);

  return (
    <div className="min-h-0 flex-1 overflow-auto p-4">
      <div className="mb-3">
        <h2 className="text-[14px] font-semibold">Fleet overview</h2>
        <p className="mt-0.5 text-[10.5px] ncs-finder-muted">
          Port and route posture across {connected.length} connected servers.
        </p>
      </div>
      <div className="grid grid-cols-1 gap-2 lg:grid-cols-2">
        {rows.map((row) => (
          <article
            key={row.id}
            className="rounded-[10px] border border-[var(--finder-hairline)] p-3"
          >
            <div className="flex items-center justify-between gap-3">
              <div className="min-w-0">
                <h3 className="truncate text-[12.5px] font-semibold">{row.name}</h3>
                <p className="truncate font-mono text-[9.5px] ncs-finder-muted">{row.id}</p>
              </div>
              <span
                className={"size-2 rounded-full " + (row.error ? "bg-rose-500" : "bg-emerald-500")}
                title={row.error || "Available"}
              />
            </div>
            {row.error ? (
              <p className="mt-3 text-[10.5px] text-rose-500">{row.error}</p>
            ) : (
              <dl className="mt-3 grid grid-cols-5 gap-2 text-center">
                <FleetDatum label="Listening" value={row.ports} />
                <FleetDatum label="Managed" value={row.managed} />
                <FleetDatum label="Routes" value={row.routes} />
                <FleetDatum label="Exposed" value={row.exposed} warn={row.exposed > 0} />
                <FleetDatum label="Conflicts" value={row.conflicts} warn={row.conflicts > 0} />
              </dl>
            )}
          </article>
        ))}
      </div>
      {!loading && !rows.length ? (
        <div className="py-16 text-center text-[11.5px] ncs-finder-muted">
          No connected servers are available.
        </div>
      ) : null}
      {loading ? (
        <div className="py-16 text-center text-[11.5px] ncs-finder-muted">
          Reading fleet posture…
        </div>
      ) : null}
    </div>
  );
}

function FleetDatum({ label, value, warn }: { label: string; value: number; warn?: boolean }) {
  return (
    <div className="rounded-[8px] bg-[var(--finder-nav-hover)] px-1 py-2">
      <dd className={"text-[14px] font-semibold " + (warn ? "text-amber-500" : "")}>{value}</dd>
      <dt className="mt-0.5 text-[8.5px] uppercase tracking-[0.06em] ncs-finder-muted">{label}</dt>
    </div>
  );
}

function RoutesPanel({
  routes,
  workloads,
  loading,
  available,
  serverId,
  canManage,
  onChanged,
}: {
  routes: ProxyRoute[];
  workloads: Workload[];
  loading: boolean;
  available: boolean;
  serverId: string;
  canManage: boolean;
  onChanged: () => Promise<void>;
}) {
  const [certificates, setCertificates] = useState<Record<string, TLSCertificate>>({});
  const [checking, setChecking] = useState<string | null>(null);
  const [tlsError, setTLSError] = useState<Record<string, string>>({});
  const [showAdd, setShowAdd] = useState(false);
  const [routeBusy, setRouteBusy] = useState(false);
  const [routeError, setRouteError] = useState<string | null>(null);
  const [form, setForm] = useState({
    domain: "",
    port: "3000",
    provider: "caddy" as "caddy" | "nginx",
    tls: "automatic" as "off" | "automatic",
  });
  useEffect(() => {
    setCertificates({});
    setChecking(null);
    setTLSError({});
  }, [serverId]);
  return (
    <div className="min-h-0 flex-1 overflow-auto p-4">
      <div className="mb-3 flex items-start justify-between gap-3">
        <div>
          <h2 className="text-[14px] font-semibold">Reverse proxy routes</h2>
          <p className="mt-0.5 text-[10.5px] ncs-finder-muted">
            Discovery and validated managed configuration for Nginx and Caddy.
          </p>
        </div>
        <button
          type="button"
          disabled={!canManage}
          onClick={() => setShowAdd((current) => !current)}
          className="ncs-finder-control h-7 rounded-[8px] px-2.5 text-[10.5px] disabled:opacity-40"
        >
          {showAdd ? "Cancel" : "+ Add route"}
        </button>
      </div>
      {showAdd ? (
        <div className="mb-3 rounded-[10px] border border-[var(--finder-hairline)] p-3">
          <div className="grid grid-cols-[1fr_90px_100px_110px_auto] items-end gap-2">
            <Field label="Domain">
              <input
                value={form.domain}
                onChange={(event) =>
                  setForm((current) => ({ ...current, domain: event.target.value }))
                }
                placeholder="api.example.com"
                className="ncs-finder-control h-7 w-full rounded-[8px] px-2 text-[11px]"
              />
            </Field>
            <Field label="Port">
              <input
                type="number"
                min={1}
                max={65535}
                value={form.port}
                onChange={(event) =>
                  setForm((current) => ({ ...current, port: event.target.value }))
                }
                className="ncs-finder-control h-7 w-full rounded-[8px] px-2 text-[11px]"
              />
            </Field>
            <Field label="Provider">
              <select
                value={form.provider}
                onChange={(event) => {
                  const provider = event.target.value as "caddy" | "nginx";
                  setForm((current) => ({
                    ...current,
                    provider,
                    tls: provider === "nginx" ? "off" : current.tls,
                  }));
                }}
                className="ncs-finder-control h-7 w-full rounded-[8px] px-2 text-[11px]"
              >
                <option value="caddy">Caddy</option>
                <option value="nginx">Nginx</option>
              </select>
            </Field>
            <Field label="TLS">
              <select
                value={form.tls}
                onChange={(event) =>
                  setForm((current) => ({
                    ...current,
                    tls: event.target.value as "off" | "automatic",
                  }))
                }
                className="ncs-finder-control h-7 w-full rounded-[8px] px-2 text-[11px]"
              >
                <option value="off">HTTP only</option>
                {form.provider === "caddy" ? <option value="automatic">Automatic</option> : null}
              </select>
            </Field>
            <button
              type="button"
              disabled={routeBusy || !form.domain.trim() || !Number(form.port)}
              onClick={async () => {
                setRouteBusy(true);
                setRouteError(null);
                try {
                  await createProxyRoute(serverId, {
                    ...form,
                    domain: form.domain.trim(),
                    port: Number(form.port),
                  });
                  await onChanged();
                  setShowAdd(false);
                } catch (reason) {
                  setRouteError(
                    reason instanceof Error ? reason.message : "Unable to create route",
                  );
                } finally {
                  setRouteBusy(false);
                }
              }}
              className="ncs-workloads-primary h-7 rounded-[8px] bg-[var(--finder-accent)] px-3 text-[10.5px] font-medium text-white disabled:opacity-40"
            >
              {routeBusy ? "Applying…" : "Validate & apply"}
            </button>
          </div>
          <p className="mt-2 text-[9.5px] ncs-finder-muted">
            Requires an existing conf.d import and passwordless administrative validation/reload
            access.
          </p>
          {routeError ? <p className="mt-1 text-[10px] text-rose-500">{routeError}</p> : null}
        </div>
      ) : null}
      <div className="overflow-hidden rounded-[10px] border border-[var(--finder-hairline)]">
        <table className="w-full min-w-[680px] table-fixed text-left text-[11.5px]">
          <thead className="ncs-finder-list-head">
            <tr>
              <th className="w-[27%] px-3 py-2 font-medium">Domain</th>
              <th className="w-[25%] px-3 py-2 font-medium">Upstream</th>
              <th className="w-[12%] px-3 py-2 font-medium">Service</th>
              <th className="w-[12%] px-3 py-2 font-medium">TLS health</th>
              <th className="w-[24%] px-3 py-2 font-medium">Source</th>
            </tr>
          </thead>
          <tbody className="ncs-finder-rows">
            {routes.map((route) => {
              const target = workloads.find((item) => item.port === route.port);
              const certificate = certificates[route.domain];
              return (
                <tr key={`${route.provider}:${route.domain}:${route.upstream}`}>
                  <td className="px-3 py-2.5 font-medium">{route.domain}</td>
                  <td className="truncate px-3 py-2.5 font-mono" title={route.upstream}>
                    {route.upstream}
                  </td>
                  <td className="px-3 py-2.5">
                    <span
                      className={
                        target?.status === "running" ? "text-emerald-500" : "ncs-finder-muted"
                      }
                    >
                      {target
                        ? `${target.name} · :${route.port}`
                        : route.port
                          ? `Unmatched · :${route.port}`
                          : "Unknown"}
                    </span>
                  </td>
                  <td className="px-3 py-2.5 capitalize">
                    {route.tls === "off" ? (
                      <span className="text-amber-500">Off</span>
                    ) : (
                      <button
                        type="button"
                        disabled={checking === route.domain}
                        title={
                          certificate?.issuer ||
                          tlsError[route.domain] ||
                          `Inspect live certificate · ${route.tls}`
                        }
                        onClick={async () => {
                          setChecking(route.domain);
                          setTLSError((current) => ({ ...current, [route.domain]: "" }));
                          try {
                            const result = await checkRouteTLS(serverId, route.domain);
                            setCertificates((current) => ({ ...current, [route.domain]: result }));
                          } catch (reason) {
                            setTLSError((current) => ({
                              ...current,
                              [route.domain]:
                                reason instanceof Error ? reason.message : "TLS check failed",
                            }));
                          } finally {
                            setChecking(null);
                          }
                        }}
                        className={
                          "rounded-[6px] px-1.5 py-1 text-left text-[10.5px] hover:bg-[var(--finder-nav-hover)] disabled:opacity-50 " +
                          (certificate?.status === "expired" || certificate?.status === "expiring"
                            ? "text-amber-500"
                            : "text-emerald-500")
                        }
                      >
                        {checking === route.domain
                          ? "Checking…"
                          : certificate
                            ? `${certificate.status} · ${certificate.daysRemaining}d`
                            : tlsError[route.domain]
                              ? "Check failed"
                              : "Check TLS"}
                      </button>
                    )}
                  </td>
                  <td className="px-3 py-2.5">
                    <div className="flex items-center justify-between gap-2">
                      <span className="block capitalize">{route.provider}</span>
                      {route.configPath.includes("/ncs-") ? (
                        <button
                          type="button"
                          disabled={!canManage || routeBusy}
                          onClick={async () => {
                            if (!window.confirm(`Remove managed route ${route.domain}?`)) return;
                            setRouteBusy(true);
                            setRouteError(null);
                            try {
                              await deleteProxyRoute(serverId, route);
                              await onChanged();
                            } catch (reason) {
                              setRouteError(
                                reason instanceof Error ? reason.message : "Unable to remove route",
                              );
                            } finally {
                              setRouteBusy(false);
                            }
                          }}
                          className="text-[9px] text-rose-500 disabled:opacity-40"
                        >
                          Remove
                        </button>
                      ) : null}
                    </div>
                    <span
                      className="block truncate font-mono text-[9.5px] ncs-finder-muted"
                      title={route.configPath}
                    >
                      {route.configPath}
                    </span>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {!loading && !routes.length ? (
        <div className="py-16 text-center text-[11.5px] ncs-finder-muted">
          {available
            ? "No common Nginx or Caddy reverse-proxy routes were discovered."
            : "Route discovery is unavailable on this server. Port management remains available."}
        </div>
      ) : null}
    </div>
  );
}

function Summary({
  label,
  value,
  helper,
  icon: Icon,
  color,
}: {
  label: string;
  value: string | number;
  helper: string;
  icon: typeof Activity;
  color: string;
}) {
  return (
    <article className="min-w-0 border-r border-[var(--finder-hairline)] px-3 py-2.5 last:border-r-0">
      <div className="flex items-center gap-2">
        <span
          className={
            "flex size-7 items-center justify-center rounded-[8px] bg-[var(--finder-nav-hover)] " +
            color
          }
        >
          <Icon className="size-3.5" />
        </span>
        <div className="min-w-0">
          <p className="text-[10.5px] ncs-finder-muted">{label}</p>
          <p className="truncate text-[17px] font-semibold tabular-nums">{value}</p>
        </div>
      </div>
      <p className="mt-1 truncate text-[10px] ncs-finder-muted">{helper}</p>
    </article>
  );
}

function Row({
  item,
  selected,
  busy,
  readOnly,
  onSelect,
  onAct,
}: {
  item: Workload;
  selected: boolean;
  busy: boolean;
  readOnly: boolean;
  onSelect: () => void;
  onAct: (action: "start" | "stop" | "restart") => void;
}) {
  const running = item.status === "running";
  return (
    <tr
      data-selected={selected}
      onClick={onSelect}
      className="ncs-finder-row cursor-pointer border-b border-[var(--finder-hairline)]"
    >
      <td className="px-3 py-2">
        <div className="flex min-w-0 items-center gap-2">
          <span
            className={
              "size-2 rounded-full " + (running ? "bg-emerald-500" : "bg-[var(--finder-muted)]")
            }
          />
          <div className="min-w-0">
            <p className="truncate font-medium">{item.name}</p>
            <p className="truncate text-[10px] ncs-finder-muted">
              {item.pid ? "PID " + item.pid : item.unit || "not started"}
            </p>
          </div>
        </div>
      </td>
      <td className="px-3 py-2 font-mono">
        {item.port || "—"}
        {item.port ? (
          <span className="ml-1 text-[9px] uppercase ncs-finder-muted">{item.protocol}</span>
        ) : null}
      </td>
      <td className="px-3 py-2">
        <span className="block truncate ncs-finder-muted" title={item.address}>
          {item.address || "Not listening"}
        </span>
        <span className={"text-[9.5px] " + (item.conflict ? "text-rose-500" : "ncs-finder-muted")}>
          {item.conflict ? "Conflict" : item.exposure || "unknown"}
        </span>
      </td>
      <td className="px-3 py-2 ncs-finder-muted">
        {running ? formatUptime(item.uptimeSeconds || 0) : "Stopped"}
      </td>
      <td className="px-3 py-2">
        <span
          className={
            "rounded-full px-1.5 py-0.5 text-[9.5px] " +
            (item.autoStart
              ? "bg-emerald-500/12 text-emerald-600"
              : "bg-[var(--finder-nav-hover)] ncs-finder-muted")
          }
        >
          {item.autoStart
            ? item.lingerState === "no"
              ? "Linger"
              : "On"
            : item.autoStartState === "disabled"
              ? "Off"
              : "Unknown"}
        </span>
      </td>
      <td className="px-3 py-2">
        <div className="flex justify-end">
          {running && item.managed ? (
            <Action
              label="Redeploy"
              icon={RotateCw}
              disabled={busy || readOnly}
              onClick={() => onAct("restart")}
            />
          ) : null}
          {running ? (
            <Action
              label="Stop"
              icon={Square}
              disabled={busy || readOnly}
              onClick={() => onAct("stop")}
            />
          ) : (
            <Action
              label="Start"
              icon={Play}
              disabled={busy || readOnly || !item.managed}
              onClick={() => onAct("start")}
            />
          )}
        </div>
      </td>
    </tr>
  );
}

function Action({
  label,
  icon: Icon,
  disabled,
  onClick,
}: {
  label: string;
  icon: typeof Play;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      disabled={disabled}
      onClick={(event) => {
        event.stopPropagation();
        onClick();
      }}
      className="ncs-finder-plain-button flex size-7 items-center justify-center rounded-[7px] disabled:opacity-35"
    >
      <Icon className="size-3.5" />
    </button>
  );
}

function DetailPanel({
  item,
  serverId,
  busy,
  readOnly,
  onAct,
  onDeleted,
  onUpdated,
}: {
  item: Workload | null;
  serverId: string;
  busy: string | null;
  readOnly: boolean;
  onAct: (action: "start" | "stop" | "restart") => void;
  onDeleted: () => void;
  onUpdated: () => Promise<void>;
}) {
  const [health, setHealth] = useState<"idle" | "checking" | "healthy" | "unhealthy">("idle");
  const [logs, setLogs] = useState<string | null>(null);
  const [operationError, setOperationError] = useState<string | null>(null);
  const [editingPolicy, setEditingPolicy] = useState(false);
  const [savingPolicy, setSavingPolicy] = useState(false);
  const [policy, setPolicy] = useState(() => ({
    restartPolicy:
      item?.restartPolicy === "no" || item?.restartPolicy === "always"
        ? item.restartPolicy
        : ("on-failure" as "no" | "on-failure" | "always"),
    cpuQuota: parseCPUQuota(item?.cpuQuota),
    memoryMaxMB: parseMemoryLimit(item?.memoryLimit),
    autoStart: Boolean(item?.autoStart),
  }));
  if (!item)
    return (
      <aside className="flex items-center justify-center px-5 text-center text-[11.5px] ncs-finder-muted">
        Select a port to see its service and resource usage.
      </aside>
    );
  const running = item.status === "running";
  return (
    <aside className="ncs-workloads-detail min-h-0 overflow-auto p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-[10px] font-semibold uppercase tracking-[0.13em] ncs-finder-muted">
            Port detail
          </p>
          <h2 className="mt-1 truncate text-[16px] font-semibold">{item.name}</h2>
          <p className="mt-0.5 text-[11px] ncs-finder-muted">
            {running ? "Running" : "Stopped"}
            {item.port ? " on port " + item.port : ""}
          </p>
        </div>
        <span className="rounded-[8px] bg-[var(--finder-nav-hover)] px-2 py-1 font-mono text-[13px] font-semibold">
          :{item.port || "—"}
        </span>
      </div>
      <div className="mt-4 grid grid-cols-2 gap-2">
        <Metric
          icon={Cpu}
          label="CPU"
          value={running ? (item.cpu || 0).toFixed(1) + "%" : "—"}
          progress={item.cpu || 0}
        />
        <Metric
          icon={MemoryStick}
          label="Memory"
          value={running ? formatBytes(item.memoryBytes || 0) : "—"}
          progress={item.memory || 0}
        />
      </div>
      <dl className="mt-4 space-y-3 border-y border-[var(--finder-hairline)] py-3 text-[11px]">
        <Datum label="Working folder" value={item.cwd || "Unavailable"} mono />
        <Datum label="Command" value={item.command || item.unit || "Unavailable"} mono />
        <div className="grid grid-cols-2 gap-3">
          <Datum
            label="PID / user"
            value={item.pid ? item.pid + " · " + (item.user || "unknown") : "Not running"}
          />
          <Datum
            label="Uptime"
            value={running ? formatUptime(item.uptimeSeconds || 0) : "Stopped"}
          />
        </div>
        <div className="grid grid-cols-2 gap-3">
          <Datum
            label="Protocol / family"
            value={(item.protocol || "tcp").toUpperCase() + " · " + (item.family || "Unknown")}
          />
          <Datum
            label="Exposure"
            value={item.conflict ? "Port conflict" : item.exposure || "Unknown"}
          />
        </div>
        <div className="grid grid-cols-2 gap-3">
          <Datum
            label="Auto-start"
            value={item.autoStart ? "Enabled" : item.autoStartState || "Not detected"}
          />
          <Datum label="Control" value={item.managed ? "NCS managed" : "Discovered only"} />
        </div>
        {item.managed ? (
          <div className="grid grid-cols-2 gap-3">
            <Datum label="Restart policy" value={item.restartPolicy || "On failure"} />
            <Datum
              label="Resource limits"
              value={`${item.cpuQuota && item.cpuQuota !== "infinity" ? "CPU " + item.cpuQuota : "CPU unlimited"} · ${item.memoryLimit && item.memoryLimit !== "infinity" ? "RAM " + item.memoryLimit : "RAM unlimited"}`}
            />
          </div>
        ) : null}
        {item.nextRun ? <Datum label="Next scheduled run" value={item.nextRun} /> : null}
        <Datum
          label="Bind address"
          value={
            item.address
              ? item.address + ":" + item.port
              : item.port
                ? "port " + item.port
                : "Not listening"
          }
          mono
        />
      </dl>
      <div className="mt-3 grid grid-cols-2 gap-2">
        <button
          type="button"
          disabled={readOnly || !running || !item.port || health === "checking"}
          onClick={async () => {
            setHealth("checking");
            setOperationError(null);
            try {
              const result = await checkWorkloadHealth(serverId, item);
              setHealth(result.healthy ? "healthy" : "unhealthy");
            } catch (reason) {
              setHealth("unhealthy");
              setOperationError(reason instanceof Error ? reason.message : "Health check failed");
            }
          }}
          className="ncs-finder-control flex h-8 items-center justify-center gap-1.5 rounded-[8px] text-[11px] disabled:opacity-40"
        >
          <HeartPulse className="size-3.5" />
          {health === "checking"
            ? "Checking…"
            : health === "healthy"
              ? "Healthy"
              : health === "unhealthy"
                ? "Unhealthy"
                : "Test health"}
        </button>
        <button
          type="button"
          disabled={readOnly || !item.managed}
          onClick={async () => {
            setOperationError(null);
            try {
              const result = await getWorkloadLogs(serverId, item.unit, 100);
              setLogs(result.logs || "No journal entries yet.");
            } catch (reason) {
              setOperationError(reason instanceof Error ? reason.message : "Unable to read logs");
            }
          }}
          className="ncs-finder-control flex h-8 items-center justify-center gap-1.5 rounded-[8px] text-[11px] disabled:opacity-40"
        >
          <ScrollText className="size-3.5" /> View logs
        </button>
      </div>
      {item.managed ? (
        <button
          type="button"
          disabled={readOnly || Boolean(busy)}
          onClick={() => setEditingPolicy((current) => !current)}
          className="ncs-finder-control mt-2 flex h-8 w-full items-center justify-center gap-1.5 rounded-[8px] text-[11px] disabled:opacity-40"
        >
          <SlidersHorizontal className="size-3.5" />
          {editingPolicy ? "Close service policy" : "Configure service policy"}
        </button>
      ) : null}
      {editingPolicy && item.managed ? (
        <div className="mt-2 rounded-[10px] border border-[var(--finder-hairline)] p-2.5">
          <div className="grid grid-cols-2 gap-2">
            <Field label="Restart policy">
              <select
                value={policy.restartPolicy}
                onChange={(event) =>
                  setPolicy((current) => ({
                    ...current,
                    restartPolicy: event.target.value as "no" | "on-failure" | "always",
                  }))
                }
                className="ncs-finder-control h-7 w-full rounded-[8px] px-2 text-[11px]"
              >
                <option value="on-failure">On failure</option>
                <option value="always">Always</option>
                <option value="no">Never</option>
              </select>
            </Field>
            <label className="flex h-full items-end gap-1.5 pb-1 text-[10.5px]">
              <input
                type="checkbox"
                checked={policy.autoStart}
                onChange={(event) =>
                  setPolicy((current) => ({ ...current, autoStart: event.target.checked }))
                }
                className="accent-[var(--finder-accent)]"
              />
              Start at boot
            </label>
            <Field label="CPU quota %">
              <input
                type="number"
                min={1}
                max={1000}
                value={policy.cpuQuota}
                onChange={(event) =>
                  setPolicy((current) => ({ ...current, cpuQuota: event.target.value }))
                }
                placeholder="Unlimited"
                className="ncs-finder-control h-7 w-full rounded-[8px] px-2 text-[11px]"
              />
            </Field>
            <Field label="RAM ceiling MB">
              <input
                type="number"
                min={1}
                value={policy.memoryMaxMB}
                onChange={(event) =>
                  setPolicy((current) => ({ ...current, memoryMaxMB: event.target.value }))
                }
                placeholder="Unlimited"
                className="ncs-finder-control h-7 w-full rounded-[8px] px-2 text-[11px]"
              />
            </Field>
          </div>
          <button
            type="button"
            disabled={savingPolicy}
            onClick={async () => {
              setSavingPolicy(true);
              setOperationError(null);
              try {
                await updateWorkload(serverId, {
                  unit: item.unit,
                  restartPolicy: policy.restartPolicy,
                  cpuQuota: Number(policy.cpuQuota) || 0,
                  memoryMaxMB: Number(policy.memoryMaxMB) || 0,
                  autoStart: policy.autoStart,
                });
                await onUpdated();
                setEditingPolicy(false);
              } catch (reason) {
                setOperationError(
                  reason instanceof Error ? reason.message : "Unable to update service policy",
                );
              } finally {
                setSavingPolicy(false);
              }
            }}
            className="ncs-workloads-primary mt-2 h-7 w-full rounded-[8px] bg-[var(--finder-accent)] text-[11px] font-medium text-white disabled:opacity-40"
          >
            {savingPolicy ? "Applying…" : "Apply policy and restart if running"}
          </button>
        </div>
      ) : null}
      {operationError ? (
        <p role="alert" className="mt-2 text-[10.5px] text-rose-600">
          {operationError}
        </p>
      ) : null}
      {logs !== null ? (
        <pre className="mt-2 max-h-40 overflow-auto rounded-[8px] bg-black/70 p-2 font-mono text-[9.5px] leading-4 text-slate-200 whitespace-pre-wrap">
          {logs}
        </pre>
      ) : null}
      {!item.managed ? (
        <p className="mt-3 rounded-[8px] border border-amber-500/20 bg-amber-500/8 p-2.5 text-[10.5px] leading-4 text-amber-800 dark:text-amber-200">
          Discovered processes can be stopped. Start and redeploy need an NCS-managed service so the
          original command can be reproduced safely.
        </p>
      ) : null}
      <div className="mt-4 flex gap-2">
        {running ? (
          <>
            <button
              type="button"
              disabled={Boolean(busy) || readOnly || !item.managed}
              onClick={() => onAct("restart")}
              className="ncs-finder-control flex h-8 flex-1 items-center justify-center gap-1.5 rounded-[8px] text-[11.5px] disabled:opacity-40"
            >
              <RotateCw className="size-3.5" /> Redeploy
            </button>
            <button
              type="button"
              disabled={Boolean(busy) || readOnly}
              onClick={() => onAct("stop")}
              className="flex h-8 flex-1 items-center justify-center gap-1.5 rounded-[8px] border border-rose-500/25 bg-rose-500/8 text-[11.5px] text-rose-600 disabled:opacity-40"
            >
              <Square className="size-3.5" /> Stop
            </button>
          </>
        ) : (
          <button
            type="button"
            disabled={Boolean(busy) || readOnly || !item.managed}
            onClick={() => onAct("start")}
            className="ncs-workloads-primary h-8 w-full rounded-[8px] bg-[var(--finder-accent)] text-[11.5px] font-medium text-white disabled:opacity-40"
          >
            Start service
          </button>
        )}
      </div>
      {item.managed ? (
        <button
          type="button"
          disabled={readOnly || Boolean(busy)}
          onClick={async () => {
            if (!window.confirm(`Remove ${item.name} and its schedule from ${serverId}?`)) return;
            try {
              await deleteWorkload(serverId, item.unit);
              onDeleted();
            } catch (reason) {
              setOperationError(
                reason instanceof Error ? reason.message : "Unable to remove service",
              );
            }
          }}
          className="mt-2 flex h-7 w-full items-center justify-center gap-1.5 rounded-[8px] text-[10.5px] text-rose-600 hover:bg-rose-500/8 disabled:opacity-40"
        >
          <Trash2 className="size-3" /> Remove managed service
        </button>
      ) : null}
    </aside>
  );
}

function Metric({
  icon: Icon,
  label,
  value,
  progress,
}: {
  icon: typeof Cpu;
  label: string;
  value: string;
  progress: number;
}) {
  return (
    <div className="rounded-[10px] border border-[var(--finder-hairline)] p-2.5">
      <p className="flex items-center gap-1.5 text-[10px] ncs-finder-muted">
        <Icon className="size-3" /> {label}
      </p>
      <p className="mt-1 text-[14px] font-semibold">{value}</p>
      <div className="mt-2 h-1 overflow-hidden rounded-full bg-[var(--finder-nav-hover)]">
        <div
          className="h-full rounded-full bg-[var(--finder-accent)]"
          style={{ width: Math.min(100, Math.max(0, progress)) + "%" }}
        />
      </div>
    </div>
  );
}

function Datum({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="min-w-0">
      <dt className="text-[9.5px] font-medium uppercase tracking-[0.08em] ncs-finder-muted">
        {label}
      </dt>
      <dd
        title={value}
        className={"mt-0.5 break-words leading-4 " + (mono ? "font-mono text-[10.5px]" : "")}
      >
        {value}
      </dd>
    </div>
  );
}

function parseCPUQuota(value?: string) {
  if (!value || value === "infinity") return "";
  const match = value.match(/^([\d.]+)(us|ms|s)?$/);
  if (!match) return "";
  const amount = Number(match[1]);
  const seconds =
    match[2] === "us" ? amount / 1_000_000 : match[2] === "ms" ? amount / 1000 : amount;
  return String(Math.round(seconds * 100));
}

function parseMemoryLimit(value?: string) {
  if (!value || value === "infinity") return "";
  const bytes = Number(value);
  return Number.isFinite(bytes) && bytes > 0 ? String(Math.round(bytes / 1024 / 1024)) : "";
}

function RunSheet({
  serverId,
  onClose,
  onRun,
}: {
  serverId: string;
  onClose: () => void;
  onRun: (input: RunWorkloadInput) => Promise<void>;
}) {
  const [form, setForm] = useState({
    name: "",
    script: "",
    cwd: isSampleServer(serverId) ? "/home/deploy" : "/srv",
    port: "3000",
    protocol: "tcp" as "tcp" | "udp",
    args: "",
    mode: "now" as "now" | "later" | "repeat",
    schedule: "",
    recurrence: "daily" as "hourly" | "daily" | "weekly",
    restartPolicy: "on-failure" as "no" | "on-failure" | "always",
    environment: "",
    cpuQuota: "",
    memoryMaxMB: "",
    autoStart: false,
  });
  const [picker, setPicker] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const set = (key: keyof typeof form, value: string | boolean) =>
    setForm((current) => ({ ...current, [key]: value }));
  const valid =
    form.name.trim() &&
    form.script.startsWith("/") &&
    form.cwd.startsWith("/") &&
    Number(form.port) > 0 &&
    Number(form.port) <= 65535 &&
    (form.mode !== "later" || form.schedule);
  async function submit() {
    if (!valid) return;
    setBusy(true);
    setError(null);
    try {
      await onRun({
        name: form.name.trim(),
        script: form.script.trim(),
        cwd: form.cwd.trim(),
        port: Number(form.port),
        protocol: form.protocol,
        args: form.args
          .split("\n")
          .map((arg) => arg.trim())
          .filter(Boolean),
        schedule: form.mode === "later" ? new Date(form.schedule).toISOString() : undefined,
        recurrence: form.mode === "repeat" ? form.recurrence : undefined,
        autoStart: form.autoStart,
        restartPolicy: form.restartPolicy,
        environment: form.environment
          .split("\n")
          .map((value) => value.trim())
          .filter(Boolean),
        cpuQuota: Number(form.cpuQuota) || 0,
        memoryMaxMB: Number(form.memoryMaxMB) || 0,
      });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Unable to create workload");
      setBusy(false);
    }
  }
  return (
    <div className="absolute inset-0 z-50 flex items-center justify-center bg-black/35 p-4">
      <section
        role="dialog"
        aria-modal="true"
        aria-labelledby="run-title"
        className="ncs-finder-sheet relative flex max-h-full w-full max-w-[620px] flex-col overflow-hidden rounded-[14px] border border-[var(--finder-hairline)] shadow-[0_24px_80px_rgba(0,0,0,0.28)]"
      >
        <header className="flex items-center justify-between border-b border-[var(--finder-hairline)] px-4 py-2.5">
          <div>
            <h2 id="run-title" className="text-[14px] font-semibold">
              New managed service
            </h2>
            <p className="mt-0.5 text-[10.5px] ncs-finder-muted">
              Run now, schedule it, or enable it at server boot.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="ncs-finder-plain-button flex size-7 items-center justify-center rounded-full"
          >
            <X className="size-4" />
          </button>
        </header>
        <div className="min-h-0 overflow-auto px-4 py-3">
          <div className="grid grid-cols-[1fr_100px_88px] gap-3">
            <Field label="Name">
              <input
                value={form.name}
                onChange={(event) => set("name", event.target.value)}
                placeholder="API server"
                className="ncs-finder-search h-7 w-full rounded-[8px] px-2.5 text-[12px] outline-none"
              />
            </Field>
            <Field label="Port">
              <input
                value={form.port}
                onChange={(event) => set("port", event.target.value)}
                type="number"
                min={1}
                max={65535}
                className="ncs-finder-search h-7 w-full rounded-[8px] px-2.5 text-[12px] outline-none"
              />
            </Field>
            <Field label="Protocol">
              <select
                value={form.protocol}
                onChange={(event) => set("protocol", event.target.value)}
                className="ncs-finder-search h-7 w-full rounded-[8px] px-2 text-[11px] uppercase outline-none"
              >
                <option value="tcp">TCP</option>
                <option value="udp">UDP</option>
              </select>
            </Field>
          </div>
          <div className="mt-2 grid grid-cols-[1fr_auto] items-end gap-2">
            <Field label="Remote script or executable">
              <input
                value={form.script}
                onChange={(event) => set("script", event.target.value)}
                placeholder="/srv/api/start.sh"
                className="ncs-finder-search h-7 w-full rounded-[8px] px-2.5 font-mono text-[11px] outline-none"
              />
            </Field>
            <button
              type="button"
              onClick={() => setPicker(true)}
              className="ncs-finder-control flex h-7 items-center gap-1.5 rounded-[8px] px-2.5 text-[11px]"
            >
              <Folder className="size-3.5" /> Browse
            </button>
          </div>
          <div className="mt-2">
            <Field label="Working folder">
              <input
                value={form.cwd}
                onChange={(event) => set("cwd", event.target.value)}
                className="ncs-finder-search h-7 w-full rounded-[8px] px-2.5 font-mono text-[11px] outline-none"
              />
            </Field>
          </div>
          <div className="mt-2">
            <Field label="Arguments · one per line">
              <textarea
                value={form.args}
                onChange={(event) => set("args", event.target.value)}
                rows={1}
                placeholder={"--host=0.0.0.0\n--production"}
                className="ncs-finder-search w-full resize-none rounded-[8px] px-2.5 py-1.5 font-mono text-[11px] outline-none"
              />
            </Field>
          </div>
          <div className="mt-2">
            <Field label="Environment · non-secret KEY=value, one per line">
              <textarea
                value={form.environment}
                onChange={(event) => set("environment", event.target.value)}
                rows={2}
                placeholder={"NODE_ENV=production\nLOG_LEVEL=info"}
                className="ncs-finder-search w-full resize-none rounded-[8px] px-2.5 py-1.5 font-mono text-[11px] outline-none"
              />
            </Field>
          </div>
          <div className="mt-3 flex items-center gap-2">
            <div className="ncs-finder-segment flex rounded-[8px] p-px">
              <button
                type="button"
                data-active={form.mode === "now"}
                onClick={() => set("mode", "now")}
                className="ncs-finder-segment-button rounded-[6px] px-3 py-1.5 text-[11px]"
              >
                Run now
              </button>
              <button
                type="button"
                data-active={form.mode === "later"}
                onClick={() => set("mode", "later")}
                className="ncs-finder-segment-button rounded-[6px] px-3 py-1.5 text-[11px]"
              >
                Schedule
              </button>
              <button
                type="button"
                data-active={form.mode === "repeat"}
                onClick={() => set("mode", "repeat")}
                className="ncs-finder-segment-button rounded-[6px] px-3 py-1.5 text-[11px]"
              >
                Repeat
              </button>
            </div>
            {form.mode === "later" ? (
              <input
                type="datetime-local"
                value={form.schedule}
                onChange={(event) => set("schedule", event.target.value)}
                className="ncs-finder-control h-7 rounded-[8px] px-2 text-[11px]"
              />
            ) : null}
            {form.mode === "repeat" ? (
              <select
                value={form.recurrence}
                onChange={(event) => set("recurrence", event.target.value)}
                className="ncs-finder-control h-7 rounded-[8px] px-2 text-[11px]"
              >
                <option value="hourly">Hourly</option>
                <option value="daily">Daily</option>
                <option value="weekly">Weekly</option>
              </select>
            ) : null}
            <label className="ml-auto flex cursor-pointer items-center gap-1.5 rounded-[8px] border border-[var(--finder-hairline)] px-2.5 py-1.5 text-[10.5px]">
              <input
                type="checkbox"
                checked={form.autoStart}
                onChange={(event) => set("autoStart", event.target.checked)}
                className="accent-[var(--finder-accent)]"
              />
              Auto-start at boot
            </label>
          </div>
          <div className="mt-2 flex items-center justify-end gap-2 text-[10.5px]">
            <label htmlFor="cpu-quota" className="ncs-finder-muted">
              CPU %
            </label>
            <input
              id="cpu-quota"
              type="number"
              min="1"
              max="1000"
              value={form.cpuQuota}
              onChange={(event) => set("cpuQuota", event.target.value)}
              placeholder="∞"
              className="ncs-finder-control h-7 w-16 rounded-[8px] px-2 text-[11px]"
            />
            <label htmlFor="memory-limit" className="ncs-finder-muted">
              RAM MB
            </label>
            <input
              id="memory-limit"
              type="number"
              min="1"
              value={form.memoryMaxMB}
              onChange={(event) => set("memoryMaxMB", event.target.value)}
              placeholder="∞"
              className="ncs-finder-control h-7 w-20 rounded-[8px] px-2 text-[11px]"
            />
            <label htmlFor="restart-policy" className="ncs-finder-muted">
              Restart policy
            </label>
            <select
              id="restart-policy"
              value={form.restartPolicy}
              onChange={(event) => set("restartPolicy", event.target.value)}
              className="ncs-finder-control h-7 rounded-[8px] px-2 text-[11px]"
            >
              <option value="on-failure">On failure</option>
              <option value="always">Always</option>
              <option value="no">Never</option>
            </select>
          </div>
          {error ? (
            <p role="alert" className="mt-3 text-[11px] text-rose-600">
              {error}
            </p>
          ) : null}
        </div>
        <footer className="flex items-center justify-between border-t border-[var(--finder-hairline)] px-4 py-2.5">
          <p className="flex items-center gap-1.5 text-[10px] ncs-finder-muted">
            <ShieldCheck className="size-3" /> Structured arguments; no shell command input.
          </p>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={onClose}
              className="ncs-finder-plain-button rounded-[8px] px-3 py-1.5 text-[12px]"
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={!valid || busy}
              onClick={() => void submit()}
              className="ncs-workloads-primary rounded-[8px] bg-[var(--finder-accent)] px-3 py-1.5 text-[12px] font-medium text-white disabled:opacity-40"
            >
              {busy ? "Creating…" : form.mode === "later" ? "Schedule" : "Run"}
            </button>
          </div>
        </footer>
        {picker ? (
          <FilePicker
            serverId={serverId}
            initialPath={form.cwd}
            onClose={() => setPicker(false)}
            onSelect={(entry) => {
              set("script", entry.path);
              set("cwd", parentPath(entry.path));
              setPicker(false);
            }}
          />
        ) : null}
      </section>
    </div>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1 block text-[10px] font-medium uppercase tracking-[0.1em] ncs-finder-muted">
        {label}
      </span>
      {children}
    </label>
  );
}

function FilePicker({
  serverId,
  initialPath,
  onClose,
  onSelect,
}: {
  serverId: string;
  initialPath: string;
  onClose: () => void;
  onSelect: (entry: FileEntry) => void;
}) {
  const [path, setPath] = useState(initialPath.startsWith("/") ? initialPath : "/");
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    let cancelled = false;
    const request = isSampleServer(serverId)
      ? Promise.resolve().then(() => listPreviewFiles(serverId, path))
      : listFiles(serverId, path);
    void request
      .then((result) => {
        if (!cancelled) {
          setEntries(result.entries);
          setPath(result.path);
          setError(null);
        }
      })
      .catch((reason) => {
        if (!cancelled)
          setError(reason instanceof Error ? reason.message : "Unable to open folder");
      });
    return () => {
      cancelled = true;
    };
  }, [path, serverId]);
  return (
    <div className="absolute inset-0 z-10 flex flex-col bg-[var(--finder-content)]">
      <header className="flex items-center gap-2 border-b border-[var(--finder-hairline)] px-3 py-2">
        <button
          type="button"
          onClick={onClose}
          className="ncs-finder-plain-button flex size-7 items-center justify-center rounded-[7px]"
        >
          <ArrowLeft className="size-4" />
        </button>
        <div className="min-w-0 flex-1">
          <p className="text-[12px] font-medium">Choose remote executable</p>
          <p className="truncate font-mono text-[9.5px] ncs-finder-muted">{path}</p>
        </div>
        <button
          type="button"
          disabled={path === "/"}
          onClick={() => setPath(parentPath(path))}
          className="ncs-finder-control rounded-[7px] px-2 py-1 text-[10.5px] disabled:opacity-40"
        >
          Up
        </button>
      </header>
      <div className="min-h-0 flex-1 overflow-auto p-2">
        {error ? (
          <p className="p-3 text-[11px] text-rose-600">{error}</p>
        ) : (
          entries.map((entry) => (
            <button
              key={entry.path}
              type="button"
              onClick={() => (entry.type === "dir" ? setPath(entry.path) : onSelect(entry))}
              className="ncs-finder-nav-item flex w-full items-center gap-2 rounded-[8px] px-2.5 py-2 text-left"
            >
              {entry.type === "dir" ? (
                <Folder className="size-4 text-sky-500" />
              ) : (
                <FileCode2 className="size-4 ncs-finder-muted" />
              )}
              <span className="min-w-0 flex-1 truncate text-[11.5px]">{entry.name}</span>
              <span className="text-[9.5px] ncs-finder-muted">
                {entry.type === "file" ? entry.mode : "Folder"}
              </span>
            </button>
          ))
        )}
      </div>
    </div>
  );
}

function EmptyInline({ hasItems }: { hasItems: boolean }) {
  return (
    <div className="flex min-h-48 flex-col items-center justify-center px-6 text-center">
      <ServerCog className="mb-3 size-8 ncs-finder-muted" strokeWidth={1.4} />
      <p className="text-[13px] font-medium">
        {hasItems ? "No matching ports" : "No listening ports found"}
      </p>
      <p className="mt-1 text-[11.5px] ncs-finder-muted">
        {hasItems
          ? "Clear the search or change the filter."
          : "Create a managed workload or start a service that listens on TCP."}
      </p>
    </div>
  );
}
function Empty({ title, detail }: { title: string; detail: string }) {
  return (
    <div className="ncs-finder flex h-full flex-col items-center justify-center bg-[var(--finder-content)] px-6 text-center text-[var(--finder-text)]">
      <ServerCog className="mb-3 size-9 ncs-finder-muted" strokeWidth={1.4} />
      <h2 className="text-[14px] font-semibold">{title}</h2>
      <p className="mt-1 text-[11.5px] ncs-finder-muted">{detail}</p>
    </div>
  );
}
function relativeTime(value: string) {
  const seconds = Math.max(0, Math.round((Date.now() - new Date(value).getTime()) / 1000));
  return seconds < 5
    ? "just now"
    : seconds < 60
      ? seconds + "s ago"
      : Math.round(seconds / 60) + "m ago";
}
