import { useEffect } from "react";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { HostedAccountControls, HostedAuthBoundary } from "./HostedAuthBoundary";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { AUTH_EXPIRED_EVENT } from "@/src/lib/hosted-auth";
import * as hostedAuth from "@/src/lib/hosted-auth";
import { clearInjectedDesktopConfig, setInjectedDesktopConfig } from "@/src/lib/runtime/config";

vi.mock("@/src/lib/api/client", async importOriginal => ({ ...await importOriginal<typeof import("@/src/lib/api/client")>(), apiRequest: vi.fn() }));
vi.mock("@/src/components/brand/BrandMark", () => ({ BrandMark: () => <span>NoCode Server</span> }));
vi.mock("./HostedPreferences", () => ({ HostedPreferences: ({ children }: { children: React.ReactNode }) => children }));
const request = vi.mocked(apiRequest);
const session = { userId: "user-a", absoluteExpiresAt: 2_000_000_000 };
const closed = vi.fn();
function Workspace() {
  useEffect(() => () => closed(), []);
  return <><p>Private workspace</p><HostedAccountControls /></>;
}

it("unmounts private state offline and revalidates on reconnect and page resume without activity", async () => {
  request.mockResolvedValue(session);
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  await screen.findByText("Private workspace");
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  act(() => window.dispatchEvent(new Event("offline")));
  expect(screen.queryByText("Private workspace")).not.toBeInTheDocument();
  expect(closed).toHaveBeenCalledTimes(1);
  expect(screen.getByRole("heading", { name: "Connection required" })).toBeVisible();
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(true);
  await act(async () => { window.dispatchEvent(new Event("online")); });
  expect(screen.getByText("Private workspace")).toBeVisible();
  await act(async () => { window.dispatchEvent(new Event("pageshow")); });
  expect(request.mock.calls.every(([path]) => path === "/api/auth/session")).toBe(true);
  expect(request).toHaveBeenCalledTimes(3);
});

it("conceals the BFCache snapshot synchronously and ignores pre-freeze session responses", async () => {
  let resolve!: (value: typeof session) => void;
  request.mockResolvedValueOnce(session).mockImplementationOnce(() => new Promise(done => { resolve = done; }))
    .mockRejectedValueOnce(new ApiError("expired", 401));
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  await screen.findByText("Private workspace");
  act(() => window.dispatchEvent(new Event("pageshow")));
  const workspace = screen.getByText("Private workspace");
  act(() => {
    window.dispatchEvent(new Event("pagehide"));
    expect(workspace.closest("[hidden]")).not.toBeNull();
    expect(workspace.closest<HTMLElement>("[hidden]")?.inert).toBe(true);
  });
  await act(async () => resolve(session));
  expect(workspace).not.toBeVisible();
  await act(async () => { window.dispatchEvent(new Event("pageshow")); });
  expect(screen.queryByText("Private workspace")).not.toBeInTheDocument();
});
beforeEach(() => {
  request.mockReset(); closed.mockReset();
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
  vi.stubGlobal("BroadcastChannel", undefined);
});
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); vi.unstubAllEnvs(); clearInjectedDesktopConfig(); });

it("blocks private children until verified and unmounts them on expiry", async () => {
  let resolve!: (value: typeof session) => void;
  request.mockImplementationOnce(() => new Promise(done => { resolve = done; }));
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  expect(screen.queryByText("Private workspace")).not.toBeInTheDocument();
  await act(async () => resolve(session));
  expect(screen.getByText("Private workspace")).toBeVisible();
  act(() => window.dispatchEvent(new Event(AUTH_EXPIRED_EVENT)));
  expect(screen.queryByText("Private workspace")).not.toBeInTheDocument();
  expect(closed).toHaveBeenCalledTimes(1);
  const form = screen.getByRole("button", { name: "Sign in with email" }).closest("form");
  expect(form).toHaveAttribute("method", "post");
  expect(form).toHaveAttribute("action", "/api/auth/login");
});

it("does not renew on polling, output, synthetic input or visibility changes", async () => {
  request.mockResolvedValue(session);
  vi.useFakeTimers();
  await act(async () => { render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>); });
  fireEvent.keyDown(document, { key: "a" }); fireEvent.pointerDown(document); fireEvent.wheel(document);
  window.dispatchEvent(new MessageEvent("message", { data: "terminal output" }));
  await act(async () => { await vi.advanceTimersByTimeAsync(30_000); });
  expect(request.mock.calls.every(([path]) => path === "/api/auth/session")).toBe(true);
  expect(request).toHaveBeenCalledTimes(2);
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  fireEvent(document, new Event("visibilitychange"));
  expect(screen.getByText("Private workspace")).not.toBeVisible();
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
  await act(async () => { fireEvent(document, new Event("visibilitychange")); });
  expect(screen.getByText("Private workspace")).toBeVisible();
  expect(request.mock.calls.every(([path]) => path === "/api/auth/session")).toBe(true);
  expect(closed).not.toHaveBeenCalled();
});

it("readonly polling clears the workspace on 401", async () => {
  request.mockResolvedValueOnce(session).mockRejectedValueOnce(new ApiError("expired", 401));
  vi.useFakeTimers();
  await act(async () => { render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>); });
  await act(async () => { await vi.advanceTimersByTimeAsync(30_000); });
  expect(screen.queryByText("Private workspace")).not.toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Sign in with email" })).toBeVisible();
});

it("does not pretend sign-out succeeded when the service returns 503", async () => {
  request.mockResolvedValueOnce(session).mockRejectedValueOnce(new ApiError("unavailable", 503));
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  await screen.findByText("Private workspace");
  fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
  await screen.findByRole("heading", { name: "Sign-out could not be confirmed" });
  expect(screen.queryByText("Private workspace")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Sign in with email" })).not.toBeInTheDocument();
  expect(request).toHaveBeenLastCalledWith("/api/auth/logout", { method: "POST", headers: { "X-NCS-Expected-User": session.userId } });
});

it("clears previous workspace state when a revalidation changes accounts", async () => {
  request.mockResolvedValueOnce(session).mockResolvedValueOnce({ ...session, userId: "user-b" });
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  await screen.findByText("Private workspace");
  fireEvent(document, new Event("visibilitychange"));
  await waitFor(() => expect(closed).toHaveBeenCalledTimes(1));
});

it("does not contact hosted auth or add account controls for desktop", () => {
  setInjectedDesktopConfig({ mode: "desktop", apiOrigin: "http://127.0.0.1:43127", localAuthToken: "test-only", status: "ready" });
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  expect(screen.getByText("Private workspace")).toBeVisible();
  expect(request).not.toHaveBeenCalled();
  expect(screen.queryByRole("button", { name: "Sign out" })).not.toBeInTheDocument();
});

it("scopes logout notifications to the current account without sharing tokens", async () => {
  const postMessage = vi.fn();
  let receiver: ((event: MessageEvent) => void) | null = null;
  vi.stubGlobal("BroadcastChannel", class {
    postMessage = postMessage;
    close = vi.fn();
    set onmessage(value: (event: MessageEvent) => void) { receiver = value; }
  });
  request.mockResolvedValue(session);
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  await screen.findByText("Private workspace");
  expect(postMessage).toHaveBeenCalledWith({ type: "session-changed" });
  act(() => { receiver?.(new MessageEvent("message", { data: { type: "signed-out", ownerId: "old-user" } })); });
  expect(screen.getByText("Private workspace")).toBeVisible();
  act(() => { receiver?.(new MessageEvent("message", { data: { type: "signed-out" } })); });
  expect(screen.getByText("Private workspace")).toBeVisible();
  act(() => { receiver?.(new MessageEvent("message", { data: { type: "signed-out", ownerId: session.userId } })); });
  expect(screen.queryByText("Private workspace")).not.toBeInTheDocument();
  expect(postMessage.mock.calls.every(([message]) => Object.keys(message).join() === "type")).toBe(true);
});

it("retains the initiating logout owner across failure and retry", async () => {
  const postMessage = vi.fn();
  vi.stubGlobal("BroadcastChannel", class { postMessage = postMessage; close = vi.fn(); onmessage = null; });
  request.mockResolvedValueOnce(session).mockRejectedValueOnce(new ApiError("unavailable", 503)).mockResolvedValueOnce(undefined);
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  await screen.findByText("Private workspace");
  fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
  fireEvent.click(await screen.findByRole("button", { name: "Retry sign out" }));
  await screen.findByRole("button", { name: "Sign in with email" });
  expect(request.mock.calls.slice(1).every(([, init]) => new Headers(init?.headers).get("X-NCS-Expected-User") === session.userId)).toBe(true);
  expect(postMessage).toHaveBeenCalledWith({ type: "signed-out", ownerId: session.userId });
  expect(postMessage.mock.calls.every(([message]) => Object.keys(message).every(key => key === "type" || key === "ownerId"))).toBe(true);
});

it("ignores old-account logout/activity after a verified account switch", async () => {
  let receiver: ((event: MessageEvent) => void) | null = null;
  vi.stubGlobal("BroadcastChannel", class {
    postMessage = vi.fn(); close = vi.fn();
    set onmessage(value: (event: MessageEvent) => void) { receiver = value; }
  });
  const suppress = vi.fn();
  vi.spyOn(hostedAuth, "createActivityGate").mockReturnValue({ suppress, input: vi.fn() });
  request.mockResolvedValueOnce(session).mockResolvedValueOnce({ ...session, userId: "user-b" });
  render(<HostedAuthBoundary><Workspace /></HostedAuthBoundary>);
  await screen.findByText("Private workspace");
  await act(async () => { receiver?.(new MessageEvent("message", { data: { type: "session-changed" } })); });
  await waitFor(() => expect(closed).toHaveBeenCalledTimes(1));
  act(() => {
    receiver?.(new MessageEvent("message", { data: { type: "signed-out", ownerId: session.userId } }));
    receiver?.(new MessageEvent("message", { data: { type: "activity", ownerId: session.userId } }));
  });
  expect(screen.getByText("Private workspace")).toBeVisible();
  expect(suppress).not.toHaveBeenCalled();
  act(() => { receiver?.(new MessageEvent("message", { data: { type: "activity", ownerId: "user-b" } })); });
  expect(suppress).toHaveBeenCalledTimes(1);
  act(() => { receiver?.(new MessageEvent("message", { data: { type: "signed-out", ownerId: "user-b" } })); });
  expect(screen.queryByText("Private workspace")).not.toBeInTheDocument();
});
