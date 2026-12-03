import { apiRequest } from "@/src/lib/api/client";
import { isSampleServer } from "@/src/lib/sample-servers";

export type Workload = {
  id: string;
  name: string;
  address: string;
  protocol: "tcp" | "udp";
  family: "IPv4" | "IPv6" | "unknown";
  exposure: "local" | "private" | "public" | "all interfaces" | "unknown";
  conflict: boolean;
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
  lingerState: string;
  managed: boolean;
  unit: string;
  restartPolicy?: string;
  cpuQuota?: string;
  memoryLimit?: string;
  nextRun?: string;
  lastRun?: string;
};

export type WorkloadSnapshot = {
  workloads: Workload[];
  routes: ProxyRoute[];
  routesAvailable: boolean;
  capabilities: {
    mode: "admin" | "operator" | "read-only";
    canManage: boolean;
    canManageRoutes: boolean;
  };
  observedAt: string;
};

export type ProxyRoute = {
  domain: string;
  upstream: string;
  port: number;
  provider: "nginx" | "caddy";
  tls: "off" | "automatic" | "configured";
  configPath: string;
};

export type TLSCertificate = {
  domain: string;
  subject: string;
  issuer: string;
  serial: string;
  fingerprint: string;
  notBefore: string;
  notAfter: string;
  daysRemaining: number;
  status: "valid" | "expiring" | "expired" | "not-yet-valid";
};

export type WorkloadRevision = {
  id: string;
  unit: string;
  kind: "service" | "policy";
  createdAt: number;
};

export type RunWorkloadInput = {
  name: string;
  script: string;
  cwd: string;
  port: number;
  protocol: "tcp" | "udp";
  args: string[];
  schedule?: string;
  recurrence?: "hourly" | "daily" | "weekly";
  autoStart: boolean;
  restartPolicy: "no" | "on-failure" | "always";
  environment: string[];
  cpuQuota: number;
  memoryMaxMB: number;
};

export type UpdateWorkloadInput = {
  unit: string;
  restartPolicy: "no" | "on-failure" | "always";
  cpuQuota: number;
  memoryMaxMB: number;
  autoStart: boolean;
};

export function listWorkloads(serverId: string, init?: RequestInit) {
  if (isSampleServer(serverId)) {
    return Promise.resolve({
      workloads: SAMPLE_WORKLOADS,
      routes: SAMPLE_ROUTES,
      routesAvailable: true,
      capabilities: { mode: "read-only", canManage: false, canManageRoutes: false },
      observedAt: new Date().toISOString(),
    });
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
    protocol: "tcp",
    family: "IPv4",
    exposure: "all interfaces",
    conflict: false,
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
    lingerState: "yes",
    managed: true,
    unit: "ncs-web-console-12ab34cd.service",
  },
  {
    id: "sample-api",
    name: "api-gateway",
    address: "127.0.0.1",
    protocol: "tcp",
    family: "IPv4",
    exposure: "local",
    conflict: false,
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
    lingerState: "yes",
    managed: true,
    unit: "ncs-api-gateway-98ef76ab.service",
  },
  {
    id: "sample-postgres",
    name: "postgres",
    address: "127.0.0.1",
    protocol: "tcp",
    family: "IPv4",
    exposure: "local",
    conflict: false,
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
    lingerState: "unknown",
    managed: false,
    unit: "postgresql.service",
  },
  {
    id: "sample-worker",
    name: "queue-worker",
    address: "",
    protocol: "tcp",
    family: "IPv4",
    exposure: "unknown",
    conflict: false,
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
    lingerState: "yes",
    managed: true,
    unit: "ncs-worker-01.service",
  },
];

const SAMPLE_ROUTES: ProxyRoute[] = [
  {
    domain: "console.northwind.example",
    upstream: "http://127.0.0.1:3000",
    port: 3000,
    provider: "caddy",
    tls: "automatic",
    configPath: "/etc/caddy/Caddyfile",
  },
  {
    domain: "api.northwind.example",
    upstream: "http://127.0.0.1:8080",
    port: 8080,
    provider: "nginx",
    tls: "configured",
    configPath: "/etc/nginx/sites-enabled/api.conf",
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

export function getWorkloadLogs(serverId: string, unit: string, lines = 100) {
  const query = new URLSearchParams({ serverId, unit, lines: String(lines) });
  return apiRequest<{ logs: string }>(`/api/domains/logs?${query.toString()}`, {
    timeoutMs: 20_000,
  });
}

export function getWorkloadActivity(serverId: string, lines = 150) {
  if (isSampleServer(serverId)) {
    return Promise.resolve({
      activity: [
        "2026-12-01T14:42:18+05:30 northwind systemd[1201]: Started NCS Workload: web-console.",
        "2026-12-01T14:40:03+05:30 northwind systemd[1201]: Started NCS Workload: api-gateway.",
        "2026-12-01T09:15:44+05:30 northwind systemd[1201]: Stopped NCS Workload: queue-worker.",
      ].join("\n"),
    });
  }
  const query = new URLSearchParams({ serverId, lines: String(lines) });
  return apiRequest<{ activity: string }>(`/api/domains/activity?${query.toString()}`, {
    timeoutMs: 20_000,
  });
}

export function getWorkloadRevisions(serverId: string) {
  if (isSampleServer(serverId)) {
    return Promise.resolve<{ revisions: WorkloadRevision[] }>({
      revisions: [
        {
          id: "1764579600000000000.policy",
          unit: "ncs-api-gateway-98ef76ab.service",
          kind: "policy",
          createdAt: 1764579600,
        },
        {
          id: "1764493200000000000.service",
          unit: "ncs-web-console-12ab34cd.service",
          kind: "service",
          createdAt: 1764493200,
        },
      ],
    });
  }
  const query = new URLSearchParams({ serverId });
  return apiRequest<{ revisions: WorkloadRevision[] }>(`/api/domains/revisions?${query}`, {
    timeoutMs: 20_000,
  });
}

export function rollbackWorkload(serverId: string, unit: string, revision: string) {
  return apiRequest<{ ok: boolean }>("/api/domains/rollback", {
    method: "POST",
    body: JSON.stringify({ serverId, unit, revision }),
    timeoutMs: 25_000,
  });
}

export function checkWorkloadHealth(serverId: string, workload: Workload) {
  return apiRequest<{ healthy: boolean }>("/api/domains/health", {
    method: "POST",
    body: JSON.stringify({
      serverId,
      protocol: workload.protocol,
      address: workload.address,
      port: workload.port,
    }),
    timeoutMs: 10_000,
  });
}

export function deleteWorkload(serverId: string, unit: string) {
  return apiRequest<{ ok: boolean }>("/api/domains/service", {
    method: "DELETE",
    body: JSON.stringify({ serverId, unit }),
    timeoutMs: 20_000,
  });
}

export function updateWorkload(serverId: string, input: UpdateWorkloadInput) {
  return apiRequest<{ ok: boolean }>("/api/domains/service", {
    method: "PATCH",
    body: JSON.stringify({ serverId, ...input }),
    timeoutMs: 25_000,
  });
}

export function checkRouteTLS(serverId: string, domain: string) {
  if (isSampleServer(serverId)) {
    const notAfter = new Date(Date.now() + 64 * 86_400_000);
    return Promise.resolve<TLSCertificate>({
      domain,
      subject: `CN = ${domain}`,
      issuer: "C = US, O = Let's Encrypt, CN = E8",
      serial: "04A1B2C3D4",
      fingerprint: "AA:BB:CC:DD",
      notBefore: new Date(Date.now() - 26 * 86_400_000).toISOString(),
      notAfter: notAfter.toISOString(),
      daysRemaining: 64,
      status: "valid",
    });
  }
  return apiRequest<TLSCertificate>("/api/domains/tls", {
    method: "POST",
    body: JSON.stringify({ serverId, domain }),
    timeoutMs: 12_000,
  });
}

export function createProxyRoute(
  serverId: string,
  input: { domain: string; port: number; provider: "caddy" | "nginx"; tls: "off" | "automatic" },
) {
  return apiRequest<{ ok: boolean }>("/api/domains/route", {
    method: "POST",
    body: JSON.stringify({ serverId, ...input }),
    timeoutMs: 30_000,
  });
}

export function deleteProxyRoute(serverId: string, route: ProxyRoute) {
  return apiRequest<{ ok: boolean }>("/api/domains/route", {
    method: "DELETE",
    body: JSON.stringify({ serverId, provider: route.provider, domain: route.domain }),
    timeoutMs: 30_000,
  });
}
