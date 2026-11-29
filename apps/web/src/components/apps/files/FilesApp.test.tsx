import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FilesApp } from "@/src/components/apps/files/FilesApp";
import { WindowManagerProvider, useWindowManager } from "@/src/components/window/window-context";
import { ApiError } from "@/src/lib/api/client";
import type { ExtractJob, FileEntry } from "@/src/lib/api/files";

const mockEntries: FileEntry[] = [
  {
    name: "alpha.txt",
    path: "/home/alpha.txt",
    type: "file",
    size: 100,
    mode: "-rw-r--r--",
    modified: "2026-03-30T10:00:00Z",
  },
  {
    name: "beta.txt",
    path: "/home/beta.txt",
    type: "file",
    size: 200,
    mode: "-rw-r--r--",
    modified: "2026-03-30T10:00:00Z",
  },
  {
    name: "gamma_folder",
    path: "/home/gamma_folder",
    type: "dir",
    size: 0,
    mode: "drwxr-xr-x",
    modified: "2026-03-30T10:00:00Z",
  },
];

const {
  listFilesMock,
  deleteFileMock,
  copyItemMock,
  moveItemMock,
  compressItemsMock,
  createDirectoryMock,
  fetchMock,
  sessionState,
  mocks,
} = vi.hoisted(() => ({
  listFilesMock: vi.fn(),
  deleteFileMock: vi.fn(),
  copyItemMock: vi.fn(),
  moveItemMock: vi.fn(),
  compressItemsMock: vi.fn(),
  createDirectoryMock: vi.fn(),
  fetchMock: vi.fn(),
  sessionState: { connected: true as boolean },
  mocks: {
    startExtract: vi.fn(),
    getExtractJob: vi.fn(),
    resolveExtract: vi.fn(),
    cancelExtract: vi.fn(),
  },
}));

vi.mock("@/src/lib/api/files", async () => {
  const actual = await vi.importActual<typeof import("@/src/lib/api/files")>("@/src/lib/api/files");
  return {
    ...actual,
    listFiles: (...args: unknown[]) => listFilesMock(...args),
    deleteFile: (...args: unknown[]) => deleteFileMock(...args),
    copyItem: (...args: unknown[]) => copyItemMock(...args),
    moveItem: (...args: unknown[]) => moveItemMock(...args),
    compressItems: (...args: unknown[]) => compressItemsMock(...args),
    createDirectory: (...args: unknown[]) => createDirectoryMock(...args),
    startExtract: (...args: unknown[]) => mocks.startExtract(...args),
    getExtractJob: (...args: unknown[]) => mocks.getExtractJob(...args),
    resolveExtract: (...args: unknown[]) => mocks.resolveExtract(...args),
    cancelExtract: (...args: unknown[]) => mocks.cancelExtract(...args),
    downloadUrl: vi.fn((_serverId: string, path: string) => `/mock/download?path=${path}`),
  };
});

function renderApp() {
  return render(
    <WindowManagerProvider>
      <FilesApp />
    </WindowManagerProvider>,
  );
}

// Exposes the window manager's state so tests can assert which app opened a file.
function OpenWindowsProbe() {
  const { windows } = useWindowManager();
  return (
    <output data-testid="open-windows">
      {windows.map((item) => `${item.id} ${item.payload?.filePath ?? ""}`).join("|")}
    </output>
  );
}

function select(name: string, modifiers: { ctrlKey?: boolean } = {}) {
  const row = screen.getByText(name).closest("tr")!;
  fireEvent.mouseDown(row, { clientX: 10, clientY: 10, ...modifiers });
  fireEvent.mouseUp(row, { clientX: 10, clientY: 10, ...modifiers });
  return row;
}

vi.mock("@/src/lib/session", () => ({
  useSelectedServer: () => ({
    id: "srv-1",
    name: "Prod",
    username: "deploy",
    connected: sessionState.connected,
  }),
  useSession: () => ({
    servers: [],
    connectServer: vi.fn(),
    disconnectServer: vi.fn(),
    reconnectServer: vi.fn(),
  }),
}));

vi.mock("@/src/lib/api/server-context", () => ({
  useServer: () => ({ server: { username: "deploy" } }),
  useOptionalServer: () => ({ server: { username: "deploy" } }),
}));

// Most tests here drive the list view (rows are <tr>); Finder icon-view tests set their own view.
beforeEach(() => {
  localStorage.setItem("nocodeserver-files-view", "list");
  localStorage.removeItem("nocodeserver-files-favorites");
  localStorage.removeItem("nocodeserver-files-handlers");
});

afterEach(() => {
  localStorage.removeItem("nocodeserver-files-favorites");
  localStorage.removeItem("nocodeserver-files-handlers");
  sessionState.connected = true;
});

describe("FilesApp multi-select", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    listFilesMock.mockResolvedValue({
      path: "/",
      entries: mockEntries,
    });
    deleteFileMock.mockResolvedValue({ status: "ok" });
    copyItemMock.mockResolvedValue({ status: "ok" });
    moveItemMock.mockResolvedValue({ status: "ok" });
    fetchMock.mockImplementation(async () => new Response("data"));
    vi.stubGlobal("fetch", fetchMock);
    URL.createObjectURL = vi.fn(() => "blob:mock");
    URL.revokeObjectURL = vi.fn();
  });

  it("selects multiple items and shows item count in toolbar and status bar", async () => {
    const user = userEvent.setup();

    render(
      <WindowManagerProvider>
        <FilesApp />
      </WindowManagerProvider>,
    );

    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    const rowAlpha = screen.getByText("alpha.txt").closest("tr")!;
    const rowBeta = screen.getByText("beta.txt").closest("tr")!;

    // Select alpha.txt
    fireEvent.mouseDown(rowAlpha, { clientX: 10, clientY: 10 });
    fireEvent.mouseUp(rowAlpha, { clientX: 10, clientY: 10 });
    expect(screen.getByText(/1 of 3 selected/)).toBeInTheDocument();

    // Ctrl+Click beta.txt
    fireEvent.mouseDown(rowBeta, { clientX: 10, clientY: 20, ctrlKey: true });
    fireEvent.mouseUp(rowBeta, { clientX: 10, clientY: 20, ctrlKey: true });
    expect(screen.getByText(/2 of 3 selected/)).toBeInTheDocument();

    // Clear selection
    // Clear selection from the toolbar's more menu
    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(screen.getByRole("menuitem", { name: "Clear Selection" }));

    expect(screen.queryByText(/2 of 3 selected/)).not.toBeInTheDocument();
  });

  it("selects all items via the toolbar more menu", async () => {
    const user = userEvent.setup();

    render(
      <WindowManagerProvider>
        <FilesApp />
      </WindowManagerProvider>,
    );

    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(screen.getByRole("menuitem", { name: "Select All" }));

    expect(screen.getByText(/3 of 3 selected/)).toBeInTheDocument();
    expect(screen.getByText("alpha.txt").closest("tr")).toHaveClass("ncs-selected");
    expect(screen.getByText("beta.txt").closest("tr")).toHaveClass("ncs-selected");
    expect(screen.getByText("gamma_folder").closest("tr")).toHaveClass("ncs-selected");
  });

  it("handles multi-item delete confirmation and execution", async () => {
    const user = userEvent.setup();

    render(
      <WindowManagerProvider>
        <FilesApp />
      </WindowManagerProvider>,
    );

    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    // Select alpha and beta
    const rowAlpha = screen.getByText("alpha.txt").closest("tr")!;
    const rowBeta = screen.getByText("beta.txt").closest("tr")!;

    fireEvent.mouseDown(rowAlpha, { clientX: 10, clientY: 10 });
    fireEvent.mouseUp(rowAlpha, { clientX: 10, clientY: 10 });

    fireEvent.mouseDown(rowBeta, { clientX: 10, clientY: 20, ctrlKey: true });
    fireEvent.mouseUp(rowBeta, { clientX: 10, clientY: 20, ctrlKey: true });

    // Click Delete in toolbar
    const deleteBtn = screen.getByRole("button", { name: "Delete" });
    await user.click(deleteBtn);

    // Verify confirmation prompt
    const dialog = screen.getByRole("alertdialog");
    expect(dialog).toBeInTheDocument();
    expect(dialog).toHaveTextContent(/Delete 2 items\? This action cannot be undone\./i);

    // Confirm Delete
    const confirmDeleteBtn = screen.getAllByRole("button", { name: "Delete" })[1];
    await user.click(confirmDeleteBtn);

    await waitFor(() => {
      expect(deleteFileMock).toHaveBeenCalledWith("srv-1", "/home/alpha.txt");
      expect(deleteFileMock).toHaveBeenCalledWith("srv-1", "/home/beta.txt");
    });
  });

  it("warns before downloading a selection with folders and offers compression", async () => {
    const user = userEvent.setup();
    renderApp();
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    select("alpha.txt");
    select("gamma_folder", { ctrlKey: true });
    await user.click(screen.getByRole("button", { name: "Download" }));

    expect(screen.getByRole("alertdialog")).toHaveTextContent(
      /Folders can’t be downloaded directly/i,
    );
    expect(fetchMock).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Compress…" }));
    expect(screen.getByLabelText("Archive name")).toHaveValue("Archive.zip");
  });

  it("downloads files with progress and retries only the failed ones", async () => {
    const user = userEvent.setup();
    let betaAttempts = 0;
    fetchMock.mockImplementation(async (url: string) => {
      if (url.includes("beta") && betaAttempts++ === 0) {
        return new Response(JSON.stringify({ error: "permission denied" }), { status: 403 });
      }
      return new Response("data");
    });
    renderApp();
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    select("alpha.txt");
    select("beta.txt", { ctrlKey: true });
    await user.click(screen.getByRole("button", { name: "Download" }));

    const panel = await screen.findByRole("status", { name: "Downloads" });
    await waitFor(() => expect(panel).toHaveTextContent("1 of 2 complete, 1 failed"));
    expect(panel).toHaveTextContent("Failed: permission denied");

    await user.click(screen.getByRole("button", { name: "Retry failed" }));
    await waitFor(() => expect(panel).toHaveTextContent("2 of 2 complete"));
    const urls = fetchMock.mock.calls.map(([url]) => String(url));
    expect(urls.filter((u) => u.includes("alpha"))).toHaveLength(1);
    expect(urls.filter((u) => u.includes("beta"))).toHaveLength(2);
  });

  it("copies with the keyboard and asks before replacing on paste", async () => {
    const user = userEvent.setup();
    renderApp();
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    const row = select("alpha.txt");
    fireEvent.keyDown(row, { key: "c", ctrlKey: true });
    fireEvent.keyDown(row, { key: "v", ctrlKey: true });

    expect(screen.getByRole("alertdialog")).toHaveTextContent(
      /An item named “alpha.txt” already exists/,
    );
    await user.click(screen.getByRole("button", { name: "Keep Both" }));
    await waitFor(() =>
      expect(copyItemMock).toHaveBeenCalledWith(
        "srv-1",
        "/home/alpha.txt",
        "/alpha (1).txt",
        false,
      ),
    );

    fireEvent.keyDown(select("alpha.txt"), { key: "v", ctrlKey: true });
    await user.click(screen.getByRole("button", { name: "Replace" }));
    await waitFor(() =>
      expect(copyItemMock).toHaveBeenCalledWith("srv-1", "/home/alpha.txt", "/alpha.txt", true),
    );
  });

  it("moves cut items and empties the clipboard", async () => {
    const user = userEvent.setup();
    renderApp();
    expect(await screen.findByText("beta.txt")).toBeInTheDocument();

    fireEvent.contextMenu(screen.getByText("beta.txt"));
    await user.click(screen.getByRole("menuitem", { name: "Cut" }));
    expect(screen.getByRole("button", { name: "Paste “beta.txt”" })).toBeInTheDocument();

    // The listing already holds a "beta.txt", so pasting here asks first.
    fireEvent.keyDown(select("alpha.txt"), { key: "v", ctrlKey: true });
    await user.click(screen.getByRole("button", { name: "Replace" }));
    await waitFor(() =>
      expect(moveItemMock).toHaveBeenCalledWith("srv-1", "/home/beta.txt", "/beta.txt", true),
    );
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: /^Paste/ })).not.toBeInTheDocument(),
    );
  });

  it("asks before replacing an existing archive", async () => {
    const user = userEvent.setup();
    compressItemsMock
      .mockRejectedValueOnce(new ApiError("already exists", 409))
      .mockResolvedValueOnce({ status: "ok", path: "/gamma_folder.zip" });
    renderApp();
    expect(await screen.findByText("gamma_folder")).toBeInTheDocument();

    fireEvent.contextMenu(screen.getByText("gamma_folder"));
    await user.click(screen.getByRole("menuitem", { name: "Compress" }));
    expect(screen.getByLabelText("Archive name")).toHaveValue("gamma_folder.zip");
    await user.selectOptions(screen.getByLabelText("Format"), "tar.gz");
    expect(screen.getByLabelText("Archive name")).toHaveValue("gamma_folder.tar.gz");
    await user.selectOptions(screen.getByLabelText("Format"), "zip");
    await user.click(screen.getByRole("button", { name: "Compress" }));

    expect(await screen.findByText("“gamma_folder.zip” already exists.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Replace" }));
    await waitFor(() =>
      expect(compressItemsMock).toHaveBeenLastCalledWith(
        "srv-1",
        "/",
        ["gamma_folder"],
        "gamma_folder.zip",
        "zip",
        true,
      ),
    );
    expect(await screen.findByText("Created “gamma_folder.zip”.")).toBeInTheDocument();
  });

  it("switches to tar.gz when zip is missing on the server", async () => {
    const user = userEvent.setup();
    compressItemsMock
      .mockRejectedValueOnce(new ApiError("zip is not installed on the server", 400))
      .mockResolvedValueOnce({ status: "ok", path: "/gamma_folder.tar.gz" });
    renderApp();
    expect(await screen.findByText("gamma_folder")).toBeInTheDocument();

    fireEvent.contextMenu(screen.getByText("gamma_folder"));
    await user.click(screen.getByRole("menuitem", { name: "Compress" }));
    await user.click(screen.getByRole("button", { name: "Compress" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/Switched to TAR.GZ/);
    expect(screen.getByLabelText("Format")).toHaveValue("tar.gz");
    expect(screen.getByLabelText("Archive name")).toHaveValue("gamma_folder.tar.gz");

    await user.click(screen.getByRole("button", { name: "Compress" }));
    await waitFor(() =>
      expect(compressItemsMock).toHaveBeenLastCalledWith(
        "srv-1",
        "/",
        ["gamma_folder"],
        "gamma_folder.tar.gz",
        "tar.gz",
        false,
      ),
    );
  });
});

const archiveEntries: FileEntry[] = [
  {
    name: "notes.txt",
    path: "/notes.txt",
    type: "file",
    size: 10,
    mode: "-rw-r--r--",
    modified: "2026-10-01T10:00:00Z",
  },
  {
    name: "site.zip",
    path: "/site.zip",
    type: "file",
    size: 2048,
    mode: "-rw-r--r--",
    modified: "2026-10-01T10:00:00Z",
  },
];

function job(overrides: Partial<ExtractJob>): ExtractJob {
  return {
    id: "job-1",
    state: "scanning",
    archive: "/site.zip",
    destination: "/",
    done: 0,
    total: 0,
    conflicts: [],
    extracted: [],
    ...overrides,
  };
}

const POLL_WAIT = { timeout: 3000 };

async function renderFiles() {
  render(
    <WindowManagerProvider>
      <FilesApp />
    </WindowManagerProvider>,
  );
  expect(await screen.findByText("site.zip")).toBeInTheDocument();
}

function openMenu(name: string) {
  fireEvent.contextMenu(screen.getByText(name).closest("tr")!, { clientX: 20, clientY: 20 });
}

describe("FilesApp archive extraction", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    listFilesMock.mockResolvedValue({ path: "/", entries: archiveEntries });
  });

  it("offers extraction only for supported archives", async () => {
    await renderFiles();

    openMenu("notes.txt");
    expect(screen.queryByRole("menuitem", { name: "Extract Here" })).not.toBeInTheDocument();

    openMenu("site.zip");
    expect(screen.getByRole("menuitem", { name: "Extract Here" })).toBeInTheDocument();
    expect(screen.getByRole("menuitem", { name: "Extract To…" })).toBeInTheDocument();
  });

  it("extracts here, refreshes the folder, and selects the result", async () => {
    const user = userEvent.setup();
    mocks.startExtract.mockResolvedValue(job({ state: "scanning" }));
    mocks.getExtractJob.mockResolvedValue(
      job({ state: "done", done: 3, total: 3, extracted: ["/site"] }),
    );
    await renderFiles();
    const extracted: FileEntry = { ...archiveEntries[0], name: "site", path: "/site", type: "dir" };
    listFilesMock.mockResolvedValue({ path: "/", entries: [...archiveEntries, extracted] });

    openMenu("site.zip");
    await user.click(screen.getByRole("menuitem", { name: "Extract Here" }));

    expect(mocks.startExtract).toHaveBeenCalledWith("srv-1", "/site.zip", "here", undefined);
    expect(await screen.findByText("Checking “site.zip”…")).toBeInTheDocument();
    expect(
      await screen.findByText("Extracted “site.zip” to /site.", {}, POLL_WAIT),
    ).toBeInTheDocument();
    await waitFor(() => expect(screen.getByText("site").closest("tr")).toHaveClass("ncs-selected"));
  });

  it("extracts to a chosen folder", async () => {
    const user = userEvent.setup();
    mocks.startExtract.mockResolvedValue(job({ state: "scanning", destination: "/srv/out" }));
    mocks.getExtractJob.mockResolvedValue(
      job({ state: "done", destination: "/srv/out", extracted: ["/srv/out/site"] }),
    );
    await renderFiles();

    openMenu("site.zip");
    await user.click(screen.getByRole("menuitem", { name: "Extract To…" }));
    const input = screen.getByDisplayValue("/site");
    await user.clear(input);
    await user.type(input, "/srv/out");
    await user.click(screen.getByRole("button", { name: "Extract" }));

    expect(mocks.startExtract).toHaveBeenCalledWith("srv-1", "/site.zip", "to", "/srv/out");
    expect(
      await screen.findByText("Extracted “site.zip” to /srv/out/site.", {}, POLL_WAIT),
    ).toBeInTheDocument();
  });

  it("asks before overwriting and continues with keep both", async () => {
    const user = userEvent.setup();
    mocks.startExtract.mockResolvedValue(
      job({ state: "awaiting_decision", total: 2, conflicts: ["site"] }),
    );
    mocks.resolveExtract.mockResolvedValue(job({ state: "extracting", total: 2 }));
    mocks.getExtractJob.mockResolvedValue(
      job({ state: "done", done: 2, total: 2, extracted: ["/site (1)"] }),
    );
    await renderFiles();

    openMenu("site.zip");
    await user.click(screen.getByRole("menuitem", { name: "Extract Here" }));

    const prompt = await screen.findByRole("alertdialog");
    expect(prompt).toHaveTextContent("“site” already exists in /.");
    await user.click(screen.getByRole("button", { name: "Keep both" }));

    expect(mocks.resolveExtract).toHaveBeenCalledWith("srv-1", "job-1", "keep-both");
    expect(
      await screen.findByText("Extracted “site.zip” to /site (1).", {}, POLL_WAIT),
    ).toBeInTheDocument();
  });

  it("shows progress and lets the user cancel", async () => {
    const user = userEvent.setup();
    mocks.startExtract.mockResolvedValue(job({ state: "extracting", done: 1, total: 4 }));
    mocks.getExtractJob.mockResolvedValue(job({ state: "extracting", done: 1, total: 4 }));
    mocks.cancelExtract.mockResolvedValue(job({ state: "extracting", done: 1, total: 4 }));
    await renderFiles();

    openMenu("site.zip");
    await user.click(screen.getByRole("menuitem", { name: "Extract Here" }));

    expect(await screen.findByText("Extracting “site.zip”… 1 of 4 (25%)")).toBeInTheDocument();
    expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "25");

    mocks.getExtractJob.mockResolvedValue(job({ state: "cancelled", done: 1, total: 4 }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(mocks.cancelExtract).toHaveBeenCalledWith("srv-1", "job-1");
    expect(
      await screen.findByText(
        "Extraction of “site.zip” was cancelled. Nothing was changed.",
        {},
        POLL_WAIT,
      ),
    ).toBeInTheDocument();
  });

  it("reports extraction failures", async () => {
    const user = userEvent.setup();
    mocks.startExtract.mockResolvedValue(job({ state: "scanning" }));
    mocks.getExtractJob.mockResolvedValue(
      job({ state: "failed", error: "archive is corrupted or is not a valid ZIP archive" }),
    );
    await renderFiles();

    openMenu("site.zip");
    await user.click(screen.getByRole("menuitem", { name: "Extract Here" }));

    expect(
      await screen.findByText(
        "Couldn’t extract “site.zip”: archive is corrupted or is not a valid ZIP archive.",
        {},
        POLL_WAIT,
      ),
    ).toBeInTheDocument();
  });
});

describe("FilesApp Finder layout", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.removeItem("nocodeserver-files-view");
    localStorage.removeItem("nocodeserver-files-favorites");
    listFilesMock.mockResolvedValue({ path: "/", entries: mockEntries });
  });

  it("switches to list view, remembers it, and navigates from the sidebar", async () => {
    const user = userEvent.setup();
    localStorage.removeItem("nocodeserver-files-view");

    render(
      <WindowManagerProvider>
        <FilesApp />
      </WindowManagerProvider>,
    );

    expect(await screen.findByRole("listbox", { name: "Files" })).toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: "List view" }));
    expect(screen.getByText("Date Modified")).toBeInTheDocument();
    expect(localStorage.getItem("nocodeserver-files-view")).toBe("list");

    const places = screen.getByRole("navigation", { name: "Places" });
    expect(places).toHaveTextContent("Prod");
    await user.click(screen.getByRole("button", { name: "Favorite: tmp" }));
    await waitFor(() => expect(listFilesMock).toHaveBeenCalledWith("srv-1", "/tmp"));
    localStorage.removeItem("nocodeserver-files-view");
  });

  it("shows the applications catalog in the main pane and opens an app from there", async () => {
    const user = userEvent.setup();
    render(
      <WindowManagerProvider>
        <FilesApp />
        <OpenWindowsProbe />
      </WindowManagerProvider>,
    );
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Applications" }));

    expect(screen.getByRole("heading", { name: "Applications" })).toBeInTheDocument();
    expect(screen.queryByRole("listbox", { name: "Files" })).not.toBeInTheDocument();
    expect(screen.queryByText("alpha.txt")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Terminal" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Settings" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Editor" }));
    await waitFor(() => expect(screen.getByTestId("open-windows")).toHaveTextContent("editor"));
  });

  it("returns to file browsing when a sidebar favorite is selected", async () => {
    const user = userEvent.setup();
    renderApp();
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Applications" }));
    expect(screen.getByRole("heading", { name: "Applications" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Favorite: tmp" }));
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Applications" })).not.toBeInTheDocument();
  });

  it("opens the context menu at the cursor, outside the window's layout", async () => {
    render(
      <WindowManagerProvider>
        <FilesApp />
      </WindowManagerProvider>,
    );

    const item = await screen.findByRole("option", { name: "beta.txt" });
    fireEvent.contextMenu(item, { clientX: 140, clientY: 120 });

    const menu = screen.getByRole("menu", { name: "File actions" });
    // Rendered on <body> so position: fixed is relative to the viewport, not
    // to the window (whose backdrop-filter would otherwise offset it).
    expect(menu.parentElement).toBe(document.body);
    expect(menu).toHaveStyle({ left: "140px", top: "120px" });
  });

  it("opens the current server's root from Server Files (/)", async () => {
    const user = userEvent.setup();
    listFilesMock.mockResolvedValue({ path: "/", entries: mockEntries });
    renderApp();
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Favorite: Server Files (/)" }));
    await waitFor(() => expect(listFilesMock).toHaveBeenCalledWith("srv-1", "/"));
    expect(screen.getByRole("button", { name: "Favorite: Server Files (/)" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("adds, renames, and removes a folder favorite from the menu", async () => {
    const user = userEvent.setup();
    localStorage.removeItem("nocodeserver-files-favorites");
    renderApp();
    expect(await screen.findByText("gamma_folder")).toBeInTheDocument();

    fireEvent.contextMenu(screen.getByText("alpha.txt"));
    expect(screen.queryByRole("menuitem", { name: "Add to Favorites" })).not.toBeInTheDocument();
    fireEvent.contextMenu(screen.getByText("gamma_folder"));
    await user.click(screen.getByRole("menuitem", { name: "Add to Favorites" }));
    expect(await screen.findByText("Added “gamma_folder” to Favorites.")).toBeInTheDocument();

    const favorite = screen.getByRole("button", { name: "Favorite: gamma_folder" });
    fireEvent.contextMenu(favorite);
    await user.click(screen.getByRole("menuitem", { name: "Rename" }));
    const input = screen.getByLabelText("Rename favorite");
    await user.clear(input);
    await user.type(input, "Projects{Enter}");
    expect(await screen.findByRole("button", { name: "Favorite: Projects" })).toBeInTheDocument();

    fireEvent.contextMenu(screen.getByRole("button", { name: "Favorite: Projects" }));
    await user.click(screen.getByRole("menuitem", { name: "Remove from Favorites" }));
    expect(screen.queryByRole("button", { name: "Favorite: Projects" })).not.toBeInTheDocument();
    localStorage.removeItem("nocodeserver-files-favorites");
  });

  it("opens a file in the Viewer by default and in the Editor once it is the default app", async () => {
    const user = userEvent.setup();
    localStorage.removeItem("nocodeserver-files-handlers");
    render(
      <WindowManagerProvider>
        <FilesApp />
        <OpenWindowsProbe />
      </WindowManagerProvider>,
    );
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    fireEvent.contextMenu(screen.getByText("alpha.txt"));
    await user.click(screen.getByRole("menuitem", { name: "Set as Default: Editor" }));
    expect(await screen.findByText(".txt files now open in the Editor.")).toBeInTheDocument();
    expect(JSON.parse(localStorage.getItem("nocodeserver-files-handlers") || "{}")).toEqual({
      defaultHandlers: { "srv-1": { "ext:txt": "editor" } },
    });

    // Double-click (Open) now routes through the stored handler.
    fireEvent.doubleClick(screen.getByRole("option", { name: "alpha.txt" }));
    await waitFor(() => expect(screen.getByTestId("open-windows")).toHaveTextContent("editor:"));
    expect(screen.getByTestId("open-windows")).toHaveTextContent("/home/alpha.txt");
    localStorage.removeItem("nocodeserver-files-handlers");
  });

  it("opens files in the Viewer when no default app is set", async () => {
    localStorage.removeItem("nocodeserver-files-handlers");
    render(
      <WindowManagerProvider>
        <FilesApp />
        <OpenWindowsProbe />
      </WindowManagerProvider>,
    );
    expect(await screen.findByText("beta.txt")).toBeInTheDocument();

    fireEvent.doubleClick(screen.getByRole("option", { name: "beta.txt" }));
    await waitFor(() => expect(screen.getByTestId("open-windows")).toHaveTextContent("viewer:"));
    expect(screen.getByTestId("open-windows")).not.toHaveTextContent("editor:");
  });

  it("clears a default handler from the menu", async () => {
    const user = userEvent.setup();
    localStorage.setItem(
      "nocodeserver-files-handlers",
      JSON.stringify({ defaultHandlers: { "srv-1": { "ext:txt": "editor" } } }),
    );
    renderApp();
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    fireEvent.contextMenu(screen.getByText("alpha.txt"));
    await user.click(screen.getByRole("menuitem", { name: "Clear Default Handler" }));
    expect(await screen.findByText(".txt files open in the Viewer again.")).toBeInTheDocument();
    expect(JSON.parse(localStorage.getItem("nocodeserver-files-handlers") || "{}")).toEqual({
      defaultHandlers: {},
    });
    localStorage.removeItem("nocodeserver-files-handlers");
  });

  it("shows an unavailable state without requesting a disconnected server", async () => {
    const user = userEvent.setup();
    sessionState.connected = false;
    localStorage.setItem(
      "nocodeserver-files-favorites",
      JSON.stringify({
        "srv-1": {
          favorites: [
            { id: "fav-1", label: "Remote logs", path: "/var/log", groupId: "ungrouped" },
          ],
          groups: [],
          collapsed: {},
        },
      }),
    );
    listFilesMock.mockClear();
    renderApp();
    expect(
      await screen.findByRole("button", { name: "Favorite: Remote logs" }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Favorite: Remote logs" }));
    expect(await screen.findByText(/Prod is disconnected/)).toBeInTheDocument();
    expect(listFilesMock).not.toHaveBeenCalledWith("srv-1", "/var/log");
    sessionState.connected = true;
  });

  it("opens the user's real home directory from the sidebar", async () => {
    const user = userEvent.setup();
    listFilesMock.mockImplementation(async (_serverId: string, path: string) =>
      path === "~" ? { path: "/root", entries: [] } : { path: "/", entries: mockEntries },
    );

    render(
      <WindowManagerProvider>
        <FilesApp />
      </WindowManagerProvider>,
    );
    expect(await screen.findByText("alpha.txt")).toBeInTheDocument();

    // Home asks the server for "~" instead of guessing /home/<user>.
    await user.click(screen.getByRole("button", { name: "Favorite: Home" }));
    await waitFor(() => expect(listFilesMock).toHaveBeenCalledWith("srv-1", "~"));
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Favorite: Home" })).toHaveAttribute(
        "aria-current",
        "page",
      ),
    );
    expect(screen.getByRole("heading", { name: "root" })).toBeInTheDocument();
  });

  it("keeps typing and Enter in the name field when switching dialogs, and Escape cancels (#12)", async () => {
    const user = userEvent.setup();
    localStorage.setItem("nocodeserver-files-view", "list");
    createDirectoryMock.mockResolvedValue({ status: "ok" });
    renderApp();
    await screen.findByText("gamma_folder");

    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(screen.getByRole("menuitem", { name: "New File" }));
    select("gamma_folder");
    await user.click(screen.getByRole("button", { name: "New folder" }));
    await user.keyboard("newdir{Enter}");

    await waitFor(() => expect(createDirectoryMock).toHaveBeenCalledWith("srv-1", "/newdir"));
    expect(listFilesMock).not.toHaveBeenCalledWith("srv-1", "/home/gamma_folder");

    await user.click(screen.getByRole("button", { name: "New folder" }));
    await user.keyboard("{Escape}");
    expect(screen.queryByText("Folder name")).not.toBeInTheDocument();
    localStorage.removeItem("nocodeserver-files-view");
  });
});
