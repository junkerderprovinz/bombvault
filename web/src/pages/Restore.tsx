// The Restore page. Most restores bring one entry back to one moment, so the
// page opens on the entries and the backups of the one that is picked. The
// compose stacks, whose containers come back together, follow, and the rare
// ways, the emergency and the other sources, wait at the bottom.
import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type MouseEvent, type ReactNode } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { EmptyState } from "@glimstone/react/EmptyState";
import { TextButton } from "@glimstone/react/TextButton";

import { BarButton, BulkBar } from "../components/backups/BulkBar";
import { EntryGlyph, KIND_LABEL, KindGlyph, entryName, kindHue } from "../components/backups/kinds";
import { KindTile, TileRow } from "../components/backups/KindTiles";
import { useRowSelection } from "../components/backups/useRowSelection";
import { Button } from "../components/Button";
import { IconArchive, IconDesktop, IconForward, IconSearch, IconSelectAll } from "../components/glyphs";
import { InfoBubble } from "../components/InfoBubble";
import { InstanceWindow } from "./instances/InstanceWindow";
import { IconCheck, IconContainers, IconDownload, IconFleet, IconFolder, IconRecovery, IconRestore } from "../components/navGlyphs";
import { PageAction, PageActions } from "../components/PageActions";
import { PageTitle } from "../components/PageTitle";
import { ProgressBar } from "../components/ProgressBar";
import { AppdataWindow } from "../components/restore/AppdataWindow";
import { BackupRail } from "../components/restore/BackupRail";
import { DefinitionOnly } from "../components/restore/DefinitionOnly";
import { EmergencyScene } from "../components/restore/EmergencyScene";
import { EmergencyWindow } from "../components/restore/EmergencyWindow";
import { FileSearch } from "../components/restore/FileSearch";
import { KeyState } from "../components/restore/KeyState";
import { NotStartedNotice } from "../components/restore/NotStartedNotice";
import { OldFolderWindow } from "../components/restore/OldFolderWindow";
import { RestoreRequests } from "../components/restore/RestoreRequests";
import { PlaceChecks } from "../components/restore/PlaceChecks";
import { RestoreManyWindow } from "../components/restore/RestoreManyWindow";
import { RestoreWindow, type RestoreAsk } from "../components/restore/RestoreWindow";
import { StackWindow, membersLine } from "../components/restore/StackWindow";
import { ToolImportWindow } from "../components/restore/ToolImportWindow";
import { ImageFilesCard } from "../components/disks/ImageFilesCard";
import { RestoreCancelButton } from "../components/RestoreCancelButton";
import { Rows } from "../components/storage/rows";
import {
  getEmergency,
  getSettings,
  listItemRuns,
  listItems,
  listPullSources,
  listSharedOthers,
  openPulledCopy,
  openSharedOther,
  openedAsPairedPhone,
  type BackupItem,
  type EmergencyState,
  type ForeignInventory,
  type PullSourceView,
  type Run,
  type Settings,
  type SharedOtherServer,
} from "../lib/api";
import { ATTENTION_CHANGED_EVENT } from "../lib/attention";
import { hueVars } from "../lib/appearance";
import { ENTRY_KIND, ENTRY_KINDS, type EntryKind } from "../lib/backupEntry";
import { DISK_IMAGES, entriesOf, entryTarget, isGone, itemId, itemProgressKey, listedItems, stacksOf } from "../lib/backupList";
import { definitionOnly } from "../lib/entry";
import { useT, type TranslationKey } from "../lib/i18n";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { anyActive, useProgress, type ProgressState } from "../lib/progress";
import { formatRecent } from "../lib/reltime";
import { listDiskSets, type DiskSet } from "../lib/disks";
import { joinsMany, leftOut, type LeftOut } from "../lib/restoreMany";
import { findingsOf, parseEmergencyStep, parseEmergencyWay, recommend, recommendationWhy } from "../lib/restorePlan";
import { useToast } from "../lib/toast";
import { useLongPress } from "../lib/useLongPress";
import { useOpenAnomalies } from "../lib/useAnomalies";
import { useOwnLogin } from "../lib/useOwnLogin";
import { leaveLayers } from "../lib/useBackCloses";
import { useEntry } from "../lib/useEntry";
import { useDesktopApp } from "../lib/usePlatform";
import { useTimeline } from "../lib/useTimeline";
import { usePageReturn } from "../lib/useVisibilityGate";
import { Card, hueCounter } from "./settings/shared";
import { EmptyArt } from "../components/emptyArt";

// The tiles stand in the order of the Backups page, with the self-backup last.
const TILE_ORDER: EntryKind[] = ["container", "vm", "flash", "files", "zfs", "config"];

function hasBackups(item: BackupItem): boolean {
  return item.lastBackup > 0;
}

/** When the newest backup of an entry was made, on this computer or on the one
 *  it was recovered from. */
function newestBackup(item: BackupItem): number {
  return item.lastBackup || (item.heldBackup?.at ?? 0);
}

const LEFT_OUT_TIP: Record<LeftOut, TranslationKey> = {
  zfs: "restoreMany.leftOut.zfs",
  config: "restoreMany.leftOut.config",
};

/**
 * EntryPick is one entry of the list. A click opens its backups below the
 * list; Ctrl+click, Shift+click or a long press pick it for a restore together
 * with others, as rows are picked on the Backups page. While entries are being
 * picked a plain click or Space picks it, and a picked entry shows a check in
 * place of its glyph.
 */
function EntryPick({
  item,
  open,
  chosen,
  selecting,
  onClick,
  onLongPress,
}: {
  item: BackupItem;
  /** Its backups stand below the list. */
  open: boolean;
  chosen: boolean;
  selecting: boolean;
  onClick: (e: MouseEvent) => void;
  onLongPress: () => void;
}) {
  const { t, lang } = useT();
  const press = useLongPress(onLongPress);
  const joins = joinsMany(item);
  const out = leftOut(item.kind);
  const name = entryName(item, t);
  const lit = open || chosen;
  return (
    <li
      style={hueVars(kindHue(item.kind)) as CSSProperties}
      data-picked={lit || undefined}
      className="glim-hue relative min-w-0 pointer-coarse:select-none pointer-coarse:[-webkit-touch-callout:none]"
    >
      <button
        type="button"
        role={selecting ? "checkbox" : undefined}
        aria-checked={selecting ? chosen : undefined}
        aria-expanded={selecting ? undefined : open}
        disabled={!hasBackups(item) || (selecting && !joins)}
        onClick={(e) => {
          if (!press.took()) onClick(e);
        }}
        // Shift+click would otherwise mark the text between the two rows.
        onMouseDown={(e) => {
          if (e.shiftKey) e.preventDefault();
        }}
        {...(joins ? press.handlers : {})}
        className={`flex w-full items-center gap-3 rounded-control p-2 text-start transition-colors disabled:text-off ${
          lit ? "bg-accentSoft" : "enabled:hover:bg-hover"
        }${selecting && out ? " pe-9" : ""}`}
      >
        <span
          className="glim-row-glyph flex h-9 w-9 flex-none items-center justify-center rounded-control bg-stone-surface2 [&_svg]:h-[18px] [&_svg]:w-[18px]"
        >
          {chosen ? <IconCheck /> : <EntryGlyph item={item} />}
        </span>
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-sm font-semibold text-stone-text">{name}</span>
          <span className={`truncate text-xs ${lit ? "text-stone-textSub" : "text-stone-textMuted"}`}>
            {hasBackups(item)
              ? t("restorePage.newest").replace("{when}", () => formatRecent(item.lastBackup, lang))
              : t("restorePage.none")}
          </span>
        </span>
      </button>
      {selecting && out && hasBackups(item) && (
        <span className="absolute end-2 top-1/2 flex -translate-y-1/2">
          <InfoBubble tip={t(LEFT_OUT_TIP[out])} />
        </span>
      )}
    </li>
  );
}

/** EntryRestore reads what the window needs to know about the entry, which
 *  the list of all entries does not carry. The window opens while it reads. */
function EntryRestore({
  item,
  name,
  timeline,
  ask,
  onClose,
}: {
  item: BackupItem;
  name: string;
  timeline: Parameters<typeof RestoreWindow>[0]["timeline"];
  ask: RestoreAsk;
  onClose: () => void;
}) {
  const { t } = useT();
  const { entry, status } = useEntry(item.kind, item.key);
  if (entry || status === "loading") {
    return <RestoreWindow item={item} entry={entry} name={name} timeline={timeline} ask={ask} onClose={onClose} />;
  }
  return (
    <InstanceWindow
      title={t("entry.restore.title").replace("{name}", () => name)}
      onClose={onClose}
      footer={<Button label={t("common.close")} labelKey="common.close" tone="accent" onClick={onClose} />}
    >
      <p className="text-sm text-statusWarn">{t(status === "missing" ? "entry.missing" : "backups.loadFailed")}</p>
    </InstanceWindow>
  );
}

// As many runs as the page of an entry reads, so both find the same newest backup.
const RUN_LIMIT = 120;

/**
 * useNewestBackup reads the newest backup run of a container whose timeline
 * came back empty: one that saved the definition alone has no snapshot for a
 * storage location to list. It is undefined while that is not known yet and
 * null for an entry it is not asked for or that has no such run.
 */
function useNewestBackup(item: BackupItem, emptyTimeline: boolean): Run | null | undefined {
  const asks = emptyTimeline && item.kind === "container";
  const [newest, setNewest] = useState<Run | null | undefined>(undefined);
  useEffect(() => {
    if (!asks) return;
    let alive = true;
    listItemRuns(item.kind, item.key, RUN_LIMIT)
      .then((res) => res.runs?.find((run) => run.kind === "backup" && run.status === "success") ?? null)
      .catch(() => null)
      .then((run) => {
        if (alive) setNewest(run);
      });
    return () => {
      alive = false;
    };
  }, [asks, item.kind, item.key]);
  return asks ? newest : null;
}

/** The backups of the picked entry, and the window a restore of one opens. */
function PickedEntry({
  item,
  reveal,
  hueIndex,
}: {
  item: BackupItem;
  /** The entry was picked by hand, so its card comes into view. */
  reveal: boolean;
  hueIndex: number;
}) {
  const { t, lang } = useT();
  const navigate = useNavigate();
  const { list: openFindings } = useOpenAnomalies();
  const name = entryName(item, t);
  const domain = ENTRY_KIND[item.kind].timelineDomain;
  const read = useTimeline(domain, item.key, true);
  const timeline = useMemo(() => ({ ...read, domain }), [read, domain]);
  const { rows, loading, error } = read;
  const newestBackup = useNewestBackup(item, !loading && error === null && read.places.length > 0 && rows.length === 0);
  const findings = useMemo(() => findingsOf(openFindings, item.kind, item.key), [openFindings, item.kind, item.key]);
  const recommendation = useMemo(() => recommend(rows, findings), [rows, findings]);
  const [pick, setPick] = useState<string | null>(null);
  const [opened, setOpened] = useState<RestoreAsk | null>(null);
  const card = useRef<HTMLDivElement>(null);

  const picked = rows.findIndex((row) => row.key === pick);
  const chosen = picked >= 0 ? picked : recommendation.index;

  // jsdom has no layout to scroll.
  useEffect(() => {
    if (reveal) card.current?.scrollIntoView?.({ block: "nearest", behavior: "smooth" });
  }, [reveal]);

  return (
    <div ref={card}>
      <Card
        title={name}
        hueIndex={hueIndex}
        foot={
          <Button
            label={t("restorePage.openEntry")}
            labelKey={null}
            glyph={<IconArchive />}
            tone="subtle"
            onClick={() => navigate(entryTarget(item))}
          />
        }
      >
        {loading && <p className="text-sm text-stone-textMuted">{t("common.loadingBackups")}</p>}
        {error !== null && <p className="text-sm text-statusFail">{error || t("common.loadBackupsFailed")}</p>}
        {!loading && error === null && rows.length === 0 && (
          read.places.some((p) => p.state === "unreadable") ? (
            <EmptyState nested glyph={<EmptyArt name="unreadable" />} title={t("restorePage.placeUnreadable")} />
          ) : newestBackup === undefined ? null : newestBackup !== null && definitionOnly(newestBackup) ? (
            <DefinitionOnly name={item.key} gone={isGone(item)} newest={newestBackup} t={t} />
          ) : (
            <EmptyState
              nested
              art="empty-backups"
              title={t(read.places.every((p) => p.state === "read") ? "restoreWindow.noBackup" : "restorePage.noneReadYet")}
            />
          )
        )}
        {rows.length > 0 && (
          <BackupRail
            timeline={timeline}
            recommendation={recommendation}
            chosen={chosen}
            why={recommendationWhy(recommendation, t, lang)}
            onChoose={(i) => setPick(rows[i].key)}
            onRestore={(i) => setOpened({ snapshot: rows[i].key })}
          />
        )}
        <PlaceChecks timeline={timeline} />
      </Card>
      {opened && (
        <EntryRestore
          key={opened.snapshot}
          item={item}
          name={name}
          timeline={timeline}
          ask={opened}
          onClose={() => setOpened(null)}
        />
      )}
    </div>
  );
}

/** The restore window on a backup a file search found. A backup that lies only
 *  at a place the timeline reads on request is read for it. */
function FoundRestore({ item, ask, onClose }: { item: BackupItem; ask: RestoreAsk; onClose: () => void }) {
  const { t } = useT();
  const domain = ENTRY_KIND[item.kind].timelineDomain;
  const read = useTimeline(domain, item.key, true);
  const timeline = useMemo(() => ({ ...read, domain }), [read, domain]);
  const { places, loadPlace } = read;
  const unread = places.some((p) => p.place === ask.place && p.state === "unchecked");
  useEffect(() => {
    if (unread && ask.place) void loadPlace(ask.place);
  }, [unread, ask.place, loadPlace]);
  return <EntryRestore item={item} name={entryName(item, t)} timeline={timeline} ask={ask} onClose={onClose} />;
}

/** The restores that run, each with its progress and the way to stop it. */
function RunningCard({
  running,
  nameOf,
  hueIndex,
}: {
  running: [string, ProgressState][];
  nameOf: (key: string) => string;
  hueIndex: number;
}) {
  const { t } = useT();
  return (
    <Card title={t("restorePage.running")} hueIndex={hueIndex}>
      <Rows>
        {running.map(([key, state]) => (
          <div key={key} data-testid="running-restore" className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3 first:pt-0 last:pb-0">
            <span className="flex h-9 w-9 flex-none items-center justify-center rounded-control bg-stone-surface2 text-accentGlyph [&_svg]:h-[18px] [&_svg]:w-[18px]">
              <IconRestore />
            </span>
            <span className="flex min-w-40 flex-1 flex-col gap-1.5">
              <span className="text-sm font-semibold text-stone-text wrap-anywhere">
                {t("restorePage.restoring").replace("{name}", () => nameOf(key))}
              </span>
              <ProgressBar percent={state.percent} active inline />
            </span>
            <span className="text-sm tabular-nums text-stone-textSub">{Math.round(state.percent)} %</span>
            <RestoreCancelButton cancelKey={key} inPlace name={nameOf(key)} t={t} />
          </div>
        ))}
      </Rows>
    </Card>
  );
}

/** One of the rare ways to restore, as a row that opens its window. */
function Way({
  glyph,
  name,
  sub,
  warn = false,
  onOpen,
  newId,
}: {
  glyph: ReactNode;
  name: string;
  sub: string;
  /** The emergency stands out from the ways that are only rare. */
  warn?: boolean;
  onOpen: () => void;
  /** The change in lib/whatsNew.ts the way is, which puts its dot on it. */
  newId?: string;
}) {
  return (
    <button
      type="button"
      onClick={onOpen}
      data-new={newId}
      className="group flex w-full items-center gap-3.5 rounded-control px-1.5 py-3 text-start transition-colors hover:bg-hover"
    >
      <span
        className={`flex h-9 w-9 flex-none items-center justify-center rounded-control [&_svg]:h-[18px] [&_svg]:w-[18px] ${
          warn ? "bg-statusWarnBg text-statusWarn" : "bg-stone-surface2 text-accentGlyph group-hover:bg-accent group-hover:text-accentContrast"
        }`}
      >
        {glyph}
      </span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="text-sm font-semibold text-stone-text wrap-anywhere">{name}</span>
        <span className="text-xs text-stone-textMuted wrap-anywhere">{sub}</span>
      </span>
      <span className="flex-none text-stone-textMuted rtl:-scale-x-100 [&_svg]:h-3.5 [&_svg]:w-3.5">
        <IconForward />
      </span>
    </button>
  );
}

export function Restore() {
  return useDesktopApp() ? <DesktopRestore /> : <ServerRestore />;
}

/**
 * DesktopRestore is the Restore page of the desktop app: a file found by its
 * name, one of the computer's folder backups, or a disk image to write back.
 * The emergency waits behind one link, for a computer that was lost or set up
 * anew.
 */
function DesktopRestore() {
  const { t, lang } = useT();
  const [params, setParams] = useSearchParams();
  const progress = useProgress();
  const emergency = parseEmergencyStep(params.get("emergency"));
  const navigate = useNavigate();
  const [items, setItems] = useState<BackupItem[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [opened, setOpened] = useState<{ item: BackupItem; ask: RestoreAsk } | null>(null);
  const [oldFolder, setOldFolder] = useState(false);
  const [hostMountRoot, setHostMountRoot] = useState("");
  const [diskSets, setDiskSets] = useState<DiskSet[]>([]);

  useEffect(() => {
    if (DISK_IMAGES) {
      listDiskSets()
        .then((res) => setDiskSets((res.sets ?? []).filter((s) => s.lastImage > 0)))
        .catch(() => undefined);
    }
    getSettings()
      .then((res) => {
        if (res.ok && res.hostMountRoot !== undefined) setHostMountRoot(res.hostMountRoot);
      })
      .catch(() => undefined);
  }, []);

  const load = useCallback(() => {
    listItems()
      .then((res) => {
        if (res.ok) setItems(res.items);
        setFailed(!res.ok);
      })
      .catch(() => setFailed(true));
  }, []);
  useEffect(load, [load]);

  const busy = anyActive(progress).active;
  const wasBusy = useRef(false);
  useEffect(() => {
    if (wasBusy.current && !busy) load();
    wasBusy.current = busy;
  }, [busy, load]);

  const restorable = useMemo(
    () =>
      entriesOf(listedItems(items ?? []))
        .filter((item) => newestBackup(item) > 0)
        .sort((a, b) => entryName(a, t).localeCompare(entryName(b, t), lang)),
    [items, t, lang]
  );
  const running = Object.entries(progress).filter(([, state]) => state.active && !state.finished && state.phase === "restore");
  const runningName = (key: string) => {
    const item = (items ?? []).find((i) => itemProgressKey(i) === key);
    return item ? entryName(item, t) : key.slice(key.indexOf(":") + 1);
  };
  const nextHue = hueCounter();

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle>{t("nav.restore")}</PageTitle>

      {emergency && (
        <EmergencyWindow
          start={emergency}
          way={parseEmergencyWay(params.get("way"))}
          onClose={() => {
            leaveLayers(() => setParams({}, { replace: true }));
            load();
          }}
          onPairing={() => navigate("/settings/pairing?for=emergency", { replace: true })}
          onOldFolder={() => leaveLayers(() => {
            setParams({}, { replace: true });
            setOldFolder(true);
          })}
        />
      )}
      {oldFolder && <OldFolderWindow hostMountRoot={hostMountRoot} onClose={() => setOldFolder(false)} />}
      {opened && <FoundRestore item={opened.item} ask={opened.ask} onClose={() => setOpened(null)} />}
      <NotStartedNotice />

      {failed ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-sm text-statusWarn">{t("backups.loadFailed")}</p>
          <Button label={t("anomaly.retry")} labelKey="anomaly.retry" onClick={load} />
        </div>
      ) : !items ? (
        <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      ) : restorable.length === 0 && diskSets.length === 0 ? (
        <EmptyState art="empty-backups" title={t("desktop.restoreEmpty")} />
      ) : (
        <>
          {running.length > 0 && <RunningCard running={running} nameOf={runningName} hueIndex={nextHue()} />}
          <FileSearch items={items} hueIndex={nextHue()} onOpen={(item, ask) => setOpened({ item, ask })} />
          <Card title={t("desktop.restoreList")} hueIndex={nextHue()}>
            <div data-testid="restore-backups">
              <Rows>
                {restorable.map((item) => (
                  <Way
                    key={itemId(item)}
                    glyph={<EntryGlyph item={item} />}
                    name={entryName(item, t)}
                    sub={t("restorePage.newest").replace("{when}", () => formatRecent(newestBackup(item), lang))}
                    onOpen={() => setOpened({ item, ask: { place: item.heldBackup?.place } })}
                  />
                ))}
                {diskSets.map((set) => (
                  <Way
                    key={`disk:${set.id}`}
                    glyph={<IconDesktop />}
                    name={set.name}
                    sub={t("restorePage.newest").replace("{when}", () => formatRecent(set.lastImage, lang))}
                    onOpen={() => navigate(`/disks/restore?set=${encodeURIComponent(set.id)}&from=restore`)}
                  />
                ))}
              </Rows>
            </div>
          </Card>
          {DISK_IMAGES && <ImageFilesCard hueIndex={nextHue()} />}
        </>
      )}

      <TextButton
        data-emergency-link
        label={t("desktop.emergencyLink")}
        onClick={() => setParams({ emergency: "access" }, { replace: true })}
        className="self-start text-start"
      />
    </div>
  );
}

function ServerRestore() {
  const { t, lang } = useT();
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const emergency = parseEmergencyStep(params.get("emergency"));
  const progress = useProgress();
  const { list: openFindings } = useOpenAnomalies();

  const [items, setItems] = useState<BackupItem[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [kind, setKind] = useState<EntryKind | null>(null);
  const [query, setQuery] = useState("");
  const [pick, setPick] = useState<string | null>(null);
  const [source, setSource] = useState<"oldFolder" | "appdata" | "tools" | null>(null);
  const { push } = useToast();
  // What this server fetched from other instances, one way back per source.
  const [fetched, setFetched] = useState<PullSourceView[]>([]);
  const [fetchedOpen, setFetchedOpen] = useState<{ id: string; name: string; session: string; inventory: ForeignInventory } | null>(null);
  // The other servers whose backups lie in a shared repository with this one's.
  const [others, setOthers] = useState<SharedOtherServer[]>([]);
  const [otherOpen, setOtherOpen] = useState<{ server: SharedOtherServer; session: string; inventory: ForeignInventory } | null>(null);
  const [hostMountRoot, setHostMountRoot] = useState("/host/user");
  const [restoreFolders, setRestoreFolders] = useState<Pick<Settings, "restoreFolder" | "restoreFolders">>();
  const ownLogin = useOwnLogin();
  const [keyState, setKeyState] = useState<EmergencyState | null>(null);
  const [many, setMany] = useState<BackupItem[] | null>(null);
  const [stackOpen, setStackOpen] = useState<string | null>(null);
  const [foundOpen, setFoundOpen] = useState<{ item: BackupItem; ask: RestoreAsk } | null>(null);

  // The emergency window can take a key over or give it back, so the key is
  // read again each time it closes.
  const emergencyOpen = emergency !== null;
  useEffect(() => {
    if (emergencyOpen) return;
    getEmergency()
      .then((res) => {
        if (res.ok && res.emergency) setKeyState(res.emergency);
      })
      .catch(() => undefined);
  }, [emergencyOpen]);

  // The window's URL takes the place of the page's entry and the window holds
  // one above it, so closing steps back over that one and clears the URL in
  // place: the page is left with the one entry it had.
  const openEmergency = () => setParams({ emergency: "access" }, { replace: true });
  function closeEmergency(then?: () => void) {
    leaveLayers(() => {
      setParams({}, { replace: true });
      then?.();
    });
    window.dispatchEvent(new Event(ATTENTION_CHANGED_EVENT));
  }

  useEffect(() => {
    getSettings()
      .then((res) => {
        if (res.ok && res.hostMountRoot) setHostMountRoot(res.hostMountRoot);
        if (res.ok && res.settings) setRestoreFolders(res.settings);
      })
      .catch(() => undefined);
    listPullSources()
      .then((res) => {
        if (res.ok) setFetched((res.sources ?? []).filter((pull) => pull.snapshotsPulled > 0 || pull.lastPullOk === true));
      })
      .catch(() => undefined);
    listSharedOthers()
      .then((res) => {
        if (res.ok) setOthers(res.servers ?? []);
      })
      .catch(() => undefined);
  }, []);

  async function openOther(server: SharedOtherServer) {
    const res = await openSharedOther(server.repo, server.host).catch((err: unknown) => ({
      ok: false,
      error: err instanceof Error ? err.message : String(err),
      session: undefined,
      inventory: undefined,
    }));
    if (!res.ok || !res.session || !res.inventory) {
      push(res.error ?? t("settings.error"), "fail");
      return null;
    }
    const opened = { server, session: res.session, inventory: res.inventory };
    setOtherOpen(opened);
    return opened;
  }
  const otherName = (server: SharedOtherServer) => server.name ?? t("restorePage.unknownServer");
  const otherSub = (server: SharedOtherServer) =>
    [
      t("restorePage.otherServerHost").replace("{host}", () => server.host),
      server.error ?? t("restorePage.otherServerEntries", server.entries),
      server.newest && !server.error ? t("restorePage.otherServerNewest").replace("{when}", () => formatRecent(server.newest ?? 0, lang)) : "",
    ]
      .filter(Boolean)
      .join(" · ");

  async function openFetched(id: string, name: string) {
    const res = await openPulledCopy(id).catch((err: unknown) => ({
      ok: false,
      error: err instanceof Error ? err.message : String(err),
      session: undefined,
      inventory: undefined,
    }));
    if (!res.ok || !res.session || !res.inventory) {
      push(res.error ?? t("settings.error"), "fail");
      return null;
    }
    const opened = { id, name, session: res.session, inventory: res.inventory };
    setFetchedOpen(opened);
    return opened;
  }

  const load = useCallback(() => {
    listItems()
      .then((res) => {
        if (res.ok) setItems(res.items);
        setFailed(!res.ok);
      })
      .catch(() => setFailed(true));
  }, []);
  useEffect(load, [load]);
  // A container removed in another tab is recreated rather than restored.
  usePageReturn(load);

  // A restore can bring an entry back or add a copy, so the list is read
  // again when one ends.
  const busy = anyActive(progress).active;
  const wasBusy = useRef(false);
  useEffect(() => {
    if (wasBusy.current && !busy) load();
    wasBusy.current = busy;
  }, [busy, load]);

  const entries = useMemo(() => {
    const list = entriesOf(listedItems(items ?? []));
    const nameOf = (item: BackupItem) => entryName(item, t);
    return [...list].sort(
      (a, b) => TILE_ORDER.indexOf(a.kind) - TILE_ORDER.indexOf(b.kind) || nameOf(a).localeCompare(nameOf(b), lang)
    );
  }, [items, t, lang]);
  const restorable = entries.filter(hasBackups);
  const stacks = useMemo(() => stacksOf(listedItems(items ?? []), lang), [items, lang]);

  // The page opens on the entry that most likely needs a restore: one whose
  // recommended backup is not its newest.
  const picked =
    restorable.find((item) => itemId(item) === pick) ??
    restorable.find((item) => findingsOf(openFindings, item.kind, item.key).some((a) => a.lastGood !== undefined)) ??
    restorable[0];

  const needle = query.trim().toLowerCase();
  const shown = entries.filter(
    (item) =>
      (kind === null || item.kind === kind) &&
      `${entryName(item, t)} ${t(KIND_LABEL[item.kind])}`.toLowerCase().includes(needle)
  );
  // A stack is made of containers, so it stands with them, and the search
  // finds it by the name of any member.
  const shownStacks =
    kind === null || kind === "container"
      ? stacks.filter((stack) => [stack.project, ...stack.members.map((m) => m.name)].some((name) => name.toLowerCase().includes(needle)))
      : [];
  const joinable = shown.filter(joinsMany).map(itemId);
  const joinableKey = joinable.join(" ");
  const selection = useRowSelection(useMemo(() => (joinableKey === "" ? [] : joinableKey.split(" ")), [joinableKey]));
  const selectStart = useRef<HTMLSpanElement>(null);
  const chosenItems = shown.filter((item) => selection.picked.has(itemId(item)));

  function clickEntry(e: MouseEvent, item: BackupItem) {
    const id = itemId(item);
    const adds = e.ctrlKey || e.metaKey || e.shiftKey;
    if (joinsMany(item) && (selection.selecting || adds)) {
      // The entry opened by hand counts as picked, as the item under the
      // cursor does in a file manager, so a Shift+click reaches from it.
      if (!selection.selecting && pick !== null && picked && joinsMany(picked) && itemId(picked) !== id) selection.set(itemId(picked), true);
      selection.click(e, id);
      return;
    }
    setPick(id);
  }

  const running = Object.entries(progress).filter(([, state]) => state.active && !state.finished && state.phase === "restore");
  const runningName = (key: string) => {
    const item = (items ?? []).find((i) => itemProgressKey(i) === key);
    return item ? entryName(item, t) : key.slice(key.indexOf(":") + 1);
  };

  const nextHue = hueCounter();

  // The imports read a folder anywhere on the host, or create storage
  // locations and sign-ins, which a paired phone does not reach.
  function openImport(which: "appdata" | "tools") {
    if (openedAsPairedPhone()) ownLogin.handled({ code: "own-login-needed" });
    else setSource(which);
  }

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle>{t("nav.restore")}</PageTitle>

      <RestoreRequests t={t} openId={params.get("request")} />

      {emergency && (
        <EmergencyWindow
          start={emergency}
          way={parseEmergencyWay(params.get("way"))}
          onClose={() => closeEmergency()}
          onPairing={() => navigate("/settings/pairing?for=emergency", { replace: true })}
          onOldFolder={() => closeEmergency(() => setSource("oldFolder"))}
        />
      )}
      {source === "oldFolder" && (
        <OldFolderWindow hostMountRoot={hostMountRoot} restoreFolders={restoreFolders} onClose={() => setSource(null)} />
      )}
      {fetchedOpen && (
        <OldFolderWindow
          hostMountRoot={hostMountRoot}
          onClose={() => setFetchedOpen(null)}
          opened={{
            title: t("restorePage.fetched").replace("{name}", () => fetchedOpen.name),
            intro: t("restorePage.fetchedIntro").replaceAll("{name}", () => fetchedOpen.name),
            session: fetchedOpen.session,
            inventory: fetchedOpen.inventory,
            reopen: () => openFetched(fetchedOpen.id, fetchedOpen.name),
          }}
        />
      )}
      {otherOpen && (
        <OldFolderWindow
          hostMountRoot={hostMountRoot}
          onClose={() => setOtherOpen(null)}
          opened={{
            title: t("restorePage.otherServerTitle").replace("{name}", () => otherName(otherOpen.server)),
            intro: t("restorePage.otherServerIntro")
              .replaceAll("{name}", () => otherName(otherOpen.server))
              .replace("{host}", () => otherOpen.server.host),
            session: otherOpen.session,
            inventory: otherOpen.inventory,
            reopen: () => openOther(otherOpen.server),
          }}
        />
      )}
      {source === "appdata" && <AppdataWindow hostMountRoot={hostMountRoot} onClose={() => setSource(null)} />}
      {source === "tools" && <ToolImportWindow hostMountRoot={hostMountRoot} onClose={() => setSource(null)} />}
      {many && <RestoreManyWindow items={many} onClose={() => setMany(null)} />}
      {foundOpen && <FoundRestore item={foundOpen.item} ask={foundOpen.ask} onClose={() => setFoundOpen(null)} />}
      {stackOpen !== null && stacks.length > 0 && (
        <StackWindow stacks={stacks} initial={stackOpen} onClose={() => setStackOpen(null)} onStarted={load} />
      )}
      <NotStartedNotice />
      {ownLogin.dialog}

      {failed ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-sm text-statusWarn">{t("backups.loadFailed")}</p>
          <Button label={t("anomaly.retry")} labelKey="anomaly.retry" onClick={load} />
        </div>
      ) : !items ? (
        <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      ) : (
        <>
          {running.length > 0 && <RunningCard running={running} nameOf={runningName} hueIndex={nextHue()} />}

          {entries.length === 0 ? (
            <EmptyState art="empty-backups" title={t("backups.empty")} />
          ) : (
            <>
              <TileRow label={t("restorePage.tiles")} newId="restore-tiles" chips={false}>
                {ENTRY_KINDS.filter((k) => entries.some((item) => item.kind === k))
                  .sort((a, b) => TILE_ORDER.indexOf(a) - TILE_ORDER.indexOf(b))
                  .map((k) => {
                    const count = restorable.filter((item) => item.kind === k).length;
                    return (
                      <KindTile
                        key={k}
                        on={kind === k}
                        hue={kindHue(k)}
                        glyph={<KindGlyph kind={k} />}
                        label={t(KIND_LABEL[k])}
                        sub={t("restorePage.tileCount", count)}
                        count={count}
                        chip={false}
                        onClick={() => setKind(kind === k ? null : k)}
                      />
                    );
                  })}
              </TileRow>

              {selection.selecting && (
                <BulkBar
                  count={selection.picked.size}
                  allPicked={selection.allPicked}
                  onAll={selection.setAll}
                  onDone={selection.clear}
                  returnFocus={() => selectStart.current?.querySelector("button")?.focus()}
                  t={t}
                >
                  <span data-new-way="restore-many" className="flex">
                    <BarButton label={t("snapshots.restore")} glyph={<IconRestore />} onClick={() => setMany(chosenItems)} wide />
                  </span>
                </BulkBar>
              )}

              <div className="flex flex-col gap-3 glim-card p-4">
                <div className="flex items-center gap-2">
                  <label className="flex h-11 min-w-0 flex-1 items-center gap-2.5 rounded-control bg-stone-surface2 px-3.5 glim-field-focus-within">
                    <span className="shrink-0 text-stone-textMuted [&_svg]:h-[18px] [&_svg]:w-[18px]">
                      <IconSearch />
                    </span>
                    <input
                      type="search"
                      aria-label={t("restorePage.search")}
                      placeholder={t("restorePage.search")}
                      value={query}
                      spellCheck={false}
                      autoComplete="off"
                      onChange={(e) => setQuery(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === "Escape" && query !== "") {
                          e.stopPropagation();
                          setQuery("");
                        }
                      }}
                      className="min-w-0 flex-1 bg-transparent text-base text-stone-text outline-none placeholder:text-fieldPlaceholder"
                    />
                  </label>
                  {!selection.selecting && joinable.length > 1 && (
                    <span ref={selectStart} data-new="restore-many" className="flex">
                      <Button
                        label={t("backups.select")}
                        labelKey={null}
                        glyph={<IconSelectAll />}
                        tone="subtle"
                        hint={t("restoreMany.selectHint")}
                        onClick={() => selection.begin()}
                        className="glim-btn-key"
                      />
                    </span>
                  )}
                </div>
                <ul
                  data-testid="restore-entries"
                  className={`grid grid-cols-[repeat(auto-fill,minmax(230px,1fr))] gap-x-2 gap-y-0.5 max-md:max-h-[312px] max-md:grid-cols-1 max-md:overflow-y-auto ${
                    selection.selecting ? "select-none" : ""
                  }`}
                >
                  {shown.map((item) => {
                    const id = itemId(item);
                    return (
                      <EntryPick
                        key={id}
                        item={item}
                        open={!selection.selecting && picked !== undefined && id === itemId(picked)}
                        chosen={selection.picked.has(id)}
                        selecting={selection.selecting}
                        onClick={(e) => clickEntry(e, item)}
                        onLongPress={() => selection.begin(id)}
                      />
                    );
                  })}
                </ul>
                {shown.length === 0 && <EmptyState nested art="empty" title={t("restorePage.noMatch")} />}
              </div>

              {picked && !selection.selecting && (
                <PickedEntry key={itemId(picked)} item={picked} reveal={pick !== null} hueIndex={nextHue()} />
              )}

              {shownStacks.length > 0 && (
                <Card title={t("stack.title")} hint={t("stack.hint")} hueIndex={nextHue()} newId="restore-stacks">
                  <div data-testid="stacks">
                    <Rows>
                      {shownStacks.map((stack) => (
                        <Way
                          key={stack.project}
                          glyph={<IconContainers />}
                          name={stack.project}
                          sub={membersLine(stack, t)}
                          onOpen={() => setStackOpen(stack.project)}
                        />
                      ))}
                    </Rows>
                  </div>
                </Card>
              )}

              <FileSearch items={items} hueIndex={nextHue()} onOpen={(item, ask) => setFoundOpen({ item, ask })} />
            </>
          )}
        </>
      )}

      <div className="grid gap-6 md:grid-cols-2 md:gap-10">
        <Card title={t("restorePage.emergency")} hueIndex={nextHue()} newId="restore-emergency">
          <EmergencyScene words />
          <KeyState state={keyState} onChanged={setKeyState} />
          <Way
            glyph={<IconRecovery />}
            name={t("restorePage.emergencyWay")}
            sub={t("restorePage.emergencyWayKit")}
            warn
            onOpen={openEmergency}
          />
        </Card>
        <Card title={t("restorePage.otherSources")} hueIndex={nextHue()} newId="restore-fetched">
          <Rows>
            <Way
              glyph={<IconFolder />}
              name={t("restorePage.oldFolder")}
              sub={t("restorePage.oldFolderHint")}
              onOpen={() => setSource("oldFolder")}
            />
            <Way
              glyph={<IconDownload />}
              name={t("recovery.abTitle")}
              sub={t("restorePage.appdataHint")}
              onOpen={() => openImport("appdata")}
            />
            <Way
              glyph={<IconArchive />}
              name={t("toolImport.title")}
              sub={t("toolImport.hint")}
              onOpen={() => openImport("tools")}
              newId="restore-tool-import"
            />
            {fetched.map((pull) => (
              <Way
                key={pull.id}
                glyph={<IconFleet />}
                name={t("restorePage.fetched").replace("{name}", () => pull.name)}
                sub={t("restorePage.fetchedHint")}
                onOpen={() => void openFetched(pull.id, pull.name)}
              />
            ))}
          </Rows>
        </Card>
      </div>

      {others.length > 0 && (
        <Card title={t("restorePage.otherServers")} hint={t("restorePage.otherServersHint")} hueIndex={nextHue()} newId="restore-other-servers">
          <div data-testid="other-servers">
            <Rows>
              {others.map((server) => (
                <Way
                  key={`${server.repo}:${server.host}`}
                  glyph={<IconFleet />}
                  name={otherName(server)}
                  sub={otherSub(server)}
                  onOpen={() => void openOther(server)}
                />
              ))}
            </Rows>
          </div>
        </Card>
      )}

      <PageActions>
        <PageAction
          primary
          label={t("entry.config.startRecovery")}
          glyph={<IconRecovery />}
          onClick={openEmergency}
        />
      </PageActions>
    </div>
  );
}
