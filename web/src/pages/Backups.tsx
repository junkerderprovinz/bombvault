// The Backups page: everything that is backed up in one list, whatever its
// kind. The tiles choose what the list shows, the bar above it filters, orders
// and searches, and a row says in one status how its entry is doing. Rows can
// be picked like files, and what is picked is acted on together.
import { useCallback, useEffect, useMemo, useRef, useState, type MouseEvent } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { EmptyState } from "@glimstone/react/EmptyState";

import { ActionMenu, type MenuAction, type MenuPlace } from "../components/backups/ActionMenu";
import { MoreMenu } from "../components/backups/MoreMenu";
import { AddWindow } from "../components/backups/AddWindow";
import { CloneCard } from "../components/disks/CloneCard";
import { DiskSets } from "../components/disks/DiskSets";
import { RunLegend } from "../components/glim-local/RunStrip";
import { BackupRow, LIST_COLUMNS, LIST_SPAN, SelfRow } from "../components/backups/BackupRow";
import { BarButton, BulkBar } from "../components/backups/BulkBar";
import { KIND_LABEL, KIND_SCHEDULE_LABEL, entryName, tileLabel } from "../components/backups/kinds";
import { KindTiles } from "../components/backups/KindTiles";
import { ListBar } from "../components/backups/ListBar";
import { NodeSections } from "../components/backups/NodeSections";
import { BatchNote, DumpIntro, ZFSDownNote } from "../components/backups/ListNotes";
import { useBulkActions } from "../components/backups/useBulkActions";
import { useReplicateAll } from "../components/backups/useReplicateAll";
import { useRowSelection } from "../components/backups/useRowSelection";
import { ZFSConnectionWindow } from "../components/backups/ZFSConnectionWindow";
import { AppImageCard } from "../components/AppImageCard";
import { acknowledgeStop, stopAsk } from "../components/BackupButton";
import { Button } from "../components/Button";
import { useScheduleSentence } from "../components/EffectiveScheduleLine";
import { IconClearSelection, IconEye, IconPause, IconSearch, IconSelectAll } from "../components/glyphs";
import { InfoBubble } from "../components/InfoBubble";
import { IconAdd, IconBackupNow, IconClose, IconSchedules, IconSync, IconZFS } from "../components/navGlyphs";
import { PageAction, PageActions } from "../components/PageActions";
import { PageTitle } from "../components/PageTitle";
import { zfsReaches } from "../components/zfs/ZFSConnectionCard";
import { Card } from "./settings/shared";
import {
  discoverAll,
  getSettings,
  listItems,
  openedAsPairedPhone,
  zfsConnection,
  type BackupItem,
  type ListItemsResponse,
  type Settings,
  type ZFSConnectionResult,
} from "../lib/api";
import { ENTRY_KIND, type EntryKind } from "../lib/backupEntry";
import {
  DISK_IMAGES,
  NOT_INSTALLED,
  TILE_KINDS,
  addStart,
  canBackUp,
  entriesOf,
  entryTarget,
  filterEntries,
  inSchedule,
  isGone,
  itemId,
  itemProgressKey,
  itemReplicaKey,
  listedItems,
  loadListView,
  parseTile,
  runStrip,
  runsNow,
  saveListView,
  showsSelf,
  sortItems,
  tileEntries,
  tilePath,
  type AddedKind,
  type ListView,
  type Tile,
} from "../lib/backupList";
import { introDatabases } from "../lib/dbdump";
import { useT } from "../lib/i18n";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { anyActive, busyPhraseKey, useProgress } from "../lib/progress";
import { startFullBackup } from "../lib/entryBackup";
import { useToast } from "../lib/toast";
import { useAnomalyItems, useAnomalySummary, useOpenAnomalies } from "../lib/useAnomalies";
import { useLoadMore } from "../lib/useLoadMore";
import { useIsDesktop } from "../lib/useMediaQuery";
import { useAndroid, useDesktopApp, useSandboxed } from "../lib/usePlatform";
import { useNodes } from "../lib/useNodes";
import { usePageReturn } from "../lib/useVisibilityGate";
import type { NodeEntryKind } from "../lib/nodeEntries";

const PHONE_ROWS = 20;

// Storage keys keep the bv- prefix, since renaming one resets what every
// browser has stored under it.
const DBDUMP_INTRO_KEY = "bv-dbdump-intro-seen";

function introSeen(): boolean {
  try {
    return localStorage.getItem(DBDUMP_INTRO_KEY) === "1";
  } catch {
    // Without storage the note shows again, which is the harmless way to be wrong.
    return false;
  }
}

function kindsEnabled(settings: Settings | null): Partial<Record<EntryKind, boolean>> {
  if (!settings) return {};
  return {
    container: settings.containersEnabled,
    vm: settings.vmsEnabled,
    flash: settings.flashEnabled,
    files: settings.filesEnabled,
    zfs: settings.zfsEnabled,
    config: settings.configEnabled,
  };
}

export function Backups() {
  const { t, lang } = useT();
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const isDesktop = useIsDesktop();
  // The desktop app backs up folders and whole disks alone, so there is no
  // kind to pick between.
  const desktopApp = useDesktopApp();
  const sandboxed = useSandboxed();
  const phone = useAndroid();
  const { push } = useToast();
  const progress = useProgress();
  const anomalies = useAnomalyItems();
  const anomalyEnabled = useAnomalySummary().summary?.enabled ?? false;
  const { byRunId } = useOpenAnomalies();
  const sentence = useScheduleSentence();
  const { nodes } = useNodes();

  const [list, setList] = useState<ListItemsResponse | null>(null);
  const [failed, setFailed] = useState(false);
  const [settings, setSettings] = useState<Settings | null>(null);
  const [host, setHost] = useState({ mountRoot: "", sourceRoot: "" });
  const [view, setView] = useState(loadListView);
  const [query, setQuery] = useState("");
  const [discovering, setDiscovering] = useState(false);
  const [starting, setStarting] = useState(false);
  const [introDismissed, setIntroDismissed] = useState(introSeen);
  const [rowMenu, setRowMenu] = useState<{ place: MenuPlace; id: string } | null>(null);
  const [adding, setAdding] = useState<AddedKind | "choose" | null>(null);
  const [zfsOpen, setZfsOpen] = useState(false);
  const [zfsDown, setZfsDown] = useState<ZFSConnectionResult | null>(null);

  // The desktop app's first start sends a new computer here to add its first
  // folder. The address drops the ask, so a reload does not open it again.
  useEffect(() => {
    if (params.get("add") !== "files") return;
    setAdding("files");
    setParams(
      (next) => {
        next.delete("add");
        return next;
      },
      { replace: true },
    );
  }, [params, setParams]);

  // Only the newest read may land, or a slow answer would bring back a list
  // that a later one has already replaced.
  const read = useRef(0);
  const load = useCallback(() => {
    const n = ++read.current;
    return listItems()
      .then((res) => {
        if (n !== read.current) return;
        if (res.ok) setList(res);
        setFailed(!res.ok);
      })
      .catch(() => {
        if (n === read.current) setFailed(true);
      });
  }, []);

  useEffect(() => {
    void load();
    getSettings()
      .then((res) => {
        if (res.ok && res.settings) setSettings(res.settings);
        if (res.hostMountRoot) setHost({ mountRoot: res.hostMountRoot, sourceRoot: res.hostSourceRoot ?? res.hostMountRoot });
      })
      .catch(() => undefined);
  }, [load]);

  // The list changes when a run ends and not in between, so it is read again
  // then and never on a timer: listing the VMs costs the server a round trip
  // to libvirt.
  const running = anyActive(progress);
  const addButton = useRef<HTMLSpanElement>(null);
  const wasBusy = useRef(false);
  useEffect(() => {
    if (wasBusy.current && !running.active) void load();
    wasBusy.current = running.active;
  }, [running.active, load]);

  // A container removed in another tab reaches Not installed without a reload.
  usePageReturn(load);

  // A replica run reports apart from the backups and ends the same way, so
  // the list is read again when the last one does.
  const replicating = Object.entries(progress).some(([key, state]) => key.startsWith("zfs-replica:") && state.active);
  const wasReplicating = useRef(false);
  useEffect(() => {
    if (wasReplicating.current && !replicating) void load();
    wasReplicating.current = replicating;
  }, [replicating, load]);

  const items = useMemo(() => listedItems(list?.items ?? []), [list]);
  const entries = useMemo(() => entriesOf(items), [items]);
  const self = items.find((item) => item.self);
  const enabled = kindsEnabled(settings);

  const gone = entries.filter(isGone).length;
  const tiles: { tile: Tile; count: number }[] = [
    { tile: "all", count: entries.length },
    ...TILE_KINDS.filter((kind) => enabled[kind] || entries.some((item) => item.kind === kind)).map((kind) => ({
      tile: kind,
      count: tileEntries(entries, kind).length,
    })),
    ...(gone > 0 ? [{ tile: NOT_INSTALLED, count: gone } as const] : []),
  ];
  const asked = parseTile(params.get("kind"));
  const tile = tiles.some((x) => x.tile === asked) ? asked : "all";

  const shown = useMemo(() => {
    const nameOf = (item: BackupItem) => entryName(item, t);
    const sorted = sortItems(filterEntries(entries, tile, view, query, nameOf), view.sort, {
      nameOf,
      isRunning: (item) => runsNow(progress[itemProgressKey(item)]),
      lang,
    });
    // The programs stand in the first card.
    return [...sorted.filter((item) => item.program), ...sorted.filter((item) => !item.program)];
  }, [entries, tile, view, query, progress, t, lang]);

  const selection = useRowSelection(useMemo(() => shown.map(itemId), [shown]));
  const pickedItems = shown.filter((item) => selection.picked.has(itemId(item)));
  const actions = useBulkActions({ progress, reload: load, push, t });
  const nameOf = (item: BackupItem) => entryName(item, t);
  const zfsEntries = useMemo(() => entries.filter((item) => item.kind === "zfs" && !isGone(item)), [entries]);
  const replicas = useReplicateAll({ items: zfsEntries, progress, push, t });

  // A reload replaces the array, which would send a phone back to its first
  // rows. The key keeps the reader's place until the view itself changes.
  const windowKey = JSON.stringify([isDesktop, tile, view, query]);
  const { visible, showMore, hasMore } = useLoadMore(shown, isDesktop ? Infinity : PHONE_ROWS, windowKey);
  const installed = visible.filter((item) => !isGone(item));
  const notInstalled = visible.filter(isGone);
  const programs = installed.filter((item) => item.program);
  const others = installed.filter((item) => !item.program);
  const onlyPrograms = programs.length > 0 && programs.length === shown.length;
  const cards = programs.length > 0 && !onlyPrograms ? 2 : 1;
  const selfShown = showsSelf(self, tile, view, query) && installed.length === shown.filter((item) => !isGone(item)).length;
  const showIp = view.sort.field === "ip";

  const onContainers = tile === "all" || tile === "container";
  const nodeKinds: NodeEntryKind[] = tile === "all" ? ["container", "files"] : tile === "container" || tile === "files" ? [tile] : [];
  const databases = onContainers
    ? introDatabases(entries.filter((item) => item.kind === "container" && !isGone(item)))
    : [];

  // A connection that is down fails every ZFS entry, so the list of them
  // says so. It is asked again once its window closes.
  const onZFS = tile === "zfs" && !!enabled.zfs;
  useEffect(() => {
    if (!onZFS || zfsOpen) return;
    let alive = true;
    zfsConnection()
      .then((res) => {
        if (alive) setZfsDown(zfsReaches(res) ? null : res);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [onZFS, zfsOpen]);

  function changeView(next: ListView) {
    setView(next);
    saveListView(next);
  }

  function dismissIntro() {
    setIntroDismissed(true);
    try {
      localStorage.setItem(DBDUMP_INTRO_KEY, "1");
    } catch {
      // The note comes back next time.
    }
  }

  async function discover() {
    setDiscovering(true);
    try {
      const found = await discoverAll();
      if (found.skipped.length > 0) {
        push(t("common.discoverSkipped").replace("{list}", found.skipped.join(", ")), "warn");
      }
      const count = found.containers + found.vms + found.files + found.zfs;
      if (found.error) push(found.error, "fail");
      else push(count > 0 ? t("backups.discover.found", count) : t("backups.discover.none"), "success");
      // The count does not say that a rebuilt ZFS item stays off until it was checked.
      if (found.zfs > 0) push(t("zfs.discovered", found.zfs), "success");
      await load();
    } catch (err) {
      push(err instanceof Error ? err.message : t("common.discoverFailed"), "fail");
    } finally {
      setDiscovering(false);
    }
  }

  // On a phone the corner is one tap from the thumb, so it asks first. The
  // phone app backs up no containers.
  const everythingAsk = isDesktop ? {} : { question: t("home.everythingAsk"), warning: phone ? undefined : t("home.everythingWarn") };

  async function backUpEverything() {
    setStarting(true);
    await startFullBackup(push, t);
    setStarting(false);
  }

  // A tile backs up what it shows and the schedule would run.
  async function backUpTile() {
    const scheduled = tileEntries(entries, tile).filter((item) => canBackUp(item) && inSchedule(item));
    if (scheduled.length === 0) {
      push(t("backups.nothingScheduled"), "warn");
      return;
    }
    await actions.backUp(scheduled);
  }

  async function backUpOne(item: BackupItem) {
    if (item.kind === "container") acknowledgeStop();
    await actions.backUpOne(item);
  }

  function openRowMenu(e: MouseEvent, item: BackupItem) {
    setRowMenu({ place: { x: e.clientX, y: e.clientY }, id: itemId(item) });
  }

  // A right click acts on the row, or on the whole selection when the row is
  // part of it.
  function rowMenuActions(item: BackupItem): { heading?: string; actions: MenuAction[] } {
    const id = itemId(item);
    if (selection.picked.has(id) && selection.picked.size > 1) {
      const inPlan = pickedItems.every((it) => it.included);
      return {
        heading: t("zfs.add.selected", pickedItems.length),
        actions: [
          { id: "backup", label: t("containers.backupSelected"), glyph: <IconBackupNow />, onSelect: () => void actions.backUp(pickedItems) },
          inPlan
            ? { id: "pause", label: t("schedule.pause"), glyph: <IconPause />, onSelect: () => void actions.setIncluded(pickedItems, false, nameOf) }
            : { id: "resume", label: t("schedule.resume"), glyph: <IconSchedules />, onSelect: () => void actions.setIncluded(pickedItems, true, nameOf) },
          { id: "clear", label: t("backups.select.clear"), glyph: <IconClearSelection />, onSelect: selection.clear },
        ],
      };
    }
    const live = progress[itemProgressKey(item)];
    const list: MenuAction[] = [];
    if (runsNow(live) && live.phase === "backup") {
      list.push({
        id: "cancel",
        label: t("backup.cancel"),
        glyph: <IconClose />,
        onSelect: () => void actions.cancelBackup(item, nameOf(item)),
        question: t("backup.cancelAsk").replace(/\{name\}/g, () => nameOf(item)),
      });
    } else if (canBackUp(item) && !runsNow(live)) {
      list.push({ id: "backup", label: t("containers.backupNow"), glyph: <IconBackupNow />, onSelect: () => void backUpOne(item), ...stopAsk(item.kind, t) });
    }
    if (ENTRY_KIND[item.kind].setIncluded) {
      list.push(
        item.included
          ? { id: "pause", label: t("schedule.pause"), glyph: <IconPause />, onSelect: () => void actions.setIncluded([item], false, nameOf) }
          : { id: "resume", label: t("schedule.resume"), glyph: <IconSchedules />, onSelect: () => void actions.setIncluded([item], true, nameOf) }
      );
    }
    list.push(
      { id: "open", label: t("instances.open"), glyph: <IconEye />, onSelect: () => navigate(entryTarget(item)) },
      { id: "select", label: t("backups.select"), glyph: <IconSelectAll />, onSelect: () => selection.set(id, true) }
    );
    return { actions: list };
  }

  const moreActions: MenuAction[] = [
    { id: "select", label: t("backups.select"), glyph: <IconSelectAll />, onSelect: () => selection.begin() },
    { id: "discover", label: t("containers.discover"), glyph: <IconSearch />, onSelect: () => void discover() },
    ...(!isDesktop && onZFS && replicas.available
      ? [{ id: "replicate", label: t("zfs.replica.replicateAll"), glyph: <IconSync />, onSelect: () => void replicas.start() }]
      : []),
    ...(enabled.zfs
      ? [{ id: "zfs", label: t("backups.zfsConnection"), glyph: <IconZFS />, onSelect: () => setZfsOpen(true) }]
      : []),
  ];

  // A new entry is picked from the host's folders and pools, which a paired
  // phone does not browse.
  const addWith = openedAsPairedPhone() ? null : addStart(tile, enabled);
  // The ZFS tile's button opens the dataset form, which offers no folder.
  const addsFolder = !!enabled.files && (addWith === "files" || addWith === "choose");
  const busyTitle = running.active ? t(busyPhraseKey(running.phase, running.stage)) : undefined;
  const menuItem = rowMenu && shown.find((item) => itemId(item) === rowMenu.id);
  const menu = menuItem && rowMenuActions(menuItem);

  // An open finding that is more than a note colours the run it was raised on.
  const flagged = (runId: string) => (byRunId.get(runId) ?? []).some((a) => a.severity !== "info");
  const listBox = `@container glim-content-fade${selection.selecting ? " select-none" : ""}`;
  const row = (item: BackupItem) => {
    const id = itemId(item);
    return (
      <BackupRow
        key={id}
        item={item}
        name={nameOf(item)}
        tones={runStrip(item, flagged)}
        progress={progress[itemProgressKey(item)]}
        replicaProgress={progress[itemReplicaKey(item)]}
        anomaly={anomalies.find(item.kind, item.key)}
        anomalyEnabled={anomalyEnabled}
        scheduleSentence={(it) => sentence(it.effectiveSchedule, KIND_SCHEDULE_LABEL[it.kind])}
        picked={selection.picked.has(id)}
        showIp={showIp}
        onClick={(e) => selection.click(e, id)}
        onPick={(on) => selection.set(id, on)}
        onMenu={(e) => openRowMenu(e, item)}
        onLongPress={() => selection.begin(id)}
        t={t}
        lang={lang}
      />
    );
  };

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle>{t("backups.title")}</PageTitle>

      {failed ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-sm text-statusWarn">{t("backups.loadFailed")}</p>
          <Button label={t("anomaly.retry")} labelKey="anomaly.retry" onClick={() => void load()} />
        </div>
      ) : !list ? (
        <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      ) : (
        <>
          {!desktopApp && <KindTiles tiles={tiles} chosen={tile} onChoose={(next) => navigate(tilePath(next), { replace: true })} t={t} />}

          {list.unlisted.length > 0 && (
            <p className="glim-card p-4 text-sm text-statusWarn">
              {t("backups.unlisted").replace(
                "{kinds}",
                new Intl.ListFormat(lang, { type: "conjunction" }).format(list.unlisted.map((kind) => t(KIND_LABEL[kind])))
              )}
            </p>
          )}

          {!introDismissed && databases.length > 0 && <DumpIntro databases={databases} onDismiss={dismissIntro} t={t} />}
          {actions.batch && <BatchNote {...actions.batch} t={t} />}
          {replicas.batch && <BatchNote {...replicas.batch} t={t} />}
          {selection.selecting && (
            <BulkBar count={selection.picked.size} allPicked={selection.allPicked} onAll={selection.setAll} onDone={selection.clear} t={t}>
              <BarButton
                label={t("containers.backupSelected")}
                glyph={<IconBackupNow />}
                onClick={() => void actions.backUp(pickedItems)}
                disabled={actions.busy || running.active}
                title={busyTitle}
              />
              <BarButton
                label={t("schedule.resume")}
                glyph={<IconSchedules />}
                onClick={() => void actions.setIncluded(pickedItems, true, nameOf)}
                disabled={actions.busy}
              />
              <BarButton
                label={t("schedule.pause")}
                glyph={<IconPause />}
                onClick={() => void actions.setIncluded(pickedItems, false, nameOf)}
                disabled={actions.busy}
              />
            </BulkBar>
          )}
          {onZFS && zfsDown && <ZFSDownNote result={zfsDown} onView={() => setZfsOpen(true)} t={t} />}

          {entries.length === 0 && !self ? (
            <EmptyState art="empty-backups" title={t("backups.empty")} />
          ) : (
            <div className="flex flex-col gap-4 md:gap-6">
              <ListBar view={view} onView={changeView} query={query} onQuery={setQuery} t={t} />
              {programs.length > 0 && (
                <Card title={t("nav.programs")} hueIndex={0}>
                  <div className={listBox}>
                    <div className={LIST_COLUMNS}>
                      <ul className={LIST_SPAN}>{programs.map(row)}</ul>
                    </div>
                    {onlyPrograms && <RunLegend />}
                  </div>
                </Card>
              )}
              {!onlyPrograms && (
                <Card title={desktopApp ? tileLabel("files", t) : tile === "all" ? t("backups.allEntries") : tileLabel(tile, t)} hueIndex={cards - 1}>
                  <div className={listBox}>
                    <div className={LIST_COLUMNS}>
                      <ul className={LIST_SPAN}>
                        {others.map(row)}
                        {selfShown && <SelfRow item={self} showIp={showIp} t={t} />}
                      </ul>
                      {notInstalled.length > 0 && (installed.length > 0 || selfShown) && (
                        <div className="col-span-full flex items-center gap-1.5 border-t border-stone-border px-1.5 pb-1.5 pt-4 text-xs font-medium uppercase tracking-wider text-stone-textMuted">
                          <h3>{t("containers.notInstalledTitle")}</h3>
                          <InfoBubble tip={t("backups.notInstalledHint")} />
                        </div>
                      )}
                      <ul className={LIST_SPAN}>{notInstalled.map(row)}</ul>
                    </div>
                    {installed.length > 0 && <RunLegend />}
                    {shown.length === 0 && !selfShown && (
                      <EmptyState nested art="empty" title={t("filter.noMatch")} />
                    )}
                    {hasMore && (
                      <div className="pt-2">
                        <Button
                          label={t("common.loadMore")}
                          labelKey="common.loadMore"
                          tone="subtle"
                          onClick={showMore}
                          className="min-h-11 w-full justify-center"
                        />
                      </div>
                    )}
                  </div>
                </Card>
              )}
            </div>
          )}
          <NodeSections nodes={nodes} kinds={nodeKinds} firstHue={cards} />
          {sandboxed && (
            <AppImageCard dismissKey="flatpak-disks" title={t("disks.sets")} hueIndex={cards}>
              {t("flatpak.disks")}
            </AppImageCard>
          )}
          {desktopApp && DISK_IMAGES && <DiskSets firstHue={cards} />}
          {desktopApp && DISK_IMAGES && <CloneCard hueIndex={cards + 2} />}
        </>
      )}

      {menuItem && menu && rowMenu && (
        <ActionMenu
          label={nameOf(menuItem)}
          heading={menu.heading}
          actions={menu.actions}
          place={rowMenu.place}
          onClose={() => setRowMenu(null)}
        />
      )}
      {adding && (
        <AddWindow
          start={adding}
          enabled={enabled}
          hostMountRoot={host.mountRoot}
          hostRoot={host.sourceRoot}
          anchor={addButton.current}
          onClose={() => setAdding(null)}
          onAdded={() => void load()}
        />
      )}
      {zfsOpen && <ZFSConnectionWindow onClose={() => setZfsOpen(false)} />}

      {list && !failed && (
        <PageActions>
          <MoreMenu
            page
            label={t("nav.more")}
            actions={moreActions}
            newId="backups-actions"
            busy={discovering}
            title={discovering ? t("containers.discovering") : undefined}
          />
          {tile === "all" ? (
            <PageAction
              label={t("backups.backUpEverything")}
              glyph={<IconBackupNow />}
              onClick={() => void backUpEverything()}
              disabled={starting || running.active}
              title={busyTitle}
              {...everythingAsk}
            />
          ) : (
            tile !== NOT_INSTALLED && (
              <PageAction
                label={t("files.backupAll")}
                glyph={<IconBackupNow />}
                onClick={() => void backUpTile()}
                disabled={actions.busy || running.active}
                title={busyTitle}
              />
            )
          )}
          {isDesktop && onZFS && replicas.available && (
            <span data-new="zfs-replicate-all" className="flex">
              <PageAction
                label={t("zfs.replica.replicateAll")}
                glyph={<IconSync />}
                onClick={() => void replicas.start()}
                disabled={replicas.busy || actions.busy || running.active}
                title={busyTitle}
              />
            </span>
          )}
          {addWith && (
            <span ref={addButton} data-new-way={addsFolder ? "add-entry" : undefined} className="flex">
              <PageAction
                primary
                label={t(tile === "files" ? "backups.addFolder" : tile === "zfs" ? "backups.addDataset" : "folders.add")}
                glyph={<IconAdd />}
                onClick={() => setAdding(addWith)}
              />
            </span>
          )}
        </PageActions>
      )}
    </div>
  );
}
