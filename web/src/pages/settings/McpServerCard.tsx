import { useCallback, useEffect, useRef, useState } from "react";
import { catalogPicker, confirmPress, watchArmed } from "@glimstone/core";
import { MCP_PROVIDERS } from "@glimstone/core/mcpProviders";
import { PickerWindow } from "@glimstone/react/PickerWindow";
import { ConnectionRow } from "@glimstone/react/ConnectionRow";
import { EmptyState } from "@glimstone/react/EmptyState";
import { Badge } from "../../components/Badge";
import { Button } from "../../components/Button";
import { ConfirmPrompt } from "../../components/ConfirmPrompt";
import { Note } from "../../components/entry/Note";
import { Notice } from "../../components/Notice";
import { IconInfo, IconKeyRevoke, IconLink, IconLog, IconRetry } from "../../components/glyphs";
import { InfoBubble } from "../../components/InfoBubble";
import { RevealInput } from "../../components/RevealInput";
import { IconAdd, IconDownload, IconPencil, IconTrash } from "../../components/navGlyphs";
import { Rows, SettingRow } from "../../components/storage/rows";
import { Toggle } from "../../components/Toggle";
import {
  MCP_CERTIFICATE_URL,
  addMcpCertificateName,
  createMcpKey,
  listMcpKeys,
  purgeMcpKey,
  revokeMcpKey,
  rotateMcpKey,
  updateMcpKey,
  type McpKeySecretResponse,
  type McpKeyView,
  type McpKeysResponse,
  type McpOAuthView,
  type OkEnvelope,
  explainedError,
} from "../../lib/api";
import { withinBase } from "../../lib/base";
import { copyText } from "../../lib/clipboard";
import { useT, type TranslationKey } from "../../lib/i18n";
import {
  CLOUD_CLIENTS,
  GROUP_LABEL,
  LOCAL_CLIENTS,
  OTHER_CLIENT,
  catalogId,
  clientById,
  keyClient,
  storedId,
  type McpClient,
} from "../../lib/mcpClients";
import { mcpUrl, type McpSnippetInput } from "../../lib/mcpSnippets";
import { formatTs, relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { InstanceWindow } from "../instances/InstanceWindow";
import { McpClientDialog, type FreshKey } from "./McpClientDialog";
import { catalogGlyph, keyTileMark } from "./McpClientMark";
import { CopyField } from "./CopyField";
import { McpKeyLog } from "./McpKeyLog";
import { McpOAuthSettings } from "./McpOAuthSettings";
import { Card, SubCard, useOpenPasswordField } from "./shared";
import { EmptyArt } from "../../components/emptyArt";

// McpServerCard is where an MCP key comes from, and the only place it is ever
// visible: the server keeps a hash, so a key that is not copied out of the
// panel below is lost and has to be replaced.
//
// Without a key the endpoint answers 404, which makes this card the switch for
// the whole feature. It therefore also says when a key could go to the wrong
// party: a web interface without a login password, where anyone who opens it
// can make one.

/** The refusals of mcp_keys.go that the card answers with a sentence of its
 *  own rather than with the server's English one. */
const CODE_MESSAGE: Record<string, TranslationKey> = {
  "mcp-key-not-found": "mcp.notFound",
  "mcp-key-limit": "mcp.limitReached",
  "mcp-key-label-invalid": "mcp.labelInvalid",
  "mcp-key-label-taken": "mcp.labelTaken",
  "cert-not-own": "mcp.certNotOwn",
  "cert-name-invalid": "mcp.certNameInvalid",
  "cert-name-limit": "mcp.certNameLimit",
  "cert-write-failed": "mcp.certWriteFailed",
};

/** Why a revoked key or grant is in the list, where it is not the operator's
 *  own Revoke. */
const REVOKED_REASON: Partial<Record<McpKeyView["revokedReason"], TranslationKey>> = {
  "config-restore": "mcp.revokedByRestore",
  replaced: "mcp.revokedReplaced",
  expired: "mcp.revokedExpired",
  "refresh-reuse": "mcp.revokedReuse",
  "code-replay": "mcp.revokedReuse",
  client: "mcp.revokedByClient",
  "oauth-off": "mcp.revokedOAuthOff",
  "oauth-moved": "mcp.revokedOAuthMoved",
};

type Pending =
  | { kind: "rotate" | "revoke" | "purge"; item: McpKeyView }
  | { kind: "certificate" };

/** How often the card asks for the key list while a setup dialog waits for
 *  the client's first call. */
const FIRST_CALL_POLL_MS = 3000;

/** The window of clients, in the catalog's groups, with Other client as the
 *  last tile. The web chats call in from their vendor's servers, so their
 *  group carries the warning about the internet. */
function ClientPicker({ onPick, onClose }: { onPick: (c: McpClient) => void; onClose: () => void }) {
  const { t, lang } = useT();
  const clients = [...LOCAL_CLIENTS, ...CLOUD_CLIENTS, OTHER_CLIENT];
  const { items, groups } = catalogPicker(MCP_PROVIDERS, {
    ids: clients.map((c) => catalogId(c.id)),
    titles: {
      chat: t(GROUP_LABEL.chat),
      models: t(GROUP_LABEL.models),
      web: { title: t(GROUP_LABEL.web), hint: t("mcp.cloudWarning") },
      editor: t(GROUP_LABEL.editor),
      extension: t(GROUP_LABEL.extension),
      terminal: t(GROUP_LABEL.terminal),
      automation: t(GROUP_LABEL.automation),
    },
    glyph: (entry) => catalogGlyph(entry.glyph),
    lang,
    own: (entry) => (entry.id === OTHER_CLIENT.id ? { label: t("mcp.otherClient") } : undefined),
  });

  return (
    <PickerWindow
      title={t("mcp.chooseClient")}
      search={false}
      hint={t("mcp.connectHint")}
      items={items}
      groups={groups}
      text={{
        search: t("mcp.search"),
        none: t("mcp.noMatch"),
        clear: t("settings.search.clear"),
        close: t("common.close"),
        cancel: t("common.cancel"),
        back: t("common.back"),
      }}
      onPick={(id) => {
        const client = clients.find((c) => c.id === storedId(id));
        if (client) onPick(client);
      }}
      onClose={onClose}
    />
  );
}

export function McpServerCard({ hueIndex, passwordSet }: { hueIndex?: number; passwordSet?: boolean }) {
  const { t } = useT();
  const { push } = useToast();
  const ownLogin = useOwnLogin();
  const openPasswordField = useOpenPasswordField();
  const [data, setData] = useState<McpKeysResponse | null>(null);
  const [lists, setLists] = useState(0);
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [askedRevoke, setAskedRevoke] = useState<string | null>(null);
  // The phone's confirm sheet stays tappable while a call runs, and busy
  // reaches the card's buttons only with the next render, so a second tap
  // would run the call twice.
  const inFlight = useRef(false);
  const [fresh, setFresh] = useState<FreshKey | null>(null);
  const [keyVisible, setKeyVisible] = useState(true);
  const [dialog, setDialog] = useState<McpClient | null>(null);
  const [choosing, setChoosing] = useState(false);
  const [details, setDetails] = useState<string | null>(null);
  const [logOf, setLogOf] = useState<McpKeyView | null>(null);
  const [draft, setDraft] = useState("");
  const [pending, setPending] = useState<Pending | null>(null);
  const [shake, setShake] = useState<Record<string, number>>({});

  const bumpShake = (id: string) => setShake((s) => ({ ...s, [id]: (s[id] ?? 0) + 1 }));

  const reload = useCallback(async () => {
    try {
      const res = await listMcpKeys();
      if (!res.ok) {
        setFailed(true);
        return;
      }
      setData(res);
      setLists((n) => n + 1);
      setFailed(false);
      // A handed-out key stays until it is dismissed, unless the list shows
      // that it stopped working: revoked, or replaced from another tab.
      setFresh((f) => (f && res.keys.some((k) => k.id === f.id && k.hint === f.hint) ? f : null));
    } catch {
      setFailed(true);
    }
  }, []);

  // Switching sign-in through OAuth off, or moving its address, revokes every
  // grant, so the keys are read again.
  const oauthChanged = (oauth: McpOAuthView) => {
    const ended = !oauth.enabled || oauth.issuer !== data?.oauth.issuer;
    setData((prev) => (prev ? { ...prev, oauth } : prev));
    if (ended && data?.keys.some((k) => k.viaOAuth)) void reload();
  };

  // Setting or clearing the login password further down the tab changes what
  // this card may offer, so it asks the server again.
  useEffect(() => {
    void reload();
  }, [reload, passwordSet]);

  // An open setup dialog waits for the client's first call, which shows as a
  // change in the key's last use. It asks at once too, so the dialog learns
  // each key's last use as of its opening.
  useEffect(() => {
    if (dialog === null) return;
    void reload();
    const timer = window.setInterval(() => void reload(), FIRST_CALL_POLL_MS);
    return () => window.clearInterval(timer);
  }, [dialog, reload]);

  const origin = window.location.origin;
  // An IPv6 hostname keeps its brackets, the certificate names do not.
  const host = window.location.hostname.replace(/^\[(.*)\]$/, "$1");
  const secure = origin.toLowerCase().startsWith("https:");

  const keys = data?.keys ?? [];
  // A key APP_KEY no longer matches is listed so it can be replaced, but it
  // lets no assistant in.
  const working = keys.filter((k) => !k.unusable).length;
  // Grants have a limit of their own, so only the keys count against this one.
  const staticKeys = keys.filter((k) => !k.viaOAuth).length;
  const oauthActive = data?.oauth.active === true;
  const revoked = data?.revoked ?? [];
  const limit = data?.limit ?? 0;
  const certificate = data?.certificate ?? null;
  const certCovers =
    certificate !== null && certificate.names.some((n) => n.toLowerCase() === host.toLowerCase());
  // The client trusts BombVault's own certificate only through the file it is
  // pointed at, so the snippets take their mcp-remote form as soon as this
  // address is served with it.
  const ownCertificate = secure && certificate !== null && certificate.selfIssued && certCovers;

  /** The sentence for a refused call: the card's own for a known code, the
   *  server's otherwise. */
  function refusal(res: OkEnvelope): string {
    const key = res.code ? CODE_MESSAGE[res.code] : undefined;
    if (key === "mcp.limitReached") return t(key, limit);
    if (key) return t(key);
    return res.error ?? t("common.actionFailed");
  }

  /** Runs one key or certificate call, reports its outcome and refreshes the
   *  list. It answers with the payload so a caller can take the fresh key out
   *  of it. */
  async function act<T extends OkEnvelope>(
    id: string,
    call: () => Promise<T>,
    okMessage: string
  ): Promise<T | null> {
    if (inFlight.current) return null;
    inFlight.current = true;
    setBusy(true);
    try {
      const res = await call();
      if (!res.ok) {
        if (!ownLogin.handled(res)) push(refusal(res), "fail");
        bumpShake(id);
        if (res.code === "mcp-key-not-found") await reload();
        return null;
      }
      if (okMessage) push(okMessage, "success");
      await reload();
      return res;
    } catch (err) {
      push(err instanceof Error ? err.message : t("common.actionFailed"), "fail");
      bumpShake(id);
      return null;
    } finally {
      inFlight.current = false;
      setBusy(false);
      setPending(null);
    }
  }

  // The row's action cannot be a ConfirmButton, so the first press turns its
  // label into the question and the same watch disarms it again.
  useEffect(() => {
    if (askedRevoke === null) return;
    const button = document.querySelector<HTMLElement>(`[data-key-id="${askedRevoke}"] [data-connection="revoke"]`);
    if (!button) return;
    return watchArmed(button, () => setAskedRevoke(null));
  }, [askedRevoke]);

  function pressRevoke(k: McpKeyView) {
    const press = confirmPress(askedRevoke === k.id);
    setAskedRevoke(press.armed ? k.id : null);
    if (press.fire) void act(`revoke:${k.id}`, () => revokeMcpKey(k.id), t("mcp.revoked"));
  }

  function showFresh(res: McpKeySecretResponse) {
    if (res.key && res.item) setFresh({ key: res.key, id: res.item.id, hint: res.item.hint });
  }

  // The card takes the key the moment the server answers, so it survives a
  // dialog closed while the call ran.
  async function create(client: McpClient, label: string, canStart: boolean): Promise<FreshKey | null> {
    const id = client.id === OTHER_CLIENT.id ? "" : client.id;
    const res = await act("create", () => createMcpKey(label, canStart, id), t("mcp.created"));
    if (!res?.key || !res.item) return null;
    const made = { key: res.key, id: res.item.id, hint: res.item.hint };
    setKeyVisible(true);
    setFresh(made);
    return made;
  }

  async function rotate(item: McpKeyView) {
    const res = await act(`rotate:${item.id}`, () => rotateMcpKey(item.id), t("mcp.rotated"));
    if (res) showFresh(res);
  }

  async function rename(item: McpKeyView) {
    const next = draft.trim();
    if (next === "" || next === item.label) return;
    // A refused name stays in the field, so the operator can correct it.
    await act(`rename:${item.id}`, () => updateMcpKey(item.id, { label: next }), t("mcp.renamed"));
  }

  async function setPermission(item: McpKeyView, field: "canStartBackups" | "canRequestRestores", on: boolean) {
    // The row follows the switch at once and the answer decides whether it
    // stays there, so what the operator sees is the state the server holds.
    const show = (v: boolean) =>
      setData((prev) =>
        prev
          ? { ...prev, keys: prev.keys.map((k) => (k.id === item.id ? { ...k, [field]: v } : k)) }
          : prev
      );
    setBusy(true);
    show(on);
    let refused: string | undefined;
    try {
      const res = await updateMcpKey(item.id, { [field]: on });
      if (res.ok) {
        push(t("mcp.permissionSaved"), "success");
        return;
      }
    } catch (err) {
      // A refused save and an unreachable server leave the same wrong switch
      // on screen, so both take the way back below.
      refused = explainedError(err);
    } finally {
      setBusy(false);
    }
    show(!on);
    bumpShake(`${field}:${item.id}`);
    push(refused ?? t("common.saveFailed"), "fail");
  }

  function downloadCertificate() {
    const a = document.createElement("a");
    a.href = MCP_CERTIFICATE_URL;
    a.download = "";
    document.body.appendChild(a);
    a.click();
    a.remove();
  }

  async function copy(text: string) {
    const ok = await copyText(text);
    push(ok ? t("common.copied") : t("vm.ssh.copyFailed"), ok ? "success" : "fail");
  }

  const snippetBase: Omit<McpSnippetInput, "key"> = {
    origin,
    endpointPath: withinBase(data?.endpointPath ?? "/mcp"),
    selfSigned: ownCertificate,
  };
  const endpoint = mcpUrl(snippetBase);

  // The newest restore-revoked key still matters as long as no key was created
  // after it: once one was, the operator has clearly seen the notice.
  const restoreRevoked = revoked
    .filter((k) => k.revokedReason === "config-restore")
    .reduce((newest, k) => Math.max(newest, k.revokedAt), 0);
  const showRestoreNotice =
    restoreRevoked > 0 && !keys.some((k) => Math.max(k.createdAt, k.rotatedAt) > restoreRevoked);

  const open = keys.find((k) => k.id === details) ?? null;
  const allowStartHint = data
    ? t("mcp.allowStartHint")
        .replace("{n}", String(data.startsPerHour))
        .replace("{minutes}", String(data.cooldownMinutes))
        .replace("{perDay}", String(data.itemStartsPerDay))
    : "";

  function who(k: McpKeyView): string {
    const client = clientById(k.client);
    return [
      client && client !== OTHER_CLIENT && client.name !== k.label ? client.name : "",
      k.viaOAuth ? "" : t("mcp.keyHint").replace("{hint}", k.hint),
    ]
      .filter(Boolean)
      .join(" · ");
  }

  function history(k: McpKeyView): string {
    return [
      k.viaOAuth
        ? t("mcp.grantCreated").replace("{date}", formatTs(k.createdAt))
        : k.rotatedAt > 0
          ? t("mcp.keyRotated").replace("{date}", formatTs(k.rotatedAt))
          : t("mcp.keyCreated").replace("{date}", formatTs(k.createdAt)),
      k.unusable === "app-key-changed"
        ? t("mcp.keyUnusable")
        : k.lastUsedAt === 0
          ? t("mcp.keyNeverUsed")
          : t("mcp.keyLastUsedNoAddr").replace("{when}", relativeTime(t, k.lastUsedAt)),
    ].join(" · ");
  }

  function facts(k: McpKeyView): string {
    return [who(k), history(k)].filter(Boolean).join(" · ");
  }

  function openDetails(k: McpKeyView) {
    setDraft(k.label);
    setDetails(k.id);
  }

  // A confirmation takes the place of the key's window, so only one dialog is
  // ever open.
  function confirmFor(kind: "rotate" | "revoke", item: McpKeyView) {
    setDetails(null);
    setPending({ kind, item });
  }

  return (
    <Card title={t("mcp.title")} hint={t("mcp.hint")} hueIndex={hueIndex}>
      {failed && <p className="text-sm text-statusWarn">{t("mcp.loadFailed")}</p>}

      {!failed && (
        <Rows>
          <SettingRow label={t("mcp.statusLabel")}>
            <span className="flex items-center gap-2 text-sm text-stone-text">
              <span
                className={`inline-block h-2 w-2 rounded-full ${working > 0 ? "bg-statusOkSolid" : "bg-stone-textMuted"}`}
              />
              {data === null
                ? t("folder.loading")
                : working > 0
                  ? t("mcp.statusOn", working)
                  : oauthActive
                    ? t("mcp.statusOAuthOnly")
                    : keys.length > 0
                      ? t("mcp.statusNoneWorks")
                      : t("mcp.statusOff")}
            </span>
          </SettingRow>
        </Rows>
      )}

      {data !== null && !failed && (
        <>
          {data.authEnabled === false && (
            <Notice
              dismissKey="mcp-no-password"
              action={
                <Button
                  label={t("mcp.setPassword")}
                  labelKey="mcp.setPassword"
                  tone="subtle"
                  onClick={openPasswordField}
                  hueIndex={hueIndex}
                />
              }
            >
              {t("mcp.noPasswordWarning")}
            </Notice>
          )}

          {/* Keyed by the restore, so the next one that revokes keys says so again. */}
          {showRestoreNotice && (
            <Notice dismissKey={`mcp-restore-revoked-${restoreRevoked}`}>{t("mcp.restoreRevokedNotice")}</Notice>
          )}

          {keys.some((k) => k.unusable === "app-key-changed") && <Note tone="warn">{t("mcp.appKeyChanged")}</Note>}

          <Rows>
            <SettingRow label={t("mcp.endpointLabel")} hint={t("mcp.endpointHint")}>
              <CopyField value={endpoint} label={t("mcp.endpointLabel")} onCopy={() => void copy(endpoint)} t={t} />
            </SettingRow>
          </Rows>

          <McpOAuthSettings
            oauth={data.oauth}
            authEnabled={data.authEnabled}
            onChange={oauthChanged}
            idPrefix="bv-mcp-card"
            t={t}
          />

          <Rows>
            <SettingRow label={t("mcp.snippetsLabel")} hint={t("mcp.connectHint")}>
              <Button
                label={t("mcp.chooseClient")}
                labelKey="mcp.chooseClient"
                glyph={<IconLink />}
                onClick={() => setChoosing(true)}
              />
            </SettingRow>
          </Rows>
        </>
      )}

      {/* Outside the load gate: the server keeps no copy of this key, so a
          failed reload must not hide it. The open setup dialog shows it itself. */}
      {fresh !== null && dialog === null && (
        <SettingRow label={t("mcp.newKeyTitle")} hint={t("mcp.showOnce")}>
          <RevealInput
            visible={keyVisible}
            onToggleVisible={() => setKeyVisible((v) => !v)}
            showLabel={t("common.showValue")}
            hideLabel={t("common.hideValue")}
            value={fresh.key}
            readOnly
            aria-label={t("mcp.newKeyTitle")}
            wrapperClassName="w-80 max-w-full"
            className="rounded-control bg-stone-surface2 px-3 py-1.5 font-mono text-sm text-stone-text glim-field-focus"
          />
          <Button label={t("mcp.copyKey")} labelKey="common.copy" tone="subtle" onClick={() => void copy(fresh.key)} hueIndex={hueIndex} />
          <Button label={t("mcp.dismissKey")} labelKey="mcp.dismissKey" tone="accent" onClick={() => setFresh(null)} hueIndex={hueIndex} />
        </SettingRow>
      )}

      {data !== null && !failed && (
        <>
          <div className="flex flex-col gap-1">
            <h3 className="text-xs font-semibold text-stone-textSub">{t("mcp.keysTitle")}</h3>
            {keys.length === 0 ? (
              <EmptyState nested glyph={<EmptyArt name="key" />} title={t("mcp.keysEmpty")} />
            ) : (
              <ul className="glim-key-tiles flex flex-col gap-2">
                {keys.map((k) => (
                  <li key={k.id}>
                    <ConnectionRow
                      data-key-id={k.id}
                      name={k.label}
                      mark={keyTileMark(keyClient(k))}
                      status={who(k) || undefined}
                      badges={
                        <>
                          {k.unusable === "app-key-changed" ? (
                            <Badge tone="fail" size="small">
                              {t("mcp.invalid")}
                            </Badge>
                          ) : (
                            !k.canStartBackups && (
                              <Badge tone="neutral" size="small">
                                {t("mcp.readOnly")}
                              </Badge>
                            )
                          )}
                          {k.canRequestRestores && (
                            <Badge tone="ok" size="small">
                              {t("mcp.restoreRequestsOn")}
                            </Badge>
                          )}
                        </>
                      }
                      control={
                        <Toggle
                          key={shake[`canStartBackups:${k.id}`] ?? 0}
                          label={t("mcp.allowStart")}
                          checked={k.canStartBackups}
                          onChange={(v) => void setPermission(k, "canStartBackups", v)}
                          disabled={busy}
                          className={shake[`canStartBackups:${k.id}`] ? "glim-shake" : ""}
                        />
                      }
                      actions={[
                        {
                          id: "details",
                          label: t("mcp.details"),
                          labelKey: "mcp.details",
                          glyph: <IconInfo />,
                          onClick: () => openDetails(k),
                        },
                        {
                          id: "revoke",
                          label: askedRevoke === k.id ? t("mcp.revokeAsk") : t("mcp.revoke"),
                          labelKey: "mcp.revoke",
                          glyph: <IconKeyRevoke />,
                          title: askedRevoke === k.id ? t("mcp.revokeAsk") : undefined,
                          disabled: busy,
                          onClick: () => pressRevoke(k),
                        },
                      ]}
                      text={{ test: "", edit: "", remove: "" }}
                    >
                      <span>{history(k)}</span>
                    </ConnectionRow>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {secure && certificate !== null && (certificate.selfIssued || !certCovers) && (
            <SubCard title={t("mcp.certTitle")}>
              {ownCertificate && (
                <SettingRow label={t("mcp.certRow")} hint={t("mcp.certRowHint")}>
                  <Button
                    label={t("mcp.certDownload")}
                    labelKey="mcp.certDownload"
                    glyph={<IconDownload />}
                    onClick={downloadCertificate}
                  />
                </SettingRow>
              )}
              {!certCovers && (
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-card bg-statusWarnBgSoft px-3 py-2.5 text-sm leading-relaxed text-stone-text">
                  <p className="min-w-0 flex-1 basis-60">
                    {(certificate.selfIssued
                      ? t("mcp.certNotForThisAddress")
                      : t("mcp.certOwnNotForThisAddress")
                    ).replace("{host}", host)}
                  </p>
                  {certificate.selfIssued && (
                    <Button
                      label={t("mcp.certAddAddress")}
                      labelKey="mcp.certAddAddress"
                      glyph={<IconAdd />}
                      onClick={() => setPending({ kind: "certificate" })}
                      disabled={busy}
                      className={`glim-btn-wrap${shake.certificate ? " glim-shake" : ""}`}
                    />
                  )}
                </div>
              )}
            </SubCard>
          )}

          {revoked.length > 0 && (
            <SubCard title={t("mcp.revokedList", revoked.length)}>
              <Rows as="ul">
                {revoked.map((k) => (
                  <SettingRow
                    key={k.id}
                    as="li"
                    label={k.label}
                    glyph={
                      <span aria-hidden="true" className="inline-flex text-stone-textMuted">
                        <IconKeyRevoke />
                      </span>
                    }
                    note={t(REVOKED_REASON[k.revokedReason] ?? "mcp.revokedAt").replace("{date}", formatTs(k.revokedAt))}
                  >
                    <Button label={t("mcp.log")} labelKey="mcp.log" glyph={<IconLog />} onClick={() => setLogOf(k)} />
                    <span className="flex items-center gap-1.5">
                      <Button
                        label={t("common.delete")}
                        labelKey="common.delete"
                        glyph={<IconTrash />}
                        variant="icon"
                        glyphOnly
                        onClick={() => setPending({ kind: "purge", item: k })}
                        disabled={busy || k.inUse}
                        className={shake[`purge:${k.id}`] ? "glim-shake" : ""}
                      />
                      {/* A disabled button takes no hover or focus, so the reason
                          sits beside it. */}
                      {k.inUse && <InfoBubble tip={t("mcp.inUseTip")} />}
                    </span>
                  </SettingRow>
                ))}
              </Rows>
            </SubCard>
          )}
        </>
      )}

      {open !== null && (
        <InstanceWindow
          title={open.label}
          facts={facts(open)}
          onClose={() => setDetails(null)}
          footer={
            <>
              {!open.viaOAuth && (
                <Button
                  label={t("mcp.rotate")}
                  labelKey="mcp.rotate"
                  glyph={<IconRetry />}
                  tone="subtle"
                  onClick={() => confirmFor("rotate", open)}
                  disabled={busy}
                />
              )}
              <Button
                label={t("mcp.revoke")}
                labelKey="mcp.revoke"
                glyph={<IconKeyRevoke />}
                tone="subtle"
                onClick={() => confirmFor("revoke", open)}
                disabled={busy}
              />
              <Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={() => setDetails(null)} />
            </>
          }
        >
          <Rows>
            {open.unusable === "app-key-changed" && <Note tone="warn">{t("mcp.keyUnusable")}</Note>}
            {!open.viaOAuth && (
              <SettingRow label={t("mcp.labelLabel")}>
                <input
                  value={draft}
                  maxLength={64}
                  aria-label={t("mcp.labelLabel")}
                  onChange={(e) => setDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") void rename(open);
                  }}
                  className={`w-56 max-w-full rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus${
                    shake[`rename:${open.id}`] ? " glim-shake" : ""
                  }`}
                />
                <Button
                  label={t("mcp.rename")}
                  labelKey="mcp.rename"
                  glyph={<IconPencil />}
                  onClick={() => void rename(open)}
                  disabled={busy || draft.trim() === "" || draft.trim() === open.label}
                />
              </SettingRow>
            )}
            <SettingRow label={t("mcp.allowStart")} hint={allowStartHint}>
              <Toggle
                key={shake[`canStartBackups:${open.id}`] ?? 0}
                label={t("mcp.allowStart")}
                hideLabel
                checked={open.canStartBackups}
                onChange={(v) => void setPermission(open, "canStartBackups", v)}
                disabled={busy}
                className={shake[`canStartBackups:${open.id}`] ? "glim-shake" : ""}
              />
            </SettingRow>
            <SettingRow label={t("mcp.allowRestoreRequests")} hint={t("mcp.allowRestoreRequestsHint")}>
              <Toggle
                key={shake[`canRequestRestores:${open.id}`] ?? 0}
                label={t("mcp.allowRestoreRequests")}
                hideLabel
                checked={open.canRequestRestores}
                onChange={(v) => void setPermission(open, "canRequestRestores", v)}
                disabled={busy}
                className={shake[`canRequestRestores:${open.id}`] ? "glim-shake" : ""}
              />
            </SettingRow>
            {open.lastUsedAt > 0 && (
              <SettingRow
                label={t("mcp.lastUsedLabel")}
                note={open.lastUsedFrom ? t("mcp.lastUsedFrom").replace("{addr}", open.lastUsedFrom) : undefined}
              >
                <span className="glim-num text-sm text-stone-text">{formatTs(open.lastUsedAt)}</span>
              </SettingRow>
            )}
            <div className="flex flex-col gap-2 pt-3">
              <span className="flex items-center gap-2 text-xs font-semibold text-stone-textSub">
                {t("mcp.log")}
                <span className="glim-num font-normal text-stone-textMuted">{t("mcp.callsToday", open.callsToday)}</span>
              </span>
              <McpKeyLog keyId={open.id} used={open.lastUsedAt > 0} t={t} />
            </div>
          </Rows>
        </InstanceWindow>
      )}

      {logOf !== null && (
        <InstanceWindow
          title={logOf.label}
          facts={t(REVOKED_REASON[logOf.revokedReason] ?? "mcp.revokedAt").replace("{date}", formatTs(logOf.revokedAt))}
          onClose={() => setLogOf(null)}
          footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={() => setLogOf(null)} />}
        >
          <McpKeyLog keyId={logOf.id} used={logOf.lastUsedAt > 0} t={t} />
        </InstanceWindow>
      )}

      {choosing && (
        <ClientPicker
          onPick={(c) => {
            setChoosing(false);
            setDialog(c);
          }}
          onClose={() => setChoosing(false)}
        />
      )}
      {dialog !== null && data !== null && (
        <McpClientDialog
          key={dialog.id}
          client={dialog}
          keys={keys}
          lists={lists}
          snippetBase={snippetBase}
          limitNote={staticKeys >= limit ? t("mcp.limitReached", limit) : undefined}
          oauth={data.oauth}
          authEnabled={data.authEnabled}
          onOAuthChange={oauthChanged}
          allowStartHint={allowStartHint}
          onCreate={(label, canStart) => create(dialog, label, canStart)}
          onCopy={(text) => void copy(text)}
          onDownloadCertificate={downloadCertificate}
          onClose={(used) => {
            setDialog(null);
            if (used) setFresh((f) => (f?.id === used ? null : f));
          }}
          t={t}
        />
      )}

      {pending?.kind === "certificate" && (
        <ConfirmPrompt
          title={t("mcp.certAddTitle").replace("{host}", host)}
          message={t("mcp.certAddConfirm").replace("{host}", host)}
          confirmLabel={t("mcp.certAddAddress")}
          confirmLabelKey="mcp.certAddAddress"
          cancelLabel={t("common.cancel")}
          onConfirm={() =>
            void act("certificate", () => addMcpCertificateName(host), t("mcp.certAdded"))
          }
          onCancel={() => setPending(null)}
        />
      )}

      {pending?.kind === "rotate" && (
        <ConfirmPrompt
          title={t("mcp.rotateTitle")}
          message={t("mcp.rotateConfirm").replace("{name}", pending.item.label)}
          confirmLabel={t("mcp.rotate")}
          confirmLabelKey="mcp.rotate"
          cancelLabel={t("common.cancel")}
          onConfirm={() => void rotate(pending.item)}
          onCancel={() => setPending(null)}
        />
      )}

      {pending?.kind === "revoke" && (
        <ConfirmPrompt
          title={t("mcp.revokeTitle")}
          message={t("mcp.revokeConfirm").replace("{name}", pending.item.label)}
          confirmLabel={t("mcp.revoke")}
          confirmLabelKey="mcp.revoke"
          cancelLabel={t("common.cancel")}
          onConfirm={() =>
            void act(`revoke:${pending.item.id}`, () => revokeMcpKey(pending.item.id), t("mcp.revoked"))
          }
          onCancel={() => setPending(null)}
        />
      )}

      {pending?.kind === "purge" && (
        <ConfirmPrompt
          title={t("mcp.purgeTitle")}
          message={t("mcp.purgeConfirm").replace("{name}", pending.item.label)}
          confirmLabel={t("common.delete")}
          confirmLabelKey="common.delete"
          cancelLabel={t("common.cancel")}
          onConfirm={() =>
            void act(`purge:${pending.item.id}`, () => purgeMcpKey(pending.item.id), t("mcp.purged"))
          }
          onCancel={() => setPending(null)}
        />
      )}
      {ownLogin.dialog}
    </Card>
  );
}
