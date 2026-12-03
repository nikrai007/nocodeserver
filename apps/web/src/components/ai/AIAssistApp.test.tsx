// @vitest-environment-options {"url":"https://ncs.example"}
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AIAssistApp } from "./AIAssistApp";
import { selectionContext } from "@/src/lib/ai-context";

const mocks = vi.hoisted(() => ({
  openWindow: vi.fn(),
  servers: [
    { id: "s1", name: "Staging", connected: true },
    { id: "s2", name: "Production", connected: true },
  ],
}));
vi.mock("@/src/components/window/window-context", () => ({
  useWindowManager: () => ({ openWindow: mocks.openWindow }),
}));
vi.mock("@/src/lib/session", () => ({ useSession: () => ({ servers: mocks.servers }) }));
const config = {
  configured: true,
  endpoint: "https://api.openai.com/v1/chat/completions",
  model: "m",
  revision: "revision-1",
};
const answer = () =>
  new Response(
    'event: delta\ndata: {"text":"Review this command"}\n\nevent: done\ndata: {"ok":true}\n\n',
  );
let requests: { path: string; body?: string; method?: string }[];
beforeEach(() => {
  requests = [];
  mocks.openWindow.mockReset();
  mocks.servers[0].connected = true;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, options?: RequestInit) => {
      requests.push({ path, body: options?.body as string, method: options?.method });
      if (path.endsWith("profiles")) return Response.json({ profiles: [] });
      if (path.endsWith("config")) return Response.json(config);
      return answer();
    }),
  );
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});
async function ready() {
  await waitFor(() => expect(screen.getByLabelText("Message AI")).not.toBeDisabled());
}
async function send() {
  fireEvent.change(screen.getByLabelText("Message AI"), { target: { value: "Help" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await screen.findByText("Review this command");
}
describe("NCS Assist", () => {
  it.each(["exhausted", "changed"])("keeps explicit platform chat selection and blocks further work when %s", async (outcome) => {
    vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
    let sent = false;
    const fetcher = vi.fn(async (path: string, options?: RequestInit) => {
      if (path.endsWith("profiles")) return Response.json({ profiles: [] });
      if (path.endsWith("platform")) return Response.json({ available: !sent || outcome === "changed", revision: sent && outcome === "changed" ? "changed-revision" : "platform-revision", model: "managed-model", requestsRemaining: sent && outcome === "exhausted" ? 0 : 2 });
      if (path.endsWith("chat")) { sent = true; return answer(); }
      return Response.json(config);
    });
    vi.stubGlobal("fetch", fetcher);
    render(<AIAssistApp />);
    await waitFor(() => expect(screen.getByLabelText("Message AI")).not.toBeDisabled());
    expect(fetcher.mock.calls.some(([path]) => path.endsWith("platform"))).toBe(false);
    fireEvent.change(screen.getByLabelText("Chat model"), { target: { value: "platform" } });
    await screen.findByText(/2 requests remaining/);
    fireEvent.change(screen.getByLabelText("Message AI"), { target: { value: "Help" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await screen.findByText("Review this command");
    await waitFor(() => expect(screen.getByLabelText("Message AI")).toBeDisabled());
    if (outcome === "changed") await screen.findByText(/Platform provider changed/);
    else await screen.findByText(/0 requests remaining/);
    expect(screen.getByLabelText("Chat model")).toHaveValue("platform");
    expect(screen.getByRole("button", { name: "Review diagnostics" })).toBeDisabled();
    const call = fetcher.mock.calls.find(([path]) => path.endsWith("chat"))!;
    expect(JSON.parse(call[1]!.body as string)).toMatchObject({ profileId: "platform", configRevision: "platform-revision" });
    expect(fetcher.mock.calls.some(([path]) => path.includes("config?profileId=platform"))).toBe(false);
  });
  it("shares context only after explicit opt-in and never sends Auto", async () => {
    render(<AIAssistApp />);
    await ready();
    fireEvent.change(screen.getByLabelText("Server context"), {
      target: { value: "private notes" },
    });
    await send();
    const chat = JSON.parse(requests.find((r) => r.path.endsWith("chat"))!.body!);
    expect(chat).toMatchObject({ mode: "assist", configRevision: "revision-1" });
    expect(chat.snapshot).toBeUndefined();
    expect(screen.getByRole("button", { name: /Auto/ })).toHaveAttribute("aria-disabled", "true");
    fireEvent.click(screen.getByRole("button", { name: /Auto/ }));
    expect(screen.getByText(/Auto is coming soon/)).toBeInTheDocument();
  });
  it("sends only reviewed selection with matching target and opens that terminal without commands", async () => {
    const snapshot = selectionContext("terminal-selection", "selected error", "s1", "Staging");
    render(<AIAssistApp payload={{ aiContext: snapshot }} />);
    await ready();
    expect(screen.getByLabelText(/Share this context/)).not.toBeChecked();
    fireEvent.click(screen.getByLabelText(/Share this context/));
    await send();
    const chat = JSON.parse(requests.find((r) => r.path.endsWith("chat"))!.body!);
    expect(chat).toMatchObject({
      serverId: "s1",
      snapshot: { serverId: "s1", text: "selected error", source: "terminal-selection" },
    });
    expect(screen.getByLabelText("Chat target")).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Open target Terminal" }));
    expect(mocks.openWindow).toHaveBeenCalledWith("terminal", {
      serverId: "s1",
      serverName: "Staging",
      terminalRequestId: expect.any(String),
    });
  });
  it("opens chat without provider fields and routes configuration to Settings", async () => {
    render(<AIAssistApp />);
    await ready();
    expect(screen.queryByLabelText("API key")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Model ID")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "AI settings" }));
    expect(mocks.openWindow).toHaveBeenCalledWith("settings", {
      settingsSection: "ai",
      settingsRequestId: expect.any(String),
    });
    await send();
    expect(requests.some((r) => r.method === "PUT")).toBe(false);
  });
  it("resets history and shared context when Settings changes provider", async () => {
    render(<AIAssistApp />);
    await ready();
    await send();
    fireEvent(window, new Event("ncs-ai-config-changed"));
    await waitFor(() => expect(screen.queryByText("Review this command")).not.toBeInTheDocument());
    await ready();
    expect(screen.getByLabelText(/Share this context/)).not.toBeChecked();
  });
  it("shows a friendly unavailable state without rendering configuration in chat", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        Response.json(
          {
            error:
              "AI is disabled. Enable NOCODE_AI_ENABLED and configure desktop authentication or a trusted authenticated web proxy.",
          },
          { status: 503 },
        ),
      ),
    );
    render(<AIAssistApp />);
    await screen.findByText(/AI is not enabled for this NCS installation/);
    expect(screen.queryByText(/NOCODE_AI_ENABLED/)).not.toBeInTheDocument();
    expect(screen.queryByLabelText("API key")).not.toBeInTheDocument();
    expect(screen.getByLabelText("Message AI")).toBeDisabled();
  });
  it("blocks a disconnected target and clears context before switching targets", async () => {
    render(
      <AIAssistApp
        payload={{
          aiContext: selectionContext("editor-selection", "private staging code", "s1", "Staging"),
        }}
      />,
    );
    await ready();
    fireEvent.change(screen.getByLabelText("Chat target"), { target: { value: "s2" } });
    expect(screen.getByLabelText("Server context")).toHaveValue("");
    expect(screen.getByLabelText(/Share this context/)).not.toBeChecked();
  });
  it("disables sending when the selected target disconnects", async () => {
    const { rerender } = render(<AIAssistApp payload={{ serverId: "s1" }} />);
    await ready();
    mocks.servers[0].connected = false;
    rerender(<AIAssistApp payload={{ serverId: "s1" }} />);
    expect(screen.getByLabelText("Message AI")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Open target Terminal" })).toBeDisabled();
  });
  it("retries failed answers without replaying partial assistant text", async () => {
    let calls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, options?: RequestInit) => {
        requests.push({ path, body: options?.body as string });
        if (path.endsWith("profiles")) return Response.json({ profiles: [] });
        if (path.endsWith("config")) return Response.json(config);
        calls++;
        return calls === 1 ? new Response('event: delta\ndata: {"text":"partial"}\n\n') : answer();
      }),
    );
    render(<AIAssistApp />);
    await ready();
    fireEvent.change(screen.getByLabelText("Message AI"), { target: { value: "Help" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    fireEvent.click(await screen.findByRole("button", { name: "Retry answer" }));
    await screen.findByText("Review this command");
    const chats = requests.filter((r) => r.path.endsWith("chat"));
    expect(JSON.parse(chats[1].body!).messages).toEqual([{ role: "user", content: "Help" }]);
  });
  it("can reload after a configuration loading error", async () => {
    let calls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        ++calls === 1
          ? Response.json({ error: "temporarily unavailable" }, { status: 503 })
          : Response.json(config),
      ),
    );
    render(<AIAssistApp />);
    await screen.findByText("temporarily unavailable");
    fireEvent.click(screen.getByRole("button", { name: "Retry loading connection" }));
    await ready();
  });
  it("sends the selected profile and its revision without changing saved defaults", async () => {
    const profile = {
      ...config,
      id: "b".repeat(32),
      name: "Alternate",
      model: "alternate-model",
      revision: "r-alt",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, options?: RequestInit) => {
        requests.push({ path, body: options?.body as string, method: options?.method });
        if (path.endsWith("profiles")) return Response.json({ profiles: [profile] });
        if (path.includes("config?")) return Response.json(profile);
        if (path.endsWith("config")) return Response.json(config);
        return answer();
      }),
    );
    render(<AIAssistApp />);
    await ready();
    await screen.findByRole("option", { name: "Alternate · alternate-model" });
    fireEvent.change(screen.getByLabelText("Chat model"), { target: { value: profile.id } });
    await ready();
    await send();
    expect(JSON.parse(requests.find((r) => r.path.endsWith("chat"))!.body!)).toMatchObject({
      profileId: profile.id,
      configRevision: "r-alt",
    });
    expect(requests.some((r) => r.method === "PUT")).toBe(false);
    expect(screen.getByLabelText("Chat model")).toBeDisabled();
  });
});
