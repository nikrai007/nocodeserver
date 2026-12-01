import { afterEach, it, expect, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppStudio } from "./AppStudio";
import { WidgetView } from "./WidgetView";
import { exampleWidget } from "@/src/lib/widget-spec";
vi.mock("@/src/components/window/window-context", () => ({
  useWindowManager: () => ({ openWindow: vi.fn() }),
}));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
it("requires preview before installation and saves only declarative content", async () => {
  const fetcher = vi.fn(async (_path: string, init?: RequestInit) =>
    Response.json(
      init?.method === "POST"
        ? { id: "id1", revision: "rev1", spec: exampleWidget }
        : { widgets: [] },
    ),
  );
  vi.stubGlobal("fetch", fetcher);
  render(<AppStudio />);
  expect(screen.getByRole("button", { name: "Install widget" })).toBeDisabled();
  fireEvent.click(screen.getByRole("button", { name: "Preview widget" }));
  expect(screen.getByRole("button", { name: "Install widget" })).not.toBeDisabled();
  fireEvent.click(screen.getByRole("button", { name: "Install widget" }));
  await screen.findByText("Widget installed. Open it below or from Apps.");
  const body = JSON.parse(
    fetcher.mock.calls.find(([, init]) => init?.method === "POST")![1]!.body as string,
  );
  expect(body.spec).toEqual(exampleWidget);
  expect(screen.getByRole("button", { name: "Open installed widget" })).toBeInTheDocument();
});
it("AI draft does not install without an explicit click", async () => {
  const fetcher = vi.fn(async (path: string) =>
    Response.json(
      path.endsWith("config")
        ? { configured: true, revision: "r1" }
        : path.endsWith("draft")
          ? { spec: exampleWidget }
          : { widgets: [] },
    ),
  );
  vi.stubGlobal("fetch", fetcher);
  render(<AppStudio />);
  fireEvent.change(screen.getByLabelText("Widget request"), {
    target: { value: "A deployment checklist" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Draft with AI" }));
  await screen.findByText("AI draft ready. Review it, then install explicitly.");
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(3));
  expect(fetcher.mock.calls.filter(([path]) => path.endsWith("widgets"))).toHaveLength(1);
});
it("renders untrusted HTML as escaped text without script elements", () => {
  const { container } = render(
    <WidgetView
      spec={{
        ...exampleWidget,
        blocks: [{ type: "text", label: "Untrusted", text: "<script>alert(1)</script>" }],
      }}
    />,
  );
  expect(container.querySelector("script")).toBeNull();
  expect(screen.getByText("<script>alert(1)</script>")).toBeInTheDocument();
});
