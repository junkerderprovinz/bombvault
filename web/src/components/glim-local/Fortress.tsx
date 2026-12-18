// Mirrors GlimStone's Fortress until the package carries it: its empty cards show house pictures.
import { Fragment, useEffect, useMemo, useRef, useState, useSyncExternalStore, type CSSProperties, type ReactNode } from "react";
import {
  COPIED_MS,
  copyText,
  createFortressFlow,
  fill,
  hueVars,
  joinRefusalText,
  listOf,
  MARKS,
  othersLine,
  phraseReady,
  shake,
  storedShowOthers,
  storeShowOthers,
  qrCode,
  type ChangeAnswer,
  type FortressAnswer,
  type FortressApp,
  type FortressFlow,
  type FortressInstance,
  type FortressLabelKeys,
  type FortressPermission,
  type FortressState,
  type FortressText,
  type PhraseAnswer,
  type ToastSeverity,
  windowFocusTarget,
} from "@glimstone/core";
import { Button } from "@glimstone/react/Button";
import { Card } from "@glimstone/react/Card";
import { EmptyState } from "./EmptyState";
import { FieldRow } from "@glimstone/react/FieldRow";
import { FortressAppCard } from "@glimstone/react/FortressAppCard";
import { FortressPermissions } from "./FortressPermissions";
import { InfoBubble } from "@glimstone/react/InfoBubble";
import { PasswordField } from "@glimstone/react/PasswordField";
import { Toggle } from "@glimstone/react/Toggle";
import { Window, type WindowAction } from "@glimstone/react/Window";
import { glyphFor, IconClose, MarkSvg } from "@glimstone/react/glyphs";

export type { ChangeAnswer, FortressAnswer, FortressLabelKeys, FortressText, PhraseAnswer } from "@glimstone/core";

const LABEL_KEYS: FortressLabelKeys = {
  join: "fortressJoin",
  leave: "fortressLeave",
  showPhrase: "fortressShowPhrase",
  changePhrase: "fortressChangePhrase",
  remove: "delete",
  later: "fortressLater",
  unlock: "unlock",
  copy: "copy",
};

export interface FortressProps {
  text: FortressText;
  /** The interface language, for counts and lists. */
  lang: string;
  /** The app showing the page. */
  app: { id: string; name: string; logo?: string };
  joined: boolean;
  /** The other apps of the fortress, each with its instances. */
  apps: FortressApp[];
  permissions: FortressPermission[];
  onPermission: (id: string, on: boolean) => Promise<FortressAnswer>;
  /** Puts the small confirmation of a saved permission, or the reason it failed, into the app's toasts. */
  notify?: (message: string, severity: ToastSeverity) => void;
  onJoin: (words: string[]) => Promise<FortressAnswer>;
  /** Removes an instance, of this app or another. Without it no other app offers Remove. */
  onRemove?: (id: string) => Promise<FortressAnswer>;
  /** `password` is set where `phrasePassword` asks for it first. Without it there is no Show phrase. */
  onShowPhrase?: (password?: string) => Promise<PhraseAnswer>;
  /** Offered right after a removal and beside `removed`, since until the phrase changes the fortress takes no new app. */
  onChangePhrase?: () => Promise<ChangeAnswer>;
  /** The instances removed since the phrase last changed, by name ("Bravo on Atlas"). While there are any, a line says that no new app can join. */
  removed?: string[];
  /** Another member removed this app, so the empty place says so until it joins again. */
  removedHere?: boolean;
  /** Whether the other apps show. Without it the switch keeps its state on this device. */
  showOthers?: boolean;
  onShowOthers?: (on: boolean) => void;
  /** The app draws the switch for the other apps itself, such as at the top of its pairing card, with `showOthers` and `othersLine`. */
  hideSwitch?: boolean;
  /** The devices this app is paired with today, whose pairing moves into the fortress on joining. */
  pairedWith?: string[];
  /** A member of a fortress this app saw on the network while it is in none. */
  found?: { app: string; device: string; logo?: string };
  /** Asks for the app's password before the phrase shows. */
  phrasePassword?: boolean;
  onOpen?: (app: FortressApp, instance: FortressInstance) => void;
  /** The app's own card for another app, such as the one its Instances tab draws, in place of FortressAppCard. With `onRemove` it gets `remove`, which asks before an instance goes, as the app's own cards do. */
  renderApp?: (app: FortressApp, hueIndex: number, remove?: (id: string, name: string) => void) => ReactNode;
  /** What the QR code beside the words carries, the words alone without it. */
  phraseQr?: (words: string[]) => string;
  /** Something of the app's own under a permission's words. */
  permissionExtra?: (permission: FortressPermission) => ReactNode;
  labelKeys?: Partial<FortressLabelKeys>;
  /** The rainbow position the fortress's first card takes, after the app's own cards. */
  hueStart?: number;
  /** This app's own instance cards. As a function it gets `remove`, which asks before an instance goes. */
  children?: ReactNode | ((remove: (id: string, device: string) => void) => ReactNode);
}

/**
 * The fortress in the Instances tab ("The fortress" in the design language):
 * the app's own instances first, the switch for the other apps and, once it is
 * on, their cards and the permissions, with Show phrase or Enter phrase in the
 * corner. Changing the phrase and leaving live in the pairing settings
 * (FortressPairing).
 */
export function Fortress(props: FortressProps) {
  const { text, lang, app, joined, apps, permissions, onPermission, found, removed = [], hueStart = 0, children } = props;
  const latest = useRef(props);
  latest.current = props;
  const flow = useMemo(
    () => createFortressFlow(() => ({ ...latest.current, failed: latest.current.text.failed, joinRefusal: (code) => joinRefusalText(latest.current.text, code) })),
    [],
  );
  const s = useSyncExternalStore(flow.subscribe, flow.state, flow.state);
  const keys = { ...LABEL_KEYS, ...props.labelKeys };

  const [ownShow, setOwnShow] = useState(storedShowOthers);
  const showOthers = props.showOthers ?? ownShow;
  const setShowOthers = (on: boolean) => {
    if (props.onShowOthers) props.onShowOthers(on);
    else {
      storeShowOthers(on);
      setOwnShow(on);
    }
  };
  const line = othersLine(text, lang, apps);
  // An app that shows the phrase in its pairing settings leaves the corner out.
  const corner =
    joined &&
    props.onShowPhrase && (
      <Button
        label={text.showPhrase}
        labelKey={keys.showPhrase}
        tone="accent"
        size="key"
        busy={s.busy === "show"}
        onClick={() => void flow.openPhrase()}
        data-fortress="show"
      />
    );

  return (
    <div data-glim="Fortress" className="glim-fortress">
      <div className="glim-fortress-grid">
        {typeof children === "function" ? children(flow.openRemove) : children}
        {!joined && (
          <Card data-fortress="out" title={text.fortress} hint={fill(props.removedHere ? text.removedHereHint : text.outHint, { app: app.name })}>
            <EmptyState nested art="empty-fortress" title={props.removedHere ? text.removedHereTitle : text.outTitle} />
            {found && (
              <p className="glim-instance-found">
                {found.logo && <img src={found.logo} alt="" />}
                <span>{fill(text.found, { app: found.app, device: found.device })}</span>
              </p>
            )}
            <div className="glim-empty-foot">
              <Button label={text.enterPhrase} labelKey={keys.join} onClick={flow.openJoin} data-fortress="open-join" />
            </div>
          </Card>
        )}
      </div>

      {joined && !props.hideSwitch && (
        <div className="glim-card glim-fortress-switch glim-hue" style={hueVars(hueStart) as CSSProperties}>
          <SwitchText text={text} line={line} />
          <Toggle label={text.showOthers} hideLabel checked={showOthers} onChange={setShowOthers} data-fortress="others" />
        </div>
      )}

      {joined && removed.length > 0 && (
        <div className="glim-fortress-removed" data-fortress="removed" role="status">
          {glyphFor("info")}
          <span>{fill(text.removedNote, { devices: listOf(lang, removed) })}</span>
          {props.onChangePhrase && (
            <Button label={text.changePhrase} labelKey={keys.changePhrase} tone="subtle" onClick={flow.openChange} data-fortress="open-change" />
          )}
        </div>
      )}

      {joined && showOthers && (
        <>
          <div className="glim-fortress-grid">
            {apps.map((a, i) =>
              props.renderApp ? (
                <Fragment key={a.id}>{props.renderApp(a, hueStart + 1 + i, props.onRemove && flow.openRemove)}</Fragment>
              ) : (
                <FortressAppCard
                  key={a.id}
                  app={a}
                  text={text}
                  lang={lang}
                  hueIndex={hueStart + 1 + i}
                  onOpen={props.onOpen}
                  onRemove={props.onRemove && flow.openRemove}
                  removeKey={keys.remove}
                />
              ),
            )}
          </div>
          <FortressPermissions
            text={text}
            app={app}
            apps={[app, ...apps]}
            permissions={permissions}
            onPermission={onPermission}
            notify={props.notify}
            hueIndex={hueStart + 1 + apps.length}
            extra={props.permissionExtra}
          />
        </>
      )}

      {corner && <div className="glim-fortress-actions">{corner}</div>}

      {s.window && <FortressWindow flow={flow} state={s} props={props} keys={keys} />}
    </div>
  );
}

interface WindowContext {
  text: FortressText;
  lang: string;
  app: { id: string; name: string };
  pairedWith?: string[];
  leaveNote?: string;
  phraseQr?: (words: string[]) => string;
}

function PhraseQr({ content, name }: { content: string; name: string }) {
  const code = useMemo(() => qrCode(content), [content]);
  const side = code.size + 8;
  // A camera reads dark modules on a light ground, so these two colours stay put in every theme.
  return (
    <svg className="glim-phrase-qr" data-fortress="qr" role="img" aria-label={name} viewBox={`-4 -4 ${side} ${side}`} shapeRendering="crispEdges">
      <rect x={-4} y={-4} width={side} height={side} fill="#ffffff" />
      <path d={code.path} fill="#161616" />
    </svg>
  );
}

function FortressWindow({ flow, state, props, keys }: { flow: FortressFlow; state: FortressState; props: WindowContext; keys: FortressLabelKeys }) {
  const { text, lang, app } = props;
  const w = state.window!;
  const card = useRef<HTMLDivElement>(null);
  const [copied, setCopied] = useState(false);
  const paired = props.pairedWith?.length ? listOf(lang, props.pairedWith) : null;
  const way = { cancel: text.cancel, close: text.close };
  const busy = state.busy !== null;

  useEffect(() => {
    const refused = state.refusal && card.current?.querySelector<HTMLElement>(`[data-fortress="${state.refusal.button}"]`);
    return refused ? shake(refused) : undefined;
  }, [state.refusal]);

  const focus = w.kind === "join" ? w.focus : -1;
  useEffect(() => {
    if (focus >= 0) card.current?.querySelector<HTMLInputElement>(`[data-word="${focus}"]`)?.focus();
  }, [focus]);

  // The window stays mounted from one step to the next, so the focus it takes
  // on opening does not come again, and the button that was pressed may be gone.
  const kind = w.kind;
  const opened = useRef(false);
  useEffect(() => {
    if (!opened.current) {
      opened.current = true;
      return;
    }
    if (card.current) windowFocusTarget(card.current)?.focus();
  }, [kind]);

  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(false), COPIED_MS);
    return () => clearTimeout(t);
  }, [copied]);

  const error = state.error && (
    <p className="glim-fortress-error" role="alert">
      {state.error}
    </p>
  );
  const send = (button: string, run: () => Promise<void>, label: string, key: string, disabled = false): WindowAction => ({
    label,
    labelKey: key,
    primary: true,
    disabled: disabled || busy,
    attrs: { "data-fortress": button },
    onClick: () => {
      void run();
      return false;
    },
  });
  const words = (list: string[]) => (
    <div className="glim-phrase-show">
      <ol className="glim-phrase-words" data-fortress="words">
        {list.map((word, i) => (
          <li key={i}>
            <span className="glim-phrase-number glim-num">{i + 1}</span>
            {word}
          </li>
        ))}
      </ol>
      <PhraseQr content={props.phraseQr ? props.phraseQr(list) : list.join(" ")} name={text.qrName} />
      <p className="glim-phrase-scan">{text.scanHint}</p>
    </div>
  );
  const copy = (list: string[]): WindowAction => ({
    label: text.copy,
    labelKey: keys.copy,
    attrs: { "data-fortress": "copy" },
    onClick: () => {
      void copyText(list.join(" ")).then(setCopied);
      return false;
    },
  });
  // Window adds Close only to a foot with something in it, so a window that only says something brings its own.
  const close: WindowAction = { label: text.close, labelKey: "common.close", glyph: <IconClose />, wayOut: true };
  const common = { ref: card, text: way, onClose: flow.close };

  switch (w.kind) {
    case "join":
      return (
        <Window
          {...common}
          title={text.joinTitle}
          size="wide"
          actions={[send("join", flow.join, text.join, keys.join, !phraseReady(w.words))]}
        >
          <form
            className="glim-fortress-text"
            onSubmit={(e) => {
              e.preventDefault();
              void flow.join();
            }}
          >
            <p>{text.about}</p>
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
            {paired && (
              <p className="glim-fortress-note" data-fortress="moves">
                {glyphFor("info")}
                <span>{fill(text.moves, { app: app.name, devices: paired })}</span>
              </p>
            )}
            {error}
          </form>
        </Window>
      );
    case "joined":
      return (
        <Window {...common} title={text.joinTitle} actions={[close]}>
          <div className="glim-fortress-result">
            <span className="glim-fortress-result-mark" aria-hidden="true">
              <MarkSvg mark={MARKS.check} />
            </span>
            <div className="glim-fortress-text">
              <p className="glim-fortress-result-title">{fill(text.joinedTitle, { app: app.name })}</p>
              <p className="glim-fortress-sub">
                {paired ? `${fill(text.joinedMoved, { devices: paired })} ` : ""}
                {text.joinedNext}
              </p>
            </div>
          </div>
        </Window>
      );
    case "leave":
      return (
        <Window {...common} title={text.leaveTitle} actions={[send("leave", flow.leave, text.leaveConfirm, keys.leave)]}>
          <div className="glim-fortress-text">
            <p>
              {fill(text.leaveBody, { app: app.name })}
              {paired && ` ${fill(text.leavePairing, { devices: paired })}`}
              {props.leaveNote && ` ${props.leaveNote}`}
            </p>
            <p className="glim-fortress-sub">{text.leaveBack}</p>
            {error}
          </div>
        </Window>
      );
    case "remove":
      return (
        <Window {...common} title={fill(text.removeTitle, { device: w.device })} actions={[send("remove", flow.remove, text.remove, keys.remove)]}>
          <div className="glim-fortress-text">
            <p>{fill(text.removeBody, { device: w.device })}</p>
            <p className="glim-fortress-sub">{text.removeBack}</p>
            {error}
          </div>
        </Window>
      );
    case "removed":
      return (
        <Window
          {...common}
          title={text.removedTitle}
          actions={[
            { label: text.later, labelKey: keys.later, wayOut: true, attrs: { "data-fortress": "later" } },
            send("change", flow.change, text.changeConfirm, keys.changePhrase),
          ]}
        >
          <div className="glim-fortress-text">
            <p>{fill(text.removedBody, { device: w.device })}</p>
            {error}
          </div>
        </Window>
      );
    case "phrase":
      if (w.step === "password") {
        return (
          <Window {...common} title={text.phraseTitle} actions={[send("unlock", flow.unlock, text.unlock, keys.unlock, w.password === "")]}>
            <form
              className="glim-fortress-text"
              onSubmit={(e) => {
                e.preventDefault();
                void flow.unlock();
              }}
            >
              <p>{fill(text.phrasePassword, { app: app.name })}</p>
              <PasswordField
                aria-label={fill(text.password, { app: app.name })}
                placeholder={fill(text.password, { app: app.name })}
                value={w.password}
                onChange={(e) => flow.setPassword(e.target.value)}
                text={{ show: text.showPassword, hide: text.hidePassword }}
              />
              {error}
            </form>
          </Window>
        );
      }
      return (
        <Window {...common} title={text.phraseTitle} size="wide" start={copied ? text.copied : undefined} actions={[copy(w.words)]}>
          <div className="glim-fortress-text">
            <p>{text.phraseBody}</p>
            {words(w.words)}
          </div>
        </Window>
      );
    case "change":
      return (
        <Window {...common} title={text.changeTitle} actions={[send("change", flow.change, text.changeConfirm, keys.changePhrase)]}>
          <div className="glim-fortress-text">
            <p>{text.changeBody}</p>
            <p className="glim-fortress-sub">{text.changeAway}</p>
            {error}
          </div>
        </Window>
      );
    case "changed":
      return (
        <Window {...common} title={text.changedTitle} size="wide" start={copied ? text.copied : undefined} actions={[copy(w.words)]}>
          <div className="glim-fortress-text">
            <p>{text.phraseBody}</p>
            {words(w.words)}
            {w.left.length > 0 && <p className="glim-fortress-sub">{fill(text.changedLeft, { devices: listOf(lang, w.left) })}</p>}
          </div>
        </Window>
      );
  }
}

export interface FortressPhraseRowProps {
  text: FortressText;
  lang: string;
  app: { id: string; name: string };
  onShowPhrase?: (password?: string) => Promise<PhraseAnswer>;
  phrasePassword?: boolean;
  phraseQr?: (words: string[]) => string;
  onChangePhrase?: () => Promise<ChangeAnswer>;
  pairedWith?: string[];
  labelKeys?: Partial<FortressLabelKeys>;
}

/**
 * The row with Show phrase and Change, each behind its window. An app puts it
 * on the card where its phrase lives, so the fortress card keeps leaving.
 */
export function FortressPhraseRow(props: FortressPhraseRowProps) {
  const { text } = props;
  const latest = useRef(props);
  latest.current = props;
  const flow = useMemo(() => createFortressFlow(() => ({ ...latest.current, failed: latest.current.text.failed })), []);
  const s = useSyncExternalStore(flow.subscribe, flow.state, flow.state);
  const keys = { ...LABEL_KEYS, ...props.labelKeys };
  if (!props.onShowPhrase && !props.onChangePhrase) return null;
  return (
    <>
      <FieldRow label={text.phraseTitle} hint={props.onChangePhrase && text.changePhraseAbout}>
        {props.onShowPhrase && (
          <Button label={text.showPhrase} labelKey={keys.showPhrase} busy={s.busy === "show"} onClick={() => void flow.openPhrase()} data-fortress="show" />
        )}
        {props.onChangePhrase && <Button label={text.change} labelKey={keys.changePhrase} onClick={flow.openChange} data-fortress="open-change" />}
      </FieldRow>
      {s.window && <FortressWindow flow={flow} state={s} props={props} keys={keys} />}
    </>
  );
}

function SwitchText({ text, line }: { text: FortressText; line: string }) {
  return (
    <span className="glim-fortress-switch-text">
      <span className="glim-fortress-switch-name">
        {text.showOthers}
        <InfoBubble tip={text.about} />
      </span>
      <span className="glim-fortress-sub">{line}</span>
    </span>
  );
}

/** The switch for the other apps as a row of the fortress card. */
export function FortressSwitchRow({
  text,
  lang,
  apps,
  on,
  onChange,
}: {
  text: FortressText;
  lang: string;
  apps: FortressApp[];
  on: boolean;
  onChange: (on: boolean) => void;
}) {
  return (
    <FieldRow
      label={text.showOthers}
      hint={text.about}
      drawn={
        <span className="glim-fortress-switch-text">
          <span className="glim-fortress-switch-name">{text.showOthers}</span>
          <span className="glim-fortress-sub">{othersLine(text, lang, apps)}</span>
        </span>
      }
    >
      <Toggle label={text.showOthers} hideLabel checked={on} onChange={onChange} data-fortress="others" />
    </FieldRow>
  );
}

export interface FortressPairingProps {
  text: FortressText;
  lang: string;
  app: { id: string; name: string };
  onLeave: () => Promise<FortressAnswer>;
  /** `password` is set where `phrasePassword` asks for it first. Without it there is no Show phrase here. */
  onShowPhrase?: (password?: string) => Promise<PhraseAnswer>;
  /** Asks for the app's password before the phrase shows. */
  phrasePassword?: boolean;
  /** What the QR code beside the words carries, the words alone without it. */
  phraseQr?: (words: string[]) => string;
  /** Without it there is no way to change the phrase here, for an app that cannot keep a new one. */
  onChangePhrase?: () => Promise<ChangeAnswer>;
  /** The devices whose pairing ends with leaving. */
  pairedWith?: string[];
  /** A sentence of the app's own for the leave window, such as what stays as it is. */
  leaveNote?: string;
  labelKeys?: Partial<FortressLabelKeys>;
  hueIndex?: number;
  /** Rows of the app's own above the phrase, such as the name the instance goes by. */
  children?: ReactNode;
  /** Rows of the app's own below leaving, such as the switch for the other apps. */
  after?: ReactNode;
}

/**
 * The fortress card in the app's pairing settings: leaving, behind a window
 * that says what it does, and the rows an app adds. Without a phrase card of
 * its own, the card also holds Show phrase and Change.
 */
export function FortressPairing(props: FortressPairingProps) {
  const { text, app, hueIndex, children } = props;
  const latest = useRef(props);
  latest.current = props;
  const flow = useMemo(() => createFortressFlow(() => ({ ...latest.current, failed: latest.current.text.failed })), []);
  const s = useSyncExternalStore(flow.subscribe, flow.state, flow.state);
  const keys = { ...LABEL_KEYS, ...props.labelKeys };
  return (
    <Card data-glim="FortressPairing" title={text.pairing} hueIndex={hueIndex}>
      {children}
      <FortressPhraseRow {...props} />
      <FieldRow label={text.leaveRow} hint={fill(text.leaveAbout, { app: app.name })}>
        <Button label={text.leaveConfirm} labelKey={keys.leave} onClick={flow.openLeave} data-fortress="open-leave" />
      </FieldRow>
      {props.after}
      {s.window && <FortressWindow flow={flow} state={s} props={props} keys={keys} />}
    </Card>
  );
}
