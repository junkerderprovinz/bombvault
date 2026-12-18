// Mirrors GlimStone's SignInTile until the package carries it: its empty cards show house pictures.
import { useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent, type ReactNode } from "react";
import {
  accountFacts,
  componentText,
  createSignInTileFlow,
  fill,
  passkeyFacts,
  passkeyNoticeKey,
  passwordGoes,
  plural,
  qrCode,
  removalQuestion,
  sessionFacts,
  showTileRefusal,
  SIGN_IN_TILE_CARDS,
  SIGN_IN_TILE_KEYS,
  SIGN_IN_TOKEN_LIVES,
  signInDevice,
  signInRedirectAddress,
  signInScopeItems,
  signInServiceActions,
  signInServiceBadge,
  signInServiceLabel,
  signInRoleItems,
  signInServiceName,
  signInServicePicker,
  signInServiceQuiet,
  signInServiceStatus,
  signInTestLabel,
  signInTileCards,
  signInWhen,
  signInCardNotice,
  signInCardWaiting,
  signInShortHint,
  signInPasswordAsks,
  signInPasswordElsewhere,
  tokenFacts,
  type Catalog,
  type SignInApi,
  type SignInTileCard,
  type SignInTileField,
  type SignInTileFlow,
  type SignInTileLabelKeys,
  type SignInTileRemoval,
  type SignInTileState,
  type SignInTileText,
  type ToastSeverity,
} from "@glimstone/core";
import { Accordion } from "@glimstone/react/Accordion";
import { Badge } from "@glimstone/react/Badge";
import { Button } from "@glimstone/react/Button";
import { Card } from "@glimstone/react/Card";
import { ConnectionRow } from "@glimstone/react/ConnectionRow";
import { CopyField } from "@glimstone/react/CopyField";
import { EmptyState } from "./EmptyState";
import type { EmptyArtName } from "./emptyArt";
import { signInCardArt } from "./signInArt";
import { FieldRow } from "@glimstone/react/FieldRow";
import { FieldRowGroup } from "@glimstone/react/FieldRowGroup";
import { glyphFor, IconCancel, IconCheck, IconClose } from "@glimstone/react/glyphs";
import { PasswordField } from "@glimstone/react/PasswordField";
import { PickerWindow } from "@glimstone/react/PickerWindow";
import { Selector } from "@glimstone/react/Selector";
import { TextField } from "@glimstone/react/TextField";
import { Toggle } from "@glimstone/react/Toggle";
import { UnavailableNotice } from "@glimstone/react/UnavailableNotice";
import { useConfirm } from "@glimstone/react/useConfirm";
import { useDismissed } from "@glimstone/react/useDismissed";
import { Window, type WindowAction } from "@glimstone/react/Window";

export type { SignInTileCard, SignInTileLabelKeys, SignInTileText } from "@glimstone/core";

// The settings tile "Sign-in" ("The sign-in tile" in the design language):
// the password, the question before sensitive changes, two-factor, passkeys,
// sessions, API tokens, sign-in services and accounts, each a card of its own.
// The flow lives in the core and talks to the kit through the client, so the
// tile reads what it shows itself; the app hands in the client and its words.

export interface SignInTileProps {
  api: SignInApi;
  text: SignInTileText;
  /** The interface language, for counts, lists and dates. */
  lang: string;
  /** The identity catalog, `IDENTITY_PROVIDERS`, or the part of it the app offers. */
  providers: Catalog;
  /** The cards to draw, in the tile's own order. A card the account may not see stays out. */
  cards?: readonly SignInTileCard[];
  /** The scopes a new token can take, the narrowest first, as the app's kit knows them. */
  scopes?: string[];
  /** Puts what a change did, or why it failed, into the app's toasts. */
  notify?: (message: string, severity: ToastSeverity) => void;
  /** The path a test sign-in comes back to, where the tile stands. */
  returnTo?: string;
  /** The code a sign-in service sent back, from `takeSignInCode()`. */
  arrived?: string | null;
  /** Leaves the page for a test sign-in. Without it the browser goes there. */
  onLeave?: (url: string) => void;
  /** Formats a date the way the app writes them. */
  time?: (iso: string) => string;
  /** The rainbow position the first card takes. */
  hueStart?: number;
  labelKeys?: Partial<SignInTileLabelKeys>;
}

interface Ctx {
  s: SignInTileState;
  cards: readonly SignInTileCard[];
  flow: SignInTileFlow;
  text: SignInTileText;
  lang: string;
  scopes: string[];
  keys: SignInTileLabelKeys;
  when: (iso: string) => string;
  eye: { show: string; hide: string; confirm: string; mismatch: string };
  err: (field: SignInTileField) => string | undefined;
  ask: (what: SignInTileRemoval, id: string, name: string) => void;
}

const enter = (run: () => void) => (e: KeyboardEvent) => {
  if (e.key === "Enter") {
    e.preventDefault();
    run();
  }
};

export function SignInTile(props: SignInTileProps) {
  const { text, lang, providers, cards = SIGN_IN_TILE_CARDS, scopes = ["read", "all"], arrived, time, hueStart = 0 } = props;
  const latest = useRef(props);
  latest.current = props;
  const [flow] = useState(() =>
    createSignInTileFlow(() => ({ ...latest.current, cards: latest.current.cards ?? SIGN_IN_TILE_CARDS, scopes: latest.current.scopes ?? ["read", "all"] })),
  );
  const s = useSyncExternalStore(flow.subscribe, flow.state, flow.state);
  useEffect(() => flow.start(), [flow]);
  useEffect(() => {
    if (arrived) flow.arrive(arrived);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [arrived]);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => showTileRefusal(s.refusal), [s.refusal?.count]);
  const { confirm, confirmDialog } = useConfirm({ title: text.confirm, cancel: text.cancel, confirm: text.confirm });

  const ctx: Ctx = {
    s,
    cards,
    flow,
    text,
    lang,
    scopes,
    keys: { ...SIGN_IN_TILE_KEYS, ...props.labelKeys },
    when: time ?? signInWhen(lang),
    eye: { show: text.show, hide: text.hide, confirm: text.confirmPassword, mismatch: text.mismatch },
    err: (field) => (s.invalid?.field === field ? s.invalid.message : undefined),
    ask: (what, id, name) => {
      const q = removalQuestion(text, what, name);
      void confirm(q.message, { confirmLabel: q.confirm, confirmLabelKey: ctx.keys.remove }).then((yes) => {
        if (yes) void flow.remove(what, id);
      });
    },
  };

  return (
    <div data-glim="SignInTile" className="glim-signin-tile">
      {signInTileCards(s, cards).map((c, i) => {
        const hue = hueStart + i;
        if (c === "password") return <PasswordCard key={c} ctx={ctx} hue={hue} />;
        if (c === "askPassword") return <AskPasswordCard key={c} ctx={ctx} hue={hue} />;
        if (c === "twoFactor") return <TwoFactorCard key={c} ctx={ctx} hue={hue} />;
        if (c === "passkeys") return <PasskeysCard key={c} ctx={ctx} hue={hue} />;
        if (c === "sessions") return <SessionsCard key={c} ctx={ctx} hue={hue} />;
        if (c === "tokens") return <TokensCard key={c} ctx={ctx} hue={hue} />;
        if (c === "services") return <ServicesCard key={c} ctx={ctx} hue={hue} providers={providers} />;
        return <AccountsCard key={c} ctx={ctx} hue={hue} />;
      })}
      <TileWindow ctx={ctx} api={props.api} providers={providers} />
      {confirmDialog}
    </div>
  );
}

// The words of a row's own buttons: a service's test, edit and remove, and a passkey's rename in place of edit.
function rowText(ctx: Ctx, edit = ctx.text.services.edit) {
  return { test: ctx.text.services.test, edit, remove: ctx.text.remove };
}

// A card that waits for a password draws the empty state its list would, with its picture of the card waiting.
function Notice({ notice, art, button }: { notice: { title: string }; art: EmptyArtName; button?: { label: string; labelKey: string } | null }) {
  if (!button) return <EmptyState nested art={art} title={notice.title} />;
  return (
    <div className="glim-signin-tile-body">
      <EmptyState nested art={art} title={notice.title} />
      <div className="glim-signin-tile-foot glim-empty-foot">
        <Button label={button.label} labelKey={button.labelKey} disabled title={notice.title} />
      </div>
    </div>
  );
}

function waitingButton({ s, text, keys }: Ctx, card: Exclude<SignInTileCard, "password">) {
  const w = signInCardWaiting(text, s, card);
  return w && { label: w.label, labelKey: keys[w.key] };
}

function PasswordCard({ ctx, hue }: { ctx: Ctx; hue: number }) {
  const { s, flow, text, keys, eye, err } = ctx;
  const t = text.password;
  const had = !!s.me?.password;
  const open = s.me?.via === "open";
  const elsewhere = signInPasswordElsewhere(text, s);
  const asks = signInPasswordAsks(s, ctx.cards) && !s.editing;
  return (
    <Card title={t.title} hint={open ? t.openHint : fill(t.hint, { min: s.offer?.minPassword ?? 12 })} hueIndex={hue} data-signin-card="password">
      {elsewhere ? (
        <div className="glim-signin-tile-body">
          <p className="glim-signin-tile-text">{elsewhere}</p>
          {asks && <AskPasswordRow ctx={ctx} />}
        </div>
      ) : (
        <div className="glim-signin-tile-body">
          {had ? (
            <FieldRowGroup>
              <FieldRow label={t.state} value={t.set} />
              {asks && <AskPasswordRow ctx={ctx} />}
            </FieldRowGroup>
          ) : (
            !s.editing && <EmptyState nested art={signInCardArt("password", s)} title={t.none} />
          )}
          {s.editing && (
            <FieldRowGroup>
              {had && (
                <FieldRow label={t.current}>
                  <PasswordField autoComplete="current-password" value={s.draft.current} onChange={(e) => flow.set("current", e.target.value)} text={eye} error={err("current")} />
                </FieldRow>
              )}
              <FieldRow label={t.next}>
                <PasswordField
                  confirm
                  value={s.draft.next}
                  onChange={(e) => flow.set("next", e.target.value)}
                  onConfirmedChange={flow.setConfirmed}
                  text={eye}
                  error={err("next")}
                  note={signInShortHint(t.shortHint, s.draft.next, s.offer?.minPassword ?? 12)}
                />
              </FieldRow>
            </FieldRowGroup>
          )}
          <div className="glim-signin-tile-foot glim-empty-foot">
            {s.editing ? (
              <>
                <Button label={text.cancel} labelKey="common.cancel" glyph={<IconCancel />} onClick={flow.cancelPassword} />
                <Button
                  label={t.save}
                  labelKey={keys.savePassword}
                  tone="accent"
                  busy={s.busy === "save-password"}
                  disabled={!s.confirmed || (had && s.draft.current === "")}
                  data-signin-tile="save-password"
                  onClick={() => void flow.savePassword()}
                />
              </>
            ) : (
              <>
                {had && <Button label={t.remove} labelKey={keys.removePassword} data-signin-tile="ask-remove-password" onClick={flow.askRemovePassword} />}
                <Button label={had ? t.change : t.add} labelKey={had ? keys.change : keys.setPassword} data-signin-tile="edit-password" onClick={flow.editPassword} />
              </>
            )}
          </div>
        </div>
      )}
    </Card>
  );
}

function AskPasswordRow({ ctx }: { ctx: Ctx }) {
  const { s, flow, text } = ctx;
  return (
    <FieldRow label={text.askPassword.label} hint={text.askPassword.when}>
      <Toggle checked={!!s.settings?.askPassword} onChange={(on) => void flow.setAskPassword(on)} data-signin-tile="ask-password" />
    </FieldRow>
  );
}

function AskPasswordCard({ ctx, hue }: { ctx: Ctx; hue: number }) {
  const { s, text } = ctx;
  const t = text.askPassword;
  const notice = signInCardNotice(text, s, "askPassword");
  return (
    <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="askPassword">
      {notice ? <Notice notice={notice} art={signInCardArt("askPassword", s)} /> : <AskPasswordRow ctx={ctx} />}
    </Card>
  );
}

function TwoFactorCard({ ctx, hue }: { ctx: Ctx; hue: number }) {
  const { s, flow, text, lang, keys } = ctx;
  const t = text.twoFactor;
  const notice = signInCardNotice(text, s, "twoFactor");
  const on = !!s.me?.twoFactor;
  return (
    <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="twoFactor">
      {notice ? (
        <Notice notice={notice} art={signInCardArt("twoFactor", s)} button={waitingButton(ctx, "twoFactor")} />
      ) : (
        <div className="glim-signin-tile-body">
          {on ? (
            <FieldRowGroup>
              <FieldRow label={t.state} value={t.on} tone="ok" />
              <FieldRow label={t.codesLeft} value={plural(lang, t.codesLeftValue, s.me?.recoveryLeft ?? 0)} />
            </FieldRowGroup>
          ) : (
            <EmptyState nested art={signInCardArt("twoFactor", s)} title={t.none} />
          )}
          <div className="glim-signin-tile-foot glim-empty-foot">
            {on ? (
              <>
                <Button label={t.newCodes} labelKey={keys.newCodes} busy={s.busy === "two-factor-codes"} data-signin-tile="two-factor-codes" onClick={() => void flow.newCodes()} />
                <Button label={t.turnOff} labelKey={keys.turnOff} data-signin-tile="ask-two-factor-off" onClick={flow.askTwoFactorOff} />
              </>
            ) : (
              <Button label={t.setUp} labelKey={keys.setUp} busy={s.busy === "two-factor-set-up"} data-signin-tile="two-factor-set-up" onClick={() => void flow.setUpTwoFactor()} />
            )}
          </div>
        </div>
      )}
    </Card>
  );
}

function PasskeysCard({ ctx, hue }: { ctx: Ctx; hue: number }) {
  const { s, flow, text, keys, when, ask } = ctx;
  const t = text.passkeys;
  const notice = signInCardNotice(text, s, "passkeys");
  const here = s.passkeysHere;
  const [hidden, setHidden] = useDismissed(passkeyNoticeKey(location));
  return (
    <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="passkeys">
      {notice ? (
        <Notice notice={notice} art={signInCardArt("passkeys", s)} button={waitingButton(ctx, "passkeys")} />
      ) : (
        <div className="glim-signin-tile-body">
          {!here && !hidden && (
            <UnavailableNotice title={t.unavailableTitle} reason={t.unavailable} onDismiss={() => setHidden(true)} text={componentText(ctx.lang).notice} />
          )}
          {s.passkeys.length > 0 ? (
            <div className="glim-signin-tile-rows">
              {s.passkeys.map((p) => {
                const facts = passkeyFacts(text, p, when);
                return (
                  <ConnectionRow
                    key={p.id}
                    name={p.name}
                    mark={glyphFor(keys.passkey)}
                    status={facts.added}
                    text={rowText(ctx, t.rename)}
                    labelKeys={{ edit: keys.rename, remove: keys.remove }}
                    onEdit={() => flow.askRenamePasskey(p.id)}
                    onRemove={() => ask("passkey", p.id, p.name)}
                  >
                    <p className="glim-connection-status">{facts.more}</p>
                  </ConnectionRow>
                );
              })}
            </div>
          ) : (
            here && <EmptyState nested art={signInCardArt("passkeys", s)} title={t.none} />
          )}
          {here && (
            <div className="glim-signin-tile-foot glim-empty-foot">
              <Button label={t.add} labelKey={keys.add} data-signin-tile="passkey-ask-add" onClick={() => flow.askAddPasskey()} />
            </div>
          )}
        </div>
      )}
    </Card>
  );
}

function SessionsCard({ ctx, hue }: { ctx: Ctx; hue: number }) {
  const { s, flow, text, keys, when } = ctx;
  const t = text.sessions;
  const others = s.sessions.some((x) => !x.current);
  const notice = signInCardNotice(text, s, "sessions");
  if (notice) {
    return (
      <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="sessions">
        <Notice notice={notice} art={signInCardArt("sessions", s)} button={waitingButton(ctx, "sessions")} />
      </Card>
    );
  }
  return (
    <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="sessions">
      <div className="glim-signin-tile-body">
        <div className="glim-signin-tile-rows">
          {s.sessions.map((x) => {
            const device = signInDevice(x.agent, t);
            return (
              <ConnectionRow
                key={x.id}
                name={device.name}
                mark={glyphFor(device.phone ? keys.phone : keys.laptop)}
                status={sessionFacts(text, x, s.serviceLabels, when).join(" · ")}
                badges={x.current && <Badge size="small" tone="active">{t.current}</Badge>}
                text={rowText(ctx)}
                actions={x.current ? [] : [{ id: "end", label: t.end, labelKey: keys.end, busy: s.busy === `session-end-${x.id}`, onClick: () => void flow.endSession(x.id) }]}
              />
            );
          })}
        </div>
        {others && (
          <div className="glim-signin-tile-foot glim-empty-foot">
            <Button label={t.endOthers} labelKey={keys.endOthers} busy={s.busy === "sessions-end-others"} data-signin-tile="sessions-end-others" onClick={() => void flow.endOtherSessions()} />
          </div>
        )}
      </div>
    </Card>
  );
}

function TokensCard({ ctx, hue }: { ctx: Ctx; hue: number }) {
  const { s, flow, text, keys, when, ask } = ctx;
  const t = text.tokens;
  const notice = signInCardNotice(text, s, "tokens");
  return (
    <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="tokens">
      {notice ? (
        <Notice notice={notice} art={signInCardArt("tokens", s)} />
      ) : (
        <div className="glim-signin-tile-body">
          {s.tokens.length > 0 ? (
            <div className="glim-signin-tile-rows">
              {s.tokens.map((k) => (
                <ConnectionRow
                  key={k.id}
                  name={k.name}
                  mark={glyphFor(keys.token)}
                  status={tokenFacts(text, k, when).join(" · ")}
                  badges={
                    k.scopes.length > 0 &&
                    k.scopes.map((scope) => (
                      <Badge key={scope} size="small">
                        {t.scopes[scope] ?? scope}
                      </Badge>
                    ))
                  }
                  text={rowText(ctx)}
                  actions={[{ id: "revoke", label: t.revoke, labelKey: keys.revoke, onClick: () => ask("token", k.id, k.name) }]}
                />
              ))}
            </div>
          ) : (
            <EmptyState nested art={signInCardArt("tokens", s)} title={t.none} />
          )}
          <div className="glim-signin-tile-foot glim-empty-foot">
            <Button label={t.create} labelKey={keys.createToken} data-signin-tile="token-ask" onClick={flow.askToken} />
          </div>
        </div>
      )}
    </Card>
  );
}

function ServicesCard({ ctx, hue, providers }: { ctx: Ctx; hue: number; providers: Catalog }) {
  const { s, flow, text, keys, when, ask } = ctx;
  const t = text.services;
  const notice = signInCardNotice(text, s, "services");
  return (
    <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="services">
      {notice ? (
        <Notice notice={notice} art={signInCardArt("services", s)} />
      ) : (
        <div className="glim-signin-tile-body">
          {(s.services?.length ?? 0) > 0 ? (
            <div className="glim-signin-tile-rows">
              {(s.services ?? []).map((x) => {
                const badge = signInServiceBadge(text, x);
                const label = signInServiceLabel(x, providers, text);
                const own = !x.fromConfig;
                return (
                  <ConnectionRow
                    key={x.id}
                    name={label.name}
                    mark={label.mark ?? glyphFor(keys.service)}
                    status={signInServiceStatus(text, x, when)}
                    badges={
                      badge && (
                        <Badge size="small" tone={badge.tone}>
                          {badge.label}
                        </Badge>
                      )
                    }
                    data-signin-service={x.provider}
                    control={
                      own && (
                        <Toggle
                          checked={x.on}
                          label={t.show}
                          hideLabel
                          refused={!x.tested || x.paused ? t.mustTest : undefined}
                          onChange={(on) => void flow.setServiceOn(x.id, on)}
                          data-signin-tile={`service-on-${x.id}`}
                        />
                      )
                    }
                    text={rowText(ctx)}
                    labelKeys={{ test: keys.test, edit: keys.edit, remove: keys.remove }}
                    actions={signInServiceActions<ReactNode>(text, x, s, keys.turnOn, (id) => void flow.confirmService(id))}
                    test={s.rowTests[x.id]}
                    onTest={own ? () => void flow.testService(x.id) : undefined}
                    onEdit={own ? () => flow.editService(x.id) : undefined}
                    onRemove={own ? () => ask("service", x.id, label.name) : undefined}
                  />
                );
              })}
            </div>
          ) : (
            <EmptyState nested art={signInCardArt("services", s)} title={t.none} />
          )}
          <div className="glim-signin-tile-foot glim-empty-foot">
            <Button label={t.add} labelKey={keys.addService} data-signin-tile="service-pick" onClick={flow.pickService} />
          </div>
        </div>
      )}
    </Card>
  );
}

function AccountsCard({ ctx, hue }: { ctx: Ctx; hue: number }) {
  const { s, flow, text, keys, when, ask } = ctx;
  const t = text.accounts;
  const notice = signInCardNotice(text, s, "accounts");
  if (notice) {
    return (
      <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="accounts">
        <Notice notice={notice} art={signInCardArt("accounts", s)} />
      </Card>
    );
  }
  return (
    <Card title={t.title} hint={t.hint} hueIndex={hue} data-signin-card="accounts">
      <div className="glim-signin-tile-rows">
        {(s.accounts ?? []).map((a) => {
          const mine = a.owner || a.id === s.me?.account;
          return (
            <ConnectionRow
              key={a.id}
              name={a.name}
              mark={glyphFor(keys.account)}
              status={accountFacts(text, a, s.serviceLabels, when).join(" · ")}
              badges={
                (a.owner || a.blocked) && (
                  <>
                    {a.owner && <Badge size="small">{t.owner}</Badge>}
                    {a.blocked && (
                      <Badge size="small" tone="warn">
                        {t.blocked}
                      </Badge>
                    )}
                  </>
                )
              }
              text={rowText(ctx)}
              labelKeys={{ remove: keys.remove }}
              actions={
                mine
                  ? []
                  : [
                      {
                        id: "block",
                        label: a.blocked ? t.unblock : t.block,
                        labelKey: a.blocked ? keys.unblock : keys.block,
                        busy: s.busy === `account-block-${a.id}`,
                        onClick: () => void flow.block(a.id, !a.blocked),
                      },
                    ]
              }
              onRemove={mine ? undefined : () => ask("account", a.id, a.name)}
            />
          );
        })}
      </div>
    </Card>
  );
}

function TileWindow({ ctx, api, providers }: { ctx: Ctx; api: SignInApi; providers: Catalog }) {
  const { s, flow, text, lang, scopes, keys, eye, err } = ctx;
  const w = s.window;
  if (!w) return null;
  const words = { cancel: text.cancel, close: text.close };
  const cancel: WindowAction = { label: text.cancel, labelKey: "common.cancel", glyph: <IconCancel />, wayOut: true };
  const act = (label: string, labelKey: string, hook: string, run: () => Promise<void> | void, more: Partial<WindowAction> = {}): WindowAction => ({
    label,
    labelKey,
    busy: s.busy === hook,
    attrs: { "data-signin-tile": hook },
    onClick: () => {
      void run();
      return false;
    },
    ...more,
  });

  if (w.kind === "removePassword") {
    const t = text.password;
    const goes = passwordGoes(text, lang, s);
    return (
      <Window title={t.removeTitle} text={words} closeOnBackdrop={false} onClose={flow.close} actions={[cancel, act(t.remove, keys.removePassword, "remove-password", flow.removePassword)]}>
        <div className="glim-signin-tile-body">
          <p className="glim-signin-tile-text">{t.removeText}</p>
          {goes.length > 0 && (
            <ul className="glim-signin-tile-goes">
              {goes.map((g) => (
                <li key={g}>{g}</li>
              ))}
            </ul>
          )}
          <FieldRow label={t.current}>
            <PasswordField autoComplete="current-password" value={s.draft.current} onChange={(e) => flow.set("current", e.target.value)} onKeyDown={enter(() => void flow.removePassword())} text={eye} error={err("current")} />
          </FieldRow>
        </div>
      </Window>
    );
  }

  if (w.kind === "twoFactorSetup" || w.kind === "twoFactorOff") {
    const t = text.twoFactor;
    const setup = w.kind === "twoFactorSetup";
    const run = setup ? flow.confirmTwoFactor : flow.turnTwoFactorOff;
    const action = setup
      ? act(t.confirm, keys.confirm, "two-factor-confirm", run, { primary: true, disabled: s.draft.code.trim() === "" })
      : act(t.offConfirm, keys.turnOff, "two-factor-off", run, { disabled: s.draft.code.trim() === "" });
    const qr = setup ? qrCode(w.uri) : null;
    return (
      <Window title={setup ? t.setupTitle : t.offTitle} text={words} closeOnBackdrop={false} onClose={flow.close} actions={setup ? [action] : [cancel, action]}>
        <div className="glim-signin-tile-body">
          <p className="glim-signin-tile-text">{setup ? t.scan : t.offText}</p>
          {setup && qr && (
            <svg className="glim-signin-tile-qr" viewBox={`-2 -2 ${qr.size + 4} ${qr.size + 4}`} role="img" aria-label={t.qr}>
              <path d={qr.path} />
            </svg>
          )}
          {setup && (
            <FieldRow label={t.key}>
              <CopyField value={w.secret.replace(/(.{4})(?=.)/g, "$1 ")} text={{ copy: text.copy, copied: text.copied }} />
            </FieldRow>
          )}
          <FieldRow label={t.code}>
            <TextField
              inputMode={setup ? "numeric" : "text"}
              autoComplete="one-time-code"
              spellCheck={false}
              width="short"
              value={s.draft.code}
              onChange={(e) => flow.set("code", e.target.value)}
              onKeyDown={enter(() => void run())}
              error={err("code")}
            />
          </FieldRow>
        </div>
      </Window>
    );
  }

  if (w.kind === "recoveryCodes") {
    const t = text.twoFactor;
    return (
      <Window
        title={t.codesTitle}
        text={words}
        closeOnBackdrop={false}
        onClose={flow.close}
        actions={[
          act(t.copyCodes, keys.copy, "two-factor-copy", flow.copyCodes),
          { label: t.codesSaved, labelKey: keys.confirm, primary: true, wayOut: true, attrs: { "data-signin-tile": "two-factor-saved" } },
        ]}
      >
        <div className="glim-signin-tile-body">
          <p className="glim-signin-tile-text">{t.codesText}</p>
          <ul className="glim-signin-tile-codes">
            {w.codes.map((c) => (
              <li key={c}>{c}</li>
            ))}
          </ul>
        </div>
      </Window>
    );
  }

  if (w.kind === "addPasskey" || w.kind === "renamePasskey") {
    const t = text.passkeys;
    const add = w.kind === "addPasskey";
    const run = add ? flow.addPasskey : flow.renamePasskey;
    return (
      <Window
        title={add ? t.addTitle : t.renameTitle}
        text={words}
        closeOnBackdrop={false}
        onClose={flow.close}
        actions={[add ? act(t.continue, keys.passkey, "passkey-add", run, { primary: true }) : act(text.save, keys.save, "passkey-rename", run, { primary: true })]}
      >
        <div className="glim-signin-tile-body">
          <FieldRow label={t.name} hint={t.nameHint}>
            <TextField value={s.draft.name} onChange={(e) => flow.set("name", e.target.value)} onKeyDown={enter(() => void run())} error={err("name")} />
          </FieldRow>
          <Said said={s.said} />
        </div>
      </Window>
    );
  }

  if (w.kind === "newToken") {
    const t = text.tokens;
    return (
      <Window title={t.newTitle} text={words} closeOnBackdrop={false} onClose={flow.close} actions={[act(t.make, keys.createToken, "token-make", flow.makeToken, { primary: true })]}>
        <div className="glim-signin-tile-body">
          {s.me?.via === "open" && <p className="glim-signin-tile-text">{t.openHint}</p>}
          <FieldRowGroup>
            <FieldRow label={t.name} hint={t.nameHint}>
              <TextField value={s.draft.name} onChange={(e) => flow.set("name", e.target.value)} onKeyDown={enter(() => void flow.makeToken())} error={err("name")} />
            </FieldRow>
            <FieldRow label={t.scope}>
              <Selector inline activation="manual" value={s.draft.scope} onChange={(v) => flow.set("scope", v)} items={signInScopeItems(scopes, t.scopes)} />
            </FieldRow>
            <FieldRow label={t.lifetime}>
              <Selector inline activation="manual" value={s.draft.life} onChange={(v) => flow.set("life", v)} items={SIGN_IN_TOKEN_LIVES.map((id) => ({ id, label: t.lifetimes[id] }))} />
            </FieldRow>
          </FieldRowGroup>
        </div>
      </Window>
    );
  }

  if (w.kind === "tokenShown") {
    const t = text.tokens;
    return (
      <Window title={t.shownTitle} text={words} closeOnBackdrop={false} onClose={flow.close} actions={[{ label: t.shownDone, labelKey: keys.confirm, primary: true, wayOut: true }]}>
        <div className="glim-signin-tile-body">
          <p className="glim-signin-tile-text">{t.shownText}</p>
          <FieldRow label={w.name}>
            <CopyField value={w.value} text={{ copy: text.copy, copied: text.copied }} />
          </FieldRow>
        </div>
      </Window>
    );
  }

  const t = text.services;
  const { items, groups } = signInServicePicker(providers, text, lang, s.services, () => glyphFor(keys.service));
  const pickerText = { search: t.search, none: t.searchNone, clear: t.clear, close: text.close, cancel: text.cancel, back: text.back };
  if (w.kind === "pickService") {
    return <PickerWindow title={t.pick} hint={t.pickHint} items={items} groups={groups} text={pickerText} onPick={flow.chooseService} onClose={flow.close} />;
  }

  const name = signInServiceName(text, w.provider, s.draft.label, providers.entries.find((e) => e.id === w.provider)?.name);
  const editing = s.services?.find((x) => x.id === w.edit);
  const roleItems = signInRoleItems(text, s.roles);
  const test = s.formTest;
  const field = (key: SignInTileField, label: string, hint?: string, placeholder?: string) => (
    <FieldRow label={label} hint={hint}>
      <TextField
        mono={key !== "label"}
        value={s.draft[key]}
        placeholder={placeholder}
        onChange={(e) => flow.set(key, e.target.value)}
        onPaste={key === "clientId" ? (e) => flow.pasteClient(e.clipboardData.getData("text")) && e.preventDefault() : undefined}
        error={err(key)}
        data-signin-field={key}
      />
    </FieldRow>
  );
  return (
    <PickerWindow
      title={name}
      items={items}
      groups={groups}
      text={pickerText}
      selected={w.provider}
      onPick={flow.chooseService}
      onBack={w.edit ? flow.close : flow.pickService}
      onClose={flow.close}
      actions={[
        act(signInTestLabel(text, test), "test", "service-test", flow.testDraft, {
          glyph: test?.tone === "ok" ? <IconCheck /> : test?.tone === "danger" ? <IconClose /> : undefined,
          tone: test?.busy ? undefined : test?.tone,
          busy: !!test?.busy,
          title: test?.title,
        }),
        w.edit
          ? act(text.save, keys.save, "service-save", flow.saveService, { primary: true })
          : { label: t.turnOn, labelKey: keys.turnOn, primary: true, disabled: true, title: t.mustTest, attrs: { "data-signin-tile": "service-turn-on" } },
      ]}
    >
      <div className="glim-signin-tile-form" data-signin-form={w.provider}>
        <p className="glim-signin-tile-text">{fill(t.formHint, { name })}</p>
        <FieldRowGroup>
          {field("issuer", t.issuer, t.issuerHint)}
          {field("clientId", t.clientId)}
          <FieldRow label={t.secret} hint={w.edit ? t.secretKept : undefined}>
            <PasswordField autoComplete="off" value={s.draft.secret} onChange={(e) => flow.set("secret", e.target.value)} text={eye} error={err("secret")} data-signin-field="secret" />
          </FieldRow>
          <FieldRow label={t.redirect} hint={t.redirectHint}>
            <CopyField value={signInRedirectAddress(api, editing)} text={{ copy: text.copy, copied: text.copied }} />
          </FieldRow>
          {field("label", t.label, undefined, signInServiceLabel({ provider: w.provider }, providers, text).name)}
          {roleItems && (
            <FieldRow label={t.role} data-signin-field="role">
              <Selector inline activation="manual" value={s.draft.role} onChange={(v) => flow.set("role", v)} items={roleItems} />
            </FieldRow>
          )}
        </FieldRowGroup>
        <Accordion
          items={[{ value: "more", title: t.more }]}
          content={() => (
            <FieldRowGroup>
              {field("scopes", t.scopes)}
              {field("nameClaim", t.nameClaim)}
              {field("groupsClaim", t.groupsClaim)}
            </FieldRowGroup>
          )}
        />
        <p className="glim-signin-tile-quiet">{signInServiceQuiet(text, s, name)}</p>
        <Said said={s.said} />
      </div>
    </PickerWindow>
  );
}

// What the last try in a window came to, under its form rather than in its foot.
function Said({ said }: { said: SignInTileState["said"] }) {
  if (!said) return null;
  return (
    <p className={said.ok ? "glim-signin-tile-said" : "glim-signin-tile-said glim-signin-tile-said--fail"} role={said.ok ? "status" : "alert"}>
      {said.message}
    </p>
  );
}
