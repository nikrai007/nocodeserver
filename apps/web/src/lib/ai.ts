import { apiUrl, getInjectedDesktopConfig, localAuthHeaderName } from "@/src/lib/runtime";

export type AIConfig = {
  id?: string;
  name?: string;
  revision: string;
  endpoint: string;
  model: string;
  configured: boolean;
};
export type AIMessage = { role: "user" | "assistant"; content: string };

export async function aiFetch(path: string, init: RequestInit = {}) {
  const headers = new Headers(init.headers);
  headers.set("Content-Type", "application/json");
  const token = getInjectedDesktopConfig()?.localAuthToken?.trim();
  if (token) headers.set(localAuthHeaderName(), token);
  const response = await fetch(apiUrl(`/api/ai/${path}`), {
    ...init,
    headers,
    cache: "no-store",
    credentials: "same-origin",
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
