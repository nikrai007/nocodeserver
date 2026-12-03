import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { HostedSupportPanel } from "./HostedSupportPanel";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { clearInjectedDesktopConfig, setInjectedDesktopConfig } from "@/src/lib/runtime/config";

vi.mock("@/src/lib/api/client", async importOriginal => ({ ...await importOriginal<typeof import("@/src/lib/api/client")>(), apiRequest: vi.fn() }));
const request = vi.mocked(apiRequest);
beforeEach(() => { request.mockReset(); vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc"); });
afterEach(() => { vi.unstubAllEnvs(); clearInjectedDesktopConfig(); });
const lookup = (id: string) => {
  fireEvent.change(screen.getByLabelText("Exact internal account ID"), { target: { value: id } });
  fireEvent.click(screen.getByRole("button", { name: "Look up status" }));
};
const status = { id: "account-a", createdAt: 1_700_000_000, disabledAt: null };
const contact = { id: "account-a", email: "person@example.com", name: "Ada Lovelace", emailVerifiedAt: 1_700_000_500, updatedAt: 1_700_000_900 };
const showContact = () => fireEvent.click(screen.getByRole("button", { name: "Show verified contact" }));

it("does not enumerate or fetch before an explicit exact-ID lookup", async () => {
  request.mockResolvedValue({ id: "account-a", createdAt: 1700000000, disabledAt: null });
  render(<HostedSupportPanel />);
  expect(request).not.toHaveBeenCalled();
  lookup("account-a");
  await screen.findByText("Active");
  expect(request).toHaveBeenCalledExactlyOnceWith("/api/support/users/account-a", expect.objectContaining({ signal: expect.any(AbortSignal) }));
  expect(screen.getByText(/Successful lookups are audited/)).toBeVisible();
});

it("clears prior data and gives the same safe message for forbidden and unknown accounts", async () => {
  request.mockResolvedValueOnce({ id: "account-a", createdAt: 1700000000, disabledAt: null })
    .mockRejectedValueOnce(new ApiError("private internal reason", 403))
    .mockRejectedValueOnce(new ApiError("unknown account", 404));
  render(<HostedSupportPanel />);
  lookup("account-a"); await screen.findByText("Active");
  lookup("account-b");
  expect(screen.queryByText("Active")).not.toBeInTheDocument();
  const first = await screen.findByRole("alert");
  const message = first.textContent;
  lookup("account-c");
  expect((await screen.findByRole("alert")).textContent).toBe(message);
  expect(screen.queryByText("private internal reason")).not.toBeInTheDocument();
});

it("aborts switched requests and ignores their late responses", async () => {
  let resolve!: (value: unknown) => void;
  request.mockImplementationOnce(() => new Promise(done => { resolve = done; }))
    .mockResolvedValueOnce({ id: "account-b", createdAt: 1700000000, disabledAt: 1700000001 });
  const { unmount } = render(<HostedSupportPanel />);
  lookup("account-a");
  const signal = request.mock.calls[0][1]?.signal;
  lookup("account-b");
  await screen.findByText("account-b");
  await act(async () => resolve({ id: "account-a", createdAt: 1700000000, disabledAt: null }));
  expect(signal?.aborted).toBe(true);
  expect(screen.queryByText("account-a")).not.toBeInTheDocument();
  expect(screen.getByText("account-b")).toBeVisible();
  const latest = request.mock.calls[1][1]?.signal;
  unmount(); expect(latest?.aborted).toBe(true);
});

it("rejects path-like IDs locally and hides the form in local or desktop modes", () => {
  const { rerender, container } = render(<HostedSupportPanel />);
  lookup("../other");
  expect(request).not.toHaveBeenCalled();
  expect(screen.getByRole("alert")).toBeVisible();
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", ""); rerender(<HostedSupportPanel />);
  expect(container).toBeEmptyDOMElement();
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
  setInjectedDesktopConfig({ mode: "desktop", apiOrigin: "http://127.0.0.1:43127", localAuthToken: "test-only", status: "ready" });
  rerender(<HostedSupportPanel />); expect(container).toBeEmptyDOMElement();
});

it("reads a verified contact only on request and renders the captured snapshot", async () => {
  request.mockResolvedValueOnce(status).mockResolvedValueOnce(contact);
  render(<HostedSupportPanel />);
  expect(screen.queryByRole("button", { name: "Show verified contact" })).not.toBeInTheDocument();
  lookup("account-a");
  await screen.findByText("Active");
  expect(screen.queryByText("person@example.com")).not.toBeInTheDocument();
  showContact();
  await screen.findByText("person@example.com");
  expect(request).toHaveBeenLastCalledWith("/api/support/users/account-a/contact", expect.objectContaining({ signal: expect.any(AbortSignal) }));
  expect(screen.getByText("Verified email")).toBeVisible();
  expect(screen.getByText("Ada Lovelace")).toBeVisible();
  expect(screen.getByText("Contact captured")).toBeVisible();
  expect(screen.getByText(new Date(1_700_000_900 * 1000).toLocaleString())).toBeVisible();
});

it("reports when no verified contact snapshot exists and omits optional fields", async () => {
  request.mockResolvedValueOnce(status).mockResolvedValueOnce({ ...contact, email: "", name: "", emailVerifiedAt: null, updatedAt: 0 });
  render(<HostedSupportPanel />);
  lookup("account-a"); await screen.findByText("Active");
  showContact();
  await screen.findByText("No verified contact on file");
  expect(screen.queryByText("Contact captured")).not.toBeInTheDocument();
  expect(screen.queryByText("Name")).not.toBeInTheDocument();
});

it("shows the same generic message for forbidden and unknown contact reads", async () => {
  request.mockResolvedValueOnce(status)
    .mockRejectedValueOnce(new ApiError("private contact detail", 403))
    .mockRejectedValueOnce(new ApiError("contact not found", 404));
  render(<HostedSupportPanel />);
  lookup("account-a"); await screen.findByText("Active");
  showContact();
  const message = (await screen.findByRole("alert")).textContent;
  expect(message).toMatch(/unavailable/i);
  showContact();
  await waitFor(() => expect(screen.getByRole("alert").textContent).toBe(message));
  expect(screen.queryByText("private contact detail")).not.toBeInTheDocument();
});

it("drops a late contact response when the account ID changes", async () => {
  let resolve!: (value: unknown) => void;
  request.mockResolvedValueOnce(status)
    .mockImplementationOnce(() => new Promise(done => { resolve = done; }))
    .mockResolvedValueOnce({ id: "account-b", createdAt: 1_700_000_000, disabledAt: null });
  render(<HostedSupportPanel />);
  lookup("account-a"); await screen.findByText("Active");
  showContact();
  const contactSignal = request.mock.calls[1][1]?.signal;
  lookup("account-b");
  await screen.findByText("account-b");
  await act(async () => resolve({ ...contact, email: "late@example.com" }));
  expect(contactSignal?.aborted).toBe(true);
  expect(screen.queryByText("late@example.com")).not.toBeInTheDocument();
  expect(screen.queryByText("Verified email")).not.toBeInTheDocument();
});

it("aborts a pending contact read on unmount", async () => {
  request.mockResolvedValueOnce(status).mockImplementationOnce(() => new Promise(() => {}));
  const { unmount } = render(<HostedSupportPanel />);
  lookup("account-a"); await screen.findByText("Active");
  showContact();
  const contactSignal = request.mock.calls[1][1]?.signal;
  expect(contactSignal?.aborted).toBe(false);
  unmount();
  expect(contactSignal?.aborted).toBe(true);
});

it("never requests a contact without a successful status lookup for the same ID", async () => {
  request.mockRejectedValueOnce(new ApiError("unknown account", 404));
  render(<HostedSupportPanel />);
  lookup("account-a");
  await screen.findByRole("alert");
  expect(screen.queryByRole("button", { name: "Show verified contact" })).not.toBeInTheDocument();
  expect(request).toHaveBeenCalledTimes(1);
  expect(request.mock.calls[0][0]).toBe("/api/support/users/account-a");
});
