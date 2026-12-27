// The second step of the emergency window: what the old backups hold, what of
// it comes back, and the restore itself.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import {
  discoverAll,
  downloadRecoveryKit,
  emergencyOffsiteEntries,
  fileSetSnapshots,
  foreignClose,
  foreignRestore,
  getVMSSH,
  listContainers,
  listFileSets,
  listVMs,
  listZFSDatasets,
  openOffsiteCopy,
  restore,
  restoreFileSet,
  restoreVM,
  type Container,
  type FileSetView,
  type OffsiteEntries,
  type SealedLoss,
  type Settings,
  type VM,
  type ZFSDatasetView,
} from "../../lib/api";
import { fireAndWaitRun } from "../../lib/backupWatch";
import { lossText } from "../../lib/emergency";
import { useT } from "../../lib/i18n";
import { placementChanged } from "../../lib/placementEvents";
import { anyActive, busyPhraseKey, useProgress } from "../../lib/progress";
import { clearNotStarted, DOUBLE_CLICK_MS, holdRunLock, noteNotStarted } from "../../lib/restoreMany";
import { restoreFolderFor } from "../../lib/restorePlan";
import { isRuntimeRefusal } from "../../lib/runReason";
import { useToast } from "../../lib/toast";
import { checkRestoreOnce, restoreBlockReason } from "../../lib/useRestoreCheck";
import { ToggleRow } from "../../pages/settings/shared";
import { KindGlyph } from "../backups/kinds";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { FolderBrowser } from "../FolderBrowser";
import { IconPause } from "../glyphs";
import { IconDownload } from "../navGlyphs";
import { DiscoverFindings } from "../placement/DiscoverFindings";
import { ProgressBar } from "../ProgressBar";
import { isOffsiteSource, SourceToggle, type RepoSource } from "../SourceToggle";
import { Rows, SettingRow } from "../storage/rows";
import { Toggle } from "../Toggle";
import { DumpOnlyRow } from "./DumpOnlyRow";
import { Note, Section } from "./EmergencyParts";
import { RuntimeRetry } from "./RuntimeRetry";

type Found = Awaited<ReturnType<typeof discoverAll>>;

interface Picked {
  kind: "container" | "vm" | "files";
  /** What the restore route takes. */
  id: string;
  name: string;
  /** What the recorded run names the entry by. */
  runTarget: string;
  /** The copy it comes from, undefined for the local repository. */
  source?: string;
  /** Goes into this folder as plain files, without a definition to recreate it. */
  folder?: string;
}

type Outcome = "waiting" | "running" | "done" | "failed";

function PickRow({
  kind,
  name,
  on,
  onToggle,
  children,
}: {
  kind: Picked["kind"];
  name: string;
  on: boolean;
  onToggle: (on: boolean) => void;
  children?: ReactNode;
}) {
  return (
    <div data-testid="emergency-pick" className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
      <div className="flex items-center gap-3">
        <span className="flex h-9 w-9 flex-none items-center justify-center rounded-control bg-stone-surface2 text-accentGlyph [&_svg]:h-[18px] [&_svg]:w-[18px]">
          <KindGlyph kind={kind} />
        </span>
        <span className="min-w-0 flex-1 truncate text-sm font-semibold text-stone-text">{name}</span>
        <Toggle checked={on} onChange={onToggle} label={name} hideLabel />
      </div>
      {children}
    </div>
  );
}

export type RestorePhase = "picking" | "running" | "finished";

export function EmergencyRestore({
  settings,
  hostMountRoot,
  lost,
  withoutSettings,
  footer,
  onPhase,
}: {
  settings: Settings | null;
  hostMountRoot: string;
  /** What the settings restore could not bring over. */
  lost?: SealedLoss;
  /** The old settings did not come back, only the places of the backups. */
  withoutSettings: boolean;
  /** The place in the window's foot for this step's buttons. */
  footer: HTMLElement | null;
  /** Tells the window how far the restore is, which decides how it closes. */
  onPhase: (phase: RestorePhase) => void;
}) {
  const { t, lang } = useT();
  const { push } = useToast();

  const [found, setFound] = useState<Found | null>(null);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState<string | null>(null);
  const [containers, setContainers] = useState<Container[]>([]);
  const [vms, setVMs] = useState<VM[]>([]);
  const [fileSets, setFileSets] = useState<FileSetView[]>([]);
  const [zfsItems, setZFSItems] = useState<ZFSDatasetView[]>([]);
  const [on, setOn] = useState<ReadonlySet<string>>(new Set());
  const [folders, setFolders] = useState<Record<string, string>>({});
  const [keepStopped, setKeepStopped] = useState(true);
  const [vmSsh, setVmSsh] = useState<boolean | null>(null);
  // The local backups may have gone down with the old server. With nothing
  // local the entries come from the off-site copies.
  const [entrySource, setEntrySource] = useState<RepoSource>("local");
  const [offsite, setOffsite] = useState<OffsiteEntries | null>(null);
  const [offsiteError, setOffsiteError] = useState<string | null>(null);
  const [held, setHeld] = useState({ local: false, offsite: false });

  const [queue, setQueue] = useState<Picked[]>([]);
  const [outcomes, setOutcomes] = useState<Record<string, Outcome>>({});
  // Why an entry failed, which is what the person acts on next.
  const [reasons, setReasons] = useState<Record<string, string>>({});
  const [finished, setFinished] = useState(false);
  const [runtimeRefused, setRuntimeRefused] = useState<string[]>([]);
  const [kitError, setKitError] = useState<string | null>(null);
  const [stopAsked, setStopAsked] = useState(false);
  const stopping = useRef(false);
  const startedAt = useRef(0);
  const releaseLock = useRef(() => {});

  const running = anyActive(useProgress());
  const restoring = queue.length > 0 && !finished;
  const fromOffsite = isOffsiteSource(entrySource);

  // The restores run one after the other from this page, so leaving it drops
  // the ones that have not started.
  useEffect(() => {
    if (!restoring) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [restoring]);
  // Leaving the window inside the app stops the queue after the entry that
  // runs, so the Restore page names what was left, as after a reload.
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
      releaseLock.current();
    };
  }, []);

  useEffect(() => {
    // VM restore needs the libvirt SSH link. A missing one is a note, never a lock.
    getVMSSH()
      .then((r) => setVmSsh(r.ok && !!r.host))
      .catch(() => setVmSsh(false));
  }, []);

  const search = useCallback(async () => {
    setSearching(true);
    setSearchError(null);
    try {
      const counts = await discoverAll();
      // A search that failed in one place keeps what it found in the others.
      if (counts.error) setSearchError(/APP_KEY/i.test(counts.error) ? t("emergency.keyRemedy") : counts.error);
      // Before the lists: a folder set only an off-site copy holds gets its row here.
      setOffsiteError(null);
      const copies = await emergencyOffsiteEntries().catch((err: unknown) => ({
        ok: false,
        error: err instanceof Error ? err.message : String(err),
        entries: undefined,
      }));
      if (copies.ok && copies.entries) setOffsite(copies.entries);
      else setOffsiteError(copies.error ?? t("settings.error"));
      const [cs, vs, fs, zs] = await Promise.all([listContainers(), listVMs(), listFileSets(), listZFSDatasets()]);
      const sets = fs.ok ? (fs.fileSets ?? []) : [];
      setContainers(cs.containers ?? []);
      setVMs(vs.vms ?? []);
      setFileSets(sets);
      setZFSItems(zs.ok ? (zs.datasets ?? []) : []);
      // A container or VM this server still has would be replaced, so only the
      // missing ones start switched on. A folder set goes into its own folder.
      const known = {
        containers: new Set((cs.containers ?? []).map((c) => c.name)),
        vms: new Set((vs.vms ?? []).map((v) => v.libvirtName)),
      };
      setOn(
        new Set([
          ...(cs.containers ?? []).filter((c) => !c.installed && !c.dumpOnly && !c.self).map((c) => `container:${c.name}`),
          ...(vs.vms ?? []).filter((v) => v.state === "not-installed").map((v) => `vm:${v.libvirtName}`),
          ...sets.map((s) => `files:${s.id}`),
          ...Object.keys(copies.entries?.containers ?? {})
            .filter((name) => !known.containers.has(name))
            .map((name) => `extract:containers:${name}`),
          ...Object.keys(copies.entries?.vms ?? {})
            .filter((name) => !known.vms.has(name))
            .map((name) => `extract:vms:${name}`),
        ])
      );
      const local =
        (cs.containers ?? []).some((c) => !c.self && !c.dumpOnly && c.lastBackup) ||
        (vs.vms ?? []).some((v) => v.lastBackup) ||
        sets.some((s) => !!s.lastBackup);
      const inCopies = [copies.entries?.containers, copies.entries?.vms, copies.entries?.fileSets].some((names) => Object.keys(names ?? {}).length > 0);
      setHeld({ local, offsite: inCopies });
      if (!local && inCopies) setEntrySource("offsite");
      setFound(counts);
      if (counts.paused.length > 0 || counts.leftOpen.length > 0) placementChanged();
    } catch (err) {
      setSearchError(err instanceof Error ? err.message : String(err));
    } finally {
      setSearching(false);
    }
  }, [t]);

  const searched = useRef(false);
  useEffect(() => {
    if (searched.current) return;
    searched.current = true;
    void search();
  }, [search]);

  // A list dates its entries from the local repositories, so an off-site copy
  // says for itself what it holds.
  const inOffsite = (held: Record<string, number> | undefined, name: string) => (held?.[name] ?? 0) > 0;
  const restorable = containers.filter((c) =>
    c.self ? false : fromOffsite ? inOffsite(offsite?.containers, c.name) : !c.dumpOnly && c.lastBackup
  );
  const dumpOnly = fromOffsite ? [] : containers.filter((c) => c.dumpOnly);
  const backedUpVMs = vms.filter((v) => (fromOffsite ? inOffsite(offsite?.vms, v.libvirtName) : v.lastBackup));
  // A set that only a copy holds has nothing to offer from here.
  const shownSets = fromOffsite ? fileSets.filter((s) => inOffsite(offsite?.fileSets, s.name)) : fileSets.filter((s) => s.lastBackup || !inOffsite(offsite?.fileSets, s.name));
  // The copy that holds an entry's newest snapshot, whichever of several it is.
  const copyOf = (held: Record<string, string> | undefined, name: string) => (fromOffsite ? (held?.[name] ?? entrySource) : undefined);
  const filesOnly = fromOffsite
    ? [
        ...Object.keys(offsite?.containers ?? {})
          .filter((name) => !containers.some((c) => c.name === name))
          .map((name) => ({ domain: "containers" as const, name })),
        ...Object.keys(offsite?.vms ?? {})
          .filter((name) => !vms.some((v) => v.libvirtName === name))
          .map((name) => ({ domain: "vms" as const, name })),
      ]
    : [];
  const extractKey = (item: { domain: string; name: string }) => `extract:${item.domain}:${item.name}`;
  const extractFolder = (item: { domain: string; name: string }) =>
    folders[extractKey(item)] ?? (settings ? `${restoreFolderFor(settings, "files")}/${item.name}` : "");
  const folderOf = (set: FileSetView) =>
    folders[set.id] ?? (settings ? `${restoreFolderFor(settings, "files")}/${set.name}` : "");

  const picked: Picked[] = [
    ...restorable
      .filter((c) => on.has(`container:${c.name}`))
      .map((c) => ({ kind: "container" as const, id: c.name, name: c.name, runTarget: c.name, source: copyOf(offsite?.from.containers, c.name) })),
    // The host and the recorded run know a VM by its libvirt name.
    ...backedUpVMs
      .filter((v) => on.has(`vm:${v.libvirtName}`))
      .map((v) => ({ kind: "vm" as const, id: v.libvirtName, name: v.name, runTarget: v.libvirtName, source: copyOf(offsite?.from.vms, v.libvirtName) })),
    ...shownSets
      .filter((s) => on.has(`files:${s.id}`))
      .map((s) => ({ kind: "files" as const, id: s.id, name: s.name, runTarget: s.name, source: copyOf(offsite?.from.fileSets, s.name) })),
    ...filesOnly
      .filter((item) => on.has(extractKey(item)))
      .map((item) => ({
        kind: item.domain === "vms" ? ("vm" as const) : ("container" as const),
        id: item.name,
        name: item.name,
        runTarget: item.name,
        source: copyOf(item.domain === "vms" ? offsite?.from.vms : offsite?.from.containers, item.name),
        folder: extractFolder(item).trim(),
      })),
  ];
  const keyOf = (p: Picked) => `${p.folder === undefined ? "" : "extract:"}${p.kind}:${p.id}`;
  const missingFolder =
    shownSets.some((s) => on.has(`files:${s.id}`) && folderOf(s).trim() === "") ||
    filesOnly.some((item) => on.has(extractKey(item)) && extractFolder(item).trim() === "");

  function toggle(key: string, next: boolean) {
    setOn((prev) => {
      const set = new Set(prev);
      if (next) set.add(key);
      else set.delete(key);
      return set;
    });
  }

  async function restoreOne(p: Picked): Promise<{ ok: boolean; error?: string }> {
    const matchRun = (r: { domain: string; target: string }) => r.domain === p.kind && r.target === p.runTarget;
    const source = p.source as RepoSource | undefined;
    if (p.folder !== undefined) {
      const domain = p.kind === "vm" ? ("vms" as const) : ("containers" as const);
      const opened = await openOffsiteCopy(domain, source ?? "offsite");
      if (!opened.ok || !opened.session) return { ok: false, error: opened.error ?? t("settings.error") };
      const session = opened.session;
      const choice = { session, domain, toFolder: true };
      try {
        const check = await checkRestoreOnce({ ...choice, kind: "foreign", name: p.id, snapshotId: "latest", targetPath: p.folder });
        const blocked = restoreBlockReason(check, t);
        if (blocked !== undefined) return { ok: false, error: blocked };
        return await fireAndWaitRun({
          kind: "restore",
          matchRun,
          start: () => foreignRestore({ ...choice, item: p.id, snapshot: "latest", confirm: true, target: p.folder }),
          t,
        });
      } finally {
        foreignClose(session).catch(() => undefined);
      }
    }
    if (p.kind === "container") {
      return fireAndWaitRun({ kind: "restore", matchRun, start: () => restore(p.id, "latest", true, source, keepStopped), t });
    }
    if (p.kind === "vm") {
      return fireAndWaitRun({ kind: "restore", matchRun, start: () => restoreVM(p.id, "latest", true, source, keepStopped), t });
    }
    // The files route takes no "latest", so the newest snapshot of the set is
    // looked up when its turn comes.
    const snaps = await fileSetSnapshots(p.id, source);
    const list = snaps.ok ? (snaps.snapshots ?? []) : [];
    if (list.length === 0) return { ok: false, error: snaps.error ?? t("snapshots.none") };
    const latest = list.reduce((a, b) => (new Date(a.time) > new Date(b.time) ? a : b));
    const target = folderOf(fileSets.find((s) => s.id === p.id) as FileSetView).trim();
    const check = await checkRestoreOnce({ kind: "fileSet", name: p.id, snapshotId: latest.id, targetPath: target, source });
    const blocked = restoreBlockReason(check, t);
    if (blocked !== undefined) return { ok: false, error: blocked };
    return fireAndWaitRun({ kind: "restore", matchRun, start: () => restoreFileSet(p.id, latest.id, true, target, source), t });
  }

  // One at a time: each restore waits for the one before it, so the server
  // never turns the next away as already running.
  async function restoreAll() {
    const list = picked;
    setQueue(list);
    setOutcomes(Object.fromEntries(list.map((p) => [keyOf(p), "waiting" as Outcome])));
    setReasons({});
    setFinished(false);
    setRuntimeRefused([]);
    onPhase("running");
    stopping.current = false;
    setStopAsked(false);
    startedAt.current = Date.now();
    releaseLock.current = holdRunLock();
    const refused: string[] = [];
    for (const [i, p] of list.entries()) {
      if (stopping.current) break;
      // Kept for the Restore page, which names them when this page was left.
      noteNotStarted(list.slice(i + 1).map((next) => next.name));
      setOutcomes((prev) => ({ ...prev, [keyOf(p)]: "running" }));
      const res = await restoreOne(p).catch((err: unknown) => ({ ok: false, error: err instanceof Error ? err.message : String(err) }));
      if (gone.current) return;
      setOutcomes((prev) => ({ ...prev, [keyOf(p)]: res.ok ? "done" : "failed" }));
      if (!res.ok && res.error) setReasons((prev) => ({ ...prev, [keyOf(p)]: res.error as string }));
      if (p.kind === "container" && isRuntimeRefusal(res.error)) refused.push(p.id);
    }
    clearNotStarted();
    releaseLock.current();
    setRuntimeRefused(refused);
    setFinished(true);
    onPhase("finished");
  }

  function downloadKit() {
    setKitError(null);
    void downloadRecoveryKit().then((err) => {
      setKitError(err);
      if (err) push(err, "fail");
    });
  }

  const offered = restorable.length + backedUpVMs.length + shownSets.length + filesOnly.length + zfsItems.length + dumpOnly.length;
  const doneCount = queue.filter((p) => outcomes[keyOf(p)] === "done" || outcomes[keyOf(p)] === "failed").length;
  const failedCount = queue.filter((p) => outcomes[keyOf(p)] === "failed").length;
  const leftCount = queue.filter((p) => outcomes[keyOf(p)] === "waiting").length;
  const lostText = lossText(t, lang, lost);
  // Something this server still has gets replaced, so the button asks first.
  const replaces =
    restorable.some((c) => c.installed && on.has(`container:${c.name}`)) ||
    backedUpVMs.some((v) => v.state !== "not-installed" && on.has(`vm:${v.libvirtName}`));

  let button: ReactNode = null;
  if (restoring) {
    button = (
      <Button
        label={t("restoreMany.stop")}
        labelKey={null}
        glyph={<IconPause />}
        tone="subtle"
        disabled={stopAsked}
        hint={t("restoreMany.stopHint")}
        onClick={() => {
          if (Date.now() - startedAt.current < DOUBLE_CLICK_MS) return;
          stopping.current = true;
          setStopAsked(true);
        }}
      />
    );
  } else if (queue.length === 0) {
    const start = {
      label: t("emergency.step.restore"),
      tone: "accent" as const,
      disabled: searching || picked.length === 0 || missingFolder || running.active,
      hint: running.active ? t(busyPhraseKey(running.phase, running.stage)) : undefined,
    };
    button = replaces ? (
      <ConfirmButton
        {...start}
        labelKey="emergency.step.restore"
        question={t("emergency.restoreAsk")}
        warning={t("emergency.restoreWarn")}
        onConfirm={() => void restoreAll()}
      />
    ) : (
      <Button {...start} labelKey="emergency.step.restore" onClick={() => void restoreAll()} />
    );
  }
  const foot = footer && button && createPortal(button, footer);

  if (queue.length > 0) {
    return (
      <>
        <ProgressBar
          percent={(doneCount / queue.length) * 100}
          active={!finished}
          inline
          label={t(finished ? "common.done" : "common.restoring")}
        />
        <ul>
          {queue.map((p) => {
            const outcome = outcomes[keyOf(p)];
            return (
              <li
                key={keyOf(p)}
                data-testid="emergency-run"
                className="flex min-h-11 items-center gap-3 border-t border-stone-border py-2 first:border-t-0"
              >
                <span className="flex h-9 w-9 flex-none items-center justify-center rounded-control bg-stone-surface2 text-accentGlyph [&_svg]:h-[18px] [&_svg]:w-[18px]">
                  <KindGlyph kind={p.kind} />
                </span>
                <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <span className="text-sm text-stone-text wrap-anywhere">{p.name}</span>
                  {reasons[keyOf(p)] && <span className="text-xs leading-relaxed text-stone-textMuted wrap-break-word">{reasons[keyOf(p)]}</span>}
                </span>
                {outcome === "done" ? (
                  <Badge tone="ok">{t("common.done")}</Badge>
                ) : outcome === "failed" ? (
                  <Badge tone="fail">{t("run.statusFailed")}</Badge>
                ) : outcome === "running" ? (
                  <Badge tone="active">{t("run.statusRunning")}</Badge>
                ) : (
                  <Badge tone="neutral">{t("zfs.replica.state.waiting")}</Badge>
                )}
              </li>
            );
          })}
        </ul>
        {finished && (
          <>
            <Note tone={failedCount > 0 ? "warn" : "ok"}>
              {t("emergency.result")
                .replace("{ok}", String(queue.length - failedCount - leftCount))
                .replace("{fail}", String(failedCount))}
              {leftCount > 0 && <> {t("restoreMany.notStarted", leftCount)}</>}
            </Note>
            {runtimeRefused.length > 0 && (
              <RuntimeRetry key={runtimeRefused.join(",")} names={runtimeRefused} leaveStopped={keepStopped} t={t} />
            )}
            <Section title={t("recovery.step5")} hint={t("emergency.kitHint")}>
              <div className="flex flex-wrap items-center gap-3">
                <Button
                  label={t("recovery.kitDownload")}
                  labelKey="recovery.kitDownload"
                  glyph={<IconDownload />}
                  onClick={downloadKit}
                />
                {kitError && <span className="text-xs text-statusFail wrap-break-word">{kitError}</span>}
              </div>
            </Section>
          </>
        )}
        {foot}
      </>
    );
  }

  return (
    <>
      {lostText && <Note tone="warn">{lostText}</Note>}
      {withoutSettings && <Note tone="neutral">{t("emergency.settingsNone")}</Note>}
      {searching && <ProgressBar percent={0} active inline label={t("emergency.searching")} />}
      {found && !searching && offered === 0 && <Note tone="warn">{t("emergency.foundNone")}</Note>}
      {/* The search reads the local folders only, so what it left out says
          nothing about the copies shown here. */}
      {found && !fromOffsite && found.skippedNeedsAction && (
        <Note tone="warn">{t("common.discoverSkipped").replace("{list}", found.skipped.join(", "))}</Note>
      )}
      {found && <DiscoverFindings paused={found.paused} leftOpen={found.leftOpen} directRepos={found.directRepos} />}
      {searchError && !fromOffsite && <Note tone="fail">{searchError}</Note>}
      {!searching && held.local && held.offsite && (
        <SettingRow label={t("emergency.entrySource")}>
          <SourceToggle source={entrySource} onChange={setEntrySource} />
        </SettingRow>
      )}
      {!held.local && offsiteError && <Note tone="fail">{offsiteError}</Note>}
      {(fromOffsite || !held.local) && offsite?.unread && Object.keys(offsite.unread).length > 0 && (
        <Note tone={offered > 0 ? "warn" : "fail"}>{Object.values(offsite.unread).join(" ")}</Note>
      )}

      {restorable.length > 0 && (
        <Section title={t("nav.containers")}>
          <Rows>
            {restorable.map((c) => (
              <PickRow
                key={c.name}
                kind="container"
                name={c.name}
                on={on.has(`container:${c.name}`)}
                onToggle={(v) => toggle(`container:${c.name}`, v)}
              />
            ))}
          </Rows>
        </Section>
      )}
      {backedUpVMs.length > 0 && (
        <Section title={t("nav.vms")}>
          <Rows>
            {backedUpVMs.map((v) => (
              <PickRow
                key={v.libvirtName}
                kind="vm"
                name={v.name}
                on={on.has(`vm:${v.libvirtName}`)}
                onToggle={(next) => toggle(`vm:${v.libvirtName}`, next)}
              />
            ))}
          </Rows>
          {vmSsh === false && <Note tone="warn">{t("recovery.vmSshNote")}</Note>}
        </Section>
      )}
      {shownSets.length > 0 && (
        <Section title={t("nav.files")} hint={t("recovery.filesRestoreHint")}>
          <Rows>
            {shownSets.map((s) => (
              <PickRow key={s.id} kind="files" name={s.name} on={on.has(`files:${s.id}`)} onToggle={(v) => toggle(`files:${s.id}`, v)}>
                {on.has(`files:${s.id}`) && (
                  <FolderBrowser
                    label={t("restore.targetPath")}
                    value={folderOf(s)}
                    hostMountRoot={hostMountRoot}
                    onChange={(v) => setFolders((prev) => ({ ...prev, [s.id]: v }))}
                  />
                )}
              </PickRow>
            ))}
          </Rows>
        </Section>
      )}
      {!searching && filesOnly.length > 0 && (
        <Section title={t("emergency.filesOnly")} hint={t("recovery.filesRestoreHint")}>
          <Note tone="neutral">{t("emergency.filesOnlyHint")}</Note>
          <Rows>
            {filesOnly.map((item) => (
              <PickRow
                key={extractKey(item)}
                kind={item.domain === "vms" ? "vm" : "container"}
                name={item.name}
                on={on.has(extractKey(item))}
                onToggle={(v) => toggle(extractKey(item), v)}
              >
                {on.has(extractKey(item)) && (
                  <FolderBrowser
                    label={t("restore.targetPath")}
                    value={extractFolder(item)}
                    hostMountRoot={hostMountRoot}
                    onChange={(v) => setFolders((prev) => ({ ...prev, [extractKey(item)]: v }))}
                  />
                )}
              </PickRow>
            ))}
          </Rows>
        </Section>
      )}
      {zfsItems.length > 0 && (
        <Note tone="neutral">
          {t("recovery.zfsFound", zfsItems.length)} {t("recovery.zfsRestoreHint")}
        </Note>
      )}
      {dumpOnly.length > 0 && (
        <Section title={t("recovery.dumpOnlyTitle")} hint={t("recovery.dumpOnlyHint")}>
          <Rows>
            {dumpOnly.map((c) => (
              <DumpOnlyRow key={c.name} name={c.name} t={t} otherActive={running.active} />
            ))}
          </Rows>
        </Section>
      )}
      {restorable.length + backedUpVMs.length > 0 && (
        <ToggleRow
          label={t("restoreWindow.leaveStopped")}
          hint={t("emergency.leaveStoppedHint")}
          checked={keepStopped}
          onChange={setKeepStopped}
        />
      )}
      {foot}
    </>
  );
}
