import { apiRequest } from "@/src/lib/api/client";
import { isSampleServer } from "@/src/lib/sample-servers";

export type Workload = {
  id: string;
  name: string;
  address: string;
  port: number;
  pid: number;
  user: string;
  command: string;
  cwd: string;
  cpu: number;
  memory: number;
  memoryBytes: number;
  uptimeSeconds: number;
  status: "running" | "stopped";
  autoStart: boolean;
  autoStartState: string;
  managed: boolean;
  unit: string;
};

export type WorkloadSnapshot = {
  workloads: Workload[];
  observedAt: string;
};

export type RunWorkloadInput = {
  name: string;
  script: string;
  cwd: string;
  port: number;
  args: string[];
  schedule?: string;
  autoStart: boolean;
};

export function listWorkloads(serverId: string, init?: RequestInit) {
  if (isSampleServer(serverId)) {
    return Promise.resolve({ workloads: SAMPLE_WORKLOADS, observedAt: new Date().toISOString() });
  }
  const query = new URLSearchParams({ serverId, _: String(Date.now()) });
  return apiRequest<WorkloadSnapshot>(`/api/domains?${query.toString()}`, {
    ...init,
    timeoutMs: 20_000,
  });
}

const SAMPLE_WORKLOADS: Workload[] = [
  {
    id: "sample-web",
    name: "web-console",
    address: "0.0.0.0",
    port: 3000,
    pid: 2241,
    user: "deploy",
    command: "node server.js --production",
    cwd: "/srv/ncs/web",
    cpu: 6.4,
    memory: 2.8,
    memoryBytes: 187_432_960,
    uptimeSeconds: 18_642,
    status: "running",
    autoStart: true,
    autoStartState: "enabled",
    managed: true,
    unit: "ncs-web-console-12ab34cd.service",
  },
  {
    id: "sample-api",
    name: "api-gateway",
    address: "127.0.0.1",
    port: 8080,
    pid: 2187,
    user: "deploy",
    command: "./nocodeserver --config /etc/ncs/config.yml",
    cwd: "/srv/ncs/api",
    cpu: 2.1,
    memory: 1.6,
    memoryBytes: 104_857_600,
    uptimeSeconds: 18_670,
    status: "running",
    autoStart: true,
    autoStartState: "enabled",
    managed: true,
    unit: "ncs-api-gateway-98ef76ab.service",
  },
  {
    id: "sample-postgres",
    name: "postgres",
    address: "127.0.0.1",
    port: 5432,
    pid: 901,
    user: "postgres",
    command: "postgres -D /var/lib/postgresql/data",
    cwd: "/var/lib/postgresql",
    cpu: 0.7,
    memory: 4.2,
    memoryBytes: 281_018_368,
    uptimeSeconds: 86_442,
    status: "running",
    autoStart: false,
    autoStartState: "unknown",
    managed: false,
    unit: "postgresql.service",
  },
  {
    id: "sample-worker",
    name: "queue-worker",
    address: "",
    port: 9100,
    pid: 0,
    user: "",
    command: "",
    cwd: "/srv/ncs/worker",
    cpu: 0,
    memory: 0,
    memoryBytes: 0,
    uptimeSeconds: 0,
    status: "stopped",
    autoStart: false,
    autoStartState: "disabled",
    managed: true,
    unit: "ncs-worker-01.service",
  },
];

export function runWorkload(serverId: string, input: RunWorkloadInput) {
  return apiRequest<{ ok: boolean; unit: string }>("/api/domains/run", {
    method: "POST",
    body: JSON.stringify({ serverId, ...input }),
    timeoutMs: 25_000,
  });
}

export function controlWorkload(
  serverId: string,
  workload: Pick<Workload, "unit" | "pid">,
  action: "start" | "stop" | "restart",
) {
  return apiRequest<{ ok: boolean; action: string }>("/api/domains/control", {
    method: "POST",
    body: JSON.stringify({ serverId, unit: workload.unit, pid: workload.pid, action }),
    timeoutMs: 20_000,
  });
}
