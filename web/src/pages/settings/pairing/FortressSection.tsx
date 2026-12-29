// The rows and the section the Pairing page builds on the fortress. One phrase
// opens the group and the fortress alike, so the page speaks of the group only.
import { useMemo, useRef, useSyncExternalStore, useState, type ReactNode } from "react";
import { useNavigate } from "react-router-dom";
import {
  createFortressFlow,
  fill,
  fortressText,
  joinRefusalText,
  listOf,
  openRefusalText,
  phraseReady,
  type ChangeAnswer,
  type FortressAnswer,
  type FortressApp,
  type FortressInstance,
  type FortressLogLine,
  type FortressStatusReport,
  type FortressText,
  type PhraseAnswer,
} from "@glimstone/core";
import { Button } from "@glimstone/react/Button";
import { FieldRow } from "@glimstone/react/FieldRow";
import { FortressStatusWindow } from "@glimstone/react/FortressStatusWindow";
import { glyphFor } from "@glimstone/react/glyphs";
import { Window } from "@glimstone/react/Window";
import { Fortress, FortressPhraseRow } from "@glimstone/react/Fortress";
import { FortressPermissions } from "@glimstone/react/FortressPermissions";
import { ConfirmButton } from "../../../components/ConfirmButton";
import { IconFleet } from "../../../components/navGlyphs";
import {
  changeFortressPhrase,
  failureOf,
  fortressMemberStatus,
  joinFortress,
  leaveFortress,
  openFortressMember,
  rejoinFortress,
  removeFortressMember,
  setFortressPermission,
  showFortressPhrase,
  showPhrase,
  type FortressState,
  type GroupState,
  type NodeKind,
} from "../../../lib/api";
import { withinBase } from "../../../lib/base";
import { useT } from "../../../lib/i18n";
import { formatTs } from "../../../lib/reltime";
import { useToast } from "../../../lib/toast";
import { fortressPermissions, permissionOf } from "./fortressModel";
import { refusalText } from "./ThisInstanceCard";

// The logo lets the permissions show BombVault beside the app it works with.
const APP = { id: "bombvault", name: "BombVault", logo: "/logo.svg" };
// The words BombVault's own buttons use for the same acts, so that they wear
// the same glyphs: a new phrase is a key rotated.
const LABEL_KEYS = {
  join: "pairing.join",
  showPhrase: "pairing.show",
  changePhrase: "api.rotate",
  remove: "fortress.remove",
  later: "fortress.dismiss",
};

/** useFortressText is GlimStone's words with BombVault's own where they would
 *  name the fortress or where this page says more. */
export function useFortressText(): FortressText {
  const { t, lang } = useT();
  return useMemo(() => {
    const own = fortressText(lang);
    return {
      ...own,
      showOthers: t("instances.fortressApps"),
      about: t("fortress.about"),
      enterPhrase: t("pairing.enter"),
      phraseWhere: t("fortress.phraseWhere"),
      phraseBody: t("pairing.wordsTip"),
      phraseMoved: t("fortress.phraseMoved"),
      changePhraseAbout: t("fortress.changePhraseAbout"),
      changeBody: t("fortress.changeBody"),
      changeAway: t("fortress.changeAway"),
      changedLeft: t("fortress.changedLeft"),
      scanHint: t("pairing.qrCaption"),
      joinRefused: t("pairing.joinError"),
      joinLocked: t("fortress.joinLocked"),
      removeBack: t("fortress.removeBack"),
      removedBody: t("fortress.removedBody"),
      removedNote: t("fortress.removedNote"),
      openRefused: { ...own.openRefused, permission_off: t("fortress.openOff"), removed: t("fortress.openRemoved") },
    };
  }, [lang, t]);
}

/** revealPhrase asks for the phrase again: the fortress's while this
 *  instance keeps it, the group's otherwise. Both want a fresh sign-in, and
 *  an older one brings up the password question before the request goes
 *  again. forKind names the kind of instance it is shown to add. */
export function revealPhrase(fortress: boolean, forKind?: NodeKind) {
  return fortress ? showFortressPhrase(forKind) : showPhrase(forKind);
}

/** changePhrase asks the server for a new phrase and words its answer for GlimStone's flow. */
async function changePhrase(text: FortressText): Promise<ChangeAnswer> {
  const r = await changeFortressPhrase().catch(() => ({ ok: false as const, error: text.failed, phrase: undefined, left: undefined }));
  if (!r.ok || !r.phrase) return { error: r.error ?? text.failed };
  const left = (r.left ?? []).map((l) => (l.name ? fill(text.memberOn, { app: l.name, device: l.device }) : l.device));
  return { words: r.phrase.split(" "), left };
}

/** The status window of a member without pages of its own, while it loads
 *  and once it answered. */
interface StatusShown {
  app: FortressApp;
  instance: FortressInstance;
  report?: FortressStatusReport;
  log?: FortressLogLine[];
  error?: string;
}

/** useOpenMember opens another member from its card: its own pages in a tab
 *  of their own where it offers them, else its status and the end of its log
 *  in a window, as for a plugin, whose pages live in Unraid. A refusal says
 *  why in a toast. */
export function useOpenMember(view: FortressState, text: FortressText): [(app: FortressApp, instance: FortressInstance) => void, ReactNode] {
  const { lang } = useT();
  const { push } = useToast();
  const [shown, setShown] = useState<StatusShown | null>(null);

  const refusal = (code?: string) => {
    if (code === "own-login-needed") return failureOf(403, code).message;
    return openRefusalText(text, code ?? "unreachable");
  };

  const openPages = async (id: string) => {
    const r = await openFortressMember(id).catch(() => null);
    if (r?.ok && r.path) window.open(withinBase(r.path), "_blank", "noopener");
    else push(refusal(r?.code), "fail");
  };

  const showStatus = async (app: FortressApp, instance: FortressInstance) => {
    setShown({ app, instance });
    const r = await fortressMemberStatus(instance.id, lang).catch(() => null);
    const answer: StatusShown = { app, instance };
    if (r?.ok && r.report) {
      answer.report = { ...r.report, next: r.report.next.map((n) => ({ title: n.title, at: formatTs(n.at) })) };
      answer.log = (r.log ?? []).map((l) => ({ at: formatTs(l.at), level: l.level, text: l.text }));
    } else {
      answer.error = refusal(r?.code);
    }
    setShown((current) => (current?.instance.id === instance.id ? answer : current));
  };

  const open = (app: FortressApp, instance: FortressInstance) => {
    if (view.members.find((m) => m.id === instance.id)?.opens) void openPages(instance.id);
    else void showStatus(app, instance);
  };

  return [
    open,
    shown && (
      <FortressStatusWindow
        app={shown.app}
        instance={shown.instance}
        report={shown.report}
        log={shown.log}
        loading={!shown.report && shown.error === undefined}
        error={shown.error}
        text={text}
        lang={lang}
        onClose={() => setShown(null)}
      />
    ),
  ];
}

/** useChangePhrase asks for a new phrase and reads the page again once there is one. */
function useChangePhrase(onChanged: () => void): () => Promise<ChangeAnswer> {
  const text = useFortressText();
  return () =>
    changePhrase(text).then((answer) => {
      if (answer.words) onChanged();
      return answer;
    });
}

/** usePhraseHandlers is what showing and changing the phrase need, for the card that holds the phrase row. */
function usePhraseHandlers(view: FortressState, group: GroupState, onChanged: () => void) {
  const text = useFortressText();
  // An own relay rides along on a second line of the code, since the app has
  // no other way to learn its address.
  const phraseQr = group.relay.mode === "own" ? (words: string[]) => `${words.join(" ")}\n${group.relay.url}` : undefined;
  const onShowPhrase = async (): Promise<PhraseAnswer> => {
    const r = await revealPhrase(view.phrase).catch(() => ({ ok: false as const, error: text.failed, phrase: undefined }));
    if (r.ok && r.phrase) return { words: r.phrase.split(" ") };
    return { error: r.error ?? text.failed };
  };
  const onChangePhrase = useChangePhrase(onChanged);
  return { onShowPhrase, onChangePhrase, phraseQr };
}

export function PhraseRow({ view, group, onChanged }: { view: FortressState; group: GroupState; onChanged: () => void }) {
  const { lang } = useT();
  const text = useFortressText();
  const phrase = usePhraseHandlers(view, group, onChanged);
  return (
    <FortressPhraseRow
      text={text}
      lang={lang}
      app={APP}
      onShowPhrase={view.phrase || group.active ? phrase.onShowPhrase : undefined}
      phraseQr={phrase.phraseQr}
      onChangePhrase={view.phrase && !view.steppedOut ? phrase.onChangePhrase : undefined}
      pairedWith={view.pairedWith}
      labelKeys={LABEL_KEYS}
    />
  );
}

function useAct(act: () => Promise<FortressState>, onChanged: () => void): [boolean, () => Promise<void>] {
  const { push } = useToast();
  const text = useFortressText();
  const [busy, setBusy] = useState(false);
  const run = async () => {
    setBusy(true);
    const r = await act().catch(() => null);
    setBusy(false);
    if (r?.ok) onChanged();
    else push(r?.error ?? text.failed, "fail");
  };
  return [busy, run];
}

/** LeaveRow ends both, the pairing with the devices and the one with the other apps. */
export function LeaveRow({ onChanged }: { onChanged: () => void }) {
  const { t } = useT();
  const [busy, leave] = useAct(leaveFortress, onChanged);
  return (
    <FieldRow data-search-row={t("fortress.groupRow")} label={t("fortress.groupRow")} hint={fill(t("fortress.groupAbout"), { app: APP.name })}>
      <ConfirmButton label={t("pairing.leave")} labelKey="pairing.leave" question={t("fortress.groupAsk")} tone="neutral" busy={busy} onConfirm={() => void leave()} />
    </FieldRow>
  );
}

/** RejoinRow brings the other apps back to an instance that stepped away from them. */
export function RejoinRow({ onChanged }: { onChanged: () => void }) {
  const { t } = useT();
  const text = useFortressText();
  const [busy, rejoin] = useAct(rejoinFortress, onChanged);
  return (
    <FieldRow label={text.showOthers} hint={fill(t("fortress.steppedOut"), { app: APP.name })}>
      <Button label={text.rejoin} labelKey="pairing.join" busy={busy} onClick={() => void rejoin()} data-fortress="rejoin" />
    </FieldRow>
  );
}

/** OtherAppsRow names the other apps of the group, whose cards stand on the Instances page, and leads there. */
export function OtherAppsRow({ apps }: { apps: FortressApp[] }) {
  const { t, lang } = useT();
  const text = useFortressText();
  const navigate = useNavigate();
  return (
    <FieldRow
      data-search-row={text.showOthers}
      label={text.showOthers}
      hint={text.about}
      drawn={
        <span className="glim-fortress-switch-text">
          <span className="glim-fortress-switch-name">{text.showOthers}</span>
          <span className="glim-fortress-sub">{listOf(lang, apps.map((app) => app.name))}</span>
        </span>
      }
    >
      <Button label={t("instances.title")} labelKey="instances.title" glyph={<IconFleet />} onClick={() => navigate("/instances")} />
    </FieldRow>
  );
}

/** useJoin enters twelve words and words the server's answer for GlimStone's flow. */
function useJoin(onChanged: () => void): (words: string[]) => Promise<FortressAnswer> {
  const { t } = useT();
  const text = useFortressText();
  return async (words) => {
    const r = await joinFortress(words.join(" ")).catch(() => null);
    if (r?.ok) {
      onChanged();
      return { ok: true };
    }
    if (r?.code === "closedUntilNewPhrase") return { code: r.code };
    if (r?.code === "inFortress") return { error: t("fortress.inFortress") };
    return { error: r ? refusalText(t, r) : text.failed };
  };
}

/** OtherApps draws the cards of the other apps, which get what asks before one
 *  of them goes, and names the apps that were removed since the phrase last
 *  changed. With neither it stays mounted out of sight, since its window still
 *  shows the new phrase after the last removed app is off the list. */
export function OtherApps({
  view,
  onChanged,
  children,
}: {
  view: FortressState;
  onChanged: () => void;
  children?: (remove: (id: string, name: string) => void) => ReactNode;
}) {
  const { lang } = useT();
  const text = useFortressText();
  const onChangePhrase = useChangePhrase(onChanged);

  const onRemove = async (id: string): Promise<FortressAnswer> => {
    const r = await removeFortressMember(id);
    if (!r.ok) return { error: r.error ?? text.failed };
    onChanged();
    return { ok: true };
  };

  return (
    <div className={children || view.removed.length > 0 ? undefined : "hidden"}>
      <Fortress
        text={text}
        lang={lang}
        app={APP}
        joined
        hideSwitch
        showOthers={false}
        apps={[]}
        permissions={[]}
        onPermission={() => Promise.resolve({})}
        onJoin={() => Promise.resolve({})}
        onRemove={onRemove}
        onChangePhrase={view.phrase ? onChangePhrase : undefined}
        removed={view.removed.map((r) => fill(text.memberOn, { app: r.name, device: r.device }))}
        pairedWith={view.pairedWith}
        labelKeys={LABEL_KEYS}
      >
        {children}
      </Fortress>
    </div>
  );
}

/** FortressSection is what the other apps of the group may do, and the line
 *  that no new app can join after one was removed. */
export function FortressSection({
  view,
  apps,
  hueIndex,
  onChanged,
}: {
  view: FortressState;
  apps: FortressApp[];
  hueIndex: number;
  onChanged: () => void;
}) {
  const { t } = useT();
  const { push } = useToast();
  const text = useFortressText();

  const onPermission = async (id: string, on: boolean): Promise<FortressAnswer> => {
    const r = await setFortressPermission(permissionOf(id, on));
    if (!r.ok) return { error: r.error ?? text.failed };
    onChanged();
    return { ok: true };
  };

  return (
    <>
      <OtherApps view={view} onChanged={onChanged} />
      {apps.length > 0 && (
        <FortressPermissions
          text={text}
          app={APP}
          apps={[APP, ...apps]}
          permissions={fortressPermissions(view.permissions, view.members, t)}
          onPermission={onPermission}
          notify={(message, severity) => push(message, severity)}
          hueIndex={hueIndex}
        />
      )}
    </>
  );
}

/**
 * Says that the group has a new phrase BombVault could not follow on its own,
 * and takes its words. With them BombVault stays the member it was.
 */
export function NewWords({ onChanged }: { onChanged: () => void }) {
  const text = useFortressText();
  const onJoin = useJoin(onChanged);
  const latest = useRef({ text, onJoin });
  latest.current = { text, onJoin };
  const flow = useMemo(
    () =>
      createFortressFlow(() => ({
        onJoin: latest.current.onJoin,
        failed: latest.current.text.failed,
        joinRefusal: (code) => joinRefusalText(latest.current.text, code),
      })),
    [],
  );
  const s = useSyncExternalStore(flow.subscribe, flow.state, flow.state);
  const w = s.window?.kind === "join" ? s.window : null;

  return (
    <>
      <div className="glim-fortress-removed" data-fortress="moved" role="status">
        {glyphFor("info")}
        <span>
          <strong>{text.changedTitle}</strong> {fill(text.phraseMoved, { app: APP.name })}
        </span>
        <Button label={text.enterPhrase} labelKey="pairing.join" tone="subtle" onClick={flow.openJoin} data-fortress="open-new-words" />
      </div>
      {w && (
        <Window
          title={text.changedTitle}
          size="wide"
          text={{ cancel: text.cancel, close: text.close }}
          onClose={flow.close}
          actions={[
            {
              label: text.join,
              labelKey: "pairing.join",
              primary: true,
              disabled: s.busy === "join" || !phraseReady(w.words),
              attrs: { "data-fortress": "join" },
              onClick: () => {
                void flow.join();
                return false;
              },
            },
          ]}
        >
          <form
            className="glim-fortress-text"
            onSubmit={(e) => {
              e.preventDefault();
              void flow.join();
            }}
          >
            <p>{fill(text.phraseMoved, { app: APP.name })}</p>
            <div className="glim-phrase-fields">
              {w.words.map((word, i) => (
                <label key={i} className="glim-phrase-field">
                  <span className="glim-phrase-number glim-num">{i + 1}</span>
                  <input
                    className="glim-input"
                    data-word={i}
                    value={word}
                    aria-label={fill(text.word, { n: i + 1 })}
                    autoComplete="off"
                    autoCapitalize="none"
                    autoCorrect="off"
                    spellCheck={false}
                    onChange={(e) => flow.enter(i, e.target.value)}
                  />
                </label>
              ))}
            </div>
            <button type="submit" hidden />
            <p className="glim-fortress-sub">{text.phraseWhere}</p>
            {s.error && (
              <p className="glim-fortress-error" role="alert">
                {s.error}
              </p>
            )}
          </form>
        </Window>
      )}
    </>
  );
}
