// @vitest-environment jsdom
/**
 * The emergency window: the backups of the install that is gone are opened
 * with its password, its recovery kit or through the group, then the person
 * picks what comes back.
 *
 * The window goes on by itself up to the list. It stops where something of
 * this server would be replaced, and stores nothing before the person agreed.
 * A takeover can be undone until the first backup.
 *
 * A repository that holds a database only as dumps holds the only copy of
 * it, so those containers are listed apart and never swept into restoring
 * everything, which would bring them back with an empty database.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";

import type {
  CloudCreds,
  Container,
  DBDumpView,
  EmergencyPlace,
  EmergencyRefusal,
  EmergencySession,
  EmergencyState,
  FileSetView,
  OffsiteEntries,
  Run,
  VM,
} from "../../lib/api";
import { I18nProvider, countText, en } from "../../lib/i18n";
import { formatRecent } from "../../lib/reltime";
import type { EmergencyStep, EmergencyWay } from "../../lib/restorePlan";
import { RESTORE_NO_RUNTIME } from "../../lib/runReason";
import { ToastProvider } from "../../lib/toast";
import { SETTINGS, containerView, fileSetView, vmView } from "../../pages/backupEntry.testsupport";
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

let containersOnServer: Container[] = [];
let vmsOnServer: VM[] = [];
let setsOnServer: FileSetView[] = [];
let dumpsOnServer: DBDumpView[] = [];
let runsOnServer: Run[] = [];
// Containers whose restore Docker refuses until it is asked without a runtime.
let needsRuntime: string[] = [];

function finishedRun(kind: string, domain: string, target: string, error = ""): Run {
  return {
    id: `${kind}-${runsOnServer.length + 1}`,
    targetId: "t1",
    kind,
    status: error ? "failed" : "success",
    startedAt: 1_700_000_000,
    finishedAt: 1_700_000_010,
    snapshotId: "s1",
    bytes: 0,
    error,
    acknowledged: false,
    target,
    domain,
  };
}

// Every start runs detached and is watched through the recorded runs, so each
// one hands its finished run to the next poll.
const restore = vi.fn((name: string, _snapshot: string, _confirm: boolean, _source?: string, _stopped?: boolean, bare?: boolean) => {
  const refused = needsRuntime.includes(name) && !bare;
  runsOnServer = [...runsOnServer, finishedRun("restore", "container", name, refused ? RESTORE_NO_RUNTIME : "")];
  return Promise.resolve({ ok: true, started: true });
});
const restoreVM = vi.fn((name: string) => {
  runsOnServer = [...runsOnServer, finishedRun("restore", "vm", name)];
  return Promise.resolve({ ok: true, started: true });
});
const restoreFileSet = vi.fn((id: string) => {
  const set = setsOnServer.find((s) => s.id === id);
  runsOnServer = [...runsOnServer, finishedRun("restore", "files", set?.name ?? id)];
  return Promise.resolve({ ok: true, started: true });
});
const fileSetSnapshots = vi.fn((id: string, source?: string) => {
  void id;
  void source;
  return Promise.resolve({ ok: true, snapshots: [{ id: "f-old", time: "2026-09-01T03:00:00Z" }, { id: "f-new", time: "2026-09-20T03:00:00Z" }] });
});
// What the off-site copies hold, by entry.
const NOTHING_OFFSITE: OffsiteEntries = { containers: {}, vms: {}, fileSets: {}, from: { containers: {}, vms: {}, fileSets: {} } };
let offsiteOnServer: OffsiteEntries = NOTHING_OFFSITE;
const attachEmergencyPlaces = vi.fn((session: string) => {
  void session;
  return Promise.resolve({ ok: true });
});
const tryEmergencyPlacesAgain = vi.fn(() => answer());
const openOffsiteCopy = vi.fn((domain: string, source: string) => {
  void domain;
  void source;
  return Promise.resolve({ ok: true, session: "copy-1" });
});
const foreignRestore = vi.fn((req: { item: string }) => {
  runsOnServer = [...runsOnServer, finishedRun("restore", "container", req.item)];
  return Promise.resolve({ ok: true, started: true });
});
const importDbDump = vi.fn((name: string) => {
  runsOnServer = [...runsOnServer, finishedRun("dbimport", "container", name)];
  return Promise.resolve({ ok: true, started: true });
});
const putSettings = vi.fn((settings: unknown) => {
  void settings;
  return Promise.resolve({ ok: true });
});
const restoreConfig = vi.fn((snapshot: string, source?: string, emergency?: string) => {
  void snapshot;
  void source;
  void emergency;
  return Promise.resolve({ ok: true, staged: true, autoRestart: false });
});
const discoverAll = vi.fn(() =>
  Promise.resolve({
    containers: containersOnServer.length,
    vms: vmsOnServer.length,
    files: setsOnServer.length,
    zfs: 0,
    skipped: [] as string[],
    skippedNeedsAction: false,
    paused: [],
    leftOpen: [],
    directRepos: [],
  })
);

// The emergency as the server keeps it: the key it backs up under and, while
// one is shown, the session that tried it.
let emergencyOnServer: EmergencyState = { backupKey: "own", undoable: false };

const KIT_PLACES: EmergencyPlace[] = [
  { domain: "containers", kind: "local", location: "/mnt/user/old/containers", folder: "old/containers", state: "readable" },
  { domain: "config", kind: "local", location: "/mnt/user/old/config", folder: "old/config", state: "readable" },
  { domain: "vms", kind: "offsite", location: "rclone:box:bombvault/vms", state: "sign-in" },
  { domain: "files", kind: "local", location: "/mnt/disks/usb/files", state: "missing" },
];

const SESSION = "sess-1";

function session(over: Partial<EmergencySession> = {}): EmergencySession {
  return {
    id: SESSION,
    source: "kit",
    kit: { server: "tower", writtenAt: 1_789_000_000 },
    replaces: { cloudSignIn: false, rcloneConfig: false },
    encrypted: true,
    places: KIT_PLACES,
    expiresAt: Math.floor(Date.now() / 1000) + 1800,
    cloudSignIn: true,
    rcloneConfig: false,
    setUp: false,
    ...over,
  };
}

const answer = () => Promise.resolve({ ok: true, emergency: emergencyOnServer });
const refused = (code: EmergencyRefusal) => Promise.resolve({ ok: false, code, error: `server said ${code}` });

const SEALED = "-----BEGIN AGE ENCRYPTED FILE-----\nYWdl\n-----END AGE ENCRYPTED FILE-----\n";
const IDENTITY = "AGE-SECRET-KEY-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQ";

const readEmergencyKit = vi.fn((kit: string, identity?: string) => {
  if (kit === SEALED && !identity) return refused("kit-sealed");
  if (kit === SEALED && identity !== IDENTITY) return refused("kit-not-for-identity");
  emergencyOnServer = { ...emergencyOnServer, session: session() };
  return answer();
});
// What lies below the typed place, which the server finds by itself.
const readEmergencyKey = vi.fn((key: string, place: string, creds?: CloudCreds) => {
  void creds;
  const state = key === "wrong" ? "wrong-key" : "readable";
  emergencyOnServer = {
    ...emergencyOnServer,
    session: session({
      source: "typed",
      kit: {},
      cloudSignIn: false,
      refusal: state === "readable" ? undefined : "adopt-nothing-readable",
      places:
        state === "readable"
          ? ["containers", "config"].map((domain) => ({ domain, kind: "local", location: `/host/user/${place}/${domain}`, folder: `${place}/${domain}`, state }))
          : [{ kind: "local", location: place, folder: place, state }],
    }),
  };
  return answer();
});
const adoptEmergencyKey = vi.fn((id: string) => {
  const current = emergencyOnServer.session;
  if (!current || id !== current.id) return refused("emergency-ended");
  emergencyOnServer = {
    backupKey: "adopted",
    source: current.source,
    adoptedAt: 1_790_000_000,
    undoable: true,
    session: { ...current, refusal: "adopt-same-key" },
  };
  return answer();
});
// The kit's sign-ins reach the place that needed one, which the server tries
// again. Over this server's own it asks first.
const storeEmergencySignIns = vi.fn((id: string, replace = false) => {
  const current = emergencyOnServer.session;
  if (!current || id !== current.id) return refused("emergency-ended");
  if ((current.replaces.cloudSignIn || current.replaces.rcloneConfig) && !replace) return refused("sign-ins-exist");
  const places = current.places.map((place) => (place.state === "sign-in" ? { ...place, state: "readable" as const } : place));
  emergencyOnServer = { ...emergencyOnServer, session: { ...current, places } };
  return answer();
});
const finishEmergency = vi.fn((id: string) => {
  void id;
  emergencyOnServer = { ...emergencyOnServer, session: undefined, lost: undefined };
  return answer();
});
const cancelEmergency = vi.fn((id: string) => {
  void id;
  emergencyOnServer = { ...emergencyOnServer, session: undefined };
  return answer();
});
// Whether this install is in a group, and what the group answers a request
// for a deposit with.
let inGroup = false;
const emergencyFromGroup = vi.fn((memberId: string, ownerId: string, code: string, ask: boolean) => {
  void memberId;
  void ownerId;
  void code;
  void ask;
  emergencyOnServer = { ...emergencyOnServer, session: session({ source: "group" }) };
  return Promise.resolve({ ok: true, release: "allowed", emergency: emergencyOnServer });
});

// Also puts back the sign-ins a kit's replaced before its key was taken over.
const undoEmergency = vi.fn(() => {
  if (emergencyOnServer.backupKey === "adopted" && !emergencyOnServer.undoable) return refused("adopt-in-use");
  emergencyOnServer = { backupKey: "own", undoable: false };
  return answer();
});

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getSettings: () =>
      Promise.resolve({
        ok: true,
        settings: {
          ...SETTINGS,
          configPath: "backups/config",
          configOffsite: "",
          containersPath: "backups/containers",
          vmsPath: "backups/vms",
          flashPath: "backups/flash",
          filesPath: "backups/files",
          zfsPath: "backups/zfs",
          containersOffsite: "",
          vmsOffsite: "",
          flashOffsite: "",
          filesOffsite: "",
          zfsOffsite: "",
          encryptionEnabled: true,
        },
        hostMountRoot: "/host/user",
      }),
    putSettings: (s: unknown) => putSettings(s),
    getEmergency: () => answer(),
    readEmergencyKit: (...a: unknown[]) => readEmergencyKit(...(a as [string, string?])),
    readEmergencyKey: (...a: unknown[]) => readEmergencyKey(...(a as [string, string, CloudCreds?])),
    adoptEmergencyKey: (id: string) => adoptEmergencyKey(id),
    storeEmergencySignIns: (id: string, replace?: boolean) => storeEmergencySignIns(id, replace),
    finishEmergency: (id: string) => finishEmergency(id),
    cancelEmergency: (id: string) => cancelEmergency(id),
    undoEmergency: () => undoEmergency(),
    getGroup: () => Promise.resolve({ ok: true, active: inGroup, members: [] }),
    listOfferedDeposits: () =>
      Promise.resolve({
        ok: true,
        deposits: [{ memberId: "m-nas", memberName: "nas", ownerId: "o-tower", ownerName: "tower", updatedAt: "2026-09-14T03:00:00Z", newest: true }],
        silent: [],
      }),
    emergencyFromGroup: (...a: unknown[]) => emergencyFromGroup(...(a as [string, string, string, boolean])),
    discoverAll: () => discoverAll(),
    listContainers: () => Promise.resolve({ ok: true, containers: containersOnServer }),
    listVMs: () => Promise.resolve({ ok: true, vms: vmsOnServer }),
    listFileSets: () => Promise.resolve({ ok: true, fileSets: setsOnServer }),
    listZFSDatasets: () => Promise.resolve({ ok: true, datasets: [] }),
    listRuns: () => Promise.resolve({ ok: true, runs: runsOnServer }),
    getVMSSH: () => Promise.resolve({ ok: true, host: "tower" }),
    getRclone: () => Promise.resolve({ ok: false }),
    listOffsiteTargets: () => Promise.resolve({ ok: true, targets: [] }),
    restore: (...a: unknown[]) => restore(...(a as [string, string, boolean])),
    restoreVM: (...a: unknown[]) => restoreVM(...(a as [string])),
    restoreFileSet: (...a: unknown[]) => restoreFileSet(...(a as [string])),
    restoreConfig: (snapshot: string, source?: string, emergency?: string) => restoreConfig(snapshot, source, emergency),
    checkRestore: () => Promise.resolve({ ok: true, ready: true, checks: [], plan: null }),
    fileSetSnapshots: (...a: unknown[]) => fileSetSnapshots(...(a as [string, string?])),
    emergencyOffsiteEntries: () => Promise.resolve({ ok: true, entries: offsiteOnServer }),
    attachEmergencyPlaces: (session: string) => attachEmergencyPlaces(session),
    tryEmergencyPlacesAgain: () => tryEmergencyPlacesAgain(),
    openOffsiteCopy: (domain: string, source: string) => openOffsiteCopy(domain, source),
    foreignRestore: (req: { item: string }) => foreignRestore(req),
    foreignClose: () => Promise.resolve({ ok: true }),
    listDbDumps: () => Promise.resolve({ ok: true, dumps: dumpsOnServer }),
    importDbDump: (...a: unknown[]) => importDbDump(...(a as [string])),
    downloadRecoveryKit: () => Promise.resolve(null),
  };
});

const { EmergencyWindow } = await import("./EmergencyWindow");

function gone(over: Partial<Container> = {}): Container {
  return containerView({ name: "sonarr", state: "not-installed", installed: false, lastBackup: 1_700_000_000, ...over });
}

const onClose = vi.fn();
const onOldFolder = vi.fn();
const onPairing = vi.fn();
const OLD_KEY = "ab".repeat(32);

async function open(start: EmergencyStep = "access", way?: EmergencyWay) {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <EmergencyWindow start={start} way={way} onClose={onClose} onOldFolder={onOldFolder} onPairing={onPairing} />
        </ToastProvider>
      </I18nProvider>
    );
  });
}

async function press(el: HTMLElement) {
  await act(async () => {
    fireEvent.click(el);
  });
}

const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;
const picks = () => screen.queryAllByTestId("emergency-pick");
const pick = (name: string) => screen.getByRole("switch", { name }) as HTMLElement;
const isOn = (name: string) => pick(name).getAttribute("aria-checked") === "true";

beforeEach(() => {
  containersOnServer = [];
  vmsOnServer = [];
  setsOnServer = [];
  dumpsOnServer = [];
  runsOnServer = [];
  needsRuntime = [];
  offsiteOnServer = NOTHING_OFFSITE;
  emergencyOnServer = { backupKey: "own", undoable: false };
  inGroup = false;
  localStorage.clear();
});

afterEach(() => {
  vi.useRealTimers();
  cleanup();
  vi.clearAllMocks();
});

const places = () => screen.queryAllByTestId("emergency-place");
const identityField = () => document.querySelector<HTMLInputElement>('input[type="password"]');
const passwordField = () => screen.getByLabelText(en["emergency.password"]) as HTMLInputElement;
const type = (field: HTMLElement, value: string) => fireEvent.change(field, { target: { value } });

/** The kit reads as this emergency. */
function kitIs(over: Partial<EmergencySession>) {
  readEmergencyKit.mockImplementationOnce(() => {
    emergencyOnServer = { ...emergencyOnServer, session: session(over) };
    return answer();
  });
}

async function upload(text: string, name = "bombvault-recovery-kit.md") {
  if (!screen.queryByTestId("kit-file")) await press(button(en["emergency.way.kit"]));
  await act(async () => {
    fireEvent.change(screen.getByTestId("kit-file"), { target: { files: [new File([text], name, { type: "text/markdown" })] } });
  });
  await waitFor(() => expect(readEmergencyKit).toHaveBeenCalled());
}

/** Types the old server's password and a place, and presses Open. */
async function openWith(password: string, folder?: string) {
  type(passwordField(), password);
  if (folder !== undefined) type(screen.getByDisplayValue("backups"), folder);
  await press(button(en["instances.open"]));
}

/** Everything the kit names opens, and it carries no sign-ins. */
const ALL_READABLE: Partial<EmergencySession> = { cloudSignIn: false, places: KIT_PLACES.slice(0, 2) };

/** Without the self-backup the window goes on to the list by itself. */
const NO_SETTINGS: Partial<EmergencySession> = { cloudSignIn: false, places: KIT_PLACES.slice(0, 1) };

const inStepTwo = () => waitFor(() => expect(discoverAll).toHaveBeenCalled());

function nothingStored() {
  expect(adoptEmergencyKey).not.toHaveBeenCalled();
  expect(storeEmergencySignIns).not.toHaveBeenCalled();
  expect(putSettings).not.toHaveBeenCalled();
  expect(attachEmergencyPlaces).not.toHaveBeenCalled();
  expect(restoreConfig).not.toHaveBeenCalled();
}

describe("the first step", () => {
  it("asks for a password and one place, with the kit and the group as other ways", async () => {
    await open();
    const steps = within(screen.getByRole("radiogroup", { name: en["emergency.title"] })).getAllByRole("radio");
    expect(steps.map((s) => s.textContent?.replace(/^\d+/, "").trim())).toEqual([en["instances.open"], en["emergency.step.restore"]]);
    expect(passwordField()).toBeTruthy();
    expect(screen.getByDisplayValue("backups")).toBeTruthy();
    expect(button(en["emergency.way.kit"])).toBeTruthy();
    expect(button(en["emergency.way.group"])).toBeTruthy();
    expect(button(en["instances.open"]).disabled).toBe(true);
    expect(document.body.textContent).not.toContain("APP_KEY");
  });

  it("goes from the password to the restarted server without another question", async () => {
    await open();
    await openWith("correct horse", "old");
    expect(readEmergencyKey).toHaveBeenCalledWith("correct horse", "old", undefined);
    await waitFor(() => expect(restoreConfig).toHaveBeenCalledWith("latest", undefined, SESSION));
    expect(adoptEmergencyKey).toHaveBeenCalledTimes(1);
    expect(putSettings.mock.calls[0][0]).toMatchObject({ configPath: "old/config" });
    expect(await screen.findByText(en["recovery.configManualRestart"])).toBeTruthy();
    expect(button(en["recovery.configReload"])).toBeTruthy();
  });

  it("takes the 64 characters of an old key in the same field", async () => {
    await open();
    await openWith(OLD_KEY);
    expect(readEmergencyKey).toHaveBeenCalledWith(OLD_KEY, "backups", undefined);
    await waitFor(() => expect(adoptEmergencyKey).toHaveBeenCalledTimes(1));
  });

  it("stays on the form when the password opens nothing, names the place and stores nothing", async () => {
    await open();
    await openWith("wrong", "old");
    await waitFor(() => expect(places()).toHaveLength(1));
    expect(within(places()[0]).getByText(en["emergency.place.wrong-passwordDo"])).toBeTruthy();
    expect(passwordField().value).toBe("wrong");
    expect(screen.getByDisplayValue("old")).toBeTruthy();
    expect(cancelEmergency).toHaveBeenCalledWith(SESSION);
    nothingStored();

    await openWith("correct horse");
    await waitFor(() => expect(adoptEmergencyKey).toHaveBeenCalledTimes(1));
  });

  it("asks for a sign-in only where the kind of address takes one, and sends only its fields", async () => {
    await open();
    expect(screen.queryByLabelText(en["recovery.foreignS3KeyId"])).toBeNull();
    await press(screen.getByRole("tab", { name: en["oldFolder.remote"] }));
    const address = screen.getByRole("textbox", { name: en["oldFolder.remote"] });
    type(address, "sftp:box:/bv");
    expect(screen.queryByLabelText(en["recovery.foreignS3KeyId"])).toBeNull();
    type(address, "rest:https://box:8000/bv");
    expect(screen.getByLabelText(en["recovery.foreignRestUser"])).toBeTruthy();
    expect(screen.queryByLabelText(en["recovery.foreignS3KeyId"])).toBeNull();
    type(address, "s3:https://s3.example.com/bv");
    expect(screen.queryByLabelText(en["recovery.foreignRestUser"])).toBeNull();
    type(screen.getByLabelText(en["recovery.foreignS3KeyId"]), " AKIA1 ");
    type(screen.getByLabelText(en["recovery.foreignS3Secret"]), "s3cret");
    await openWith("correct horse");
    expect(readEmergencyKey.mock.calls[0].slice(0, 2)).toEqual(["correct horse", "s3:https://s3.example.com/bv"]);
    expect(readEmergencyKey.mock.calls[0][2]).toMatchObject({ s3KeyId: "AKIA1", s3Secret: "s3cret", restUser: "" });
  });

  it("says that the key no longer opens when the server calls it locked, and gives only the key back", async () => {
    emergencyOnServer = { backupKey: "locked", source: "kit", adoptedAt: 1_790_000_000, undoable: true };
    await open();
    expect(await screen.findByText(en["emergency.code.backup-key-locked"])).toBeTruthy();
    kitIs({ setUp: true });
    await upload("kit");
    await inStepTwo();
    expect(adoptEmergencyKey).toHaveBeenCalledTimes(1);
    expect(putSettings).not.toHaveBeenCalled();
    expect(restoreConfig).not.toHaveBeenCalled();
    expect(storeEmergencySignIns).not.toHaveBeenCalled();
  });

  it("waits for the person when an emergency is open from before", async () => {
    emergencyOnServer = { backupKey: "own", undoable: false, session: session(ALL_READABLE) };
    await open();
    expect(screen.getByText(en["emergency.resume"])).toBeTruthy();
    nothingStored();
    await press(button(en["desk.continue"]));
    await waitFor(() => expect(restoreConfig).toHaveBeenCalled());
  });
});

describe("a server that is already set up", () => {
  it("is asked before its settings and its key are replaced, and stays as it is on Cancel", async () => {
    kitIs({ ...ALL_READABLE, setUp: true });
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.setUp"])).toBeTruthy();
    nothingStored();

    await press(button(en["desk.continue"]));
    expect(button(en["emergency.setUpAsk"])).toBeTruthy();
    nothingStored();
    fireEvent.keyDown(button(en["emergency.setUpAsk"]), { key: "Escape" });
    expect(screen.queryByRole("button", { name: en["emergency.setUpAsk"] })).toBeNull();

    await press(button(en["common.cancel"]));
    expect(cancelEmergency).toHaveBeenCalledWith(SESSION);
    expect(onClose).toHaveBeenCalledTimes(1);
    nothingStored();
  });

  it("goes on once the person said yes twice", async () => {
    kitIs({ ...ALL_READABLE, setUp: true });
    await open();
    await upload("kit");
    await press(await screen.findByRole("button", { name: en["desk.continue"] }));
    await press(button(en["emergency.setUpAsk"]));
    await waitFor(() => expect(restoreConfig).toHaveBeenCalledWith("latest", undefined, SESSION));
    expect(adoptEmergencyKey).toHaveBeenCalledTimes(1);
  });

  it("is asked before the kit's sign-ins are saved, even when they replace none", async () => {
    kitIs({ setUp: true });
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.setUp"])).toBeTruthy();
    nothingStored();
  });

  it("with backups of its own is led to the old backup folder instead", async () => {
    kitIs({ refusal: "adopt-own-backups", setUp: true });
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.code.adopt-own-backups"])).toBeTruthy();
    expect(screen.queryByRole("button", { name: en["desk.continue"] })).toBeNull();
    nothingStored();
    await press(button(en["restorePage.oldFolder"]));
    expect(cancelEmergency).toHaveBeenCalledWith(SESSION);
    expect(finishEmergency).not.toHaveBeenCalled();
    expect(onOldFolder).toHaveBeenCalledTimes(1);
    nothingStored();
  });
});

describe("the recovery kit", () => {
  it("opens the backups by itself and stops only for the place that is missing", async () => {
    await open();
    await upload("# BombVault encryption-key recovery kit");
    expect(readEmergencyKit).toHaveBeenCalledWith("# BombVault encryption-key recovery kit");
    expect(await screen.findByText(en["emergency.placesLeft"])).toBeTruthy();
    expect(storeEmergencySignIns).toHaveBeenCalledWith(SESSION, undefined);
    expect(places()).toHaveLength(1);
    expect(within(places()[0]).getByText(en["emergency.place.missingOutside"])).toBeTruthy();
    expect(adoptEmergencyKey).not.toHaveBeenCalled();
    expect(putSettings).not.toHaveBeenCalled();

    await press(button(en["desk.continue"]));
    await waitFor(() => expect(restoreConfig).toHaveBeenCalledWith("latest", undefined, SESSION));
    expect(adoptEmergencyKey).toHaveBeenCalledTimes(1);
  });

  it("tries a place again once its disk is mounted", async () => {
    const missing = { ...KIT_PLACES[0], domain: "vms", location: "/mnt/user/old/vms", folder: "old/vms", state: "missing" as const };
    kitIs({ cloudSignIn: false, places: [KIT_PLACES[0], KIT_PLACES[1], missing] });
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.place.missingDo"].replace("{folder}", "old/vms"))).toBeTruthy();
    tryEmergencyPlacesAgain.mockImplementationOnce(() => {
      emergencyOnServer = { ...emergencyOnServer, session: session({ cloudSignIn: false, places: [KIT_PLACES[0], KIT_PLACES[1], { ...missing, state: "readable" }] }) };
      return answer();
    });
    await press(button(en["anomaly.retry"]));
    await waitFor(() => expect(restoreConfig).toHaveBeenCalled());
  });

  it("asks nothing about a place whose section another place holds", async () => {
    kitIs({ cloudSignIn: false, places: [...KIT_PLACES.slice(0, 2), { ...KIT_PLACES[1], location: "/mnt/user/dead/config", folder: "dead/config", state: "missing" }] });
    await open();
    await upload("kit");
    await waitFor(() => expect(restoreConfig).toHaveBeenCalled());
  });

  it("says what is left to do when it is of the server that held a shared repository", async () => {
    kitIs({ places: [{ kind: "shared", name: "Atlas", held: true, location: "/mnt/user/bv-shared/shared", folder: "bv-shared/shared", state: "readable" }] });
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.heldShared"].replace("{name}", "Atlas"))).toBeTruthy();
    nothingStored();
  });

  it("says nothing of holding a shared repository the old server only copied into", async () => {
    kitIs({ cloudSignIn: false, places: [{ kind: "shared", name: "Atlas", location: "rest:http://atlas:8001/shared", state: "readable" }] });
    await open();
    await upload("kit");
    await inStepTwo();
    expect(screen.queryByText(en["emergency.heldShared"].replace("{name}", "Atlas"))).toBeNull();
  });

  it("asks for the age identity only once the server calls it sealed, and keeps it nowhere", async () => {
    await open("access", "kit");
    expect(identityField()).toBeNull();
    await upload(SEALED, "bombvault-recovery-kit.md.age");
    await waitFor(() => expect(identityField()).not.toBeNull());
    expect(screen.getByText(en["emergency.code.kit-sealed"])).toBeTruthy();

    type(identityField()!, "AGE-SECRET-KEY-1WRONG");
    await press(button(en["kit.open"]));
    expect(readEmergencyKit).toHaveBeenLastCalledWith(SEALED, "AGE-SECRET-KEY-1WRONG");
    expect(await screen.findByText(en["emergency.code.kit-not-for-identity"])).toBeTruthy();
    expect(identityField()!.value).toBe("");

    type(identityField()!, ` ${IDENTITY} `);
    await press(button(en["kit.open"]));
    expect(readEmergencyKit).toHaveBeenLastCalledWith(SEALED, IDENTITY);
    expect(await screen.findByText(en["emergency.placesLeft"])).toBeTruthy();
    expect(identityField()).toBeNull();
    expect(document.body.innerHTML).not.toContain("AGE-SECRET-KEY-1");
  });

  it.each(["not-a-kit", "kit-key-broken", "kit-no-key", "kit-identity"] as const)("is refused as %s in a sentence", async (code) => {
    readEmergencyKit.mockImplementationOnce(() => refused(code));
    await open();
    await upload("something else");
    expect(await screen.findByText(en[`emergency.code.${code}`])).toBeTruthy();
    expect(screen.queryByText(new RegExp(`server said ${code}`))).toBeNull();
    nothingStored();
  });

  it("that is too large to be one is turned away without sending it", async () => {
    await open("access", "kit");
    await act(async () => {
      fireEvent.change(screen.getByTestId("kit-file"), { target: { files: [new File([new Uint8Array(1024 * 1024 + 1)], "big.md")] } });
    });
    expect(screen.getByText(en["kit.tooLarge"])).toBeTruthy();
    expect(readEmergencyKit).not.toHaveBeenCalled();
  });

  it("that opens none of its places leaves this server as it was", async () => {
    kitIs({ cloudSignIn: false, refusal: "adopt-nothing-readable", places: [{ ...KIT_PLACES[0], state: "wrong-key" }] });
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.code.adopt-nothing-readable"])).toBeTruthy();
    expect(within(places()[0]).getByText(en["emergency.place.wrong-keyDo"])).toBeTruthy();
    nothingStored();
    await press(button(en["emergency.another"]));
    expect(cancelEmergency).toHaveBeenCalledWith(SESSION);
    expect(passwordField()).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("of the key this server already uses is not taken over again", async () => {
    kitIs({ ...ALL_READABLE, refusal: "adopt-same-key" });
    await open();
    await upload("kit");
    await waitFor(() => expect(restoreConfig).toHaveBeenCalled());
    expect(adoptEmergencyKey).not.toHaveBeenCalled();
  });

  it("names the server it was written for and when", async () => {
    await open();
    await upload("kit");
    await screen.findByText(en["emergency.placesLeft"]);
    const when = formatRecent(1_789_000_000, "en");
    expect(screen.getByTestId("emergency-kit").textContent).toBe(en["emergency.kitOf"].replace("{server}", "tower").replace("{when}", when));
  });

  it("names a member that keeps a newer deposit and leads to asking that one", async () => {
    inGroup = true;
    kitIs({ source: "group", kit: { ownerId: "o-tower", server: "tower", writtenAt: 1_789_000_000, newerWith: "attic" } });
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.newerWith"].replaceAll("{member}", "attic").replace("{server}", "tower"))).toBeTruthy();
    await press(button(en["emergency.askNewer"].replace("{member}", "attic")));
    expect(cancelEmergency).toHaveBeenCalledWith(SESSION);
    nothingStored();
    expect(await screen.findByRole("button", { name: en["emergency.group.choose"] })).toBeTruthy();
  });
});

describe("the way through the group", () => {
  const deposit = () => screen.getByRole("button", { name: en["emergency.group.choose"] });

  it("sends an install that is in no group to the pairing", async () => {
    await open();
    await press(button(en["emergency.way.group"]));
    expect(await screen.findByText(en["emergency.group.noGroup"])).toBeTruthy();
    await press(button(en["emergency.group.toPairing"]));
    expect(onPairing).toHaveBeenCalledTimes(1);
  });

  it("is where a link from the pairing opens the window", async () => {
    inGroup = true;
    await open("access", "group");
    expect(await screen.findByText("tower")).toBeTruthy();
    expect(screen.queryByLabelText(en["emergency.password"])).toBeNull();
  });

  it("opens a deposit with the recovery code and goes on as with the kit", async () => {
    inGroup = true;
    await open("access", "group");
    await waitFor(() => expect(deposit()).toBeTruthy());
    await press(deposit());
    type(screen.getByLabelText(en["emergency.group.code"]), "abcde fghjk mnpqr stvwx");
    await press(button(en["emergency.group.ask"]));
    expect(emergencyFromGroup).toHaveBeenCalledWith("m-nas", "o-tower", "ABCDE-FGHJK-MNPQR-STVWX", true);

    await press(await screen.findByRole("button", { name: en["desk.continue"] }));
    expect(document.body.innerHTML).not.toContain("ABCDE");
    await waitFor(() => expect(restoreConfig).toHaveBeenCalled());
    expect(putSettings.mock.calls[0][0]).toMatchObject({ configPath: "old/config" });
  });

  it("opens on a request that still waits", async () => {
    inGroup = true;
    localStorage.setItem("bv-emergency-asked", JSON.stringify({ memberId: "m-nas", memberName: "nas", ownerId: "o-tower", ownerName: "tower" }));
    await open();
    expect(await screen.findByText(en["emergency.group.resumeText"].replace("{keeper}", "nas"))).toBeTruthy();
  });
});

describe("the sign-ins", () => {
  it("of the kit are saved before the key is taken over, where only they reach its places", async () => {
    const closed = session({
      rcloneConfig: true,
      refusal: "adopt-nothing-readable",
      places: [{ domain: "files", kind: "offsite", location: "rclone:box:files", state: "sign-in" }],
    });
    kitIs(closed);
    storeEmergencySignIns.mockImplementationOnce(() => {
      emergencyOnServer = { ...emergencyOnServer, session: { ...closed, refusal: undefined, places: [{ ...closed.places[0], state: "readable" }] } };
      return answer();
    });
    await open();
    await upload("kit");
    await inStepTwo();
    expect(storeEmergencySignIns).toHaveBeenCalledTimes(1);
    expect(adoptEmergencyKey).toHaveBeenCalledTimes(1);
    expect(storeEmergencySignIns.mock.invocationCallOrder[0]).toBeLessThan(adoptEmergencyKey.mock.invocationCallOrder[0]);
  });

  it("of this server are replaced only on the second press, naming which", async () => {
    kitIs({ rcloneConfig: true, replaces: { cloudSignIn: true, rcloneConfig: true } });
    await open();
    await upload("kit");
    const list = `${en["emergency.replaces.cloud"]} and ${en["emergency.replaces.rclone"]}`;
    expect(await screen.findByText(en["emergency.signInsReplaces"].replace("{list}", list))).toBeTruthy();
    nothingStored();

    await press(button(en["emergency.signInsSave"]));
    expect(storeEmergencySignIns).not.toHaveBeenCalled();
    fireEvent.keyDown(button(en["emergency.signInsAsk"]), { key: "Escape" });
    expect(screen.queryByRole("button", { name: en["emergency.signInsAsk"] })).toBeNull();
    expect(storeEmergencySignIns).not.toHaveBeenCalled();

    await press(button(en["emergency.signInsSave"]));
    await press(button(en["emergency.signInsAsk"]));
    expect(storeEmergencySignIns).toHaveBeenCalledTimes(1);
    expect(storeEmergencySignIns).toHaveBeenLastCalledWith(SESSION, true);
    expect(await screen.findByText(en["emergency.placesLeft"])).toBeTruthy();
  });

  it("of this server stay when the person goes on without the kit's", async () => {
    kitIs({ replaces: { cloudSignIn: true, rcloneConfig: false } });
    await open();
    await upload("kit");
    await press(await screen.findByRole("button", { name: en["emergency.goWithout"] }));
    await waitFor(() => expect(restoreConfig).toHaveBeenCalled());
    expect(storeEmergencySignIns).not.toHaveBeenCalled();
  });

  it("that replaced this server's go back when the window is left before the key was taken over", async () => {
    kitIs({ replaces: { cloudSignIn: true, rcloneConfig: false } });
    await open();
    await upload("kit");
    await press(await screen.findByRole("button", { name: en["emergency.signInsSave"] }));
    await press(button(en["emergency.signInsAsk"]));
    await screen.findByText(en["emergency.placesLeft"]);
    await press(button(en["common.cancel"]));
    expect(undoEmergency).toHaveBeenCalledTimes(1);
    expect(adoptEmergencyKey).not.toHaveBeenCalled();
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("a kit does not carry are asked for by hand, and the places tried again", async () => {
    const closed = session({
      cloudSignIn: false,
      refusal: "adopt-nothing-readable",
      places: [{ domain: "files", kind: "offsite", location: "rclone:box:files", state: "sign-in" }],
    });
    kitIs(closed);
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.place.sign-inDo"])).toBeTruthy();
    nothingStored();
    tryEmergencyPlacesAgain.mockImplementationOnce(() => {
      emergencyOnServer = { ...emergencyOnServer, session: { ...closed, refusal: undefined, places: [{ ...closed.places[0], state: "readable" }] } };
      return answer();
    });
    await press(button(en["anomaly.retry"]));
    await inStepTwo();
    expect(adoptEmergencyKey).toHaveBeenCalledTimes(1);
  });
});

describe("a step the server refuses", () => {
  it("asks for a sign-in at this instance when the phone app's session may not take it", async () => {
    adoptEmergencyKey.mockImplementationOnce(() => refused("own-login-needed"));
    kitIs(ALL_READABLE);
    await open();
    await upload("kit");
    await waitFor(() => expect(screen.getAllByRole("dialog").length).toBeGreaterThan(1));
    const ask = screen.getAllByRole("dialog").at(-1)!;
    expect(ask.textContent).toContain(splitLead(en["secrets.ownLoginNeeded"]).question);
    expect(within(ask).getByRole("button", { name: en["secrets.signInHere"] })).toBeTruthy();
    expect(screen.queryByText(/server said own-login-needed/)).toBeNull();
    expect(putSettings).not.toHaveBeenCalled();
  });

  it("says that a backup or restore has to end first, and goes on from there", async () => {
    adoptEmergencyKey.mockImplementationOnce(() => refused("adopt-busy"));
    kitIs(ALL_READABLE);
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.code.adopt-busy"])).toBeTruthy();
    expect(putSettings).not.toHaveBeenCalled();
    await press(button(en["anomaly.retry"]));
    await waitFor(() => expect(restoreConfig).toHaveBeenCalled());
  });

  it("because its time is over goes back to the form, with the place and without the secrets", async () => {
    adoptEmergencyKey.mockImplementationOnce(() => {
      emergencyOnServer = { backupKey: "own", undoable: false };
      return refused("emergency-ended");
    });
    await open();
    await press(screen.getByRole("tab", { name: en["oldFolder.remote"] }));
    type(screen.getByRole("textbox", { name: en["oldFolder.remote"] }), "s3:https://s3.example.com/bv");
    type(screen.getByLabelText(en["recovery.foreignS3Secret"]), "s3cret");
    await openWith("correct horse");
    expect(await screen.findByText(en["emergency.code.emergency-ended"])).toBeTruthy();
    expect(passwordField().value).toBe("");
    expect((screen.getByLabelText(en["recovery.foreignS3Secret"]) as HTMLInputElement).value).toBe("");
    expect(screen.getByDisplayValue("s3:https://s3.example.com/bv")).toBeTruthy();
  });
});

describe("leaving the window", () => {
  /** The kit is taken over and the window shows the list. */
  async function takeOver() {
    kitIs(NO_SETTINGS);
    await upload("kit");
    await inStepTwo();
  }

  it("before the key is taken over drops it from memory and asks nothing", async () => {
    kitIs({ cloudSignIn: false });
    await open();
    await upload("kit");
    await screen.findByText(en["emergency.place.sign-inDo"]);
    await press(button(en["common.cancel"]));
    expect(cancelEmergency).toHaveBeenCalledWith(SESSION);
    expect(finishEmergency).not.toHaveBeenCalled();
    expect(undoEmergency).not.toHaveBeenCalled();
    expect(onClose).toHaveBeenCalledTimes(1);
    nothingStored();
  });

  it("after the key is taken over asks whether to keep it, and undoes it when told to", async () => {
    await open();
    await takeOver();
    await press(button(en["common.cancel"]));
    expect(screen.getByText(en["emergency.leaveAsk"])).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
    await press(button(en["emergency.undo"]));
    expect(undoEmergency).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    expect(finishEmergency).not.toHaveBeenCalled();
  });

  it("keeps the key that was taken over when told to", async () => {
    await open();
    await takeOver();
    await press(button(en["common.cancel"]));
    await press(button(en["emergency.keep"]));
    expect(finishEmergency).toHaveBeenCalledWith(SESSION);
    expect(undoEmergency).not.toHaveBeenCalled();
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it("goes back to the list as it was left", async () => {
    containersOnServer = [gone()];
    await open();
    await takeOver();
    await waitFor(() => expect(isOn("sonarr")).toBe(true));
    await press(pick("sonarr"));
    await press(button(en["common.cancel"]));
    await press(button(en["common.back"]));
    expect(isOn("sonarr")).toBe(false);
    expect(discoverAll).toHaveBeenCalledTimes(1);
  });

  it("says that the key stays once a backup was written with it", async () => {
    await open();
    await takeOver();
    await press(button(en["common.cancel"]));
    emergencyOnServer = { ...emergencyOnServer, undoable: false };
    await press(button(en["emergency.undo"]));
    expect((await screen.findAllByText(en["emergency.code.adopt-in-use"])).length).toBeGreaterThan(0);
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.queryByText(en["emergency.leaveAsk"])).toBeNull();
  });

  it("asks nothing where the takeover can no longer be undone", async () => {
    adoptEmergencyKey.mockImplementationOnce(() => {
      emergencyOnServer = {
        backupKey: "adopted",
        source: "kit",
        adoptedAt: 1_790_000_000,
        undoable: false,
        session: session({ ...NO_SETTINGS, refusal: "adopt-same-key" }),
      };
      return answer();
    });
    await open();
    await takeOver();
    await press(button(en["common.cancel"]));
    expect(finishEmergency).toHaveBeenCalledWith(SESSION);
    expect(cancelEmergency).not.toHaveBeenCalled();
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("is not possible while the settings are being brought back", async () => {
    restoreConfig.mockImplementationOnce(() => new Promise(() => undefined));
    kitIs(ALL_READABLE);
    await open();
    await upload("kit");
    await waitFor(() => expect(restoreConfig).toHaveBeenCalled());
    expect(screen.getByRole("status").textContent).toContain(en["emergency.settingsWork"]);
    expect(button(en["common.cancel"]).disabled).toBe(true);
    fireEvent.keyDown(document, { key: "Escape" });
    expect(onClose).not.toHaveBeenCalled();
  });
});

describe("the settings", () => {
  it("of this server's own self-backup come back without a key, after a second press", async () => {
    await open("settings");
    await press(button(en["emergency.settingsRestore"]));
    expect(restoreConfig).not.toHaveBeenCalled();
    await press(button(en["emergency.setUpAsk"]));
    await waitFor(() => expect(restoreConfig).toHaveBeenCalledWith("latest", undefined, undefined));
    expect(await screen.findByText(en["recovery.configManualRestart"])).toBeTruthy();
    expect(screen.queryByText(new RegExp(en["emergency.loginStays"]))).toBeNull();
  });

  it("restart the server by themselves where it can, and leave its login alone", async () => {
    restoreConfig.mockResolvedValueOnce({ ok: true, staged: true, autoRestart: true });
    kitIs(ALL_READABLE);
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.loginStays"])).toBeTruthy();
    expect(screen.getByRole("status").textContent).toContain(en["emergency.restarting"]);
  });

  it("say so when they were sealed with another server's key, and can be left out", async () => {
    restoreConfig.mockResolvedValueOnce({ ok: false, code: "settings-other-key", error: "these settings were sealed with another key" } as never);
    kitIs(ALL_READABLE);
    await open();
    await upload("kit");
    expect(await screen.findByText(en["emergency.code.settings-other-key"])).toBeTruthy();
    await press(button(en["emergency.goWithout"]));
    await inStepTwo();
    expect(restoreConfig).toHaveBeenCalledTimes(1);
    expect(attachEmergencyPlaces).toHaveBeenCalledTimes(1);
    expect(screen.getByText(en["emergency.settingsNone"])).toBeTruthy();
  });

  it("without a self-backup are replaced by the places of the old backups", async () => {
    kitIs({ places: KIT_PLACES.filter((p) => p.domain !== "config") });
    await open();
    await upload("kit");
    await press(await screen.findByRole("button", { name: en["desk.continue"] }));
    await waitFor(() => expect(putSettings).toHaveBeenCalledTimes(1));
    expect(putSettings.mock.calls[0][0]).toMatchObject({
      containersPath: "old/containers",
      vmsOffsite: "rclone:box:bombvault/vms",
      filesPath: "backups/files",
      encryptionEnabled: true,
      restoreFolder: SETTINGS.restoreFolder,
    });
    await inStepTwo();
    expect(attachEmergencyPlaces).toHaveBeenCalledTimes(1);
    expect(restoreConfig).not.toHaveBeenCalled();
    expect(screen.getByText(en["emergency.settingsNone"])).toBeTruthy();
  });

  it("come from the self-backup the key opened, wherever it lies", async () => {
    kitIs({
      cloudSignIn: false,
      places: [
        { domain: "config", kind: "local", location: "/host/user/dead/config", folder: "dead/config", state: "missing" },
        { domain: "config", kind: "destination", name: "Box", location: "rest:http://box:8000/bv/selfbackup", state: "readable" },
      ],
    });
    await open();
    await upload("kit");
    await waitFor(() => expect(restoreConfig).toHaveBeenCalledWith("latest", "offsite", SESSION));
    expect(putSettings.mock.calls[0][0]).toMatchObject({ configOffsite: "rest:http://box:8000/bv/selfbackup" });
    expect(attachEmergencyPlaces).toHaveBeenCalledTimes(1);
  });
});

describe("the selection", () => {
  it("looks through the backups when the step opens", async () => {
    containersOnServer = [gone(), gone({ name: "radarr" })];
    await open("selection");
    expect(discoverAll).toHaveBeenCalledTimes(1);
    expect(picks()).toHaveLength(2);
  });

  it("looks again after the first step opened other backups", async () => {
    containersOnServer = [gone()];
    await open("selection");
    expect(discoverAll).toHaveBeenCalledTimes(1);
    await press(screen.getByRole("radio", { name: en["instances.open"] }));
    kitIs(NO_SETTINGS);
    await upload("kit");
    await waitFor(() => expect(discoverAll).toHaveBeenCalledTimes(2));
  });

  it("names what the settings restore could not bring over", async () => {
    emergencyOnServer = {
      backupKey: "adopted",
      source: "kit",
      adoptedAt: 1_790_000_000,
      undoable: true,
      lost: { count: 2, kinds: { cloud: 1, peers: 1 } },
    };
    await open("selection");
    const note = await screen.findByText(new RegExp(countText(en["emergency.lost"], "en", 2)));
    expect(note.textContent).toContain(en["emergency.lost.cloud"]);
    expect(note.textContent).toContain(en["emergency.lost.peers"]);
    expect(note.textContent).not.toContain(en["emergency.lost.rclone"]);
  });

  it("starts with what this server lacks switched on and what it has switched off", async () => {
    containersOnServer = [gone(), containerView({ name: "plex" })];
    vmsOnServer = [vmView({ state: "not-installed" })];
    await open("selection");
    expect(isOn("sonarr")).toBe(true);
    expect(isOn("plex")).toBe(false);
    expect(isOn("Windows 11")).toBe(true);
  });

  it("starts with every folder set switched on", async () => {
    setsOnServer = [fileSetView({ path: "/mnt/user/recipes" })];
    await open("selection");
    expect(picks()).toHaveLength(1);
    expect(isOn(fileSetView().name)).toBe(true);
  });

  it("keeps quiet about a place that never held backups", async () => {
    discoverAll.mockResolvedValueOnce({ ...(await discoverAll()), skipped: ["folder vms (it has not been created yet)"] });
    await open("selection");
    expect(document.body.textContent).not.toContain("it has not been created yet");
  });

  it("names a place that could not be read", async () => {
    discoverAll.mockResolvedValueOnce({
      ...(await discoverAll()),
      skipped: ["folder vms (not reachable)"],
      skippedNeedsAction: true,
    });
    await open("selection");
    expect(screen.getByText(en["common.discoverSkipped"].replace("{list}", "folder vms (not reachable)"))).toBeTruthy();
  });

  it("says so when nothing was found", async () => {
    await open("selection");
    expect(screen.getByText(en["emergency.foundNone"])).toBeTruthy();
    expect(button(en["emergency.step.restore"]).disabled).toBe(true);
  });

  it("lists the containers that exist as dumps alone apart from the others", async () => {
    containersOnServer = [gone(), gone({ name: "immich_postgres", dbTier: "curated", dbEngine: "postgres", dumpOnly: true })];
    await open("selection");
    const apart = screen.getByText(en["recovery.dumpOnlyTitle"]).closest("section") as HTMLElement;
    expect(apart.textContent).toContain("immich_postgres");
    expect(apart.textContent).not.toContain("sonarr");
    expect(picks()).toHaveLength(1);
  });

  it("brings a dump-only container back with its data from its own row", async () => {
    containersOnServer = [gone({ name: "immich_postgres", dbTier: "curated", dbEngine: "postgres", dumpOnly: true })];
    dumpsOnServer = [
      {
        id: "d1",
        time: "2026-09-23T19:10:19Z",
        engine: "postgres",
        image: "postgres:16",
        version: "16.4",
        databases: ["immich"],
        bytes: 5_000,
        damaged: false,
      },
    ];
    vi.useFakeTimers();
    await open("selection");
    fireEvent.click(button(en["recovery.restoreAndImport"]));
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(restore.mock.calls[0]).toEqual(["immich_postgres", "definition", true, undefined, undefined, false]);
    expect(importDbDump.mock.calls[0]).toEqual(["immich_postgres", "d1"]);
    expect(screen.getByText(en["dbdump.importDone"])).toBeTruthy();
  });

  it("offers a dump-only container again without GPU and runtime", async () => {
    containersOnServer = [gone({ name: "plex", dbTier: "curated", dbEngine: "postgres", dumpOnly: true })];
    needsRuntime = ["plex"];
    vi.useFakeTimers();
    await open("selection");
    fireEvent.click(button(en["recovery.restoreAndImport"]));
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(document.body.textContent).toContain(en["restore.noRuntime"].replace("{name}", "plex"));
    fireEvent.click(button(en["restore.withoutRuntime"]));
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(restore.mock.calls.at(-1)?.[5]).toBe(true);
  });
});

describe("the restore", () => {
  it("brings back what is switched on, one after the other and left stopped", async () => {
    containersOnServer = [gone(), gone({ name: "immich_postgres", dumpOnly: true })];
    vmsOnServer = [vmView({ state: "not-installed" })];
    setsOnServer = [fileSetView({ path: "" })];
    vi.useFakeTimers();
    await open("selection");
    fireEvent.click(button(en["emergency.step.restore"]));
    await act(() => vi.advanceTimersByTimeAsync(30_000));

    expect(restore.mock.calls.map((c) => c[0])).toEqual(["sonarr"]);
    expect(restore.mock.calls[0]).toEqual(["sonarr", "latest", true, undefined, true]);
    expect(restoreVM.mock.calls[0]).toEqual(["win11", "latest", true, undefined, true]);
    expect(restoreFileSet.mock.calls[0]).toEqual([setsOnServer[0].id, "f-new", true, "user/bombvault/restore/Photos", undefined]);
    expect(screen.getAllByTestId("emergency-run")).toHaveLength(3);
    expect(screen.getByText(en["emergency.result"].replace("{ok}", "3").replace("{fail}", "0"))).toBeTruthy();
    expect(button(en["recovery.kitDownload"])).toBeTruthy();

    expect(finishEmergency).not.toHaveBeenCalled();
    fireEvent.click(button(en["common.done"]));
    await act(() => vi.advanceTimersByTimeAsync(100));
    expect(finishEmergency).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("asks on the first press when it would replace something this server still has", async () => {
    containersOnServer = [containerView({ name: "plex" })];
    await open("selection");
    await press(pick("plex"));
    await press(button(en["emergency.step.restore"]));
    expect(restore).not.toHaveBeenCalled();
    expect(screen.getByText(en["emergency.restoreWarn"])).toBeTruthy();
    fireEvent.keyDown(button(en["emergency.restoreAsk"]), { key: "Escape" });
    expect(screen.queryByText(en["emergency.restoreWarn"])).toBeNull();
    expect(restore).not.toHaveBeenCalled();
  });

  it("starts what came back when it is not left stopped", async () => {
    containersOnServer = [gone()];
    vi.useFakeTimers();
    await open("selection");
    fireEvent.click(screen.getByRole("switch", { name: en["restoreWindow.leaveStopped"] }));
    fireEvent.click(button(en["emergency.step.restore"]));
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(restore.mock.calls[0]).toEqual(["sonarr", "latest", true, undefined, false]);
  });

  it("lists and restores from the off-site copies when the local backups are gone", async () => {
    containersOnServer = [gone({ lastBackup: null })];
    vmsOnServer = [vmView({ state: "not-installed", lastBackup: null })];
    setsOnServer = [fileSetView({ path: "", lastBackup: 0 })];
    offsiteOnServer = {
      containers: { sonarr: 1_790_000_000 },
      vms: { win11: 1_790_000_000 },
      fileSets: { Photos: 1_790_000_000 },
      from: { containers: { sonarr: "offsite:a" }, vms: { win11: "offsite:b" }, fileSets: { Photos: "offsite:c" } },
    };
    vi.useFakeTimers();
    await open("selection");
    await act(() => vi.advanceTimersByTimeAsync(100));
    expect(isOn("sonarr")).toBe(true);
    fireEvent.click(button(en["emergency.step.restore"]));
    await act(() => vi.advanceTimersByTimeAsync(30_000));

    expect(restore.mock.calls[0]).toEqual(["sonarr", "latest", true, "offsite:a", true]);
    expect(restoreVM.mock.calls[0]).toEqual(["win11", "latest", true, "offsite:b", true]);
    expect(fileSetSnapshots.mock.calls[0]).toEqual([setsOnServer[0].id, "offsite:c"]);
    expect(restoreFileSet.mock.calls[0]).toEqual([setsOnServer[0].id, "f-new", true, "user/bombvault/restore/Photos", "offsite:c"]);
  });

  it("says why an entry could not come back", async () => {
    containersOnServer = [gone()];
    restore.mockImplementationOnce((name: string) => {
      runsOnServer = [...runsOnServer, finishedRun("restore", "container", name, "the target folder is full")];
      return Promise.resolve({ ok: true, started: true });
    });
    vi.useFakeTimers();
    await open("selection");
    fireEvent.click(button(en["emergency.step.restore"]));
    await act(() => vi.advanceTimersByTimeAsync(30_000));
    expect(screen.getByTestId("emergency-run").textContent).toContain("the target folder is full");
  });

  it("asks where the backups are only when both the local ones and a copy hold something", async () => {
    containersOnServer = [gone()];
    offsiteOnServer = { ...NOTHING_OFFSITE, fileSets: { Photos: 1_790_000_000 }, from: { ...NOTHING_OFFSITE.from, fileSets: { Photos: "offsite:c" } } };
    await open("selection");
    expect(screen.getByRole("tab", { name: en["source.local"] }).getAttribute("aria-selected")).toBe("true");
    expect(isOn("sonarr")).toBe(true);
    cleanup();

    offsiteOnServer = NOTHING_OFFSITE;
    await open("selection");
    expect(isOn("sonarr")).toBe(true);
    expect(screen.queryByRole("tab", { name: en["source.local"] })).toBeNull();
  });

  it("brings back as plain files what a copy holds and nothing can recreate", async () => {
    offsiteOnServer = {
      ...NOTHING_OFFSITE,
      containers: { nextcloud: 1_790_000_000 },
      from: { ...NOTHING_OFFSITE.from, containers: { nextcloud: "offsite:a" } },
    };
    vi.useFakeTimers();
    await open("selection");
    await act(() => vi.advanceTimersByTimeAsync(100));
    expect(screen.getByText(en["emergency.filesOnly"])).toBeTruthy();
    expect(isOn("nextcloud")).toBe(true);
    fireEvent.click(button(en["emergency.step.restore"]));
    await act(() => vi.advanceTimersByTimeAsync(30_000));

    expect(openOffsiteCopy.mock.calls[0]).toEqual(["containers", "offsite:a"]);
    expect(foreignRestore.mock.calls[0][0]).toMatchObject({
      session: "copy-1",
      domain: "containers",
      item: "nextcloud",
      snapshot: "latest",
      confirm: true,
      target: "user/bombvault/restore/nextcloud",
      toFolder: true,
    });
    expect(restore).not.toHaveBeenCalled();
  });

  it("holds the page and the window while it runs, keeps what has not started, and can stop", async () => {
    containersOnServer = [gone(), gone({ name: "radarr" }), gone({ name: "lidarr" })];
    vi.useFakeTimers();
    await open("selection");
    fireEvent.click(button(en["emergency.step.restore"]));
    await act(() => vi.advanceTimersByTimeAsync(0));

    const leaving = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(leaving);
    expect(leaving.defaultPrevented).toBe(true);
    expect(JSON.parse(localStorage.getItem("bv-restore-many-left") ?? "{}").names).toEqual(["radarr", "lidarr"]);

    fireEvent.keyDown(document, { key: "Escape" });
    expect(document.body.textContent).toContain(en["restoreMany.held"].replace("{stop}", en["restoreMany.stop"]));
    expect(onClose).not.toHaveBeenCalled();

    await act(() => vi.advanceTimersByTimeAsync(1_000));
    fireEvent.click(button(en["restoreMany.stop"]));
    await act(() => vi.advanceTimersByTimeAsync(30_000));
    expect(restore.mock.calls.length).toBeLessThan(3);
    expect(document.body.textContent).toContain(countText(en["restoreMany.notStarted"], "en", 3 - restore.mock.calls.length).replace("{n}", String(3 - restore.mock.calls.length)));
    expect(localStorage.getItem("bv-restore-many-left")).toBeNull();
    const after = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(after);
    expect(after.defaultPrevented).toBe(false);
  });

  it("starts nothing more once it is left inside the app, and keeps what never started", async () => {
    containersOnServer = [gone(), gone({ name: "radarr" }), gone({ name: "lidarr" })];
    vi.useFakeTimers();
    await open("selection");
    fireEvent.click(button(en["emergency.step.restore"]));
    await act(() => vi.advanceTimersByTimeAsync(0));
    cleanup();
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(restore.mock.calls.map((c) => c[0])).toEqual(["sonarr"]);
    expect(JSON.parse(localStorage.getItem("bv-restore-many-left") ?? "{}").names).toEqual(["radarr", "lidarr"]);
  });

  it("offers the containers Docker refused again without GPU and runtime", async () => {
    containersOnServer = [gone({ name: "plex" }), gone()];
    needsRuntime = ["plex"];
    vi.useFakeTimers();
    await open("selection");
    fireEvent.click(button(en["emergency.step.restore"]));
    await act(() => vi.advanceTimersByTimeAsync(20_000));

    expect(screen.getByText(en["emergency.result"].replace("{ok}", "1").replace("{fail}", "1"))).toBeTruthy();
    expect(document.body.textContent).toContain(en["restore.noRuntimeList"].replace("{names}", "plex"));
    fireEvent.click(button(en["restore.withoutRuntime"]));
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(restore.mock.calls.filter((c) => c[5] === true).map((c) => c[0])).toEqual(["plex"]);
  });
});
