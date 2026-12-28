// @vitest-environment jsdom
/**
 * Restoring out of the repository of another BombVault instance.
 *
 * The window connects with the other instance's key, lists what the
 * repository holds and restores one entry at a time, with the options its
 * kind needs: a network for a container whose own this server lacks, a
 * dataset or single files of a ZFS tree.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";

import type { ForeignInventory, Snapshot, ZFSReplicaPool } from "../../lib/api";
import { I18nProvider, countText, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import { openSelect, pickOption, settle } from "../selectField.testsupport";
import { splitLead } from "../../lib/splitLead";

class NoopEventSource {
  onmessage: ((e: MessageEvent) => void) | null = null;
  close() {}
  addEventListener() {}
  removeEventListener() {}
}
(globalThis as unknown as { EventSource: unknown }).EventSource = NoopEventSource;

window.matchMedia = ((query: string) => ({
  matches: true,
  media: query,
  onchange: null,
  addListener: () => {},
  removeListener: () => {},
  addEventListener: () => {},
  removeEventListener: () => {},
  dispatchEvent: () => false,
})) as unknown as typeof window.matchMedia;

const EMPTY: ForeignInventory = { containers: [], vms: [], fileSets: [], zfs: [], dbDumps: [] };
let inventory: ForeignInventory = EMPTY;
let missingNetwork = "";
let missingPool = "";
let pools: ZFSReplicaPool[] = [];
let localContainers: string[] = [];
const session = { phone: false };

const foreignOpen = vi.fn((location: string, key: string, creds?: unknown) => {
  void location;
  void key;
  void creds;
  return Promise.resolve({ ok: true, session: "s1", inventory });
});
const foreignClose = vi.fn((session: string) => {
  void session;
  return Promise.resolve({ ok: true });
});
const foreignRestore = vi.fn((req: unknown) => {
  void req;
  return Promise.resolve({ ok: true, started: true });
});
const checkRestore = vi.fn((req: unknown) => {
  void req;
  return Promise.resolve({ ok: true, ready: true, checks: [{ id: "repository", status: "ok" }], plan: null });
});
const listForeignFiles = vi.fn((...args: unknown[]) => {
  void args;
  return Promise.resolve({ ok: true, files: [{ path: "/mnt/cache/appdata/plex/Library", type: "dir", size: 0 }] });
});

// The kit way opens the same session, and a sealed kit is turned away until
// its identity comes along.
const foreignOpenWithKit = vi.fn((location: string, kit: string, creds?: unknown, identity?: string) => {
  void location;
  void creds;
  if (kit === SEALED && !identity) return Promise.resolve({ ok: false, code: "kit-sealed", error: "sealed" });
  return Promise.resolve({ ok: true, session: "sess-kit", inventory });
});
const SEALED = "-----BEGIN AGE ENCRYPTED FILE-----";

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    listContainers: () => Promise.resolve({ ok: true, containers: localContainers.map((name) => ({ name })) }),
    listVMs: () => Promise.resolve({ ok: true, vms: [] }),
    listRuns: () => Promise.resolve({ ok: true, runs: [] }),
    foreignOpen: (location: string, key: string, creds?: unknown) => foreignOpen(location, key, creds),
    foreignOpenWithKit: (...a: unknown[]) => foreignOpenWithKit(...(a as [string, string, unknown, string?])),
    foreignClose: (session: string) => foreignClose(session),
    foreignContainerWarnings: () =>
      Promise.resolve({ ok: true, warnings: [], missingNetwork, networks: missingNetwork ? ["bridge", "proxy"] : [] }),
    foreignVMPools: () => Promise.resolve({ ok: true, missingPool, pools: missingPool ? pools : [] }),
    foreignRestore: (req: unknown) => foreignRestore(req),
    listForeignFiles: (...a: unknown[]) => listForeignFiles(...a),
    checkRestore: (req: unknown) => checkRestore(req),
    openedAsPairedPhone: () => session.phone,
  };
});

// The real field opens a folder picker of its own. Here it is its input.
vi.mock("../FolderBrowser", () => ({
  FolderBrowser: ({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) => (
    <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />
  ),
}));

const { OldFolderWindow } = await import("./OldFolderWindow");

function snap(id: string, dataset: string, stamp: string, time: string): Snapshot {
  return { id, time, paths: [`/mnt/${dataset}/.zfs/snapshot/${stamp}`], tags: ["bombvault", "zfs:" + dataset], hostname: "other" };
}

const onClose = vi.fn();

async function open() {
  let view!: ReturnType<typeof render>;
  await act(async () => {
    view = render(
      <I18nProvider>
        <ToastProvider>
          <OldFolderWindow hostMountRoot="/host/user" restoreFolders={{ restoreFolder: "user/restore" }} onClose={onClose} />
        </ToastProvider>
      </I18nProvider>
    );
  });
  return view;
}

async function press(el: HTMLElement) {
  await act(async () => {
    fireEvent.click(el);
  });
}

const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;

const PASSWORD = "correct horse";

function typePassword(password = PASSWORD) {
  fireEvent.change(screen.getByLabelText(en["recovery.foreignKey"]), { target: { value: password } });
}

async function chooseKit(text: string) {
  await press(button(en["emergency.way.kit"]));
  await act(async () => {
    fireEvent.change(screen.getByTestId("kit-file"), { target: { files: [new File([text], "bombvault-recovery-kit.md")] } });
  });
  await screen.findByText("bombvault-recovery-kit.md");
}

async function connect() {
  const view = await open();
  fireEvent.change(screen.getByLabelText(en["oldFolder.folder"]), { target: { value: "backups/other" } });
  typePassword();
  await press(button(en["recovery.foreignConnect"]));
  return view;
}

/** Opens the options of the only entry in the repository. */
async function options(): Promise<HTMLElement> {
  await press(button(en["oldFolder.options"]));
  return screen.getByTestId("foreign-item");
}

async function choose(row: HTMLElement, label: string, option: string) {
  await pickOption(within(row).getByRole("combobox", { name: label }), option);
}

const lastRestore = () => foreignRestore.mock.calls.at(-1)![0] as Record<string, unknown>;

beforeEach(() => {
  inventory = EMPTY;
  missingNetwork = "";
  missingPool = "";
  pools = [];
  localContainers = [];
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  session.phone = false;
});

describe("connecting", () => {
  it("stays locked until the place and the password are given", async () => {
    await open();
    expect(button(en["recovery.foreignConnect"]).disabled).toBe(true);
    fireEvent.change(screen.getByLabelText(en["oldFolder.folder"]), { target: { value: "backups/other" } });
    expect(button(en["recovery.foreignConnect"]).disabled).toBe(true);
    typePassword();
    expect(button(en["recovery.foreignConnect"]).disabled).toBe(false);
  });

  it("takes the 64 characters of an old key in the password field", async () => {
    await open();
    fireEvent.change(screen.getByLabelText(en["oldFolder.folder"]), { target: { value: "backups/other" } });
    typePassword("a".repeat(64));
    await press(button(en["recovery.foreignConnect"]));
    expect(foreignOpen).toHaveBeenCalledWith("backups/other", "a".repeat(64), undefined);
  });

  it("opens the folder with the old instance's recovery kit in place of the password", async () => {
    await open();
    fireEvent.change(screen.getByLabelText(en["oldFolder.folder"]), { target: { value: "backups/other" } });
    await chooseKit("# BombVault encryption-key recovery kit");
    expect(screen.queryByLabelText(en["recovery.foreignKey"])).toBeNull();
    await press(button(en["recovery.foreignConnect"]));
    expect(foreignOpenWithKit).toHaveBeenCalledWith("backups/other", "# BombVault encryption-key recovery kit", undefined, "");
    expect(foreignOpen).not.toHaveBeenCalled();
    expect(await screen.findByText(en["recovery.foreignConnected"])).toBeTruthy();
  });

  it("asks for the age identity of a sealed kit and sends it once", async () => {
    await open();
    fireEvent.change(screen.getByLabelText(en["oldFolder.folder"]), { target: { value: "backups/other" } });
    await chooseKit(SEALED);
    expect(document.querySelector('input[type="password"]')).toBeNull();
    await press(button(en["recovery.foreignConnect"]));
    expect(await screen.findByText(en["emergency.code.kit-sealed"])).toBeTruthy();
    const identity = document.querySelector<HTMLInputElement>('input[type="password"]')!;
    fireEvent.change(identity, { target: { value: "AGE-SECRET-KEY-1ABC" } });
    await press(button(en["recovery.foreignConnect"]));
    expect(foreignOpenWithKit).toHaveBeenLastCalledWith("backups/other", SEALED, undefined, "AGE-SECRET-KEY-1ABC");
    expect(await screen.findByText(en["recovery.foreignConnected"])).toBeTruthy();
    expect(document.body.innerHTML).not.toContain("AGE-SECRET-KEY-1ABC");
  });

  it("says in a sentence why a kit was turned away", async () => {
    foreignOpenWithKit.mockResolvedValueOnce({ ok: false, code: "kit-no-key", error: "this recovery kit names no key" } as never);
    await open();
    fireEvent.change(screen.getByLabelText(en["oldFolder.folder"]), { target: { value: "backups/other" } });
    await chooseKit("an old kit");
    await press(button(en["recovery.foreignConnect"]));
    expect(await screen.findByText(en["emergency.code.kit-no-key"])).toBeTruthy();
  });

  it("sends no credentials for a mounted folder", async () => {
    await connect();
    expect(foreignOpen).toHaveBeenCalledWith("backups/other", PASSWORD, undefined);
    expect(screen.getByText(en["recovery.foreignConnected"])).toBeTruthy();
  });

  it("sends the other server's credentials for a remote address", async () => {
    await open();
    await press(screen.getByRole("tab", { name: en["oldFolder.remote"] }));
    fireEvent.change(screen.getByRole("textbox", { name: en["oldFolder.remote"] }), { target: { value: "s3:https://s3.example/bucket" } });
    typePassword();
    expect(button(en["recovery.foreignConnect"]).disabled).toBe(true);
    fireEvent.change(screen.getByLabelText(en["recovery.foreignS3KeyId"]), { target: { value: "AKIA" } });
    await press(button(en["recovery.foreignConnect"]));
    expect(foreignOpen.mock.calls[0][2]).toMatchObject({ s3KeyId: "AKIA", s3Secret: "" });
  });

  it("asks for no credentials where the address takes none", async () => {
    await open();
    await press(screen.getByRole("tab", { name: en["oldFolder.remote"] }));
    fireEvent.change(screen.getByRole("textbox", { name: en["oldFolder.remote"] }), { target: { value: "sftp:box:/bv" } });
    typePassword();
    expect(screen.queryByLabelText(en["recovery.foreignS3KeyId"])).toBeNull();
    expect(screen.queryByLabelText(en["recovery.foreignRestUser"])).toBeNull();
    await press(button(en["recovery.foreignConnect"]));
    expect(foreignOpen).toHaveBeenCalledWith("sftp:box:/bv", PASSWORD, undefined);
  });

  it("shows what the server said when it refuses", async () => {
    foreignOpen.mockResolvedValueOnce({ ok: false, error: "wrong key" } as never);
    await connect();
    expect(screen.getByText("wrong key")).toBeTruthy();
    expect(screen.queryByText(en["recovery.foreignConnected"])).toBeNull();
  });

  it("says in its own words that the password does not fit", async () => {
    foreignOpen.mockResolvedValueOnce({ ok: false, code: "wrong-key", error: "Fatal: wrong password or no key found" } as never);
    await connect();
    expect(screen.getByText(en["oldFolder.wrongKey"])).toBeTruthy();
  });

  it("closes the session when it disconnects and when the window goes", async () => {
    const view = await connect();
    await press(button(en["recovery.foreignClose"]));
    expect(foreignClose).toHaveBeenCalledWith("s1");
    expect(button(en["recovery.foreignConnect"])).toBeTruthy();

    await press(button(en["recovery.foreignConnect"]));
    view.unmount();
    expect(foreignClose).toHaveBeenCalledTimes(2);
  });
});

describe("a repository that holds only database dumps", () => {
  it("is not called empty", async () => {
    inventory = { ...EMPTY, dbDumps: [{ name: "immich_postgres", snapshots: [] }] };
    await connect();
    expect(screen.queryByText(en["recovery.foreignEmpty"])).toBeNull();
    expect(screen.getByText(countText(en["recovery.foreignDbDumps"], "en", 1))).toBeTruthy();
  });
});

describe("a container", () => {
  beforeEach(() => {
    inventory = { ...EMPTY, containers: [{ name: "web", snapshots: [] }] };
  });

  it("restores from its row with what the server defaults to", async () => {
    await connect();
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ session: "s1", domain: "containers", item: "web", snapshot: "latest", confirm: true });
    expect(lastRestore().target).toBeUndefined();
  });

  it("asks before it overwrites one this server has", async () => {
    localContainers = ["web"];
    await connect();
    await press(button(en["recovery.foreignRestore"]));
    expect(foreignRestore).not.toHaveBeenCalled();
    const ask = screen.getAllByRole("dialog").at(-1)!;
    expect(within(ask).getByRole("heading", { name: splitLead(en["recovery.foreignExistsConfirm"].replace("{name}", "web")).question })).toBeTruthy();
    await press(within(ask).getByRole("button", { name: en["common.confirm"] }));
    expect(foreignRestore).not.toHaveBeenCalled();
    await press(within(ask).getByRole("button", { name: en["confirmButton.overwrite"] }));
    expect(foreignRestore).toHaveBeenCalledTimes(1);
  });

  it("goes onto bridge when this server lacks its network", async () => {
    missingNetwork = "br0.20";
    await connect();
    const row = await options();
    expect(within(row).getByText("br0.20")).toBeTruthy();
    await press(button(en["recovery.foreignRestore"]));
    expect(checkRestore.mock.calls[0][0]).toMatchObject({ kind: "foreign", name: "web", network: "bridge" });
    expect(lastRestore()).toMatchObject({ network: "bridge" });
  });

  it("goes onto the network that is picked in its place", async () => {
    missingNetwork = "br0.20";
    await connect();
    const row = await options();
    await choose(row, en["recovery.foreignNetwork"], "proxy");
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ network: "proxy" });
  });

  it("is asked nothing about a network this server has", async () => {
    await connect();
    const row = await options();
    expect(within(row).queryByRole("combobox", { name: en["recovery.foreignNetwork"] })).toBeNull();
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore().network).toBeUndefined();
  });

  it("keeps its options when the list comes back", async () => {
    await connect();
    const row = await options();
    await press(within(row).getByRole("switch", { name: en["recovery.foreignOverwrite"] }));
    await press(button(en["common.back"]));
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ overwrite: true });
  });
});

describe("a VM whose disks sit in a ZFS pool", () => {
  const TB = 1024 ** 4;
  const pool = (name: string): ZFSReplicaPool => ({ name, sizeBytes: 4 * TB, freeBytes: 2 * TB });
  const poolField = () => screen.queryByRole("combobox", { name: en["zfs.receive.pool"] });

  beforeEach(() => {
    inventory = { ...EMPTY, vms: [{ name: "win11", snapshots: [] }] };
  });

  it("asks nothing about a pool this server has", async () => {
    await connect();
    expect(poolField()).toBeNull();
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ domain: "vms", item: "win11" });
    expect(lastRestore().zvolPool).toBeUndefined();
  });

  it("goes into the only pool of this server by itself", async () => {
    missingPool = "tank";
    pools = [pool("flash")];
    await connect();
    expect(screen.getByText("tank")).toBeTruthy();
    expect(poolField()!.textContent).toContain("flash");
    await press(button(en["recovery.foreignRestore"]));
    expect(checkRestore.mock.calls[0][0]).toMatchObject({ kind: "foreign", name: "win11", zvolPool: "flash" });
    expect(lastRestore()).toMatchObject({ zvolPool: "flash" });
  });

  it("waits for a choice between several pools", async () => {
    missingPool = "tank";
    pools = [pool("flash"), pool("bulk")];
    await connect();
    expect(button(en["recovery.foreignRestore"]).disabled).toBe(true);
    await pickOption(poolField()!, /bulk/);
    expect(button(en["recovery.foreignRestore"]).disabled).toBe(false);
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ zvolPool: "bulk" });
  });

  it("says so when this server has no pool at all", async () => {
    missingPool = "tank";
    await connect();
    expect(poolField()).toBeNull();
    expect(document.body.textContent).toContain(en["restoreCheck.reason.poolMissing"].replace("{name}", "tank"));
    expect(button(en["recovery.foreignRestore"]).disabled).toBe(true);
  });

  it("asks before it overwrites a disk that is already there", async () => {
    missingPool = "tank";
    pools = [pool("flash")];
    const disk = { dataset: "flash/vms/win11", size: 1, change: "changed", free: 5, safety: "flash/vms/win11@before" };
    checkRestore.mockResolvedValueOnce({
      ok: true,
      ready: true,
      checks: [],
      plan: {
        inPlace: false,
        added: 0,
        changed: 0,
        unchanged: 0,
        extra: 0,
        files: [],
        listCapped: false,
        partial: false,
        missing: false,
        definition: [],
        shared: [],
        zvols: [disk],
      },
    } as never);
    await connect();
    await press(button(en["recovery.foreignRestore"]));
    expect(foreignRestore).not.toHaveBeenCalled();
    const ask = screen.getAllByRole("dialog").at(-1)!;
    const question = splitLead(en["recovery.foreignExistsConfirm"].replace("{name}", "flash/vms/win11")).question;
    expect(within(ask).getByRole("heading", { name: question })).toBeTruthy();
    await press(within(ask).getByRole("button", { name: en["common.confirm"] }));
    await press(within(ask).getByRole("button", { name: en["confirmButton.overwrite"] }));
    expect(foreignRestore).toHaveBeenCalledTimes(1);
  });
});

describe("an entry the repository has no definition of", () => {
  it("says where the definition is and restores its files into a folder", async () => {
    inventory = { ...EMPTY, containers: [{ name: "web", snapshots: [], noDefinition: true }] };
    await connect();
    expect(document.body.textContent).toContain(en["recovery.foreignNoDefinition"].replaceAll("{name}", "web"));
    expect(button(en["recovery.foreignRestore"]).disabled).toBe(true);
    const row = await options();
    expect(within(row).queryByRole("switch", { name: en["recovery.foreignOverwrite"] })).toBeNull();
    fireEvent.change(within(row).getByLabelText(en["recovery.foreignTargetFolder"]), { target: { value: "restore/web" } });
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ domain: "containers", item: "web", target: "restore/web", toFolder: true });
  });

  it("asks for a folder for a VM too, with none filled in", async () => {
    inventory = { ...EMPTY, vms: [{ name: "win11", snapshots: [], noDefinition: true }] };
    await connect();
    expect(document.body.textContent).toContain(en["recovery.foreignNoDefinition"].replaceAll("{name}", "win11"));
    const row = await options();
    expect((within(row).getByLabelText(en["recovery.foreignTargetFolder"]) as HTMLInputElement).value).toBe("");
  });
});

describe("a dataset tree", () => {
  beforeEach(() => {
    inventory = {
      ...EMPTY,
      zfs: [
        {
          name: "cache/appdata",
          snapshots: [
            snap("a1a1a1a1a1", "cache/appdata", "bombvault-20260901T030000Z", "2026-09-01T03:00:00Z"),
            snap("b1b1b1b1b1", "cache/appdata/plex", "bombvault-20260901T030000Z", "2026-09-01T03:00:05Z"),
            snap("a2a2a2a2a2", "cache/appdata", "bombvault-20260902T030000Z", "2026-09-02T03:00:00Z"),
            snap("b2b2b2b2b2", "cache/appdata/plex", "bombvault-20260902T030000Z", "2026-09-02T03:00:05Z"),
          ],
        },
      ],
    };
  });

  const folder = (row: HTMLElement) => within(row).getByLabelText(en["recovery.foreignTargetFolder"]);

  it("needs a folder and restores every dataset into it", async () => {
    await connect();
    expect(button(en["recovery.foreignRestore"]).disabled).toBe(true);
    const row = await options();
    fireEvent.change(folder(row), { target: { value: "restore/other" } });
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ domain: "zfs", item: "cache/appdata", snapshot: "latest", target: "restore/other", wholeTree: true });
  });

  it("offers each run of the whole tree once", async () => {
    await connect();
    await openSelect(screen.getByRole("combobox", { name: en["recovery.foreignLatest"] }));
    // The newest one and one per run, not one per snapshot of a dataset.
    expect(screen.getAllByRole("option")).toHaveLength(3);
  });

  it("restores one dataset from its own snapshots", async () => {
    await connect();
    const row = await options();
    await choose(row, en["zfs.restore.dataset"], "cache/appdata/plex");
    await openSelect(within(row).getByRole("combobox", { name: en["recovery.foreignLatest"] }));
    const offered = screen.getAllByRole("option").map((o) => o.textContent ?? "");
    expect(offered).toHaveLength(3);
    expect(offered.slice(1).every((label) => label.includes("b2b2b2b2") || label.includes("b1b1b1b1"))).toBe(true);
    await settle(() => fireEvent.click(screen.getByRole("option", { name: new RegExp("b1b1b1b1") })));

    fireEvent.change(folder(row), { target: { value: "restore/plex" } });
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ item: "cache/appdata/plex", snapshot: "b1b1b1b1b1", target: "restore/plex", wholeTree: false });
  });

  it("restores picked files of one dataset", async () => {
    await connect();
    const row = await options();
    await choose(row, en["zfs.restore.dataset"], "cache/appdata/plex");
    await press(within(row).getByRole("switch", { name: en["zfs.restore.selectFiles"] }));
    expect(listForeignFiles).toHaveBeenCalledWith("s1", "cache/appdata/plex", "latest", "zfs");

    fireEvent.click(within(row).getByRole("checkbox", { name: "/mnt" }));
    fireEvent.change(folder(row), { target: { value: "restore/plex" } });
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ item: "cache/appdata/plex", paths: ["/mnt"], wholeTree: false });
  });
});

describe("on a paired phone", () => {
  beforeEach(() => {
    session.phone = true;
  });

  it("looks for the old folder inside the restore folder and says why", async () => {
    await open();
    expect((screen.getByLabelText(en["oldFolder.folder"]) as HTMLInputElement).value).toBe("user/restore");
    expect(document.body.textContent).toContain(en["oldFolder.phoneFolderHint"]);
  });

  it("restores a container's files into a new folder inside the restore folder instead of recreating it", async () => {
    inventory = { ...EMPTY, containers: [{ name: "web", snapshots: [] }] };
    await connect();
    const row = await options();
    expect(within(row).queryByRole("switch", { name: en["recovery.foreignOverwrite"] })).toBeNull();
    expect(within(row).queryByLabelText(en["recovery.foreignAppdataDest"])).toBeNull();
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ domain: "containers", item: "web", toFolder: true });
    expect(lastRestore().overwrite).toBeUndefined();
    expect(lastRestore().target).toMatch(/^user\/restore\/web-\d{8}-\d{6}$/);
  });

  it("restores a folder set into a new folder inside the restore folder and offers no other", async () => {
    inventory = { ...EMPTY, fileSets: [{ name: "docs", snapshots: [] }] };
    await connect();
    const row = await options();
    expect(within(row).queryByLabelText(en["recovery.foreignTargetFolder"])).toBeNull();
    await press(button(en["recovery.foreignRestore"]));
    expect(lastRestore()).toMatchObject({ domain: "files", item: "docs" });
    expect(lastRestore().target).toMatch(/^user\/restore\/docs-\d{8}-\d{6}$/);
  });
});
