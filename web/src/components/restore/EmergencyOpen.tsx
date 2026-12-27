// The first step of the emergency window. The person types the old server's
// password and says where its backups are, or shows its recovery kit, or asks
// the group. From there the window goes on by itself: it takes the key over,
// brings the old settings back and stops only where the person has to decide.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import {
  adoptEmergencyKey,
  attachEmergencyPlaces,
  cancelEmergency,
  getEmergency,
  getGroup,
  getSettings,
  putSettings,
  readEmergencyKey,
  readEmergencyKit,
  restoreConfig,
  storeEmergencySignIns,
  tryEmergencyPlacesAgain,
  waitForAppBack,
  type EmergencyPlace,
  type EmergencyRefusal,
  type EmergencySession,
  type EmergencyState,
  type OkEnvelope,
  type Settings,
} from "../../lib/api";
import { withinBase } from "../../lib/base";
import {
  isStop,
  nextStep,
  placeAdvice,
  placeName,
  problemPlaces,
  refusalText,
  replacedText,
  selfBackupPlace,
  sessionKeyInUse,
  settingsOfPlaces,
  signInKind,
  type Stop,
} from "../../lib/emergency";
import { useT } from "../../lib/i18n";
import { placementErrorText } from "../../lib/placementCodes";
import { formatRecent } from "../../lib/reltime";
import { emergencyPath, type EmergencyWay } from "../../lib/restorePlan";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { checkRestoreOnce, restoreBlockReason } from "../../lib/useRestoreCheck";
import { useReveal } from "../../lib/useReveal";
import { CloudCard } from "../../pages/settings/CloudCard";
import { RcloneCard } from "../../pages/settings/RcloneCard";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { FolderBrowser } from "../FolderBrowser";
import { IconBack, IconForward, IconImport, IconKey, IconRetry, IconSave } from "../glyphs";
import { IconFleet, IconRestore } from "../navGlyphs";
import { ProgressBar } from "../ProgressBar";
import { RevealInput } from "../RevealInput";
import { Selector } from "../Selector";
import { Rows, SettingRow } from "../storage/rows";
import { EmergencyGroup, askedDeposit } from "./EmergencyGroup";
import { EMERGENCY_FIELD, Note } from "./EmergencyParts";
import { KitIdentityField, KitPicker, takeIdentity } from "./KitPicker";
import { NO_SIGN_IN, SignInFields, typedSignIn } from "./SignInFields";

type Answer = Omit<OkEnvelope, "code"> & { code?: EmergencyRefusal; emergency?: EmergencyState };

/** Where the old server's key comes from, or this server's own settings
 *  backup, which needs no key. */
export type EmergencyStart = EmergencyWay | "settings";

type Phase = "asking" | "opening" | "settings" | "restarting" | "manual" | "reload";

interface Failure {
  text: string;
  /** Only the settings did not come back, so the rest can go on without them. */
  settings?: boolean;
}

const messageOf = (err: unknown) => (err instanceof Error ? err.message : String(err));

/** The folder above the sections, which is where one server keeps them all. */
function placeAbove(path: string): string {
  return /^[a-z0-9+.-]+:/i.test(path) ? "" : path.replace(/\/+[^/]+\/*$/, "");
}

function PlaceRow({ place, source }: { place: EmergencyPlace; source: EmergencySession["source"] }) {
  const { t } = useT();
  const name = placeName(t, place);
  return (
    <div data-testid="emergency-place" className="flex flex-col gap-1 py-3 first:pt-0 last:pb-0">
      <span className="text-sm font-semibold text-stone-text wrap-anywhere">{name}</span>
      {name !== place.location && (
        <span dir="ltr" className="text-start font-mono text-xs text-stone-textMuted wrap-anywhere">
          {place.location}
        </span>
      )}
      <p className="text-xs leading-relaxed text-stone-textMuted wrap-break-word">{placeAdvice(t, place, source)}</p>
    </div>
  );
}

function PlaceRows({ places, source }: { places: EmergencyPlace[]; source: EmergencySession["source"] }) {
  return (
    <Rows>
      {places.map((place) => (
        <PlaceRow key={`${place.kind}:${place.domain ?? ""}:${place.name ?? ""}:${place.location}`} place={place} source={source} />
      ))}
    </Rows>
  );
}

export function EmergencyOpen({
  emergency,
  onEmergency,
  settings,
  hostMountRoot,
  footer,
  start,
  onHold,
  onSignInsSaved,
  onDrop,
  onDone,
  onOldFolder,
  onPairing,
}: {
  emergency: EmergencyState | null;
  onEmergency: (state: EmergencyState) => void;
  settings: Settings | null;
  hostMountRoot: string;
  /** The place in the window's foot for this step's buttons. */
  footer: HTMLElement | null;
  start: EmergencyStart | null;
  /** Told while something is being stored, when the window must not close. */
  onHold: (held: boolean) => void;
  /** Told once the kit's sign-ins are this server's. */
  onSignInsSaved: () => void;
  /** Ends the emergency and leaves this server as it was. */
  onDrop: (id: string) => Promise<void>;
  /** The backups are open. `settings` says whether the old ones came back. */
  onDone: (came: { settings: boolean }) => void;
  onOldFolder?: () => void;
  onPairing?: () => void;
}) {
  const { t, lang } = useT();
  const ownLogin = useOwnLogin();
  const session = emergency?.session;

  // A request for a deposit that waits in the group is where the person left
  // off, so the window opens on that way.
  const [way, setWay] = useState<EmergencyStart>(() => start ?? (askedDeposit() ? "group" : "key"));
  const [inGroup, setInGroup] = useState<boolean | null>(null);
  useEffect(() => {
    getGroup()
      .then((group) => setInGroup(group.ok && group.active))
      .catch(() => setInGroup(false));
  }, []);

  const [phase, setPhase] = useState<Phase>("asking");
  // An emergency from before the window was opened waits for the person.
  const [stop, setStop] = useState<Stop | "resume" | null>(session ? "resume" : null);
  const [failure, setFailure] = useState<Failure | null>(null);
  const [refusal, setRefusal] = useState<string | null>(null);
  const [tried, setTried] = useState<EmergencyPlace[]>([]);

  const agreed = useRef(new Set<Stop>());
  const signInsSaved = useRef(false);
  const reopening = useRef(false);
  const withoutSettings = useRef(false);
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
    };
  }, []);

  const [password, setPassword] = useState("");
  const [folderTyped, setFolder] = useState<string | null>(null);
  const [remote, setRemote] = useState(false);
  const [address, setAddress] = useState("");
  const [signIn, setSignIn] = useState(NO_SIGN_IN);
  const reveal = useReveal();
  const folder = folderTyped ?? placeAbove(settings?.containersPath ?? "");
  const place = (remote ? address : folder).trim();
  const kind = remote ? signInKind(address) : null;

  const [kitName, setKitName] = useState<string | null>(null);
  // A sealed kit waits here for its identity. A plain one is sent and dropped.
  const [sealed, setSealed] = useState<string | null>(null);
  const identity = useRef<HTMLInputElement>(null);

  function forgetSecrets() {
    setPassword("");
    setSignIn((prev) => ({ ...prev, s3Secret: "", restPassword: "" }));
    setSealed(null);
    setKitName(null);
  }

  function enter(next: Phase) {
    setPhase(next);
    onHold(next === "settings" || next === "restarting");
  }

  async function reload(): Promise<EmergencyState | null> {
    const now = await getEmergency().catch(() => null);
    if (!now?.ok || !now.emergency) return null;
    onEmergency(now.emergency);
    return now.emergency;
  }

  function fail(why: Failure) {
    enter("asking");
    setFailure(why);
  }

  /** One request of the emergency. It returns the state to go on from, or null
   *  once it has shown why the emergency cannot go on. */
  async function ask(call: () => Promise<Answer>, stores = true): Promise<EmergencyState | null> {
    setStop(null);
    setFailure(null);
    enter("opening");
    onHold(stores);
    try {
      const res = await call();
      if (gone.current) return null;
      if (res.emergency) onEmergency(res.emergency);
      if (res.ok && res.emergency) return res.emergency;
      if (res.code === "emergency-ended") {
        enter("asking");
        forgetSecrets();
        setRefusal(refusalText(t, res.code, res.error));
        await reload();
      } else if (res.code === "sign-ins-exist") {
        const now = await reload();
        if (now) await go(now);
      } else if (ownLogin.handled(res)) {
        enter("asking");
        setStop("resume");
      } else fail({ text: refusalText(t, res.code, res.error) });
    } catch (err) {
      if (!gone.current) fail({ text: messageOf(err) });
    }
    return null;
  }

  function begin(state: EmergencyState) {
    agreed.current = new Set();
    signInsSaved.current = false;
    withoutSettings.current = false;
    reopening.current = state.backupKey === "locked";
    setRefusal(null);
    setTried([]);
    void go(state);
  }

  async function go(from: EmergencyState) {
    setStop(null);
    setFailure(null);
    let state = from;
    for (;;) {
      const at = state.session;
      const next = nextStep(state, { agreed: agreed.current, signInsSaved: signInsSaved.current, reopening: reopening.current });
      if (next === "nothing" && at?.source === "typed") {
        enter("asking");
        setTried(at.places);
        await onDrop(at.id);
        return;
      }
      forgetSecrets();
      if (isStop(next)) {
        enter("asking");
        setStop(next);
        return;
      }
      if (next === "done" || !at) {
        enter("asking");
        onDone({ settings: true });
        return;
      }
      if (next === "bring-back") {
        await bringBack(at);
        return;
      }
      const answer = await ask(() => (next === "adopt" ? adoptEmergencyKey(at.id) : storeEmergencySignIns(at.id)));
      if (!answer) return;
      if (next === "save-sign-ins") noteSaved();
      state = answer;
    }
  }

  function noteSaved() {
    signInsSaved.current = true;
    onSignInsSaved();
  }

  function agree(...stops: Stop[]) {
    for (const said of stops) agreed.current.add(said);
    if (emergency) void go(emergency);
  }

  async function replaceSignIns(id: string) {
    const state = await ask(() => storeEmergencySignIns(id, true));
    if (!state) return;
    noteSaved();
    await go(state);
  }

  async function tryAgain(id: string) {
    const state = await ask(() => tryEmergencyPlacesAgain(id), false);
    if (state) await go(state);
  }

  async function anotherWay(next: EmergencyWay) {
    setStop(null);
    setFailure(null);
    setWay(next);
    if (session) await onDrop(session.id);
  }

  // What is read is tried on every place, which can take a minute. A window
  // that was closed meanwhile leaves no key behind.
  async function read(call: () => Promise<Answer>) {
    setRefusal(null);
    setTried([]);
    enter("opening");
    try {
      const res = await call();
      if (gone.current) {
        if (res.emergency?.session) void cancelEmergency(res.emergency.session.id).catch(() => undefined);
        return;
      }
      if (res.emergency) onEmergency(res.emergency);
      if (res.ok && res.emergency) {
        begin(res.emergency);
        return;
      }
      enter("asking");
      if (!ownLogin.handled(res) && res.code !== "kit-sealed") setRefusal(refusalText(t, res.code, res.error));
      return res.code;
    } catch (err) {
      if (gone.current) return;
      enter("asking");
      setRefusal(messageOf(err));
    }
  }

  const ready = password.trim() !== "" && place !== "";
  function open() {
    if (ready) void read(() => readEmergencyKey(password.trim(), place, typedSignIn(kind, signIn)));
  }

  async function readKit(text: string, name: string) {
    setKitName(name);
    setSealed(null);
    if ((await read(() => readEmergencyKit(text))) === "kit-sealed") setSealed(text);
  }

  function openSealed() {
    if (sealed === null) return;
    const secret = takeIdentity(identity);
    void read(() => readEmergencyKit(sealed, secret));
  }

  // A save sends the whole settings, so it starts from a fresh read. One taken
  // when the window opened would roll back what changed since.
  async function saveOnto(patch: Partial<Settings>): Promise<string | null> {
    const latest = await getSettings();
    if (!latest.ok) return latest.error ?? t("config.loadSettingsFailed");
    const res = await putSettings({ ...latest.settings, ...patch });
    return res.ok ? null : placementErrorText(t, lang, res, "settings.error");
  }

  async function attach(id: string): Promise<string | null> {
    const res = await attachEmergencyPlaces(id);
    return res.ok ? null : refusalText(t, res.code, res.error);
  }

  /** Brings the old server's settings back from its self-backup. Without one
   *  the places of the emergency are all this server learns about the old one. */
  async function bringBack(at: EmergencySession) {
    enter("settings");
    const self = withoutSettings.current ? undefined : selfBackupPlace(at.places);
    try {
      if (self) {
        const offsite = self.source === "offsite";
        const refused = (await saveOnto(offsite ? { configOffsite: self.at } : { configPath: self.at })) ?? (offsite ? await attach(at.id) : null);
        const failed = refused ?? (await restoreSettings(self.source, at.id));
        if (failed !== null) fail({ text: failed, settings: true });
        return;
      }
      const refused = (await saveOnto({ ...settingsOfPlaces(at.places), encryptionEnabled: at.encrypted })) ?? (await attach(at.id));
      if (refused !== null) {
        fail({ text: refused });
        return;
      }
      window.dispatchEvent(new Event("bv:settings-changed"));
      enter("asking");
      onDone({ settings: false });
    } catch (err) {
      fail({ text: messageOf(err), settings: self !== undefined });
    }
  }

  async function blockedBy(source: "local" | "offsite"): Promise<string | null> {
    const check = await checkRestoreOnce({ kind: "config", snapshotId: "latest", source: source === "offsite" ? source : undefined });
    const blocked = restoreBlockReason(check, t);
    if (blocked === undefined) return null;
    const failed = check.state.phase === "done" ? check.state.result.checks?.find((c) => c.status === "fail") : undefined;
    const detail = check.state.phase === "error" ? check.state.error : failed?.detail;
    return failed?.id === "key" ? t("emergency.keyRemedy") : [blocked, detail].filter(Boolean).join(" ");
  }

  /** Returns why the settings did not come back, null once the server restarts
   *  with them. */
  async function restoreSettings(source: "local" | "offsite", id?: string): Promise<string | null> {
    const blocked = await blockedBy(source);
    if (blocked !== null) return blocked;
    const res = await restoreConfig("latest", source === "offsite" ? source : undefined, id);
    if (!res.ok && !res.code && /APP_KEY/i.test(res.error ?? "")) return t("emergency.keyRemedy");
    // Without a staged snapshot the restart would apply nothing.
    if (!res.ok || !res.staged) return refusalText(t, res.code, res.error);
    if (!res.autoRestart) {
      enter("manual");
      return null;
    }
    enter("restarting");
    if (await waitForAppBack()) comeBack();
    else enter("reload");
    return null;
  }

  function comeBack() {
    window.location.assign(withinBase(emergencyPath("selection")));
  }

  async function bringOwnSettingsBack() {
    setRefusal(null);
    enter("settings");
    try {
      const local = await blockedBy("local");
      const source = local !== null && settings?.configOffsite ? "offsite" : "local";
      const failed = local !== null && source === "local" ? local : await restoreSettings(source);
      if (failed === null) return;
      setRefusal(failed);
    } catch (err) {
      setRefusal(messageOf(err));
    }
    enter("asking");
  }

  const continueButton = (onClick: () => void) => (
    <Button label={t("desk.continue")} labelKey={null} glyph={<IconForward />} tone="accent" onClick={onClick} />
  );
  const retryButton = (onClick: () => void, tone: "accent" | "neutral" = "accent") => (
    <Button label={t("anomaly.retry")} labelKey={null} glyph={<IconRetry />} tone={tone} onClick={onClick} />
  );
  const another = session && !sessionKeyInUse(emergency) && (
    <Button label={t("emergency.another")} labelKey={null} glyph={<IconBack />} tone="subtle" onClick={() => void anotherWay("key")} />
  );

  let body: ReactNode = null;
  let buttons: ReactNode = null;

  if (phase === "opening" || phase === "settings" || phase === "restarting") {
    const line = { opening: "emergency.opening", settings: "emergency.settingsWork", restarting: "emergency.restarting" } as const;
    body = (
      <div role="status" className="flex flex-col gap-3">
        <ProgressBar percent={0} active inline label={t(line[phase])} />
        {phase === "restarting" && session && <p className="text-xs text-stone-textMuted">{t("emergency.loginStays")}</p>}
      </div>
    );
  } else if (phase === "manual" || phase === "reload") {
    body = <Note tone="warn">{t(phase === "manual" ? "recovery.configManualRestart" : "recovery.configReloadWhenBack")}</Note>;
    buttons = <Button label={t("recovery.configReload")} labelKey="recovery.configReload" tone="accent" onClick={comeBack} />;
  } else if (failure && emergency) {
    body = <Note tone="fail">{failure.text}</Note>;
    buttons = (
      <>
        {failure.settings ? (
          <Button
            label={t("emergency.goWithout")}
            labelKey={null}
            glyph={<IconForward />}
            tone="subtle"
            onClick={() => {
              withoutSettings.current = true;
              void go(emergency);
            }}
          />
        ) : (
          another
        )}
        {retryButton(() => void go(emergency))}
      </>
    );
  } else if (stop && session) {
    const problems = problemPlaces(session.places);
    const rows = problems.length > 0 && <PlaceRows places={problems} source={session.source} />;
    const readable = session.places.some((p) => p.state === "readable");
    switch (stop) {
      case "resume":
        body = <p className="text-sm text-stone-text">{t("emergency.resume")}</p>;
        buttons = (
          <>
            {another}
            {continueButton(() => begin(emergency))}
          </>
        );
        break;
      case "own-backups":
        body = <Note tone="warn">{t("emergency.code.adopt-own-backups")}</Note>;
        buttons = (
          <>
            {another}
            {onOldFolder && (
              <Button label={t("restorePage.oldFolder")} labelKey={null} glyph={<IconRestore />} tone="accent" onClick={onOldFolder} />
            )}
          </>
        );
        break;
      case "kit": {
        const newer = session.kit.newerWith;
        body = (
          <>
            {newer && (
              <Note tone="warn">
                {t("emergency.newerWith")
                  .replaceAll("{member}", () => newer)
                  .replace("{server}", () => session.kit.server || t("emergency.thisServer"))}
              </Note>
            )}
            {session.places
              .filter((p) => p.kind === "shared" && p.held)
              .map((p) => (
                <Note key={p.location} tone="neutral">
                  {t("emergency.heldShared").replace("{name}", () => p.name ?? "")}
                </Note>
              ))}
          </>
        );
        buttons = (
          <>
            {newer && (
              <Button
                label={t("emergency.askNewer").replace("{member}", () => newer)}
                labelKey={null}
                glyph={<IconFleet />}
                onClick={() => void anotherWay("group")}
              />
            )}
            {continueButton(() => agree("kit"))}
          </>
        );
        break;
      }
      case "nothing":
        body = (
          <>
            <Note tone="warn">{t(session.places.length === 0 ? "emergency.noPlaces" : "emergency.code.adopt-nothing-readable")}</Note>
            {rows}
          </>
        );
        buttons = (
          <>
            {another}
            {session.places.length > 0 && retryButton(() => void tryAgain(session.id))}
          </>
        );
        break;
      case "set-up":
        body = <Note tone="warn">{t("emergency.setUp")}</Note>;
        buttons = (
          <>
            {another}
            <ConfirmButton
              label={t("desk.continue")}
              labelKey={null}
              glyph={<IconForward />}
              tone="accent"
              question={t("emergency.setUpAsk")}
              onConfirm={() => agree("set-up")}
            />
          </>
        );
        break;
      case "replace-sign-ins":
        body = (
          <Note tone="warn">{t("emergency.signInsReplaces").replace("{list}", () => replacedText(t, lang, session.replaces))}</Note>
        );
        buttons = (
          <>
            {readable ? (
              <Button
                label={t("emergency.goWithout")}
                labelKey={null}
                glyph={<IconForward />}
                tone="subtle"
                onClick={() => agree("replace-sign-ins", "places")}
              />
            ) : (
              another
            )}
            <ConfirmButton
              label={t("emergency.signInsSave")}
              labelKey={null}
              glyph={<IconSave />}
              tone="accent"
              question={t("emergency.signInsAsk")}
              onConfirm={() => void replaceSignIns(session.id)}
            />
          </>
        );
        break;
      case "sign-in": {
        const missing = problems.filter((p) => p.state === "sign-in");
        const byRclone = missing.filter((p) => p.location.startsWith("rclone:"));
        body = (
          <>
            {rows}
            {byRclone.length < missing.length && <CloudCard t={t} hueIndex={5} nested />}
            {byRclone.length > 0 && <RcloneCard t={t} hueIndex={6} nested />}
          </>
        );
        buttons = (
          <>
            {readable ? (
              <Button
                label={t("emergency.goWithout")}
                labelKey={null}
                glyph={<IconForward />}
                tone="subtle"
                onClick={() => agree("places")}
              />
            ) : (
              another
            )}
            {retryButton(() => void tryAgain(session.id))}
          </>
        );
        break;
      }
      case "places":
        body = (
          <>
            <p className="text-sm text-stone-text">{t("emergency.placesLeft")}</p>
            {rows}
          </>
        );
        buttons = (
          <>
            {retryButton(() => void tryAgain(session.id), "neutral")}
            {continueButton(() => agree("places"))}
          </>
        );
        break;
    }
  } else {
    const other = (to: EmergencyWay) => {
      const look = {
        kit: ["emergency.way.kit", <IconImport key="kit" />],
        group: ["emergency.way.group", <IconFleet key="group" />],
        key: ["emergency.way.password", <IconKey key="key" />],
      } as const;
      return (
        <Button
          key={to}
          label={t(look[to][0])}
          labelKey={null}
          glyph={look[to][1]}
          tone="subtle"
          onClick={() => {
            setRefusal(null);
            setWay(to);
          }}
        />
      );
    };
    body = (
      <>
        {emergency?.backupKey === "locked" && <Note tone="fail">{t("emergency.code.backup-key-locked")}</Note>}
        {way === "settings" && <p className="text-sm text-stone-text">{t("emergency.settingsIntro")}</p>}
        {way === "kit" && (
          <>
            <KitPicker name={kitName} onPick={(text, name) => void readKit(text, name)} />
            {sealed !== null && (
              <>
                <p className="text-sm text-stone-text">{t("emergency.code.kit-sealed")}</p>
                <KitIdentityField inputRef={identity} onEnter={openSealed} />
              </>
            )}
          </>
        )}
        {way === "group" && (
          <EmergencyGroup
            active={inGroup}
            footer={footer}
            onEmergency={(state) => {
              onEmergency(state);
              begin(state);
            }}
            onPairing={onPairing}
          />
        )}
        {way === "key" && (
          <>
            <p className="text-sm text-stone-text">{t("emergency.openIntro")}</p>
            <div className="flex flex-col gap-2">
              <SettingRow label={t("emergency.password")} hint={t("emergency.passwordHint")} htmlFor="emergency-password">
                <RevealInput
                  {...reveal}
                  id="emergency-password"
                  value={password}
                  spellCheck={false}
                  autoComplete="off"
                  onChange={(e) => setPassword(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") open();
                  }}
                  wrapperClassName="w-72 max-w-full"
                  className={EMERGENCY_FIELD}
                />
              </SettingRow>
              <SettingRow label={t("emergency.entrySource")} hint={t("emergency.placeHint")}>
                <Selector
                  items={[
                    { id: "folder", label: t("oldFolder.folder") },
                    { id: "remote", label: t("oldFolder.remote") },
                  ]}
                  label={t("emergency.entrySource")}
                  select="one"
                  active={remote ? "remote" : "folder"}
                  onChange={(id) => setRemote(id === "remote")}
                  inline
                />
              </SettingRow>
              {remote ? (
                <>
                  <input
                    aria-label={t("oldFolder.remote")}
                    value={address}
                    spellCheck={false}
                    autoComplete="off"
                    onChange={(e) => setAddress(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") open();
                    }}
                    placeholder={t("oldFolder.remotePlaceholder")}
                    dir="ltr"
                    className={EMERGENCY_FIELD}
                  />
                  <SignInFields kind={kind} value={signIn} onChange={setSignIn} onEnter={open} />
                </>
              ) : (
                <FolderBrowser label={t("oldFolder.folder")} value={folder} hostMountRoot={hostMountRoot} onChange={setFolder} />
              )}
            </div>
            {tried.length > 0 && <PlaceRows places={tried} source="typed" />}
          </>
        )}
        {refusal && <Note tone="fail">{refusal}</Note>}
        <div className="flex flex-wrap gap-2">{(["key", "kit", "group"] as const).filter((to) => to !== way).map(other)}</div>
      </>
    );
    if (way === "settings") {
      buttons = (
        <ConfirmButton
          label={t("emergency.settingsRestore")}
          labelKey={null}
          glyph={<IconRestore />}
          tone="accent"
          question={t("emergency.setUpAsk")}
          onConfirm={() => void bringOwnSettingsBack()}
          disabled={!settings}
        />
      );
    } else if (way === "kit" && sealed !== null) {
      buttons = <Button label={t("kit.open")} labelKey={null} glyph={<IconKey />} tone="accent" onClick={openSealed} />;
    } else if (way === "key") {
      buttons = (
        <Button label={t("instances.open")} labelKey={null} glyph={<IconKey />} tone="accent" onClick={open} disabled={!ready} />
      );
    }
  }

  return (
    <>
      {session?.kit.server && phase !== "manual" && phase !== "reload" && (
        <p data-testid="emergency-kit" className="text-sm text-stone-text">
          {t(session.kit.writtenAt ? "emergency.kitOf" : "emergency.kitOfUndated")
            .replace("{server}", () => session.kit.server ?? "")
            .replace("{when}", () => formatRecent(session.kit.writtenAt ?? 0, lang))}
        </p>
      )}
      {body}
      {footer && buttons && createPortal(buttons, footer)}
      {ownLogin.dialog}
    </>
  );
}
