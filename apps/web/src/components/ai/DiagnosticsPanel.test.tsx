import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { DiagnosticsPanel } from "./DiagnosticsPanel";

const plan = {
  id: "12345678901234567890123456789012",
  digest: "digest",
  status: "pending",
  policy: "linux-diagnostics-v1",
  target: { id: "s1", label: "Staging" },
  commands: ["/usr/bin/uptime"],
  expiresAt: 9999999999,
};
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
describe("approval-bound diagnostics", () => {
  it("requires explicit review, sends only plan ID/digest to approval, and prevents approval after target switch", async () => {
    const requests: { path: string; body?: string }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        requests.push({ path, body: init?.body as string });
        if (path.endsWith("capabilities"))
          return Response.json({ available: true, serverIds: ["s1", "s2"] });
        if (path.includes("?serverId=")) return Response.json({ plans: [] });
        if (path.endsWith("approve")) return Response.json({ status: "running" });
        return Response.json(plan);
      }),
    );
    const { rerender } = render(
      <DiagnosticsPanel serverId="s1" revision="rev1" onClose={() => {}} />,
    );
    fireEvent.change(await screen.findByLabelText("Diagnostic objective"), {
      target: { value: "Check uptime" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Draft diagnostic plan" }));
    const approve = await screen.findByRole("button", { name: "Approve and run once" });
    expect(approve).toBeDisabled();
    expect(screen.getByText("/usr/bin/uptime")).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText(/I reviewed/));
    fireEvent.click(approve);
    await screen.findByRole("button", { name: "Refresh job status" });
    const approval = requests.find((r) => r.path.endsWith("approve"));
    expect(JSON.parse(approval!.body!)).toEqual({ digest: "digest" });
    expect(approval!.body).not.toContain("uptime");
    rerender(<DiagnosticsPanel serverId="s2" revision="rev1" onClose={() => {}} />);
    expect(screen.getByRole("button", { name: "Approve and run once" })).toBeDisabled();
  });
  it("cannot draft plans when the administrator has not enabled diagnostics", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json({ available: false, serverIds: [] })),
    );
    render(<DiagnosticsPanel serverId="s1" revision="r" onClose={() => {}} />);
    await screen.findByText(/not enabled for this operator/);
    expect(screen.queryByRole("button", { name: "Draft diagnostic plan" })).not.toBeInTheDocument();
  });
});
