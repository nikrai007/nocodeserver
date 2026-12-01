import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { ServerNotes, type NotesSelection } from "./ServerNotes";
function Harness({ id = "one" }: { id?: string }) {
  const [selection, onSelect] = useState<NotesSelection>({ include: false, revision: "" });
  return (
    <ServerNotes
      key={id}
      serverId={id}
      serverName={id}
      busy={false}
      selection={selection}
      onSelect={onSelect}
    />
  );
}
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
describe("server-scoped saved notes", () => {
  it("loads only the selected server and requires opt-in before sharing", async () => {
    const fetcher = vi.fn(async (url: string) =>
      Response.json({ notes: url.includes("serverId=one") ? "Staging app" : "", revision: "r1" }),
    );
    vi.stubGlobal("fetch", fetcher);
    render(<Harness />);
    await screen.findByDisplayValue("Staging app");
    expect(String(fetcher.mock.calls[0]?.[0])).toContain("serverId=one");
    expect(screen.getByLabelText("Include saved server notes with my messages")).not.toBeChecked();
    fireEvent.click(screen.getByLabelText("Include saved server notes with my messages"));
    expect(screen.getByLabelText("Include saved server notes with my messages")).toBeChecked();
    fireEvent.change(screen.getByLabelText("Saved server notes"), {
      target: { value: "Changed notes" },
    });
    expect(screen.getByLabelText("Include saved server notes with my messages")).not.toBeChecked();
    expect(screen.getByLabelText("Include saved server notes with my messages")).toBeDisabled();
  });
  it("saves with the loaded revision and leaves sharing off", async () => {
    const fetcher = vi.fn(async (_url: string, init?: RequestInit) =>
      Response.json(
        init?.method === "PUT"
          ? { notes: "Updated", revision: "r2" }
          : { notes: "Original", revision: "r1" },
      ),
    );
    vi.stubGlobal("fetch", fetcher);
    render(<Harness />);
    await screen.findByDisplayValue("Original");
    fireEvent.change(screen.getByLabelText("Saved server notes"), { target: { value: "Updated" } });
    fireEvent.click(screen.getByRole("button", { name: "Save server notes" }));
    await screen.findByText(/Notes saved for this server/);
    expect(
      JSON.parse(fetcher.mock.calls.find(([, init]) => init?.method === "PUT")![1]!.body as string),
    ).toEqual({ notes: "Updated", revision: "r1" });
    expect(screen.getByLabelText("Include saved server notes with my messages")).not.toBeChecked();
  });
  it("never presents another server's loaded notes after a target switch", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) =>
        Response.json({
          notes: url.includes("one") ? "First server" : "Second server",
          revision: "r1",
        }),
      ),
    );
    const { rerender } = render(<Harness />);
    await screen.findByDisplayValue("First server");
    rerender(<Harness id="two" />);
    expect(screen.queryByDisplayValue("First server")).not.toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getByLabelText("Saved server notes")).toHaveValue("Second server"),
    );
  });
});
