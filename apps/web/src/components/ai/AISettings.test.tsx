// @vitest-environment-options {"url":"https://ncs.example"}
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AISettings } from "./AISettings";
const config = {
  configured: true,
  endpoint: "https://api.openai.com/v1/chat/completions",
  model: "saved-model",
  revision: "r1",
};
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});
describe("AI settings", () => {
  it("selects platform explicitly, hides personal edits, and refreshes quota after a failed test", async () => {
    vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
    let remaining = 1;
    const fetcher = vi.fn(async (path: string, init?: RequestInit) => {
      if (path.endsWith("platform")) return Response.json({ available: remaining > 0, revision: "platform-revision", model: "managed-model", requestsRemaining: remaining });
      if (path.endsWith("profiles")) return Response.json({ profiles: [] });
      if (path.endsWith("test")) { remaining = 0; return Response.json({ error: "Provider unavailable" }, { status: 502 }); }
      return Response.json(config);
    });
    vi.stubGlobal("fetch", fetcher);
    render(<AISettings />);
    await screen.findByDisplayValue("saved-model");
    expect(fetcher.mock.calls.some(([path]) => path.endsWith("platform"))).toBe(false);
    fireEvent.change(screen.getByLabelText("Provider profile"), { target: { value: "platform" } });
    await screen.findByText("Platform AI · managed-model");
    expect(screen.queryByLabelText("API key")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Fetch models" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save provider" })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Test platform connection/ }));
    await screen.findByText("0 requests remaining in your lifetime allotment.");
    expect(screen.getByRole("button", { name: /Test platform connection/ })).toBeDisabled();
    const call = fetcher.mock.calls.find(([path]) => path.endsWith("test"))!;
    expect(JSON.parse(call[1]!.body as string)).toEqual({ profileId: "platform", configRevision: "platform-revision" });
    expect(fetcher.mock.calls.some(([path]) => path.includes("config?profileId=platform"))).toBe(false);
  });
  it("keeps edits separate and saves the expected revision without persisting the key in the UI", async () => {
    const changed = vi.fn();
    window.addEventListener("ncs-ai-config-changed", changed);
    const fetcher = vi.fn(async (_path: string, init?: RequestInit) =>
      Response.json(
        init?.method === "PUT" ? { ...config, model: "new-model", revision: "r2" } : config,
      ),
    );
    vi.stubGlobal("fetch", fetcher);
    render(<AISettings />);
    await screen.findByDisplayValue("saved-model");
    fireEvent.change(screen.getByLabelText("Model ID"), { target: { value: "new-model" } });
    expect(screen.getByRole("button", { name: "Test saved connection" })).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Cancel edits" }));
    expect(screen.getByLabelText("Model ID")).toHaveValue("saved-model");
    fireEvent.change(screen.getByLabelText("Model ID"), { target: { value: "new-model" } });
    fireEvent.change(screen.getByLabelText("API key"), { target: { value: "test-only-key" } });
    fireEvent.click(screen.getByRole("button", { name: "Save provider" }));
    await waitFor(() => expect(changed).toHaveBeenCalledOnce());
    const call = fetcher.mock.calls.find(([, init]) => init?.method === "PUT")!;
    expect(JSON.parse(call[1]!.body as string)).toMatchObject({
      configRevision: "r1",
      model: "new-model",
      apiKey: "test-only-key",
    });
    expect(screen.getByLabelText("API key")).toHaveValue("");
    window.removeEventListener("ncs-ai-config-changed", changed);
  });
  it("blocks saving when installation access is unavailable", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        Response.json({ error: "AI is disabled. Enable NOCODE_AI_ENABLED" }, { status: 503 }),
      ),
    );
    render(<AISettings />);
    await screen.findByText(/AI is not enabled/);
    expect(screen.getByRole("button", { name: "Save provider" })).toBeDisabled();
    expect(screen.getByLabelText("API key")).toBeDisabled();
  });
  it("fetches models using a POST and selects without exposing the key in the URL", async () => {
    const fetcher = vi.fn(async (path: string, _init?: RequestInit) => {
      if (path.endsWith("models")) {
        expect(_init?.method).toBe("POST");
        return Response.json({ models: ["model-a", "model-b"] });
      }
      if (path.endsWith("profiles")) return Response.json({ profiles: [] });
      return Response.json(config);
    });
    vi.stubGlobal("fetch", fetcher);
    render(<AISettings />);
    await screen.findByDisplayValue("saved-model");
    fireEvent.change(screen.getByLabelText("API key"), { target: { value: "fake-discovery-key" } });
    fireEvent.click(screen.getByRole("button", { name: "Fetch models" }));
    const select = await screen.findByLabelText("Available models");
    fireEvent.change(select, { target: { value: "model-b" } });
    expect(screen.getByLabelText("Model ID")).toHaveValue("model-b");
    const call = fetcher.mock.calls.find(([path]) => path.endsWith("models"))!;
    expect(call[0]).not.toContain("fake-discovery-key");
    expect(call[1]?.method).toBe("POST");
    expect(JSON.parse(call[1]?.body as string)).toMatchObject({
      apiKey: "fake-discovery-key",
      configRevision: "r1",
    });
    expect(fetcher.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
  });
  it("loads an independent named profile and clears unsaved credentials on switch", async () => {
    const profile = {
      ...config,
      id: "a".repeat(32),
      name: "Second provider",
      model: "second-model",
      revision: "r2",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string) => {
        if (path.endsWith("profiles")) return Response.json({ profiles: [profile] });
        return Response.json(path.includes("profileId=") ? profile : config);
      }),
    );
    render(<AISettings />);
    await screen.findByRole("option", { name: "Second provider" });
    fireEvent.change(screen.getByLabelText("API key"), { target: { value: "discard-this-key" } });
    fireEvent.change(screen.getByLabelText("Provider profile"), { target: { value: profile.id } });
    await screen.findByDisplayValue("second-model");
    expect(screen.getByLabelText("API key")).toHaveValue("");
  });
});
