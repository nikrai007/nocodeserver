import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useEffect } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EditorView } from "@uiw/react-codemirror";
import { EditorApp } from "@/src/components/apps/EditorApp";
import { fromDisk, toDisk } from "@/src/components/apps/editor/TextEditor";
import {
  WindowManagerProvider,
  editorWindowId,
  useWindowManager,
} from "@/src/components/window/window-context";

const { readFileMock, writeFileMock, listFilesMock } = vi.hoisted(() => ({
  readFileMock: vi.fn(),
  writeFileMock: vi.fn(),
  listFilesMock: vi.fn(),
}));

vi.mock("@/src/lib/api/files", async () => {
  const actual = await vi.importActual<typeof import("@/src/lib/api/files")>("@/src/lib/api/files");
  return {
    ...actual,
    readFile: (...args: unknown[]) => readFileMock(...args),
    writeFile: (...args: unknown[]) => writeFileMock(...args),
    listFiles: (...args: unknown[]) => listFilesMock(...args),
  };
});

vi.mock("@/src/lib/session", () => ({
  useSelectedServer: () => ({ id: "srv-1", name: "Prod", username: "deploy" }),
  useSession: () => ({ servers: [{ id: "srv-1", name: "Prod", connected: true }] }),
}));

// jsdom has no layout, so CodeMirror's range measurements need stubs to mount.
function stubLayout() {
  const rect = {
    x: 0,
    y: 0,
    top: 0,
    left: 0,
    right: 0,
    bottom: 0,
    width: 0,
    height: 0,
    toJSON: () => ({}),
  } as DOMRect;
  const rectList = {
    length: 0,
    item: () => null,
    [Symbol.iterator]: function* () {},
  } as unknown as DOMRectList;
  Range.prototype.getClientRects = () => rectList;
  Range.prototype.getBoundingClientRect = () => rect;
  Element.prototype.getClientRects = () => rectList;
}

const payload = { filePath: "/etc/app.conf", fileName: "app.conf" };
const id = editorWindowId(payload.filePath);

// Renders the editor the way WindowManager does, with a stand-in for the window's close button.
function OpenEditor() {
  const { openWindow, closeWindow, windows } = useWindowManager();
  useEffect(() => {
    openWindow("editor", payload);
  }, [openWindow]);
  if (!windows.some((w) => w.id === id)) return null;
  return (
    <>
      <button type="button" onClick={() => closeWindow(id)}>
        Close window
      </button>
      <EditorApp payload={payload} windowId={id} />
      <output data-testid="ai-handoff">
        {JSON.stringify(windows.find((w) => w.app === "ai")?.payload || null)}
      </output>
    </>
  );
}

function renderEditor() {
  return render(
    <WindowManagerProvider>
      <OpenEditor />
    </WindowManagerProvider>,
  );
}

function viewOf(element: HTMLElement) {
  const view = EditorView.findFromDOM(element);
  if (!view) throw new Error("CodeMirror view not found");
  return view;
}

function replaceText(element: HTMLElement, text: string) {
  const view = viewOf(element);
  act(() => {
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } });
  });
}

describe("line endings", () => {
  it("round-trips CRLF files and leaves LF files alone", () => {
    const { text, crlf } = fromDisk("a\r\nb\r\n");
    expect(text).toBe("a\nb\n");
    expect(toDisk(`${text}c\n`, crlf)).toBe("a\r\nb\r\nc\r\n");
    expect(toDisk("a\nb", false)).toBe("a\nb");
  });
});

describe("TextEditor", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubLayout();
    writeFileMock.mockResolvedValue({ status: "ok" });
  });

  it("shares only the selected editor text without saving or reading another file", async () => {
    readFileMock.mockResolvedValue({
      path: "/etc/app.conf",
      content: "selected\nnot-selected-secret",
      writable: true,
    });
    renderEditor();
    const area = await screen.findByLabelText("Contents of app.conf");
    const view = viewOf(area);
    act(() => view.dispatch({ selection: { anchor: 0, head: 8 } }));
    fireEvent.click(screen.getByRole("button", { name: "Ask AI about selection" }));
    const handoff = JSON.parse(screen.getByTestId("ai-handoff").textContent!);
    expect(handoff.aiContext).toMatchObject({
      text: "selected",
      source: "editor-selection",
      serverId: "srv-1",
      path: "/etc/app.conf",
    });
    expect(JSON.stringify(handoff)).not.toContain("not-selected-secret");
    expect(writeFileMock).not.toHaveBeenCalled();
    expect(readFileMock).toHaveBeenCalledTimes(1);
  });

  it("loads the file and saves with Cmd+S, keeping CRLF and clearing the unsaved marker", async () => {
    readFileMock.mockResolvedValue({
      path: "/etc/app.conf",
      content: "port=80\r\n",
      writable: true,
    });
    renderEditor();
    const area = await screen.findByLabelText("Contents of app.conf");
    expect(viewOf(area).state.doc.toString()).toBe("port=80\n");
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();

    replaceText(area, "port=8080\n");
    expect(await screen.findByLabelText("Unsaved changes")).toBeInTheDocument();
    fireEvent.keyDown(area, { key: "s", metaKey: true });

    await waitFor(() =>
      expect(writeFileMock).toHaveBeenCalledWith("srv-1", "/etc/app.conf", "port=8080\r\n"),
    );
    expect(await screen.findByText("Saved")).toBeInTheDocument();
    expect(screen.queryByLabelText("Unsaved changes")).not.toBeInTheDocument();
  });

  it("shows a clear error when saving fails", async () => {
    const { ApiError } = await import("@/src/lib/api/client");
    readFileMock.mockResolvedValue({ path: "/etc/app.conf", content: "a", writable: true });
    writeFileMock.mockRejectedValue(new ApiError("permission denied", 403));
    renderEditor();
    const area = await screen.findByLabelText("Contents of app.conf");
    replaceText(area, "b");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Not saved: permission denied")).toBeInTheDocument();
    expect(screen.getByLabelText("Unsaved changes")).toBeInTheDocument();
  });

  it("opens files the SSH user can't write as read-only", async () => {
    readFileMock.mockResolvedValue({ path: "/etc/app.conf", content: "a", writable: false });
    renderEditor();
    const area = await screen.findByLabelText("Contents of app.conf");
    await waitFor(() => expect(area).toHaveAttribute("contenteditable", "false"));
    expect(screen.getByRole("alert")).toHaveTextContent(
      /Read-only: “deploy” can’t write this file/,
    );
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("refuses truncated files instead of saving a partial copy", async () => {
    readFileMock.mockResolvedValue({
      path: "/etc/app.conf",
      content: "x",
      truncated: true,
      writable: true,
    });
    renderEditor();
    expect(await screen.findByText("This file is too large to edit here")).toBeInTheDocument();
    expect(screen.queryByLabelText("Contents of app.conf")).not.toBeInTheDocument();
  });

  it("refuses binary files", async () => {
    readFileMock.mockResolvedValue({
      path: "/etc/app.conf",
      content: "a\u0000b",
      writable: true,
    });
    renderEditor();
    expect(await screen.findByText("This file can't be edited as text")).toBeInTheDocument();
    expect(screen.queryByLabelText("Contents of app.conf")).not.toBeInTheDocument();
  });

  it("asks before closing with unsaved changes", async () => {
    readFileMock.mockResolvedValue({ path: "/etc/app.conf", content: "a", writable: true });
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    renderEditor();
    const area = await screen.findByLabelText("Contents of app.conf");
    replaceText(area, "changed");

    await userEvent.click(screen.getByRole("button", { name: "Close window" }));
    expect(confirm).toHaveBeenCalledWith("Discard unsaved changes to “app.conf”?");
    expect(screen.getByLabelText("Contents of app.conf")).toBeInTheDocument();

    confirm.mockReturnValue(true);
    await userEvent.click(screen.getByRole("button", { name: "Close window" }));
    await waitFor(() =>
      expect(screen.queryByLabelText("Contents of app.conf")).not.toBeInTheDocument(),
    );
    confirm.mockRestore();
  });
});

describe("TextEditor without a file", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubLayout();
    writeFileMock.mockResolvedValue({ status: "ok" });
    listFilesMock.mockImplementation((_serverId: string, target: string) =>
      Promise.resolve(
        target === "/home/deploy/projects"
          ? { path: "/home/deploy/projects", entries: [] }
          : {
              path: "/home/deploy",
              entries: [
                {
                  name: "projects",
                  path: "/home/deploy/projects",
                  type: "dir" as const,
                  size: 0,
                  mode: "755",
                  modified: "",
                },
                {
                  name: "notes.txt",
                  path: "/home/deploy/notes.txt",
                  type: "file" as const,
                  size: 1,
                  mode: "644",
                  modified: "",
                },
              ],
            },
      ),
    );
  });

  function renderBlank() {
    return render(
      <WindowManagerProvider>
        <EditorApp windowId="editor" />
      </WindowManagerProvider>,
    );
  }

  it("opens an empty document that shows it isn't saved anywhere yet", async () => {
    renderBlank();
    const area = await screen.findByLabelText("Contents of Untitled");
    expect(viewOf(area).state.doc.toString()).toBe("");
    expect(screen.getByText("Not saved to a server")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
    expect(readFileMock).not.toHaveBeenCalled();
    expect(writeFileMock).not.toHaveBeenCalled();
  });

  it("asks where to save, then writes only after the user confirms a folder and name", async () => {
    renderBlank();
    const area = await screen.findByLabelText("Contents of Untitled");
    replaceText(area, "hello world\n");

    fireEvent.keyDown(area, { key: "s", metaKey: true });
    const sheet = await screen.findByRole("dialog", { name: "Save As" });
    expect(sheet).toBeInTheDocument();
    expect(readFileMock).not.toHaveBeenCalled();
    expect(writeFileMock).not.toHaveBeenCalled();

    // The picker lists folders from the server's home and skips files.
    await userEvent.click(await screen.findByRole("button", { name: "projects" }));
    await waitFor(() =>
      expect(listFilesMock).toHaveBeenCalledWith("srv-1", "/home/deploy/projects"),
    );

    await userEvent.clear(screen.getByLabelText("File name"));
    await userEvent.type(screen.getByLabelText("File name"), "hello.txt");
    expect(await screen.findByText("/home/deploy/projects/hello.txt")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Save file" }));

    await waitFor(() =>
      expect(writeFileMock).toHaveBeenCalledWith(
        "srv-1",
        "/home/deploy/projects/hello.txt",
        "hello world\n",
      ),
    );
    expect(await screen.findByText("Saved to /home/deploy/projects/hello.txt")).toBeInTheDocument();
    expect(screen.queryByRole("dialog", { name: "Save As" })).not.toBeInTheDocument();
    expect(screen.getByText("/home/deploy/projects/hello.txt")).toBeInTheDocument();
    expect(screen.queryByLabelText("Unsaved changes")).not.toBeInTheDocument();
  });

  it("keeps the dialog open and shows the server error when the save is refused", async () => {
    const { ApiError } = await import("@/src/lib/api/client");
    writeFileMock.mockRejectedValue(new ApiError("permission denied", 403));
    renderBlank();
    const area = await screen.findByLabelText("Contents of Untitled");
    replaceText(area, "x");

    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByRole("dialog", { name: "Save As" });
    await userEvent.click(screen.getByRole("button", { name: "Save file" }));

    expect(await screen.findByText("permission denied")).toBeInTheDocument();
    expect(screen.getByRole("dialog", { name: "Save As" })).toBeInTheDocument();
    expect(screen.getByLabelText("Unsaved changes")).toBeInTheDocument();
  });

  it("rejects a file name containing a slash before writing", async () => {
    renderBlank();
    const area = await screen.findByLabelText("Contents of Untitled");
    replaceText(area, "x");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByRole("dialog", { name: "Save As" });
    await userEvent.clear(screen.getByLabelText("File name"));
    await userEvent.type(screen.getByLabelText("File name"), "a/b.txt");

    expect(screen.getByText(/can't contain/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save file" })).toBeDisabled();
    expect(writeFileMock).not.toHaveBeenCalled();
  });

  it("cancel leaves the document unsaved and writes nothing", async () => {
    renderBlank();
    const area = await screen.findByLabelText("Contents of Untitled");
    replaceText(area, "x");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByRole("dialog", { name: "Save As" });
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("dialog", { name: "Save As" })).not.toBeInTheDocument();
    expect(writeFileMock).not.toHaveBeenCalled();
    expect(screen.getByLabelText("Unsaved changes")).toBeInTheDocument();
  });
});
