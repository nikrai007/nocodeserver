"use client";

import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import {
  Activity,
  ArrowLeft,
  Cpu,
  FileCode2,
  Folder,
  MemoryStick,
  Play,
  Plus,
  RefreshCw,
  RotateCw,
  Search,
  ServerCog,
  ShieldCheck,
  Square,
  X,
} from "lucide-react";
import { formatBytes, formatUptime } from "@/src/components/apps/monitor/format";
import {
  controlWorkload,
  listWorkloads,
  runWorkload,
  type RunWorkloadInput,
  type Workload,
} from "@/src/lib/api/domains";
import { listFiles, parentPath, type FileEntry } from "@/src/lib/api/files";
import { listPreviewFiles } from "@/src/lib/preview-files";
import { isSampleServer } from "@/src/lib/sample-servers";
import { useSelectedServer, useSession } from "@/src/lib/session";

type Filter = "all" | "running" | "stopped" | "managed";

export function DomainsApp() {
  const boundServer = useSelectedServer();
  const { selectedServer, servers } = useSession();
  const server = boundServer || selectedServer || servers.find((item) => item.connected) || null;
  const [items, setItems] = useState<Workload[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [observedAt, setObservedAt] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showRun, setShowRun] = useState(false);
  const readOnly = Boolean(server && isSampleServer(server.id));

  const refresh = useCallback(
    async (quiet = false) => {
      if (!server?.id || server.connected === false) return;
      if (!quiet) setLoading(true);
      try {
        const snapshot = await listWorkloads(server.id);
        const next = snapshot.workloads || [];
        setItems(next);
        setObservedAt(snapshot.observedAt);
        setSelectedId((id) =>
          id && next.some((item) => item.id === id) ? id : next[0]?.id || null,
        );
        setError(null);
      } catch (reason) {
        setError(reason instanceof Error ? reason.message : "Unable to read ports and services");
      } finally {
        if (!quiet) setLoading(false);
      }
    },
    [server?.connected, server?.id],
  );

  useEffect(() => {
    void refresh();
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") void refresh(true);
    }, 15_000);
    return () => window.clearInterval(timer);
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
    if (!server?.id) return;
    if (readOnly) {
      setError("Sample services are read-only. Connect a server to manage its processes.");
      return;
    }
    if (!window.confirm((action === "restart" ? "Redeploy " : action + " ") + item.name + "?"))
      return;
    setBusy(item.id + ":" + action);
    try {
      await controlWorkload(server.id, item, action);
      await refresh(true);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Workload action failed");
    } finally {
      setBusy(null);
    }
  }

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

  const running = items.filter((item) => item.status === "running").length;
  const managed = items.filter((item) => item.managed).length;
  const autoStart = items.filter((item) => item.autoStart).length;
  const memory = items.reduce((sum, item) => sum + (item.memoryBytes || 0), 0);

  return (
    <div className="ncs-finder ncs-workloads relative flex h-full min-h-0 flex-col bg-[var(--finder-content)] text-[var(--finder-text)]">
      <header className="ncs-finder-toolbar flex shrink-0 items-center gap-3 px-4 py-3">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <h1 className="text-[15px] font-semibold tracking-tight">Port Manager</h1>
            <span className="rounded-full border border-[var(--finder-hairline)] px-2 py-0.5 text-[10px] ncs-finder-muted">
              {server.name}
            </span>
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
        <button
          type="button"
          onClick={() => setShowRun(true)}
          disabled={readOnly}
          title={readOnly ? "Connect a server to create a workload" : undefined}
          className="ncs-workloads-primary flex h-8 items-center gap-1.5 rounded-[8px] bg-[var(--finder-accent)] px-3 text-[12px] font-medium text-white outline-none hover:brightness-110 focus-visible:ring-2 focus-visible:ring-[var(--finder-accent)] disabled:cursor-not-allowed disabled:opacity-45"
        >
          <Plus className="size-3.5" /> New service
        </button>
      </header>

      <section
        aria-label="Workload summary"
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
          label="Auto-start"
          value={autoStart}
          helper="enabled at boot"
          icon={ShieldCheck}
          color="text-violet-500"
        />
        <Summary
          label="Memory"
          value={formatBytes(memory)}
          helper="visible processes"
          icon={MemoryStick}
          color="text-amber-500"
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
                <th className="w-[27%] px-3 py-2 font-medium">Workload</th>
                <th className="w-[12%] px-3 py-2 font-medium">Port</th>
                <th className="w-[28%] px-3 py-2 font-medium">Working folder</th>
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
          {!loading && !visible.length ? <EmptyInline hasItems={Boolean(items.length)} /> : null}
        </div>
        <DetailPanel
          item={selected}
          busy={busy}
          readOnly={readOnly}
          onAct={(action) => selected && void act(selected, action)}
        />
      </div>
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
      <td className="px-3 py-2 font-mono">{item.port || "—"}</td>
      <td className="px-3 py-2">
        <span className="block truncate ncs-finder-muted" title={item.cwd}>
          {item.cwd || "Unavailable"}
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
          {item.autoStart ? "On" : "Off"}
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
  busy,
  readOnly,
  onAct,
}: {
  item: Workload | null;
  busy: string | null;
  readOnly: boolean;
  onAct: (action: "start" | "stop" | "restart") => void;
}) {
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
            label="Auto-start"
            value={item.autoStart ? "Enabled" : item.autoStartState || "Not detected"}
          />
          <Datum label="Control" value={item.managed ? "NCS managed" : "Discovered only"} />
        </div>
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
    args: "",
    mode: "now" as "now" | "later",
    schedule: "",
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
    (form.mode === "now" || form.schedule);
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
        args: form.args
          .split("\n")
          .map((arg) => arg.trim())
          .filter(Boolean),
        schedule: form.mode === "later" ? new Date(form.schedule).toISOString() : undefined,
        autoStart: form.autoStart,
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
          <div className="grid grid-cols-2 gap-3">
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
            </div>
            {form.mode === "later" ? (
              <input
                type="datetime-local"
                value={form.schedule}
                onChange={(event) => set("schedule", event.target.value)}
                className="ncs-finder-control h-7 rounded-[8px] px-2 text-[11px]"
              />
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
