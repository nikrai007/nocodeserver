import { apiUrl, getInjectedDesktopConfig, localAuthHeaderName } from "@/src/lib/runtime";
import { hostedAuthEnabled, notifySessionExpired, expectedOwnerHeaders } from "@/src/lib/hosted-auth";

export type AIConfig = {
  id?: string;
  name?: string;
  revision: string;
  endpoint: string;
  model: string;
  configured: boolean;
  requestsRemaining?: number;
};
export type AIMessage = { role: "user" | "assistant"; content: string };

// Platform credentials are never loaded through the personal configuration API.
export async function loadAIConfig(profileId: string, signal: AbortSignal): Promise<AIConfig> {
  if (profileId !== "platform") {
    return (await aiFetch(profileId ? `config?profileId=${encodeURIComponent(profileId)}` : "config", { signal })).json();
  }
  if (!hostedAuthEnabled()) throw new Error("Platform AI requires hosted access.");
  const value = await (await aiFetch("platform", { signal })).json();
  if (typeof value.available !== "boolean" || typeof value.revision !== "string" || typeof value.model !== "string" || !Number.isSafeInteger(value.requestsRemaining) || value.requestsRemaining < 0 || (value.available && (!value.revision || !value.model || value.requestsRemaining === 0))) {
    throw new Error("Unable to verify platform AI availability.");
  }
  return { id: "platform", name: "Platform AI", endpoint: "", model: value.model, revision: value.revision, configured: value.available, requestsRemaining: value.requestsRemaining };
}

export async function aiFetch(path: string, init: RequestInit = {}) {
  const headers = expectedOwnerHeaders(`/api/ai/${path}`, init.headers);
  const expectedOwner = headers.get("X-NCS-Expected-User");
  headers.set("Content-Type", "application/json");
  const token = getInjectedDesktopConfig()?.localAuthToken?.trim();
  if (token) headers.set(localAuthHeaderName(), token);
  const response = await fetch(apiUrl(`/api/ai/${path}`), {
    ...init,
    headers,
    cache: "no-store",
    credentials: "same-origin",
    ...(hostedAuthEnabled() ? { redirect: "error" as const } : {}),
    signal: init.signal
      ? AbortSignal.any([
          init.signal,
          AbortSignal.timeout(
            path === "chat" ||
              path === "test" ||
              path === "execution/plans" ||
              path === "widgets/draft"
              ? 100_000
              : 15_000,
          ),
        ])
      : AbortSignal.timeout(
          path === "chat" ||
            path === "test" ||
            path === "execution/plans" ||
            path === "widgets/draft"
            ? 100_000
            : 15_000,
        ),
  });
  if (!response.ok) {
    if (response.status === 401) notifySessionExpired(expectedOwner);
    let message = `AI request failed (${response.status})`;
    try {
      const body = await response.json();
      if (typeof body.error === "string") message = body.error;
    } catch {
      /* keep safe fallback */
    }
    if (/AI is disabled|NOCODE_AI_ENABLED/.test(message))
      message =
        "AI is not enabled for this NCS installation. Ask the NCS administrator to enable secure AI access, then reload settings.";
    else if (response.status === 401)
      message = "Your NCS session needs authentication. Sign in again, then retry.";
    else if (response.status === 403)
      message = "AI access is not permitted for this session. Contact your NCS administrator.";
    throw new Error(message);
  }
  return response;
}

// Stateful decoder handles UTF-8 and SSE boundaries split across arbitrary network chunks.
export async function consumeAIStream(response: Response, onDelta: (text: string) => void) {
  if (!response.body) throw new Error("Streaming is unavailable");
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let pending = "";
  let done = false;
  try {
    while (!done) {
      const chunk = await reader.read();
      pending += chunk.done ? decoder.decode() : decoder.decode(chunk.value, { stream: true });
      if (pending.length > 256_000) throw new Error("AI stream frame too large");
      let boundary: number;
      while ((boundary = pending.indexOf("\n\n")) !== -1) {
        const event = pending.slice(0, boundary);
        pending = pending.slice(boundary + 2);
        const kind = event
          .split("\n")
          .find((line) => line.startsWith("event:"))
          ?.slice(6)
          .trim();
        const raw = event
          .split("\n")
          .filter((line) => line.startsWith("data:"))
          .map((line) => line.slice(5).trimStart())
          .join("\n");
        if (!raw) continue;
        const data = JSON.parse(raw);
        if (kind === "error")
          throw new Error(
            (data.error || "AI response failed") +
              (typeof data.requestId === "string" ? ` (request ${data.requestId})` : ""),
          );
        if (kind === "delta" && typeof data.text === "string") onDelta(data.text);
        if (kind === "done") done = true;
      }
      if (chunk.done) break;
    }
    if (!done) throw new Error("Connection ended before the answer was complete");
  } finally {
    await reader.cancel().catch(() => undefined);
    reader.releaseLock();
  }
}
