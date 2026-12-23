// ThisInstanceCard is where an instance gets its phrase, its name and its
// key. Outside a group it offers two tiles: generate a phrase, or enter one
// that already exists, each opening a window. In a group it holds Show phrase,
// Change and the way out, and while nobody has come it says what to do next.
// The phrase opens the group and the fortress of the other apps at once, and
// leaving ends both.
import { useEffect, useState, type ReactNode } from "react";
import { componentText, fill } from "@glimstone/core";
import { Notice as GlimNotice } from "@glimstone/react/Notice";
import { useDismissed } from "@glimstone/react/useDismissed";
import { Card, useOpenPasswordField } from "../shared";
import { Button } from "../../../components/Button";
import { InfoBubble } from "../../../components/InfoBubble";
import { IconCheck, IconClose, IconCopy } from "../../../components/navGlyphs";
import { createPhrase, joinGroup, leaveGroup, type FortressState, type GroupState, type PhraseRefusal } from "../../../lib/api";
import { copyText } from "../../../lib/clipboard";
import { useT } from "../../../lib/i18n";
import { useToast } from "../../../lib/toast";
import { LeaveRow, NewWords, PhraseRow, RejoinRow } from "./FortressSection";
import { PairingWindow } from "./PairingWindow";
import { usePhraseEntry } from "./PhraseInput";
import { WordSlots } from "./WordSlots";
import { PhraseGlyph, PhrasePicture } from "./pairingArt";
import type { PairStage } from "./pairStage";

type T = ReturnType<typeof useT>["t"];

/** refusalText says what is wrong with a phrase the server turned down, in
 *  the reader's language. */
export function refusalText(t: T, r: PhraseRefusal): string {
  if (r.code === "closedUntilNewPhrase") return t("fortress.joinLocked");
  switch (r.reason) {
    case "word_count":
      return t("pairing.errWordCount").replace("{count}", String(r.count ?? 0));
    case "unknown_word":
      return t("pairing.errUnknownWord")
        .replace("{position}", String(r.position ?? 0))
        .replace("{word}", r.word ?? "");
    case "checksum":
      return t("pairing.errChecksum");
    default:
      return r.error ?? t("pairing.joinError");
  }
}

/** useJoinedAgo counts on from the seconds the server last reported, so the
 *  search timer runs and the minute passes between two reloads of the group. */
export function useJoinedAgo(group: GroupState): number {
  const [base, setBase] = useState({ ago: group.joinedAgo, at: Date.now() });
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const at = Date.now();
    setBase({ ago: group.joinedAgo, at });
    setNow(at);
  }, [group]);
  const waiting = group.active && group.members.length === 0 && !group.memberSeen;
  useEffect(() => {
    if (!waiting) return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [waiting]);
  return base.ago + Math.max(0, Math.floor((now - base.at) / 1000));
}

/** JoinWindow takes the words of another instance's group. The server leaves
 *  the group this instance is in first, so its members hear of it. */
export function JoinWindow({
  id,
  title,
  hint,
  label,
  tip,
  busy,
  hueIndex,
  onPair,
  onClose,
  t,
}: {
  id: string;
  title: string;
  hint: string;
  label: string;
  tip: string;
  busy: boolean;
  hueIndex?: number;
  onPair: (phrase: string) => Promise<string | null>;
  onClose: () => void;
  t: T;
}) {
  const { field, paste, pair } = usePhraseEntry({ id, label, tip, bare: true, busy, onPair, t });
  return (
    <PairingWindow
      title={title}
      hint={hint}
      hueIndex={hueIndex}
      onClose={onClose}
      footer={
        <>
          <CloseButton onClose={onClose} t={t} />
          {paste}
          {pair}
        </>
      }
    >
      {field}
    </PairingWindow>
  );
}

function CloseButton({ onClose, t }: { onClose: () => void; t: T }) {
  return <Button label={t("common.close")} labelKey="common.close" glyph={<IconClose />} tone="neutral" onClick={onClose} />;
}

export function ThisInstanceCard({
  group,
  view,
  stage,
  onGroup,
  onRefresh,
  nameRow,
  t,
  hueIndex,
}: {
  group: GroupState;
  view: FortressState;
  /** Where this instance stands. With other apps in the group it counts as paired. */
  stage: PairStage;
  onGroup: (g: GroupState) => void;
  /** Asks the server for the group and the other apps again. */
  onRefresh: () => void;
  /** Names this instance. */
  nameRow: ReactNode;
  t: T;
  hueIndex: number;
}) {
  const { push } = useToast();
  const { lang } = useT();
  // The words of a phrase made here, which show once without the password.
  const [phrase, setPhrase] = useState<string | null>(null);
  // The window over the card: the words just made, or the field for the words
  // of a first instance or of another group.
  const [shown, setShown] = useState<"words" | "enter" | null>(null);
  const [busy, setBusy] = useState(false);
  const [shake, setShake] = useState(0);
  const [copies, setCopies] = useState(0);

  async function run(action: () => Promise<void>) {
    setBusy(true);
    try {
      await action();
    } catch (err) {
      push(err instanceof Error ? err.message : t("pairing.actionError"), "fail");
      setShake((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  function refuse(error?: string) {
    push(error ?? t("pairing.actionError"), "fail");
    setShake((n) => n + 1);
  }

  function forget() {
    setPhrase(null);
    setCopies(0);
  }

  const create = () =>
    run(async () => {
      const res = await createPhrase();
      if (res.ok && res.phrase) {
        setPhrase(res.phrase);
        if (res.group) onGroup(res.group);
        setShown("words");
      } else {
        refuse(res.error);
      }
    });

  async function join(words: string): Promise<string | null> {
    setBusy(true);
    try {
      const res = await joinGroup(words);
      if (!res.ok) return refusalText(t, res);
      forget();
      setShown(null);
      onGroup(res);
      onRefresh();
      push(t("pairing.joined"), "success");
      return null;
    } catch (err) {
      return err instanceof Error ? err.message : t("pairing.actionError");
    } finally {
      setBusy(false);
    }
  }

  /** leave takes this instance out of its group, then runs then to set up
   *  what the card shows next. */
  const leave = (then: () => void) =>
    run(async () => {
      const res = await leaveGroup();
      if (res.ok) {
        forget();
        then();
        onGroup(res);
        onRefresh();
      } else {
        refuse(res.error);
      }
    });

  async function copy() {
    if (!phrase) return;
    if (await copyText(phrase)) setCopies((n) => n + 1);
    else push(t("vm.ssh.copyFailed"), "fail");
  }

  const enterTip = t("pairing.enterTip").replace("{path}", [t("settings.title"), t("pairing.title"), t("pairing.show")].join(", "));
  const closeShown = () => setShown(null);

  // Pairing works without a password, but then whoever opens this page holds
  // the words and, through the group, every instance in it.
  const [noPasswordClosed, closeNoPassword] = useDismissed("no-password");
  const openPasswordField = useOpenPasswordField();
  const noPassword = !group.passwordSet && !noPasswordClosed && (
    <div data-testid="no-password">
      <GlimNotice
        tone="warn"
        onDismiss={() => closeNoPassword(true)}
        text={componentText(lang).notice}
        action={<Button label={t("auth.setPassword")} labelKey="auth.setPassword" tone="accent" onClick={openPasswordField} />}
      >
        <strong className="block font-semibold">{t("pairing.noPasswordTitle")}</strong>
        {t("pairing.noPasswordHint")}
      </GlimNotice>
    </div>
  );

  const copyButton = (
    <Button
      label={copies > 0 ? t("common.copied") : t("common.copy")}
      labelKey={copies > 0 ? "common.copied" : "common.copy"}
      glyph={copies > 0 ? <IconCheck /> : <IconCopy />}
      tone="neutral"
      onClick={() => void copy()}
    />
  );

  const windows =
    shown === "words" ? (
      <PairingWindow
        title={t("pairing.wordsLabel")}
        hint={t("pairing.wordsTip")}
        hueIndex={hueIndex}
        onClose={closeShown}
        footer={
          <>
            <CloseButton onClose={closeShown} t={t} />
            {copyButton}
          </>
        }
      >
        {phrase && (
          <div className="flex flex-col gap-2">
            <WordSlots
              words={phrase.split(/\s+/)}
              label={t("pairing.wordsLabel")}
              // An own relay rides along on a second line, since the app has
              // no other way to learn its address.
              qr={group.relay.mode === "own" ? `${phrase}\n${group.relay.url}` : phrase}
            />
            <p className="text-center text-xs text-stone-textMuted sm:text-end">{t("pairing.qrCaption")}</p>
          </div>
        )}
      </PairingWindow>
    ) : shown === "enter" ? (
      <JoinWindow
        id="pairing-phrase"
        title={t("pairing.enter")}
        hint={t("pairing.enterSub")}
        label={t("pairing.enterLabel")}
        tip={enterTip}
        busy={busy}
        hueIndex={hueIndex}
        onPair={join}
        onClose={closeShown}
        t={t}
      />
    ) : null;

  const inside = group.active || view.joined;
  const outside = stage === "unpaired" && !view.joined;
  const choices = (
    <>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <Choice
          key={`create-${shake}`}
          picture={<PhrasePicture kind="create" />}
          title={t("pairing.create")}
          sub={t("pairing.createSub")}
          disabled={busy}
          shaking={shake > 0}
          onClick={() => void create()}
        />
        <Choice picture={<PhrasePicture kind="enter" />} title={t("pairing.enter")} sub={t("pairing.enterSub")} onClick={() => setShown("enter")} />
      </div>
      <p className="text-meta text-stone-textMuted">{t("pairing.relayNote")}</p>
    </>
  );

  const lead = stage === "alone" ? "pairing.aloneLead" : "pairing.searchingHint";
  const guidance =
    stage === "new" ? (
      <>
        <div className="flex flex-wrap items-center justify-end gap-2 text-subline text-stone-textMuted">
          {t("pairing.notFirst")}
          <Button
            label={t("pairing.notFirstButton")}
            labelKey="pairing.notFirstButton"
            glyph={<PhraseGlyph kind="enter" />}
            tone="neutral"
            onClick={() => void leave(() => setShown("enter"))}
            disabled={busy}
          />
        </div>
        <NextStep t={t} />
      </>
    ) : (
      (stage === "alone" || stage === "searching" || stage === "gone") && <p className="text-sm text-stone-textSub">{t(lead)}</p>
    );

  return (
    <>
      <Card
        title={t("instances.thisInstance")}
        hint={outside ? `${t("pairing.phraseTip")} ${t("pairing.lead")} ${t("pairing.keyNote")}` : t("pairing.phraseTip")}
        hueIndex={hueIndex}
        newId="pairing-card"
      >
        <div className="flex flex-col gap-4.5" data-stage={stage}>
          {noPassword}
          {view.phraseChanged && <NewWords onChanged={onRefresh} />}
          {outside && view.removedHere && (
            <div role="status" data-fortress="removed-here">
              <GlimNotice tone="warn">{fill(t("fortress.removedHere"), { app: "BombVault" })}</GlimNotice>
            </div>
          )}
          <div data-search-card={t("pairing.phraseTitle")} data-new="fortress-join" className="flex flex-col gap-4.5">
            {outside ? choices : guidance}
            {inside && <PhraseRow view={view} group={group} onChanged={onRefresh} />}
            {view.joined && !view.phrase && <p className="text-sm text-stone-textSub">{t("fortress.noPhraseKept")}</p>}
          </div>
          {nameRow}
          {view.steppedOut && <RejoinRow onChanged={onRefresh} />}
          {inside && <LeaveRow onChanged={onRefresh} />}
          {group.fingerprint && (
            <p className="flex items-center justify-end gap-1.5 text-sm text-stone-textMuted">
              <span dir="ltr">{t("pairing.ownKey").replace("{fingerprint}", () => group.fingerprint ?? "")}</span>
              <InfoBubble tip={t("pairing.ownKeyTip")} />
            </p>
          )}
        </div>
      </Card>
      {windows}
    </>
  );
}

/** Choice is one of two ways forward, as a tile large enough to say what
 *  happens after it, with a picture of it or a glyph at its start. */
export function Choice({
  glyph,
  picture,
  title,
  sub,
  disabled = false,
  shaking = false,
  onClick,
}: {
  glyph?: ReactNode;
  picture?: ReactNode;
  title: string;
  sub: string;
  disabled?: boolean;
  shaking?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      data-choice
      disabled={disabled}
      onClick={onClick}
      className={`group grid grid-cols-[auto_minmax(0,1fr)] items-center gap-3.5 rounded-control bg-stone-surface2 p-4 text-start transition-colors enabled:hover:bg-hover disabled:cursor-not-allowed disabled:bg-off disabled:text-off glim-field-focus ${
        shaking ? "glim-shake" : ""
      }`}
    >
      {picture ? (
        <span className="glim-choice-art">{picture}</span>
      ) : (
        <span className="grid h-11 w-11 place-items-center rounded-control bg-accent text-accentContrast [&>svg]:h-5.5 [&>svg]:w-5.5">
          {glyph}
        </span>
      )}
      <span>
        <span className="block text-title font-semibold leading-snug text-stone-text">{title}</span>
        <span className="mt-0.5 block text-subline leading-snug text-stone-textSub">{sub}</span>
      </span>
    </button>
  );
}

/** NextStep points at the button to press on the other instance, along the
 *  path to it. */
function NextStep({ t }: { t: T }) {
  const path = [t("settings.title"), t("pairing.title"), t("pairing.enter")];
  return (
    <div className="grid grid-cols-[28px_minmax(0,1fr)] items-start gap-x-3 gap-y-1 rounded-control bg-accentSoft px-4 py-3.5">
      <span className="row-span-2 grid h-7 w-7 place-items-center rounded-full bg-accent text-accentContrast">
        <PhraseGlyph kind="arrow" />
      </span>
      <strong className="text-sm font-semibold text-stone-text">{t("pairing.nextTitle")}</strong>
      <p className="text-sm text-stone-textSub">
        <span className="font-semibold text-stone-text">
          {path.map((step, i) => (
            <span key={i}>
              {i > 0 && (
                <span className="mx-1 inline-block align-[-1px] text-stone-textMuted">
                  <PhraseGlyph kind="chevron" size={12} />
                </span>
              )}
              {step}
            </span>
          ))}
        </span>{" "}
        {t("pairing.nextTail")}
      </p>
    </div>
  );
}
