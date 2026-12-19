import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";
import { colorFor, glyphFor, glyphLabelKey } from "../components/ActivityLog";
import { Badge } from "../components/Badge";
import { Button } from "../components/Button";
import { InfoBubble } from "../components/InfoBubble";
import { BottomSheet } from "../components/mobile/BottomSheet";
import { MobileSectionLabel } from "../components/mobile/MobileSectionLabel";
import { Selector } from "../components/Selector";
import { IconAdd, IconClose, IconGear } from "../components/navGlyphs";
import { buildLogLines, domainLabel, type LogLine, type ResolveName } from "../lib/activityLog";
import type { Run, ScheduleNext } from "../lib/api";
import { reachOf, serverBadge, type Reach } from "../lib/appServers";
import { hueVars } from "../lib/appearance";
import { useT, type TranslationKey } from "../lib/i18n";
import { parseProgressFrame, progressEntry, type ProgressMap } from "../lib/progress";
import { formatClockTime, relativeTime } from "../lib/reltime";
import {
  displayAddress,
  networkReason,
  type Bridge,
  type LauncherState,
  type NetworkReason,
  type Problem,
  type Server,
} from "./bridge";
import { adopt, following } from "./look";
import { PairPage } from "./PairPage";
import { WelcomeRestore } from "./SettingsBackup";
import { PageTop } from "./PageTop";
import { PhoneCard } from "./PhoneCard";
import { LanguagePage, SettingsPage } from "./SettingsPage";
import { EmptyArt } from "../components/emptyArt";

type T = ReturnType<typeof useT>["t"];

/** The pages above the list, each a history entry of its own so the phone's
 *  Back key closes it the way Back closes every page. */
type View = "list" | "pairing" | "settings" | "language" | "activity";

interface ServerLine extends LogLine {
  server: string;
  serverId: string;
}

const POLL_MS = 10000;
/** The launcher shows the tail of the log; the whole one is on each server. */
const LOG_LINES = 8;

const SEEN_KEY = "bv-launcher-seen";
/** Older than this, what the servers said is not shown as how they are. */
const SEEN_FOR_MS = 10 * 60 * 1000;
const SEEN_LINES = 200;

interface Seen {
  at: number;
  reach: Record<string, Reach>;
  lines: ServerLine[];
}

function lastSeen(): Seen | null {
  try {
    const seen = JSON.parse(localStorage.getItem(SEEN_KEY) ?? "null") as Seen | null;
    return seen && Date.now() - seen.at < SEEN_FOR_MS ? seen : null;
  } catch {
    return null;
  }
}

function remember(seen: Seen) {
  try {
    localStorage.setItem(SEEN_KEY, JSON.stringify(seen));
  } catch {
    // A full or blocked storage only costs the head start on the next visit.
  }
}

function viewIn(state: unknown): View {
  return (state as { view?: View } | null)?.view ?? "list";
}

const viewInHistory = () => viewIn(window.history.state);

/** Launcher lists the servers of the group the app is paired with, with what
 *  is running on them above the list. A tap opens one; the plus pairs. */
export function Launcher({ bridge }: { bridge: Bridge }) {
  const { t } = useT();
  const [state, setState] = useState<LauncherState | null>(null);
  // Put away here at once; the app forgets the names when it hears of it.
  const [noticed, setNoticed] = useState(false);
  const [scanFirst, setScanFirst] = useState(false);
  // The app loads the launcher anew on the way back from a server, and what
  // the servers said a moment ago shows until they answer again.
  const [seen] = useState(lastSeen);
  const [reach, setReach] = useState<Record<string, Reach>>(seen?.reach ?? {});
  const [lines, setLines] = useState<ServerLine[]>(seen?.lines ?? []);
  const heard = useRef(false);

  useEffect(() => {
    const off = bridge.listen(setState);
    bridge.send({ op: "state" });
    return off;
  }, [bridge]);

  // Android rebuilds the screen when the phone switches between dark and
  // light; the WebView brings the history back with it, and the page that was
  // open is read from there.
  const [view, setView] = useState<View>(viewInHistory);
  const shown = useRef<View>(view);
  useEffect(() => {
    const onPop = (e: PopStateEvent) => {
      const next = viewIn(e.state);
      if (shown.current === "pairing" && next !== "pairing") bridge.send({ op: "cancelJoin" });
      shown.current = next;
      setView(next);
    };
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, [bridge]);
  const show = (next: View) => {
    window.history.pushState({ view: next }, "");
    shown.current = next;
    setView(next);
  };
  const openPairing = (scan = false) => {
    setScanFirst(scan);
    show("pairing");
  };
  const back = () => window.history.back();
  const pairing = view === "pairing";
  const askCamera = useCallback(() => bridge.send({ op: "camera" }), [bridge]);

  // Taking a group over closes the page it was joined from: what comes next
  // is the list filling up.
  const paired = state?.group.paired ?? false;
  const wasPaired = useRef(paired);
  useEffect(() => {
    if (paired && !wasPaired.current && pairing) window.history.back();
    wasPaired.current = paired;
  }, [paired, pairing]);

  const followFirst = useCallback(
    (id: string | undefined) => {
      if (!id || !following()) return;
      void bridge.look(id).then((a) => {
        if (a.status === 200 && following()) adopt(a.body);
      });
    },
    [bridge]
  );

  // Every state the app pushes is a new array; the poll restarts only when
  // the servers themselves change.
  const watched = JSON.stringify(state?.servers ?? []);
  useEffect(() => {
    const list = JSON.parse(watched) as Server[];
    if (list.length === 0) return;
    let live = true;
    const resolveName: ResolveName = (key, params, count) => {
      let s = t(key as TranslationKey, count);
      if (params) for (const [name, value] of Object.entries(params)) s = s.split(`{${name}}`).join(value);
      return s;
    };
    const ids = new Set(list.map((s) => s.id));
    // Each server shows its answer as it comes, so one that is away does not
    // hold back the others.
    function poll() {
      // In the background the app drops the group, and every answer would be a miss.
      if (document.visibilityState === "hidden") return;
      followFirst(list[0]?.id);
      const now = Date.now();
      const names = shownNames(list);
      for (const s of list) {
        void readServer(bridge, s, names[s.id], resolveName, now).then((r) => {
          if (!live) return;
          heard.current = true;
          setReach((prev) => ({ ...prev, [s.id]: r.reach }));
          setLines((prev) => [...prev.filter((l) => l.serverId !== s.id && ids.has(l.serverId)), ...r.lines].sort((a, b) => a.atMs - b.atMs));
        });
      }
    }
    const onVisible = () => {
      if (document.visibilityState === "visible") poll();
    };
    poll();
    const timer = setInterval(poll, POLL_MS);
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      live = false;
      clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [bridge, watched, t, followFirst]);

  useEffect(() => {
    if (heard.current) remember({ at: Date.now(), reach, lines: lines.slice(-SEEN_LINES) });
  }, [reach, lines]);

  if (state === null) return null;

  // What was remembered of a server removed since stays out of the log.
  const listed = new Set(state.servers.map((s) => s.id));
  const logged = lines.filter((l) => listed.has(l.serverId));
  const problem = state.problem;
  const certProblem = problem && problem.kind !== "unreachable" ? problem : undefined;
  const gone = noticed ? [] : (state.addressGone ?? []);
  const putAway = () => {
    setNoticed(true);
    bridge.send({ op: "dismissAddressGone" });
  };

  const trustSheet = (
    <TrustSheet
      t={t}
      problem={certProblem}
      server={state.servers.find((s) => s.id === certProblem?.id)}
      onTrust={(p) => bridge.send({ op: p.kind === "keyChanged" ? "trustKey" : "trust", id: p.id, fingerprint: p.fingerprint ?? "" })}
      onCancel={() => bridge.send({ op: "dismiss" })}
    />
  );

  if (pairing) {
    return (
      <>
        <PairPage
          t={t}
          group={state.group}
          pairError={state.pairError}
          camera={state.camera}
          scan={scanFirst}
          onJoin={(code) => bridge.send({ op: "join", code })}
          onAdopt={() => bridge.send({ op: "adopt" })}
          onCancel={() => bridge.send({ op: "cancelJoin" })}
          onLeave={() => bridge.send({ op: "leave" })}
          onPaste={() => bridge.paste()}
          onAskCamera={askCamera}
          onBack={back}
        />
        {trustSheet}
      </>
    );
  }

  if (view === "settings") {
    return (
      <SettingsPage
        t={t}
        app={state.app}
        lock={state.lock}
        onBack={back}
        onLanguage={() => show("language")}
        onRename={(name) => bridge.send({ op: "deviceName", name })}
        onLock={(on) => bridge.send({ op: "lock", on })}
        onFollow={() => followFirst(state.servers[0]?.id)}
        onRemoveAll={() => {
          bridge.send({ op: "removeAll" });
          back();
        }}
        backup={state.backup}
        send={bridge.send}
      />
    );
  }

  if (view === "language") return <LanguagePage t={t} onBack={back} />;

  if (view === "activity") return <ActivityPage t={t} servers={state.servers} lines={logged} onBack={back} />;

  return (
    <main className="mx-auto flex min-h-dvh w-full max-w-xl flex-col gap-6 px-4 py-5">
      <header className="flex items-center gap-3">
        <img src="/logo.svg" alt="" aria-hidden="true" draggable={false} className="block h-10 w-10" />
        <h1 className="min-w-0 flex-1 truncate text-xl font-bold text-stone-text">BombVault</h1>
        <Badge as="button" size="icon" tone="active" tip={t("launcher.add")} onClick={() => openPairing()}>
          <IconAdd />
        </Badge>
        <Badge as="button" size="icon" tone="neutral" tip={t("settings.title")} onClick={() => show("settings")}>
          <IconGear />
        </Badge>
      </header>

      {gone.length > 0 && (
        <AddressGone
          t={t}
          names={gone}
          onScan={() => {
            putAway();
            openPairing(true);
          }}
          onLater={putAway}
        />
      )}

      {state.phone?.supported && (
        <PhoneCard
          t={t}
          phone={state.phone}
          trouble={problem?.id === "phone" && problem.kind === "unreachable"}
          send={bridge.send}
        />
      )}

      {state.servers.length === 0 ? (
        <>
          <EmptyState glyph={<EmptyArt name="server" />} title={t("launcher.empty")} />
          {state.backup && <WelcomeRestore t={t} restore={state.backup.restore} send={bridge.send} />}
        </>
      ) : (
        <>
          <ActivityCard t={t} lines={logged.slice(-LOG_LINES)} onOpen={() => show("activity")} />
          <div className="flex flex-col gap-2">
            {state.servers.map((s, i) => (
              <ServerCard
                key={s.id}
                t={t}
                server={s}
                index={i + 1}
                reach={reach[s.id]}
                trouble={problem?.id === s.id && problem.kind === "unreachable" ? unreachable(t, s, problem) : undefined}
                onOpen={() => bridge.send({ op: "open", id: s.id })}
              />
            ))}
          </div>
        </>
      )}

      {trustSheet}
    </main>
  );
}

/** shownNames tells servers that share a name apart by their place in the list. */
function shownNames(servers: Server[]): Record<string, string> {
  return Object.fromEntries(
    servers.map((s) => {
      const twins = servers.filter((o) => o.name === s.name);
      return [s.id, twins.length > 1 ? `${s.name} (${twins.indexOf(s) + 1})` : s.name];
    })
  );
}

/** readServer asks one server what runs there and turns the answer into the
 *  lines its own dashboard shows. */
async function readServer(
  bridge: Bridge,
  server: Server,
  name: string,
  resolveName: ResolveName,
  now: number
): Promise<{ reach: Reach; lines: ServerLine[] }> {
  const answer = await bridge.activity(server.id);
  const reach = reachOf(answer.status);
  if (reach !== "connected") return { reach, lines: [] };
  try {
    const a = JSON.parse(answer.body) as { runs?: Run[]; progress?: unknown[]; next?: ScheduleNext[] };
    const lines = buildLogLines(a.runs ?? [], inFlight(a.progress ?? [], now), a.next ?? [], resolveName, now).map((l) => ({
      ...l,
      id: `${server.id}:${l.id}`,
      server: name,
      serverId: server.id,
    }));
    return { reach: "connected", lines };
  } catch {
    // Something answered that is not BombVault, or a proxy's error page.
    return { reach: "offline", lines: [] };
  }
}

/** inFlight turns the progress events in flight into the map the log reads. */
function inFlight(events: unknown[], now: number): ProgressMap {
  const map: ProgressMap = {};
  for (const ev of events) {
    const frame = parseProgressFrame(JSON.stringify(ev));
    if (frame) map[frame.key] = progressEntry(frame, now);
  }
  return map;
}

/** ActivityCard is the tail of the log of every server; a tap opens all of it. */
function ActivityCard({ t, lines, onOpen }: { t: T; lines: ServerLine[]; onOpen: () => void }) {
  const box = useRef<HTMLDivElement>(null);
  // The newest line is at the bottom, as on the dashboard.
  useLayoutEffect(() => {
    if (box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [lines]);
  return (
    <section className="relative glim-notch-card glim-hue" style={hueVars(0) as CSSProperties}>
      <MobileSectionLabel t={t} labelKey="activityLog.title" />
      <div
        role="button"
        tabIndex={0}
        aria-label={t("activityLog.title")}
        onClick={onOpen}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") onOpen();
        }}
        className="glim-card p-2 pt-5"
      >
        {/* A fixed height, so the servers below stay where a finger aims
            while the log fills in. */}
        <div
          ref={box}
          className="flex h-48 flex-col gap-1.5 overflow-y-auto rounded-card bg-black/20 px-3 py-2 font-mono text-xs leading-relaxed"
        >
          {lines.length === 0 && <p className="text-stone-textMuted">{t("launcher.activityEmpty")}</p>}
          {lines.map((l) => (
            <LogRow key={l.id} t={t} line={l} named />
          ))}
        </div>
      </div>
    </section>
  );
}

/** One line of the log, as the dashboard writes it. */
function LogRow({ t, line, named }: { t: T; line: ServerLine; named: boolean }) {
  const resolveName: ResolveName = (key) => t(key as TranslationKey);
  return (
    <div className="flex flex-col gap-0.5">
      <div className="flex min-w-0 items-start gap-2">
        <span className="shrink-0 tabular-nums text-stone-textMuted">{formatClockTime(line.atMs / 1000, false)}</span>
        <span className={`w-4 shrink-0 text-center ${colorFor(line.status)}`} aria-label={t(glyphLabelKey(line.status))}>
          {glyphFor(line.status)}
        </span>
        {named && <span className="min-w-0 truncate font-semibold text-stone-textSub">{line.server}</span>}
        {!line.idle && <span className="shrink-0 text-stone-textMuted">{domainLabel(resolveName, line.domain)}</span>}
      </div>
      <span className={`w-full min-w-0 wrap-break-word ${line.warn ? "text-statusWarn" : colorFor(line.status)}`}>{line.text}</span>
    </div>
  );
}

/**
 * ActivityPage is the whole log over the page, of every server or of one,
 * picked in the selector at the top.
 */
function ActivityPage({ t, servers, lines, onBack }: { t: T; servers: Server[]; lines: ServerLine[]; onBack: () => void }) {
  const [shown, setShown] = useState("all");
  const box = useRef<HTMLDivElement>(null);
  const picked = shown === "all" ? lines : lines.filter((l) => l.serverId === shown);
  const names = shownNames(servers);
  useLayoutEffect(() => {
    if (box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [picked.length, shown]);
  return (
    <main className="mx-auto flex h-dvh w-full max-w-xl flex-col gap-4 px-4 pb-4 pt-2">
      <PageTop t={t} title={t("activityLog.title")} onBack={onBack} />
      {servers.length > 1 && (
        <Selector
          items={[{ id: "all", label: t("filter.all") }, ...servers.map((s) => ({ id: s.id, label: names[s.id] }))]}
          label={t("activityLog.title")}
          select="one"
          active={shown}
          onChange={setShown}
        />
      )}
      <div
        ref={box}
        className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto glim-card px-3 py-3 font-mono text-xs leading-relaxed"
      >
        {picked.length === 0 && <p className="text-stone-textMuted">{t("launcher.activityEmpty")}</p>}
        {picked.map((l) => (
          <LogRow key={l.id} t={t} line={l} named={shown === "all"} />
        ))}
      </div>
    </main>
  );
}

const REASON_TEXT: Record<NetworkReason, TranslationKey> = {
  timeout: "launcher.reason.timeout",
  refused: "launcher.reason.refused",
  noRoute: "launcher.reason.noRoute",
  name: "launcher.reason.name",
  offline: "launcher.reason.offline",
  certificate: "launcher.reason.certificate",
  dropped: "launcher.reason.dropped",
};

/** Why a server did not open: what that means for the person, and what the
 *  WebView said, which the card keeps behind an info bubble. */
interface Trouble {
  text: string;
  detail?: string;
}

function unreachable(t: T, server: Server, problem: Problem): Trouble {
  if (problem.relay) return { text: t(server.url ? "launcher.unreachableRelay" : "launcher.relayUnreachable") };
  const reason = problem.detail ? networkReason(problem.detail) : undefined;
  return { text: t(reason ? REASON_TEXT[reason] : "launcher.unreachable"), detail: problem.detail || undefined };
}

function ServerCard({
  t,
  server,
  index,
  reach,
  trouble,
  onOpen,
}: {
  t: T;
  server: Server;
  /** Rainbow position; the activity card holds 0. */
  index: number;
  reach?: Reach;
  /** What went wrong the last time this server was opened. */
  trouble?: Trouble;
  onOpen: () => void;
}) {
  const badge = serverBadge(reach, server.member ?? false);
  const behind = server.member && server.behind;
  const away = !behind && reach === "offline" && server.member && (server.seen ?? 0) > 0;
  return (
    <div style={hueVars(index) as CSSProperties} className="glim-card glim-hue glim-content-fade">
      <button type="button" onClick={onOpen} className="flex min-h-[3.75rem] w-full min-w-0 items-center gap-3 rounded-card p-4 text-start">
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="truncate text-sm font-semibold text-stone-text">{server.name}</span>
          {away && (
            <span className="text-xs text-stone-textMuted">
              {t("instances.lastSeen").replace("{time}", () => relativeTime(t, server.seen ?? 0))}
            </span>
          )}
          {behind && <span className="text-xs text-stone-textMuted">{t("pairing.behindTitle")}</span>}
        </span>
        <Badge tone={badge.tone}>{t(badge.key)}</Badge>
      </button>
      {/* Below the row rather than in it, so the info bubble is not part of
          the button that opens the server. */}
      {trouble && (
        <p role="alert" className="-mt-2 flex items-center gap-2 px-4 pb-3 text-xs text-statusFail">
          <span className="min-w-0">{trouble.text}</span>
          {trouble.detail && <InfoBubble tip={t("launcher.errorDetail").replace("{detail}", trouble.detail)} />}
        </p>
      )}
    </div>
  );
}

/** AddressGone names the servers that were saved by address, once, and
 *  offers the scanner that brings the group back. */
function AddressGone({ t, names, onScan, onLater }: { t: T; names: string[]; onScan: () => void; onLater: () => void }) {
  return (
    <section className="flex flex-col gap-3 glim-card p-4">
      <h2 className="text-sm font-semibold text-stone-text">{t("launcher.addressGoneTitle")}</h2>
      <p className="text-sm leading-relaxed text-stone-textSub">{t("launcher.addressGoneBody").replace("{names}", () => names.join(", "))}</p>
      <div className="flex flex-col gap-3">
        <Button label={t("launcher.addressGoneScan")} labelKey="launcher.addressGoneScan" tone="accent" onClick={onScan} className="glim-btn-key w-full" />
        <Button label={t("launcher.addressGoneLater")} labelKey="launcher.addressGoneLater" tone="neutral" onClick={onLater} className="glim-btn-key w-full" />
      </div>
    </section>
  );
}

function TrustSheet({
  t,
  problem,
  server,
  onTrust,
  onCancel,
}: {
  t: T;
  problem?: Problem;
  server?: Server;
  onTrust: (p: Problem) => void;
  onCancel: () => void;
}) {
  const bodyId = useId();
  const key = problem?.kind === "keyChanged";
  const changed = problem?.kind === "changed" || key;
  const host = server ? displayAddress(server.url) : "";
  const title = key ? "launcher.keyChangedTitle" : changed ? "launcher.changedTitle" : "launcher.trustTitle";
  const trust = key ? "launcher.trustKey" : changed ? "launcher.trustChanged" : "launcher.trust";
  const body = key ? "launcher.keyChangedBody" : changed ? "launcher.changedBody" : "launcher.trustBody";
  return (
    <BottomSheet
      open={problem !== undefined && server !== undefined}
      onClose={onCancel}
      headerClose={false}
      title={t(title)}
      describedBy={bodyId}
      footer={
        <div className="flex flex-col gap-3 py-3">
          <Button
            label={t("common.cancel")}
            labelKey="common.cancel"
            glyph={<IconClose />}
            tone={changed ? "accent" : "neutral"}
            onClick={onCancel}
            className="glim-btn-key w-full"
          />
          <Button
            label={t(trust)}
            labelKey={key ? "launcher.trustKey" : changed ? "launcher.trustChanged" : "launcher.trust"}
            tone={changed ? "neutral" : "accent"}
            onClick={() => problem && onTrust(problem)}
            className="glim-btn-key w-full"
          />
        </div>
      }
    >
      <div className="flex flex-col gap-4 px-4 py-3">
        <p id={bodyId} className="text-sm leading-relaxed text-stone-textSub wrap-break-word">
          {t(body).replace("{host}", host).replace("{name}", server?.name ?? "")}
        </p>
        <div className="flex flex-col gap-1.5">
          <span className="text-xs font-medium text-stone-textSub">{t("launcher.fingerprint")}</span>
          <code dir="ltr" className="rounded-control bg-stone-surface2 px-3 py-2 font-mono text-xs leading-relaxed text-stone-text break-all">
            {problem?.fingerprint}
          </code>
        </div>
      </div>
    </BottomSheet>
  );
}
