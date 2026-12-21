import { useRetryForRun } from "../restore/RetryFailed";
import { offersSnapshotActions } from "../../lib/runActions";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import {
  answerLost,
  checkDomain,
  getSettings,
  listSnapshotFiles,
  listSnapshotFilesFileSet,
  openedAsPairedPhone,
  restoreContainerFiles,
  restoreFileSetFiles,
} from "../../lib/api";
import type { FileEntry, Run } from "../../lib/api";
import { useT } from "../../lib/i18n";
import type { TranslationKey } from "../../lib/i18n";
import { humanBytes } from "../../lib/forecast";
import { formatClockTime, formatDuration, formatTs } from "../../lib/reltime";
import { isWarningNote } from "../../lib/runReason";
import { ErrorExplanation } from "../ErrorExplanation";
import { runTargetText, statusLabel, statusTone } from "../../lib/runDisplay";
import { runKindLabel } from "../../lib/runKind";
import { buildLogLines, formatLogDate } from "../../lib/activityLog";
import type { LogLine, ResolveName } from "../../lib/activityLog";
import { useProgress } from "../../lib/progress";
import type { ProgressMap } from "../../lib/progress";
import { useVisibilityGate } from "../../lib/useVisibilityGate";
import { loadErrorMessage } from "../../lib/errors";
import { useIsDesktop } from "../../lib/useMediaQuery";
import { runRestorePath } from "../../lib/restoreRequest";
import { phoneRestoreFolder, restoreFolderFor } from "../../lib/restorePlan";
import { AnomalyWindow } from "../anomalies/AnomalyWindow";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { CheckDraw } from "../CheckDraw";
import { colorFor, glyphFor, glyphLabelKey } from "../ActivityLog";
import { ProgressBar } from "../ProgressBar";
import { IconClose } from "../navGlyphs";
import { SnapshotFileTree } from "../SnapshotFileTree";
import { Rows, SettingRow } from "../storage/rows";
import { CopyWaitsLink } from "../storage/CopyDecision";
import { BottomSheet, type BottomSheetProps } from "./BottomSheet";
import { SheetFoot } from "./SheetFoot";

// RunDetailSheet; the run's details: a full-screen sheet on a phone and a
// window over the page at desktop widths, with the same content in both.
//
// Hosted component-locally by whichever surface owns the run row (the
// container/file-set surfaces, the Dashboard): `<RunDetailSheet run={...} open
// onClose={...} />` with the consumer's own open state. No route is added:
// the sheet opens over whatever surface invoked it, so a run detail never
// costs the user their place.
//
// The Run record carries no per-file counts and no exclusion lines (see
// web/src/lib/api.ts: id, targetId, kind, status, startedAt, finishedAt,
// snapshotId, bytes, error, acknowledged, target, domain; progress events
// carry only key/phase/percent/active/startedAt/snapshotIndex/snapshotTotal),
// so exactly the substitutes below are rendered, and nothing beyond them:
//   - Data volume  = humanBytes(run.bytes)          (lib/forecast formatter)
//   - Duration     = formatDuration(finishedAt − startedAt) (lib/reltime)
//   - Snapshot     = run.snapshotId.slice(0, 8), mono, full id as title
//   - activity log = the existing buildLogLines output (same lib the desktop
//     ActivityLog uses; reuse, no duplication, mono timestamp pattern verbatim)
// The per-file counts and the unticked / CACHEDIR.TAG attributions live where
// the truth lives today (the selection surfaces' own copy); surfacing them
// here would need a runs schema extension first. Numbers are never fabricated
// here; repo honesty culture.
//
// Every presentation decision reuses an existing piece:
//   - title/status: lib/runDisplay's shared helpers (extracted from Dashboard
//     into the lib; one implementation, two surfaces)
//   - shell: BottomSheet fullHeight + footer, three close paths
//     and the focus mechanism inherited
//   - log: buildLogLines + ActivityLog's mono pattern (font-mono text-xs +
//     formatLogDate/formatClockTime stamps, colorFor/glyphFor vocabulary);
//     never a second log style
//   - browse: SnapshotFileTree behind a tonal button, the parent owning the fetch
//     as in the restore window
//   - verify: checkDomain() with the Settings integrity tab's own labels
//   - restore entry: the desktop restore surface's own label
//     ("snapshots.restore"), secondary and tonal, never accent, because a
//     restore is a decision rather than the sheet's primary action. The
//     guided restore flow is not wired here; the entry restores the browse
//     tree's selection in place (asking on its own button first,
//     restoreContainerFiles / restoreFileSetFiles) and with nothing
//     selected opens the tree, since the selection is the path's input. No deep
//     link into the wizard.
//
// Domain honesty; what each run kind gets:
//   - browse/restore entry: container + files domains only (the two domains
//     with a snapshot file-listing endpoint: listSnapshotFiles /
//     listSnapshotFilesFileSet). vm/flash/config have no file-level browse API
//     (block storage / singleton paths), so the rows are absent rather than
//     dead; honest degradation, not a button that cannot work.
//   - verify: container/vm/flash/files (checkDomain's domain union). The
//     "config" and "everything" domains have no check endpoint, so the row is
//     absent there.
//   - live section: running/checking runs whose domain has a progress key,
//     gated on page visibility (the visibility gate): a hidden page unmounts the section,
//     which is the SSE unsubscribe (progress.ts's ref-count closes the shared
//     EventSource); on return the remount reconnects into the backend's
//     snapshot replay, and completion arrives through the consumer's refetched
//     run record; never extrapolated. The "everything" parent run streams no
//     key of its own, so it shows its children's lines: while it runs, every
//     live key belongs to it.
export interface RunDetailSheetProps {
  /** The run to render. The consumer refetches it (listRuns) on visibility
   *  return; the sheet is a pure view over this record and never
   *  extrapolates completion from clocks. */
  run: Run;
  /** Whether the sheet is open. The consumer owns the state (component-local
   *  hosting contract, above). */
  open: boolean;
  /** Called by every close path (BottomSheet's three paths call through). */
  onClose: () => void;
  /** At desktop widths, show the run in a window over the page instead of a
   *  sheet over the whole screen. */
  windowed?: boolean;
  /** Opens the restore window on the backup this run wrote. Offered where
   *  the host can lead there and the run left a backup. */
  onRestore?: () => void;
}

// The 44px target a thumb needs, on touch screens only.
const TOUCH = "pointer-coarse:[--btn-h:2.75rem]";

/** The sheet, or with `windowed` at desktop widths a window. Both carry the
 *  run's actions in the footer row, ahead of the button that closes it. */
function RunFrame({
  windowed,
  actions,
  ...sheet
}: Omit<BottomSheetProps, "footer" | "headerClose"> & { windowed: boolean; actions?: ReactNode }) {
  const { t } = useT();
  const isDesktop = useIsDesktop();
  if (windowed && isDesktop) {
    if (!sheet.open) return null;
    return (
      <AnomalyWindow title={sheet.title} onClose={sheet.onClose} actions={actions}>
        {sheet.children}
      </AnomalyWindow>
    );
  }
  return (
    <BottomSheet
      {...sheet}
      headerClose={false}
      footer={
        <div className={TOUCH}>
          <SheetFoot
            close={
              <Button
                label={t("common.close")}
                labelKey="common.close"
                glyph={<IconClose />}
                tone={actions ? "neutral" : "accent"}
                onClick={sheet.onClose}
              />
            }
          >
            {actions}
          </SheetFoot>
        </div>
      }
    />
  );
}

// Same cadence ActivityLog.tsx's live tail re-renders at (its LIVE_TICK_MS):
// the off-site live line's elapsed duration and this sheet's live log tick at
// the same visible rate.
const LIVE_TICK_MS = 1000;

/** The shared-SSE progress key for a run's domain, or null when the domain
 *  streams no key of its own ("everything" is the parent run; its per-domain
 *  children are the ones that publish; store.EverythingTargetID). Shapes
 *  mirror the wire examples in progress.ts ("container:plex", "vm:win11") and
 *  the keys of lib/backupEntry.ts (the self-backup as the bare "config",
 *  flash as the bare "flash").
 *
 *  The suffix is run.target; the name; never run.targetId. The backend
 *  records vm/files runs under the row's 32-hex id (StartRun(tg.ID) /
 *  StartRun(set.ID)) but publishes progress under the human name: "vm:"+name
 *  (the backup vkey and the restore rkey, internal/api/service.go) and
 *  "files:"+set.Name (the files backup key; both restore rkeys use the set
 *  name too). Keying by targetId looked up entries the backend never
 *  publishes, so the live section stayed dark for both domains; the
 *  container domain only ever worked by coincidence: a container's id is its
 *  name. */
function progressKeyFor(run: Run): string | null {
  switch (run.domain) {
    case "container":
    case "vm":
    case "files":
      // target = the name the SSE key publishes under (see above); targetId is
      // the 32-hex row id for vm/files and matches no published key.
      return `${run.domain}:${run.target}`;
    case "flash":
      return "flash";
    case "config":
      return "config";
    default:
      return null;
  }
}

/** The checkDomain() domain union a run's domain maps to, or null when the
 *  domain has no verify endpoint ("config", "everything", ""; none are in
 *  checkDomain's "containers" | "vms" | "flash" | "files" union). */
function verifyDomainFor(domain: Run["domain"]): "containers" | "vms" | "flash" | "files" | null {
  switch (domain) {
    case "container":
      return "containers";
    case "vm":
      return "vms";
    case "flash":
      return "flash";
    case "files":
      return "files";
    default:
      return null;
  }
}

// A run is in flight when it carries the shared "active" status bucket; the
// same running/checking definition statusTone gives the Badges, so the sheet's
// notion of "in flight" can never drift from the status chip two inches above.
function isInFlight(run: Run): boolean {
  return statusTone(run.status) === "active";
}

// Resolves a translation key (+ optional {placeholder} params); the only
// i18n dependency buildLogLines takes (ActivityLog.tsx's exact closure, kept
// so the merge/dedupe/order logic stays pure and identical between surfaces).
function makeResolver(t: ReturnType<typeof useT>["t"]): ResolveName {
  return (key, params) => {
    let s = t(key as TranslationKey);
    if (params) {
      for (const [name, value] of Object.entries(params)) s = s.split(`{${name}}`).join(value);
    }
    return s;
  };
}

// The ActivityLog.tsx mono line rendering, copied class-for-class;
// a single scrollable monospace list (the sheet's body scrolls; the extra
// max-h-96 scroll container of the dashboard widget would nest two scrollers
// inside the full-height sheet, so only the inner row pattern is reused).
function LogList({ lines }: { lines: LogLine[] }) {
  const { t } = useT();
  if (lines.length === 0) return null;
  return (
    <div className="rounded-card bg-black/20 font-mono text-xs leading-relaxed px-4 py-2 flex flex-col gap-0.5">
      {lines.map((l) => (
        <div key={l.id} className="flex items-start gap-2">
          {/* Minute precision, always: the sheet is phone-only (it unmounts
              at the desktop switch) and narrower than the dashboard card, so
              the seconds are precisely the characters that sink the message
              span under one-word width and break words mid-word. The
              dashboard card keeps its seconds on the desktop face; same
              call, split by the face that can afford them. */}
          <span className="text-stone-textMuted shrink-0 tabular-nums">
            {formatLogDate(l.atMs)} {formatClockTime(l.atMs / 1000, false)}
          </span>
          <span className={`shrink-0 w-4 text-center ${colorFor(l.status)}`} aria-label={t(glyphLabelKey(l.status))}>
            {glyphFor(l.status)}
          </span>
          <span className={`flex-1 min-w-0 wrap-break-word ${colorFor(l.status)}`}>{l.text}</span>
        </div>
      ))}
    </div>
  );
}

// The in-flight half of the log section: the only place this sheet subscribes
// to the shared progress singleton. Mounting is the subscription; the parent
// renders this conditionally on useVisibilityGate() (`{visible && ...}`,
// below), so hiding the page unmounts it and the singleton's ref-count
// drops the shared EventSource (whose reconnect replays the server snapshot;
// progress.ts's closeSource contract).
function LiveRunSection({ run, progressKey }: { run: Run; progressKey: string | null }) {
  const { t } = useT();
  const progressMap = useProgress();
  // buildLogLines reads `now` for the live line's elapsed-duration text; tick
  // at the ActivityLog live cadence while mounted.
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), LIVE_TICK_MS);
    return () => clearInterval(id);
  }, []);

  const resolveName = makeResolver(t);
  // The map is sliced to THIS run's single key before the builder sees it.
  // buildLiveLines emits one line per active key in the map it is handed, so
  // handing over the whole shared map made the sheet of one run list every
  // other run's live lines under its title: during a Backup Everything pass,
  // the "Backup · plex" sheet carried the VM, flash and folder lines too
  // under its title. The runs array was already scoped to
  // the one record, so history lines were never affected; only the map was.
  // The everything parent streams no key of its own (progressKeyFor returns
  // null) and owns every key that is live while it runs, since those are its
  // children. It therefore keeps the whole map: slicing it to nothing would
  // leave the one sheet the thumb-zone trigger deep-links into with no live
  // content at all for the length of the pass.
  const entry = progressKey != null ? progressMap[progressKey] : undefined;
  const ownMap: ProgressMap =
    progressKey == null ? progressMap : entry ? { [progressKey]: entry } : {};
  // Computed per render rather than memoized: the input is one run (the
  // builder is linear in runs), and the live tick re-renders this section
  // every second anyway. An idle "next up" line is dashboard-log furniture;
  // inside a specific run's detail it would read as run content; the
  // `!l.idle` filter is also what keeps the empty-progress edge (no SSE entry
  // yet) from rendering the activity-log's idle-empty line in the sheet.
  const lines = buildLogLines([run], ownMap, [], resolveName, now, now).filter((l) => !l.idle);

  const prog = entry;
  return (
    <>
      {/* The inline variant: the default ProgressBar pins
          to a positioned card's bottom edge, which inside the sheet would be
          the fixed panel itself; over the footer. Indeterminate until the
          first SSE frame carries a percent; renders nothing while the entry
          is inactive (the headline Badge and the log tail carry "running"
          until then). */}
      <ProgressBar percent={prog?.percent ?? 0} active={prog?.active ?? false} inline />
      <LogList lines={lines} />
    </>
  );
}

const NOTE_TONE = {
  fail: "bg-statusFailBgSoft text-statusFail",
  warn: "bg-statusWarnBgSoft text-statusWarn",
  plain: "bg-stone-surface2 text-stone-textSub",
} as const;

/** RunNote is the one block a run window puts a sentence about the run in. */
function RunNote({ tone, children }: { tone: keyof typeof NOTE_TONE; children: ReactNode }) {
  return <div className={`rounded-card px-4 py-3 text-sm leading-relaxed wrap-break-word ${NOTE_TONE[tone]}`}>{children}</div>;
}

/** phoneFolder is where a paired phone puts the files it restores from run:
 *  the server takes nothing but a new folder inside the restore folder there. */
async function phoneFolder(run: Run): Promise<string> {
  const { settings } = await getSettings();
  return phoneRestoreFolder(restoreFolderFor(settings, run.domain === "container" ? "container" : "files"), run.target, new Date());
}

export function RunDetailSheet({ run, open, onClose, windowed = false, onRestore }: RunDetailSheetProps) {
  const { t } = useT();
  const browseId = useId();
  const inFlight = isInFlight(run);
  const pKey = progressKeyFor(run);
  const browseSupported = run.domain === "container" || run.domain === "files";
  const verifyDomain = verifyDomainFor(run.domain);
  // The visibility pause gate (kept with the other hooks, above the !open early
  // return; hooks rules). Gating the live section below, nothing else: the
  // sheet's terminal content is a pure view over the `run` record and needs
  // no live connection.
  const visible = useVisibilityGate();
  const retry = useRetryForRun(run.kind === "restore" && !inFlight ? run.id : null);

  // --- browse section (the SnapshotFileTree mount + its fetch state) --------
  const [browseOpen, setBrowseOpen] = useState(false);
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [filesRoot, setFilesRoot] = useState("");
  const [filesLoading, setFilesLoading] = useState(false);
  const [filesError, setFilesError] = useState<string | null>(null);
  const [filter, setFilter] = useState("");
  const [selected, setSelected] = useState<Set<string>>(new Set());

  // Lazy parent-fetch on expand; the restore window's shape (list →
  // {ok, files} → tree props; #129 server reason over the generic message).
  // The cancelled flag is the late-response guard: hosts keep one mounted
  // sheet and swap its `run` prop (the Dashboard's run-sheet host), so the
  // effect re-runs per run identity and a slow listing for the previous run
  // must not overwrite the next run's tree when it finally lands.
  useEffect(() => {
    if (!open || !browseOpen) return;
    setFilesLoading(true);
    setFilesError(null);
    let cancelled = false;
    const req =
      run.domain === "container"
        ? listSnapshotFiles(run.target, run.snapshotId)
        : listSnapshotFilesFileSet(run.targetId, run.snapshotId);
    req
      .then((res) => {
        if (cancelled) return;
        if (res.ok) {
          setFiles(res.files ?? []);
          setFilesRoot(res.root ?? "");
        } else setFilesError(loadErrorMessage(res, t("files.loadFailed")));
      })
      .catch(() => {
        if (cancelled) return;
        setFilesError(t("files.loadFailed"));
      })
      .finally(() => {
        if (!cancelled) setFilesLoading(false);
      });
    return () => {
      cancelled = true;
    };
    // Keyed on the run's identity primitives, not the object: a parent
    // refetch that re-creates the Run object must not re-fetch the tree.
  }, [open, browseOpen, run.domain, run.target, run.targetId, run.snapshotId, t]);

  function togglePath(p: string) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(p)) next.delete(p);
      else next.add(p);
      return next;
    });
  }

  // --- verify row (checkDomain + inline result, IntegrityCard's vocabulary) -
  // "away" is a check whose answer was lost while the server goes on with it.
  const [verifyState, setVerifyState] = useState<"idle" | "busy" | "ok" | "fail" | "away">("idle");
  const [verifyError, setVerifyError] = useState<string | null>(null);
  // A check that resolves after the sheet closed must not write its outcome
  // onto whatever run the host shows next: "open a VM run, see the container
  // repo's red failure line". The refs are
  // runVerify's shape of the browse effect's `let cancelled` above: a ref,
  // because runVerify is a callback rather than an effect with a cleanup.
  // verifyCancelledRef is flipped by the close/run-swap effects below and
  // re-checked after every await, before any setState.
  //
  // The busy state is the check's own, kept apart from verifyState, which the
  // close resets: a check that outlives the sheet has to keep the row busy
  // when the row comes back, or the row advertises itself as ready while the
  // guard refuses the press. The server is doing the work either way.
  const verifyCancelledRef = useRef(false);
  const [verifyBusy, setVerifyBusy] = useState(false);

  async function runVerify() {
    if (!verifyDomain || verifyBusy) return;
    setVerifyBusy(true);
    verifyCancelledRef.current = false;
    setVerifyState("busy");
    setVerifyError(null);
    try {
      const res = await checkDomain(verifyDomain);
      if (verifyCancelledRef.current) return;
      if (res.ok) {
        setVerifyState("ok");
      } else {
        setVerifyState("fail");
        setVerifyError(res.error ?? t("verify.failed"));
      }
    } catch (err) {
      if (verifyCancelledRef.current) return;
      if (answerLost(err)) {
        setVerifyState("away");
        return;
      }
      setVerifyState("fail");
      setVerifyError(err instanceof Error ? err.message : t("verify.failed"));
    } finally {
      setVerifyBusy(false);
    }
  }

  // --- restore row (the selection the tree collects, restored in place) -----
  // The sheet's own restore path: the SnapshotFileTree selection restored to
  // the original locations once the button has asked, or into a folder on a
  // paired phone.
  // Round 1 shipped the row as a second toggle of the browse disclosure, so
  // two adjacent buttons promised a restore while one disclosure answered
  // for both, and pressing "Restore" with the tree open CLOSED it
  // and pressing "Restore" with the tree open closed it. The row restores the selection,
  // and with nothing selected it only ever opens the tree: the selection is
  // this path's input; it never closes it. The same cancel/in-flight ref
  // pair as the verify row above, for the identical reason: an ack landing
  // after a close must not paint the next run's sheet.
  const [restoring, setRestoring] = useState(false);
  const [restoreResult, setRestoreResult] = useState<{ started: boolean; text: string } | null>(null);
  const restoreCancelledRef = useRef(false);
  const restoreInFlightRef = useRef(false);
  const onPhone = openedAsPairedPhone();

  async function restoreSelection() {
    if (restoring || restoreInFlightRef.current) return;
    if (selected.size === 0) {
      setBrowseOpen(true);
      return;
    }
    restoreInFlightRef.current = true;
    restoreCancelledRef.current = false;
    setRestoring(true);
    setRestoreResult(null);
    try {
      const paths = [...selected];
      const into = onPhone ? await phoneFolder(run) : "";
      const res =
        run.domain === "container"
          ? await restoreContainerFiles(run.target, run.snapshotId, paths, into, true)
          : await restoreFileSetFiles(run.targetId, run.snapshotId, paths, into, true);
      if (restoreCancelledRef.current) return;
      // The server runs the restore detached, so the ack says it started and
      // nothing more. Claiming success here painted a green line over a
      // restore that was still copying, and left it green when it failed. The
      // outcome arrives where outcomes live: this sheet's own live section
      // (the restore publishes under the same key) and the run list behind it.
      setRestoreResult(
        res.ok
          ? { started: true, text: t("restore.started") }
          : { started: false, text: loadErrorMessage(res, t("files.loadFailed")) }
      );
    } catch (err) {
      if (restoreCancelledRef.current) return;
      setRestoreResult({ started: false, text: err instanceof Error ? err.message : t("files.loadFailed") });
    } finally {
      restoreInFlightRef.current = false;
      // Unconditionally: the cancel ref already drops the result write, and
      // leaving the flag set disabled the row for the life of the mount.
      setRestoring(false);
    }
  }

  // --- fresh-success CheckDraw gate -----------------------------------------
  // CheckDraw's own contract (CheckDraw.tsx): it may only appear at the exact
  // moment state transitions busy → fresh success, never at initial mount;
  // a sheet opened on an old successful run must not animate a checkmark as
  // if the run just completed. One ref-carrying effect watches for that
  // transition; but only counts it while the sheet is open: every host keeps
  // the sheet mounted when closed and keeps feeding it refreshed records from
  // its own poll, so a running → success flip landing behind a dismissed
  // sheet was never witnessed by the user and must not arm the animation for
  // the reopen. prevStatusRef keeps updating unconditionally either way, so
  // the unwitnessed transition is consumed while closed and can never re-fire
  // on reopen. openRef is the house ref-mirror (useBackupWatch's pattern):
  // the effect keys on run.status alone and reads `open` through the ref.
  const [freshOk, setFreshOk] = useState(false);
  const prevStatusRef = useRef(run.status);
  const openRef = useRef(open);
  openRef.current = open;
  useEffect(() => {
    const was = prevStatusRef.current;
    prevStatusRef.current = run.status;
    if (run.status === "success" && (was === "running" || was === "checking") && openRef.current)
      setFreshOk(true);
    else if (run.status !== "success") setFreshOk(false);
  }, [run.status]);

  // Everything the sheet holds is per-open-session state; reset on close so a
  // consumer reusing the same mount for a different run starts clean; the
  // check gate included: a witnessed animation belongs to the open session
  // that saw the transition, never to the next one. The cancel refs flip
  // here too: in-flight verify/restore writes are dropped, not delivered
  // into the reset (freshly cleaned) state.
  useEffect(() => {
    if (open) return;
    setBrowseOpen(false);
    setFiles([]);
    setFilesRoot("");
    setFilesLoading(false);
    setFilesError(null);
    setFilter("");
    setSelected(new Set());
    setVerifyState("idle");
    setVerifyError(null);
    setFreshOk(false);
    setRestoreResult(null);
    setRestoring(false);
    verifyCancelledRef.current = true;
    restoreCancelledRef.current = true;
  }, [open]);

  // A run swap by the host (the single-mounted-sheet contract) clears the same
  // things a close does: an outcome must never surface under the next run's
  // title, and a check that was in flight at the swap must not leave the row
  // reading "Checking…" for a run it was never about. Keyed on the run's
  // identity, so a parent refetch that re-creates the Run object clears
  // nothing.
  useEffect(() => {
    verifyCancelledRef.current = true;
    restoreCancelledRef.current = true;
    setVerifyState("idle");
    setVerifyError(null);
    setVerifyBusy(false);
    setRestoreResult(null);
    setRestoring(false);
  }, [run.id]);

  if (!open) return null;

  // A fact without a value is left out rather than shown as a dash. A run
  // that wrote no snapshot has no volume and no id, and a run still going has
  // no duration yet. A real zero-byte backup keeps its "0 B".
  const hasSnapshot = run.snapshotId !== "";
  const duration = run.finishedAt != null ? formatDuration(run.finishedAt - run.startedAt) : "";
  const facts = [
    hasSnapshot && { key: "volume", label: t("run.statVolume"), value: humanBytes(run.bytes) },
    duration !== "" && { key: "duration", label: t("dashboard.duration"), value: duration },
    hasSnapshot && { key: "snapshot", label: t("run.statSnapshot"), value: run.snapshotId.slice(0, 8), mono: true, title: run.snapshotId },
  ].filter((f) => f !== false);

  // The body wrapper and the footer row take no horizontal padding, since the
  // BottomSheet slots already inset every side to max(1rem, safe-area). The
  // inner cards keep their px-4, which insets them from the slot.
  const snapshotActions = offersSnapshotActions(run, inFlight);
  const showBrowse = snapshotActions && browseSupported;
  const showVerify = snapshotActions && verifyDomain !== null;
  const restorable = snapshotActions && onRestore !== undefined && runRestorePath(run) !== null;
  const actions =
    showBrowse || showVerify || restorable || retry.button ? (
      <>
        {showBrowse && (
          <Button
            label={t("recovery.foreignStepBrowse")}
            labelKey="recovery.foreignStepBrowse"
            tone="subtle"
            hueIndex={0}
            onClick={() => setBrowseOpen((o) => !o)}
            ariaExpanded={browseOpen}
            ariaControls={browseId}
            className={TOUCH}
          />
        )}
        {showVerify && (
          <Button
            label={verifyBusy ? t("integrity.checking") : t("integrity.verify")}
            labelKey={verifyBusy ? "integrity.checking" : "integrity.verify"}
            tone="neutral"
            hueIndex={1}
            onClick={() => void runVerify()}
            disabled={verifyBusy}
            className={TOUCH}
          />
        )}
        {restorable && (
          <Button
            label={t("restore.open")}
            labelKey="restore.open"
            tone="neutral"
            hueIndex={3}
            onClick={onRestore}
            className={TOUCH}
          />
        )}
        {retry.button && <span className={TOUCH}>{retry.button}</span>}
      </>
    ) : undefined;

  return (
    <RunFrame
      windowed={windowed}
      open={open}
      onClose={onClose}
      fullHeight
      // Title composes from existing keys only (runKindLabel + runTargetText;
      // no new title key). The interpunct separator keeps user text free of
      // dashes (the em-dash ban is lint-enforced and a hyphen reads as a
      // hyphenation, not a separator).
      title={`${runKindLabel(t, run.kind)} · ${runTargetText(t, run)}`}
      actions={actions}
    >
      <div className="flex flex-col gap-4 py-4">
        {/* One header line: the state and when the run ended. The drawn check
            appears only on a fresh running to success transition observed
            while open (see the gate above). */}
        <div className="flex items-center justify-between gap-2 flex-wrap">
          <Badge tone={statusTone(run.status)}>{statusLabel(run.status, t)}</Badge>
          <span className="flex items-center gap-2 text-sm text-stone-textSub tabular-nums">
            {run.status === "success" && freshOk && <CheckDraw />}
            {run.finishedAt != null && formatTs(run.finishedAt)}
          </span>
        </div>

        {/* The backend's already-scrubbed note: why a run failed or was
            skipped, or what a successful one has to add. Untranslated restic
            text stays dir="ltr" on any page language. */}
        {run.error !== "" && (
          <RunNote
            tone={run.status === "failed" ? "fail" : run.status === "success" && isWarningNote(run.error) ? "warn" : "plain"}
          >
            <ErrorExplanation reason={run.error} code={run.status === "failed" ? run.errorCode : undefined} />
          </RunNote>
        )}

        {retry.isRetry && <RunNote tone="plain">{t("restoreRetry.of")}</RunNote>}
        {retry.refused && <RunNote tone="fail">{retry.refused}</RunNote>}

        {run.copyWaits && (
          <RunNote tone="warn">
            <span className="flex flex-wrap items-baseline gap-x-2">
              {t("copyDecision.runNote")}
              <CopyWaitsLink run={run} />
            </span>
          </RunNote>
        )}

        {facts.length > 0 && (
          <Rows as="ul">
            {facts.map((f) => (
              <SettingRow key={f.key} as="li" label={f.label}>
                <span className={`text-sm text-stone-text tabular-nums ${f.mono ? "font-mono" : ""}`} title={f.title}>
                  {f.value}
                </span>
              </SettingRow>
            ))}
          </Rows>
        )}

        {/* Live section; in-flight runs get the progress bar + live log tail,
            conditionally on the visibility gate: hiding the
            page unmounts this subtree, which is the unsubscribe; the
            singleton's ref-count drops the shared EventSource and drops its
            cached state; showing the page remounts + resubscribes into the
            backend's snapshot replay. While hidden the slot renders nothing
            (an in-flight run has no history line to fall back to, and nobody
            is watching). A run that finished while hidden arrives as a
            refetched `run` record from the consumer; the terminal flip is
            server state, never extrapolated here. A finished run has its state
            and time in the header and its numbers in the facts, so it adds no
            log line of its own. */}
        {inFlight && visible && <LiveRunSection run={run} progressKey={pKey} />}

        {/* The verify check's result, in the vocabulary IntegrityCard renders
            after a check (CheckDraw + integrity.ok / the scrubbed server
            reason over verify.failed). */}
        {verifyState === "ok" && (
          <p className="flex items-center gap-2 text-sm text-statusOk">
            <CheckDraw />
            {t("integrity.ok")}
          </p>
        )}
        {verifyState === "away" && <RunNote tone="plain">{t("integrity.answerLost")}</RunNote>}
        {verifyState === "fail" && verifyError != null && <RunNote tone="fail">{verifyError}</RunNote>}

        {/* Browse section; the SnapshotFileTree mount (a purely
            presentational tree, the parent
            owns the fetch). Revealed by the footer browse disclosure, or
            opened by the restore entry below when it needs a selection. */}
        {showBrowse && browseOpen && (
          <div id={browseId}>
            <SnapshotFileTree
              files={files}
              loading={filesLoading}
              error={filesError}
              filter={filter}
              onFilterChange={setFilter}
              root={filesRoot}
              selected={selected}
              onToggle={togglePath}
              t={t}
            />
          </div>
        )}

        {/* Restore entry; in the scroll body with the tree whose selection it
            acts on, away from the thumb's default path: a restore is a
            decision. With a selection it asks first and restores it
            (restoreSelection above); it carries no
            aria-expanded/aria-controls: the footer's Browse button is the
            section's one disclosure owner, and a second control
            answering "expanded" about a different action read as a
            duplicate disclosure to a screen reader. */}
        {showBrowse &&
          (selected.size > 0 ? (
            <ConfirmButton
              label={t("snapshots.restore")}
              labelKey="snapshots.restore"
              question={t(onPhone ? "files.restoreFolderAsk" : "files.restoreAsk")}
              warning={onPhone ? undefined : t("files.restoreWarn")}
              tone="neutral"
              hueIndex={2}
              onConfirm={() => void restoreSelection()}
              disabled={restoring}
              className={`self-start ${TOUCH}`}
            />
          ) : (
            <Button
              label={t("snapshots.restore")}
              labelKey="snapshots.restore"
              tone="neutral"
              hueIndex={2}
              onClick={() => void restoreSelection()}
              disabled={restoring}
              className={`self-start ${TOUCH}`}
            />
          ))}
        {/* The restore's own line, adjacent to its control; the same shape as
            the verify result above. A started restore is
            muted, not green: the tick belongs to the recorded run, which the
            live section above and the run list behind the sheet both carry. */}
        {restoreResult != null && (
          <p
            className={`text-sm leading-relaxed wrap-break-word ${
              restoreResult.started ? "text-stone-textSub" : "text-statusFail"
            }`}
          >
            {restoreResult.text}
          </p>
        )}
        {retry.retryWindow}
      </div>
    </RunFrame>
  );
}
