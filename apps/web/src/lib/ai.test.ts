import { describe, expect, it } from "vitest";
import { consumeAIStream } from "./ai";

function response(chunks: Uint8Array[]) {
  return new Response(
    new ReadableStream({
      start(controller) {
        chunks.forEach((c) => controller.enqueue(c));
        controller.close();
      },
    }),
  );
}
describe("AI SSE transport", () => {
  it("handles events and UTF-8 split at every byte", async () => {
    const bytes = new TextEncoder().encode(
      'event: delta\ndata: {"text":"नमस्ते 🌍"}\n\nevent: done\ndata: {"ok":true}\n\n',
    );
    let text = "";
    await consumeAIStream(response(Array.from(bytes, (b) => new Uint8Array([b]))), (delta) => {
      text += delta;
    });
    expect(text).toBe("नमस्ते 🌍");
  });
  it("rejects truncated output rather than reporting success", async () => {
    await expect(
      consumeAIStream(
        response([new TextEncoder().encode('event: delta\ndata: {"text":"partial"}\n\n')]),
        () => {},
      ),
    ).rejects.toThrow("complete");
  });
  it("surfaces stream errors", async () => {
    await expect(
      consumeAIStream(
        response([
          new TextEncoder().encode('event: error\ndata: {"error":"Provider unavailable"}\n\n'),
        ]),
        () => {},
      ),
    ).rejects.toThrow("Provider unavailable");
  });
});

import { localAuthHeaderName } from "@/src/lib/runtime/config";
describe("desktop authentication compatibility", () => {
  it("uses a valid HTTP header name accepted by Fetch", () => {
    const headers = new Headers();
    expect(() => headers.set(localAuthHeaderName(), "temporary-token")).not.toThrow();
    expect(headers.get("X-NCS-Local-Token")).toBe("temporary-token");
  });
});
