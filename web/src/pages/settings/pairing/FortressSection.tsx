// The fortress on the Pairing page, built from GlimStone's parts as in the
// other apps: the Fortress card with the one phrase, its change, stepping out
// and leaving the group, and the Fortress with the other apps and their permissions.
import { useMemo, useRef, useSyncExternalStore, useState, type ReactNode } from "react";
import {
  createFortressFlow,
  fill,
  fortressText,
  joinRefusalText,
  openRefusalText,
  phraseReady,
  storedShowOthers,
  storeShowOthers,
  type ChangeAnswer,
  type FortressAnswer,
  type FortressApp,
  type FortressInstance,
  type FortressLogLine,
  type FortressPermission,
  type FortressStatusReport,
  type FortressText,
  type PhraseAnswer,
} from "@glimstone/core";
import { Button } from "@glimstone/react/Button";
import { FieldRow } from "@glimstone/react/FieldRow";
import { FortressStatusWindow } from "@glimstone/react/FortressStatusWindow";
import { glyphFor } from "@glimstone/react/glyphs";
import { Window } from "@glimstone/react/Window";
import { Fortress, FortressPairing, FortressPhraseRow, FortressSwitchRow } from "@glimstone/react/Fortress";
import { ConfirmButton } from "../../../components/ConfirmButton";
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
  stepOutOfFortress,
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
  rejoin: "pairing.join",
  leave: "pairing.leave",
  showPhrase: "pairing.show",
  changePhrase: "api.rotate",
  remove: "fortress.remove",
  later: "fortress.dismiss",
};

/** GiveBack is the setting that lets the apps in the fortress take their own
 *  backups back at all. */
export interface GiveBack {
  on: boolean;
  onChange: (on: boolean) => void;
}

/** useFortressText is GlimStone's words for the fortress with BombVault's own
 *  where this page says more: members away follow a new phrase for 30 days. */
export function useFortressText(): FortressText {
  const { t, lang } = useT();
  return useMemo(() => {
    const own = fortressText(lang);
    return {
      ...own,
      pairing: t("fortress.title"),
      enterPhrase: own.joinTitle,
      outHint: t("fortress.outBody"),
      phraseWhere: t("fortress.phraseWhere"),
      changePhraseAbout: t("fortress.changePhraseAbout"),
      changeBody: t("fortress.changeBody"),
      changeAway: t("fortress.changeAway"),
      changedLeft: t("fortress.changedLeft"),
      scanHint: t("pairing.qrCaption"),
      // Leaving ends the group as well, since stepping out is the way out of the fortress alone.
      leaveRow: t("fortress.groupRow"),
      leaveAbout: t("fortress.groupAbout"),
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
  const onChangePhrase = (): Promise<ChangeAnswer> =>
    changePhrase(text).then((answer) => {
      if (answer.words) onChanged();
      return answer;
    });
  return { onShowPhrase, onChangePhrase, phraseQr };
}

/** PhraseRow is Show phrase and Change on the card of an instance in a fortress. */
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

/** answerOf words the server's answer to a step out, a rejoin or a leave for
 *  GlimStone's flow, and reads the fortress again once it went through. */
async function answerOf(act: () => Promise<FortressState>, failed: string, onChanged: () => void): Promise<FortressAnswer> {
  const r = await act().catch(() => null);
  if (!r?.ok) return { error: r?.error ?? failed };
  onChanged();
  return { ok: true };
}

/** GroupLeaveRow takes BombVault out of the group and the fortress together,
 *  on the button's second press, since stepping out leaves the group as it is. */
function GroupLeaveRow({ onLeave }: { onLeave: () => Promise<FortressAnswer> }) {
  const { t } = useT();
  const { push } = useToast();
  const [busy, setBusy] = useState(false);
  const leave = async () => {
    setBusy(true);
    const r = await onLeave();
    setBusy(false);
    if (r.error) push(r.error, "fail");
  };
  return (
    <FieldRow label={t("fortress.groupRow")} hint={fill(t("fortress.groupAbout"), { app: APP.name })}>
      <ConfirmButton label={t("pairing.leave")} labelKey="pairing.leave" question={t("fortress.groupAsk")} tone="neutral" busy={busy} onConfirm={() => void leave()} />
    </FieldRow>
  );
}

/**
 * The fortress on the Pairing page. Inside one, the Fortress card shows the
 * phrase behind a fresh sign-in, changes it, steps BombVault out for now and
 * back in, lets it leave together with the group, and says when the fortress
 * moved to a phrase this instance has not followed. The Fortress card
 * follows with the other apps and what they may do. Outside, it
 * says so, and its twelve words join one. Giving an app its own backup back
 * needs the permission and the setting that lets backups go back at all, so
 * that permission's one switch turns both.
 */
export function FortressSection({
  view,
  apps,
  group,
  giveBack,
  hueStart,
  onChanged,
}: {
  view: FortressState;
  apps: FortressApp[];
  group: GroupState;
  giveBack?: GiveBack;
  hueStart: number;
  /** Reads the group and the fortress again after a join, a new phrase or a leave. */
  onChanged: () => void;
}) {
  const { t, lang } = useT();
  const { push } = useToast();
  const text = useFortressText();
  const [onOpen, statusWindow] = useOpenMember(view, text);
  const all = fortressPermissions(view.permissions, view.members, t);
  const givesBack = (p: FortressPermission | undefined) => !!giveBack && !!p && p.from === APP.id && p.id.endsWith(" backup.import");
  const permissions = all.map((p) => (givesBack(p) ? { ...p, on: p.on && !!giveBack?.on } : p));
  const giveBackAt = all.find(givesBack)?.id;
  const phrase = usePhraseHandlers(view, group, onChanged);
  const showsPhrase = view.phrase || (group.active && !view.joined);
  const [showOthers, setOthers] = useState(storedShowOthers);
  const setShowOthers = (on: boolean) => {
    storeShowOthers(on);
    setOthers(on);
  };

  const onJoin = async (words: string[]): Promise<FortressAnswer> => {
    const r = await joinFortress(words.join(" ")).catch(() => null);
    if (r?.ok) {
      onChanged();
      return { ok: true };
    }
    if (r?.code === "closedUntilNewPhrase") return { code: r.code };
    if (r?.code === "inFortress") return { error: t("fortress.inFortress") };
    return { error: r ? refusalText(t, lang, r) : text.failed };
  };
  const onLeave = () => answerOf(leaveFortress, text.failed, onChanged);
  const onStepOut = () => answerOf(stepOutOfFortress, text.failed, onChanged);
  const onRejoin = () => answerOf(rejoinFortress, text.failed, onChanged);
  const onRemove = async (id: string): Promise<FortressAnswer> => {
    const r = await removeFortressMember(id);
    if (!r.ok) return { error: r.error ?? text.failed };
    onChanged();
    return { ok: true };
  };
  const onPermission = async (id: string, on: boolean): Promise<FortressAnswer> => {
    const p = all.find((q) => q.id === id);
    // A give-back switch shown off over a permission that is on lacks only the setting.
    if (!givesBack(p) || p?.on !== on) {
      const r = await setFortressPermission(permissionOf(id, on));
      if (!r.ok) return { error: r.error ?? text.failed };
    }
    if (giveBack && givesBack(p)) {
      // The setting stays on while another app may still take its backup back.
      const othersOn = all.some((q) => q.id !== id && givesBack(q) && q.on);
      if (on ? !giveBack.on : giveBack.on && !othersOn) giveBack.onChange(on);
    }
    onChanged();
    return { ok: true };
  };

  return (
    <div id="fortress" data-search-card={t("fortress.title")} data-new="fortress-join" className="flex scroll-mt-6 flex-col gap-8">
      {(view.joined || group.active) && (
        <FortressPairing
          text={text}
          lang={lang}
          app={APP}
          onShowPhrase={showsPhrase && !view.joined ? phrase.onShowPhrase : undefined}
          phraseQr={phrase.phraseQr}
          onLeave={view.joined ? undefined : onLeave}
          onStepOut={view.joined ? onStepOut : undefined}
          onRejoin={view.joined ? onRejoin : undefined}
          steppedOut={view.steppedOut}
          pairedWith={view.pairedWith}
          labelKeys={LABEL_KEYS}
          hueIndex={hueStart}
          after={
            view.joined && (
              <>
                <GroupLeaveRow onLeave={onLeave} />
                {!view.steppedOut && <FortressSwitchRow text={text} lang={lang} apps={apps} on={showOthers} onChange={setShowOthers} />}
              </>
            )
          }
        >
          {view.phraseChanged && <NewWords text={text} onJoin={onJoin} />}
          {view.joined && !view.phrase && <p className="text-sm text-stone-textSub">{t("fortress.noPhraseKept")}</p>}
        </FortressPairing>
      )}
      <Fortress
        text={text}
        lang={lang}
        app={APP}
        joined={view.joined && !view.steppedOut}
        steppedOut={view.steppedOut}
        onRejoin={onRejoin}
        hideSwitch
        showOthers={showOthers}
        apps={apps}
        permissions={permissions}
        onPermission={onPermission}
        notify={(message, severity) => push(message, severity)}
        onJoin={onJoin}
        onRemove={onRemove}
        onChangePhrase={view.phrase ? phrase.onChangePhrase : undefined}
        removed={view.removed.map((r) => fill(text.memberOn, { app: r.name, device: r.device }))}
        removedHere={view.removedHere}
        onOpen={onOpen}
        pairedWith={view.pairedWith}
        permissionExtra={(p: FortressPermission) =>
          p.id === giveBackAt && <p className="text-xs text-stone-textMuted">{t("appImport.toggleHint")}</p>
        }
        labelKeys={LABEL_KEYS}
        hueStart={hueStart + 1}
      />
      {statusWindow}
    </div>
  );
}

/**
 * Says on the Fortress card that the fortress has a new phrase BombVault
 * could not follow on its own, and takes its words. With them BombVault stays
 * the member it was.
 */
function NewWords({ text, onJoin }: { text: FortressText; onJoin: (words: string[]) => Promise<FortressAnswer> }) {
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
