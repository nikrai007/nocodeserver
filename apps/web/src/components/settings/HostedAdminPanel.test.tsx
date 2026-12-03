import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { HostedAdminPanel } from "./HostedAdminPanel";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { clearInjectedDesktopConfig, setInjectedDesktopConfig } from "@/src/lib/runtime/config";

vi.mock("@/src/lib/api/client", async importOriginal => ({ ...await importOriginal<typeof import("@/src/lib/api/client")>(), apiRequest: vi.fn() }));
const request = vi.mocked(apiRequest);
const user = { id: "account-a", createdAt: 1_700_000_000, disabledAt: null, platformAdmin: false };
beforeEach(() => { request.mockReset(); vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc"); });
afterEach(() => { vi.unstubAllEnvs(); clearInjectedDesktopConfig(); });
const applied = (action: string, extra: Record<string, unknown> = {}) => ({ action, userId: "account-a", sessionsRevoked: 0, applied: true, ...extra });

it("makes one capability request for ordinary users and hides admin controls on 403", async () => {
  request.mockRejectedValue(new ApiError("forbidden", 403));
  const { container } = render(<HostedAdminPanel />);
  await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
  expect(container).toBeEmptyDOMElement();
  expect(request.mock.calls[0][0]).toBe("/api/admin/users?limit=50");
});

it("makes no requests without hosted opt-in or in desktop mode", () => {
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "");
  const { rerender } = render(<HostedAdminPanel />);
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
  setInjectedDesktopConfig({ mode: "desktop", apiOrigin: "http://127.0.0.1:43127", localAuthToken: "test-only", status: "ready" });
  rerender(<HostedAdminPanel />);
  expect(request).not.toHaveBeenCalled();
});

it("renders account status, actions and audit, with bounded cursor loading", async () => {
  let page = 0;
  request.mockImplementation(async path => {
    if (path === "/api/admin/audit?limit=50") return { events: [{ id: "event-a", action: "user.disabled", targetUserId: "account-z", createdAt: 1_700_000_000 }] };
    page++;
    return { users: [{ ...user, id: `account-${page}`, disabledAt: page === 2 ? 1_700_000_001 : null }], nextCursor: `cursor-${page}` };
  });
  render(<HostedAdminPanel />);
  await screen.findByText("account-1");
  expect(screen.getByText("user.disabled")).toBeVisible();
  expect(screen.getByText("account-z")).toBeVisible();
  for (let next = 2; next <= 5; next++) {
    fireEvent.click(screen.getByRole("button", { name: "Load more accounts" }));
    await screen.findByText(`account-${next}`);
  }
  expect(screen.getByText("Disabled")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Load more accounts" })).not.toBeInTheDocument();
  expect(request).toHaveBeenCalledTimes(6);
  expect(request.mock.calls[0][1]?.method).toBeUndefined();
  expect(request.mock.calls.every(([, options]) => !options?.method || options.method === "GET")).toBe(true);
});

it("shows Disable or Enable per account with accessible names and never mutates on load", async () => {
  request.mockResolvedValueOnce({ users: [user, { ...user, id: "account-b", disabledAt: 1_700_000_001 }] }).mockResolvedValueOnce({ events: [] });
  render(<HostedAdminPanel />);
  await screen.findByText("account-a");
  expect(screen.getByRole("button", { name: "Disable account-a" })).toBeVisible();
  expect(screen.queryByRole("button", { name: "Enable account-a" })).not.toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Enable account-b" })).toBeVisible();
  expect(screen.getByRole("button", { name: "Revoke sessions for account-a" })).toBeVisible();
  expect(request.mock.calls.every(([, options]) => !options?.method)).toBe(true);
});

it("disables an account with POST and refreshes list and audit from the server", async () => {
  type Row = { id: string; createdAt: number; disabledAt: number | null; platformAdmin: boolean };
  let users: Row[] = [user];
  let auditCalls = 0;
  request.mockImplementation(async (path, options) => {
    if (path === "/api/admin/audit?limit=50") { auditCalls++; return { events: auditCalls > 1 ? [{ id: "event-a", action: "user.disabled", targetUserId: "account-a", createdAt: 1_700_000_002 }] : [] }; }
    if (path === "/api/admin/users?limit=50") return { users: [...users] };
    if (path === "/api/admin/users/account-a/disable" && options?.method === "POST") { users = [{ ...user, disabledAt: 1_700_000_002 }]; return applied("disable"); }
    throw new Error(`unexpected ${path}`);
  });
  render(<HostedAdminPanel />);
  await screen.findByText("account-a");
  fireEvent.click(screen.getByRole("button", { name: "Disable account-a" }));
  await screen.findByRole("button", { name: "Enable account-a" });
  const call = request.mock.calls.find(([path]) => path === "/api/admin/users/account-a/disable");
  expect(call?.[0]).toBe("/api/admin/users/account-a/disable");
  expect(call?.[1]?.method).toBe("POST");
  expect(call?.[1]?.body).toBeUndefined();
  expect(await screen.findByText("user.disabled")).toBeVisible();
  expect(auditCalls).toBe(2);
  expect(screen.getByText("Disabled")).toBeVisible();
  expect(screen.queryByText("Active")).not.toBeInTheDocument();
});

it("enables a disabled account with POST and refreshes server truth", async () => {
  type Row = { id: string; createdAt: number; disabledAt: number | null; platformAdmin: boolean };
  let users: Row[] = [{ ...user, disabledAt: 1_700_000_001 }];
  request.mockImplementation(async (path, options) => {
    if (path === "/api/admin/audit?limit=50") return { events: [] };
    if (path === "/api/admin/users?limit=50") return { users: [...users] };
    if (path === "/api/admin/users/account-a/enable" && options?.method === "POST") { users = [user]; return applied("enable", { alreadyEnabled: false }); }
    throw new Error(`unexpected ${path}`);
  });
  render(<HostedAdminPanel />);
  await screen.findByRole("button", { name: "Enable account-a" });
  fireEvent.click(screen.getByRole("button", { name: "Enable account-a" }));
  await screen.findByRole("button", { name: "Disable account-a" });
  expect(request.mock.calls.find(([path]) => path === "/api/admin/users/account-a/enable")?.[1]?.method).toBe("POST");
});

it("revokes sessions with POST and keeps the account status from the server", async () => {
  request.mockImplementation(async (path, options) => {
    if (path === "/api/admin/audit?limit=50") return { events: [] };
    if (path === "/api/admin/users?limit=50") return { users: [user] };
    if (path === "/api/admin/users/account-a/revoke-sessions" && options?.method === "POST") return applied("revoke-sessions", { sessionsRevoked: 2 });
    throw new Error(`unexpected ${path}`);
  });
  render(<HostedAdminPanel />);
  await screen.findByText("account-a");
  fireEvent.click(screen.getByRole("button", { name: "Revoke sessions for account-a" }));
  await waitFor(() => expect(request.mock.calls.filter(([path]) => path === "/api/admin/users?limit=50")).toHaveLength(2));
  const call = request.mock.calls.find(([path]) => path === "/api/admin/users/account-a/revoke-sessions");
  expect(call?.[1]?.method).toBe("POST");
  expect(call?.[1]?.body).toBeUndefined();
  expect(screen.getByText("Active")).toBeVisible();
});

it("disables every action button while a mutation is in flight", async () => {
  let resolve!: (value: unknown) => void;
  request.mockImplementation(async (path, options) => {
    if (path === "/api/admin/audit?limit=50") return { events: [] };
    if (path === "/api/admin/users?limit=50") return { users: [user] };
    if (options?.method === "POST") return new Promise(done => { resolve = done; });
    throw new Error(`unexpected ${path}`);
  });
  render(<HostedAdminPanel />);
  await screen.findByText("account-a");
  fireEvent.click(screen.getByRole("button", { name: "Disable account-a" }));
  await waitFor(() => expect(screen.getByRole("button", { name: "Revoke sessions for account-a" })).toBeDisabled());
  expect(screen.getByRole("button", { name: "Disable account-a" })).toBeDisabled();
  resolve(applied("disable"));
  await screen.findByRole("button", { name: "Revoke sessions for account-a" });
  await waitFor(() => expect(screen.getByRole("button", { name: "Revoke sessions for account-a" })).toBeEnabled());
});

it("clears all admin state when a mutation is forbidden", async () => {
  request.mockImplementation(async (path, options) => {
    if (path === "/api/admin/audit?limit=50") return { events: [] };
    if (path === "/api/admin/users?limit=50") return { users: [user] };
    if (options?.method === "POST") throw new ApiError("forbidden", 403);
    throw new Error(`unexpected ${path}`);
  });
  const { container } = render(<HostedAdminPanel />);
  await screen.findByText("account-a");
  fireEvent.click(screen.getByRole("button", { name: "Disable account-a" }));
  await waitFor(() => expect(container).toBeEmptyDOMElement());
});

it("shows only a generic mutation error and reloads server truth on retry", async () => {
  let failMutation = true;
  request.mockImplementation(async (path, options) => {
    if (path === "/api/admin/audit?limit=50") return { events: [] };
    if (path === "/api/admin/users?limit=50") return { users: [user] };
    if (options?.method === "POST") {
      if (failMutation) { failMutation = false; throw new ApiError("private database detail", 503); }
      return applied("disable");
    }
    throw new Error(`unexpected ${path}`);
  });
  render(<HostedAdminPanel />);
  await screen.findByText("account-a");
  fireEvent.click(screen.getByRole("button", { name: "Disable account-a" }));
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).not.toContain("private database detail");
  expect(alert.textContent).toMatch(/could not be confirmed/i);
  fireEvent.click(screen.getByRole("button", { name: "Reload accounts" }));
  await waitFor(() => expect(screen.queryByRole("alert")).not.toBeInTheDocument());
  expect(screen.getByText("account-a")).toBeVisible();
  expect(screen.getByRole("button", { name: "Disable account-a" })).toBeEnabled();
});

it("stops repeated cursors and shows safe service errors with retry", async () => {
  request.mockRejectedValueOnce(new ApiError("private database detail", 503))
    .mockResolvedValueOnce({ users: [user], nextCursor: "a&b" })
    .mockResolvedValueOnce({ events: [] })
    .mockResolvedValueOnce({ users: [user], nextCursor: "a&b" });
  render(<HostedAdminPanel />);
  await screen.findByRole("alert");
  expect(screen.queryByText("private database detail")).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Retry" }));
  await screen.findByText("account-a");
  fireEvent.click(screen.getByRole("button", { name: "Load more accounts" }));
  await waitFor(() => expect(screen.queryByRole("button", { name: "Load more accounts" })).not.toBeInTheDocument());
  expect(request).toHaveBeenLastCalledWith("/api/admin/users?limit=50&after=a%26b", expect.anything());
  expect(screen.getAllByText("account-a")).toHaveLength(1);
});

it("aborts pending capability checks when Settings unmounts", () => {
  request.mockReturnValue(new Promise(() => {}));
  const { unmount } = render(<HostedAdminPanel />);
  const signal = request.mock.calls[0][1]?.signal;
  expect(signal?.aborted).toBe(false);
  unmount();
  expect(signal?.aborted).toBe(true);
});

it("removes stale admin data if a subsequent page is forbidden", async () => {
  request.mockResolvedValueOnce({ users: [user], nextCursor: "next" })
    .mockResolvedValueOnce({ events: [] }).mockRejectedValueOnce(new ApiError("forbidden", 403));
  const { container } = render(<HostedAdminPanel />);
  await screen.findByText("account-a");
  fireEvent.click(screen.getByRole("button", { name: "Load more accounts" }));
  await waitFor(() => expect(container).toBeEmptyDOMElement());
});

it("loads platform controls only when requested and clears all admin state on a denied save", async () => {
  request.mockResolvedValueOnce({ users: [user] }).mockResolvedValueOnce({ events: [] })
    .mockResolvedValueOnce({ revision: "a", enabled: true, endpoint: "https://provider.example/chat/completions", model: "test", configured: true })
    .mockRejectedValueOnce(new ApiError("forbidden", 403));
  const { container } = render(<HostedAdminPanel />);
  await screen.findByText("account-a");
  expect(request).toHaveBeenCalledTimes(2);
  fireEvent.click(screen.getByRole("button", { name: "Manage platform AI" }));
  fireEvent.change(await screen.findByLabelText("New platform API key"), { target: { value: "secret" } });
  fireEvent.click(screen.getByRole("button", { name: "Save platform provider" }));
  await waitFor(() => expect(container).toBeEmptyDOMElement());
});
