import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { PlatformAIAdminPanel } from "./PlatformAIAdminPanel";

vi.mock("@/src/lib/api/client", async importOriginal => ({ ...await importOriginal<typeof import("@/src/lib/api/client")>(), apiRequest: vi.fn() }));
const request = vi.mocked(apiRequest);
const config = { revision: "config-a", enabled: true, endpoint: "https://provider.example/chat/completions", model: "test-model", configured: true };
const grant = { revision: "grant-a", eligible: false, requestLimit: 5, requestsUsed: 3 };
const users = [{ id: "account+a" }, { id: "account-b" }, { id: "disabled", disabledAt: 1 }];
beforeEach(() => request.mockReset());

it("keeps the stored key hidden, clears entered keys after save and sends revision with explicit disable", async () => {
  request.mockResolvedValueOnce(config).mockResolvedValueOnce({ ...config, revision: "config-b", enabled: false });
  render(<PlatformAIAdminPanel users={users} onForbidden={vi.fn()} />);
  const key = await screen.findByLabelText("New platform API key");
  expect(key).toHaveValue(""); expect(key).toHaveAttribute("type", "password");
  fireEvent.change(key, { target: { value: "new-secret" } });
  fireEvent.click(screen.getByLabelText("Enable platform AI"));
  fireEvent.click(screen.getByRole("button", { name: "Save platform provider" }));
  await screen.findByText("Platform provider saved.");
  expect(key).toHaveValue("");
  expect(JSON.parse(String(request.mock.calls[1][1]?.body))).toEqual({ revision: "config-a", enabled: false, endpoint: config.endpoint, model: config.model, apiKey: "new-secret" });
  expect(screen.getByLabelText("Enable platform AI")).not.toBeChecked();
});

it("shows CAS conflict safely and reloads revision without retaining a write-only key", async () => {
  request.mockResolvedValueOnce(config).mockRejectedValueOnce(new ApiError("private detail", 409)).mockResolvedValueOnce({ ...config, revision: "fresh", model: "fresh-model" });
  render(<PlatformAIAdminPanel users={users} onForbidden={vi.fn()} />);
  fireEvent.change(await screen.findByLabelText("New platform API key"), { target: { value: "secret" } });
  fireEvent.click(screen.getByRole("button", { name: "Save platform provider" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("Settings changed. Reload before saving again.");
  expect(screen.queryByText("private detail")).not.toBeInTheDocument();
  expect(screen.getByLabelText("New platform API key")).toHaveValue("");
  fireEvent.click(screen.getByRole("button", { name: "Reload platform settings" }));
  await waitFor(() => expect(screen.getByLabelText("Platform model")).toHaveValue("fresh-model"));
});

it("requires explicit eligibility, preserves read-only usage and rejects limits below consumption", async () => {
  request.mockResolvedValueOnce(config).mockResolvedValueOnce(grant).mockResolvedValueOnce({ ...grant, eligible: true, requestLimit: 8, revision: "grant-b" });
  render(<PlatformAIAdminPanel users={users} onForbidden={vi.fn()} />);
  await screen.findByLabelText("Platform model");
  expect(screen.queryByRole("option", { name: "disabled" })).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText("Account for platform AI"), { target: { value: "account+a" } });
  expect(await screen.findByLabelText("Eligible for platform AI")).not.toBeChecked();
  expect(request.mock.calls[1][0]).toBe("/api/admin/ai/eligibility/account%2Ba");
  expect(screen.getByLabelText("Requests already used")).toHaveTextContent("3");
  fireEvent.change(screen.getByLabelText("Lifetime request limit"), { target: { value: "2" } });
  fireEvent.click(screen.getByRole("button", { name: "Save account eligibility" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("at least as large as requests already used");
  expect(request).toHaveBeenCalledTimes(2);
  fireEvent.change(screen.getByLabelText("Lifetime request limit"), { target: { value: "8" } });
  fireEvent.click(screen.getByLabelText("Eligible for platform AI"));
  fireEvent.click(screen.getByRole("button", { name: "Save account eligibility" }));
  await screen.findByText("Account eligibility saved.");
  expect(JSON.parse(String(request.mock.calls[2][1]?.body))).toEqual({ revision: "grant-a", eligible: true, requestLimit: 8 });
});

it("clears private settings and notifies the parent when refreshed authorization is denied", async () => {
  const denied = vi.fn();
  request.mockResolvedValueOnce(config).mockRejectedValueOnce(new ApiError("forbidden", 403));
  render(<PlatformAIAdminPanel users={users} onForbidden={denied} />);
  fireEvent.change(await screen.findByLabelText("New platform API key"), { target: { value: "secret" } });
  fireEvent.click(screen.getByRole("button", { name: "Save platform provider" }));
  await waitFor(() => expect(denied).toHaveBeenCalledOnce());
  expect(screen.queryByLabelText("New platform API key")).not.toBeInTheDocument();
});

it("aborts and ignores an old account response when the target changes", async () => {
  let resolveOld!: (value: typeof grant) => void;
  request.mockResolvedValueOnce(config).mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve; })).mockResolvedValueOnce({ ...grant, requestLimit: 20 });
  render(<PlatformAIAdminPanel users={users} onForbidden={vi.fn()} />);
  await screen.findByLabelText("Platform model");
  fireEvent.change(screen.getByLabelText("Account for platform AI"), { target: { value: "account+a" } });
  const oldSignal = request.mock.calls[1][1]?.signal;
  fireEvent.change(screen.getByLabelText("Account for platform AI"), { target: { value: "account-b" } });
  await waitFor(() => expect(screen.getByLabelText("Lifetime request limit")).toHaveValue(20));
  expect(oldSignal?.aborted).toBe(true);
  resolveOld({ ...grant, requestLimit: 1 });
  await waitFor(() => expect(screen.getByLabelText("Lifetime request limit")).toHaveValue(20));
});
