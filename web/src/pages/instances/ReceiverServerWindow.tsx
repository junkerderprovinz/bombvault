// ReceiverServerWindow sets up the append-only rest-server this box runs for
// its pairing group and its nodes, and shows how it stands once it runs: where
// members copy to, whether it still refuses deletes, which members have a
// login of their own, and the Unraid template that keeps it editable in the
// Docker tab.

import { useEffect, useState } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";
import {
  ApiError,
  RECEIVER_TEMPLATE_URL,
  checkReceiverServer,
  forgetReceiverServer,
  getGroup,
  getReceiverServer,
  revokeReceiverLogin,
  setReceiverNodeAddress,
  setReceiverServerHost,
  setUpReceiverServer,
  type ReceiverLogin,
  type ReceiverServer,
} from "../../lib/api";
import type { useT } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { Badge, type BadgeSize } from "../../components/Badge";
import { Button } from "../../components/Button";
import { ConfirmButton } from "../../components/ConfirmButton";
import { CopyBlock } from "../../components/CopyBlock";
import { FolderBrowser } from "../../components/FolderBrowser";
import { InfoBubble } from "../../components/InfoBubble";
import { IconDashboard, IconDownload, IconGear } from "../../components/navGlyphs";
import { NumberField } from "../../components/NumberField";
import { Rows, SettingRow } from "../../components/storage/rows";
import { InstanceWindow, WindowSection, WindowTabs } from "./InstanceWindow";
import { dateLocale } from "../../lib/dateLocale";
import { nodeAddressProblem } from "../../lib/nodeAddress";

type T = ReturnType<typeof useT>["t"];

const INPUT = "rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus";

/** What setting up answered, kept only until the window is closed: the
 *  password is not shown again. */
interface Fresh {
  password: string;
  template: "written" | "download" | "none";
}

/** What the last append-only check of a rest-server this box runs found. */
export function checkBadge(server: Pick<ReceiverServer, "check">, t: T, size?: BadgeSize) {
  switch (server.check) {
    case "protected":
      return <Badge tone="ok" size={size}>{t("receiver.server.protected")}</Badge>;
    case "unprotected":
      return <Badge tone="fail" size={size}>{t("receiver.server.unprotected")}</Badge>;
    case "inconclusive":
      return <Badge tone="warn" size={size}>{t("receiver.server.inconclusive")}</Badge>;
    default:
      return <Badge tone="neutral" size={size}>{t("receiver.server.unchecked")}</Badge>;
  }
}

/** The row on the append-only check of a rest-server this box runs: what it
 *  found, when, and a button to ask again. */
export function CheckRow({
  t,
  server,
  goneTip,
  checking,
  onCheck,
}: {
  t: T;
  server: Pick<ReceiverServer, "check" | "checkDetail" | "checkedAt" | "present">;
  goneTip: string;
  checking: boolean;
  onCheck: () => void;
}) {
  const detail = server.check !== "protected" && server.checkDetail;
  return (
    <SettingRow
      label={t("storage.protected")}
      note={
        (server.checkedAt > 0 || detail) && (
          <>
            {server.checkedAt > 0 && <span>{t("receiver.lastChecked").replace("{time}", () => relativeTime(t, server.checkedAt))}</span>}
            {detail && <span className="text-stone-textSub">{detail}</span>}
          </>
        )
      }
    >
      {!server.present && (
        <Badge tone="fail">
          {t("receiver.server.gone")}
          <InfoBubble tip={goneTip} onAccent />
        </Badge>
      )}
      {checkBadge(server, t)}
      <Button
        label={t("receiver.server.checkAgain")}
        labelKey="receiver.server.checkAgain"
        tone="neutral"
        onClick={onCheck}
        busy={checking}
        disabled={checking}
      />
    </SettingRow>
  );
}

type Tab = "overview" | "settings";

function downloadTemplate() {
  const a = document.createElement("a");
  a.href = RECEIVER_TEMPLATE_URL;
  a.download = "";
  a.click();
}

export function ReceiverServerWindow({
  t,
  lead,
  onClose,
}: {
  t: T;
  /** Why the window opened by itself. With it, setting up starts at once on
   *  a box that runs no receiving server yet. */
  lead?: string;
  /** Says whether a receiving server runs when the window closes. */
  onClose: (running: boolean) => void;
}) {
  const { push } = useToast();
  const [server, setServer] = useState<ReceiverServer | null>(null);
  const [defaults, setDefaults] = useState({ port: 8000, hostMountRoot: "/host/user" });
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formOpen, setFormOpen] = useState(false);
  const [fresh, setFresh] = useState<Fresh | null>(null);
  const [checking, setChecking] = useState(false);
  // null while the address field shows what the server has.
  const [hostDraft, setHostDraft] = useState<string | null>(null);
  const [savingHost, setSavingHost] = useState(false);
  // null while the field shows the address nodes are given.
  const [nodeDraft, setNodeDraft] = useState<string | null>(null);
  const [savingNode, setSavingNode] = useState(false);
  // Without a group the server is there for the nodes alone.
  const [alone, setAlone] = useState(false);
  const [tab, setTab] = useState<Tab>("overview");

  useEffect(() => {
    let alive = true;
    getGroup()
      .then((g) => alive && setAlone(!g.active))
      .catch(() => undefined);
    getReceiverServer()
      .then((r) => {
        if (!alive) return;
        if (!r.ok) {
          setError(r.error ?? t("receiver.server.loadError"));
          return;
        }
        setServer(r.server ?? null);
        setDefaults({
          port: r.defaultPort ?? 8000,
          hostMountRoot: r.hostMountRoot ?? "/host/user",
        });
        if (lead && !r.server) setFormOpen(true);
      })
      .catch((e: unknown) => alive && setError(e instanceof Error ? e.message : t("receiver.server.loadError")))
      .finally(() => alive && setLoaded(true));
    return () => {
      alive = false;
    };
  }, [t, lead]);

  const close = () => onClose(server !== null);
  const offerSetUp = loaded && !server && !error;

  async function runCheck() {
    setChecking(true);
    try {
      const r = await checkReceiverServer();
      if (r.ok && r.server) setServer(r.server);
      else push(r.error ?? t("receiver.server.loadError"), "fail");
    } catch (e) {
      push(e instanceof Error ? e.message : t("receiver.server.loadError"), "fail");
    } finally {
      setChecking(false);
    }
  }

  async function saveHost(host: string) {
    setSavingHost(true);
    try {
      const r = await setReceiverServerHost(host.trim());
      if (r.ok && r.server) {
        setServer(r.server);
        setHostDraft(null);
      } else push(r.error ?? t("settings.error"), "fail");
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    } finally {
      setSavingHost(false);
    }
  }

  async function saveNodeAddress(url: string) {
    setSavingNode(true);
    try {
      const r = await setReceiverNodeAddress(url.trim(), "");
      if (r.ok) {
        setServer((s) => s && { ...s, nodeUrl: r.nodeUrl ?? "", nodeCa: false });
        setNodeDraft(null);
      } else push(r.error ?? t("settings.error"), "fail");
    } catch (e) {
      push(e instanceof ApiError ? (e.detail ?? e.message) : t("settings.error"), "fail");
    } finally {
      setSavingNode(false);
    }
  }

  async function forget() {
    try {
      const r = await forgetReceiverServer();
      if (!r.ok) {
        push(r.error ?? t("settings.error"), "fail");
        return;
      }
      setServer(null);
      setFresh(null);
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    }
  }

  async function revoke(login: ReceiverLogin) {
    try {
      const r = await revokeReceiverLogin(login.memberId);
      if (r.ok && r.server) setServer(r.server);
      else push(r.error ?? t("settings.error"), "fail");
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    }
  }

  // Partners cannot reach the server without this address, so it stands beside
  // what the server says while it is missing.
  const hostRow = (server: ReceiverServer) => (
    <SettingRow label={t("receiver.server.host")} hint={t("receiver.server.hostTip")} htmlFor="bv-receiver-server-set-host">
      <div className="flex flex-wrap items-center gap-2">
        <input
          id="bv-receiver-server-set-host"
          type="text"
          value={hostDraft ?? server.host}
          onChange={(e) => setHostDraft(e.target.value)}
          placeholder={t("receiver.server.hostPlaceholder")}
          spellCheck={false}
          autoComplete="off"
          dir="ltr"
          className={`${INPUT} w-56 max-w-full font-mono text-start`}
        />
        <Button
          label={t("settings.save")}
          labelKey="settings.save"
          tone="neutral"
          onClick={() => void saveHost(hostDraft ?? "")}
          busy={savingHost}
          disabled={savingHost || hostDraft === null || hostDraft.trim() === server.host}
        />
      </div>
    </SettingRow>
  );

  return (
    <InstanceWindow
      closeOnBackdrop={false}
      title={t("receiver.server.title")}
      hint={t(alone ? "receiver.server.tipNodes" : "receiver.server.tip")}
      onClose={close}
      footer={
        <>
          {server && (
            <ConfirmButton
              label={t("receiver.server.forget")}
              labelKey="receiver.server.forget"
              tone="neutral"
              hint={t(alone ? "receiver.server.forgetTipNodes" : "receiver.server.forgetTip")}
              question={t("receiver.server.forgetAsk")}
              warning={t("receiver.server.forgetWarn")}
              onConfirm={() => void forget()}
            />
          )}
          <Button label={t("common.done")} labelKey="common.done" tone={offerSetUp ? "neutral" : "accent"} onClick={close} />
          {offerSetUp && (
            <Button
              label={t("receiver.server.setUp")}
              labelKey="receiver.server.setUp"
              tone="accent"
              onClick={() => setFormOpen(true)}
            />
          )}
        </>
      }
    >
      {error && <p className="text-sm text-statusFail wrap-break-word">{error}</p>}

      {offerSetUp && <p className="text-sm text-stone-textSub">{t(alone ? "receiver.server.introNodes" : "receiver.server.intro")}</p>}

      {server && (
        <WindowTabs
          items={[
            { id: "overview", label: t("nav.overview"), icon: <IconDashboard /> },
            { id: "settings", label: t("nav.settings"), icon: <IconGear /> },
          ]}
          label={t("receiver.server.title")}
          active={tab}
          onChange={(id) => setTab(id as Tab)}
        >
          {tab === "overview" && (
            <>
              <Rows>
                <CheckRow t={t} server={server} goneTip={t("receiver.server.goneTip")} checking={checking} onCheck={() => void runCheck()} />
                {!alone && (
                  <SettingRow label={t("receiver.server.address")}>
                    <bdi dir="ltr" className="font-mono text-xs text-stone-text break-all text-start">
                      {server.url || t(server.needsHost ? "receiver.server.needsHost" : "receiver.server.noAddress")}
                    </bdi>
                  </SettingRow>
                )}
                {!alone && server.needsHost && hostRow(server)}
                <SettingRow label={t("receiver.server.folder")}>
                  <bdi dir="ltr" className="font-mono text-xs text-stone-text break-all text-start">{server.hostPath}</bdi>
                </SettingRow>
              </Rows>
              {fresh && (
                <div className="flex flex-col gap-2">
                  <span className="flex items-center gap-1.5 text-sm text-stone-text">
                    {t("receiver.server.password")}
                    <InfoBubble tip={t(alone ? "receiver.server.passwordTipNodes" : "receiver.server.passwordTip")} />
                  </span>
                  <CopyBlock text={fresh.password} />
                  {fresh.template === "written" && (
                    <p className="text-xs text-statusOk">{t("receiver.server.templateWritten")}</p>
                  )}
                  {fresh.template === "download" && (
                    <p className="text-xs text-statusWarn">{t("receiver.server.templateDownload")}</p>
                  )}
                </div>
              )}
              <WindowSection
                title={t(alone ? "receiver.server.loginsNodes" : "receiver.server.logins")}
                hint={
                  alone
                    ? `${t("receiver.server.offeredNodes")} ${t("receiver.server.loginsTipNodes")}`
                    : `${t("receiver.server.offered")} ${t("receiver.server.loginsTip")}`
                }
                hueIndex={0}
              >
                {server.logins.length === 0 ? (
                  <EmptyState nested art="empty-connections" title={t(alone ? "receiver.server.noLoginsNodes" : "receiver.server.noLogins")} />
                ) : (
                  <Rows as="ul">
                    {server.logins.map((l) => (
                      <SettingRow
                        key={l.memberId}
                        as="li"
                        label={l.name}
                        note={
                          <span>
                            <bdi dir="ltr" className="font-mono">{l.user}</bdi> · {new Date(l.createdAt * 1000).toLocaleDateString(dateLocale())}
                          </span>
                        }
                      >
                        <ConfirmButton
                          label={t("receiver.server.revoke")}
                          labelKey="receiver.server.revoke"
                          tone="neutral"
                          question={t("receiver.server.revokeAsk")}
                          warning={t("receiver.server.revokeWarn").replace("{name}", () => l.name)}
                          onConfirm={() => void revoke(l)}
                        />
                      </SettingRow>
                    ))}
                  </Rows>
                )}
              </WindowSection>
            </>
          )}
          {tab === "settings" && (
            <>
              <Rows>
                {!alone && !server.needsHost && hostRow(server)}
                <SettingRow
                  label={t("nodes.address")}
                  hint={t("nodes.addressTip")}
                  htmlFor="bv-receiver-node-address"
                  note={server.nodeCa ? t("nodes.certificateSet") : undefined}
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <input
                      id="bv-receiver-node-address"
                      type="url"
                      value={nodeDraft ?? server.nodeUrl ?? ""}
                      onChange={(e) => setNodeDraft(e.target.value)}
                      placeholder="https://backup.example.org"
                      spellCheck={false}
                      autoComplete="off"
                      dir="ltr"
                      aria-invalid={nodeDraft !== null && nodeAddressProblem(nodeDraft) !== null}
                      className={`${INPUT} w-56 max-w-full font-mono text-start`}
                    />
                    <Button
                      label={t("settings.save")}
                      labelKey="settings.save"
                      tone="neutral"
                      onClick={() => void saveNodeAddress(nodeDraft ?? "")}
                      busy={savingNode}
                      disabled={savingNode || nodeDraft === null || nodeAddressProblem(nodeDraft) !== null || nodeDraft.trim() === (server.nodeUrl ?? "")}
                    />
                  </div>
                </SettingRow>
                {nodeDraft !== null && nodeAddressProblem(nodeDraft) && (
                  <p role="alert" className="py-2 text-xs text-statusWarn">
                    {t(nodeAddressProblem(nodeDraft) === "plain" ? "nodes.addressPlain" : "nodes.addressForm")}
                  </p>
                )}
                <SettingRow label={t(alone ? "receiver.server.outsideUserNodes" : "receiver.server.outsideUser")}>
                  <bdi dir="ltr" className="font-mono text-xs text-stone-text text-start">{server.user}</bdi>
                </SettingRow>
              </Rows>
              <span className="ms-auto flex max-w-full">
                <Button
                  label={t("receiver.server.downloadTemplate")}
                  labelKey="receiver.server.downloadTemplate"
                  glyph={<IconDownload />}
                  tone="neutral"
                  onClick={downloadTemplate}
                />
              </span>
            </>
          )}
        </WindowTabs>
      )}

      {formOpen && (
        <ReceiverServerDialog
          t={t}
          lead={lead}
          alone={alone}
          defaults={defaults}
          onClose={() => setFormOpen(false)}
          onDone={(s, f) => {
            setServer(s);
            setFresh(f);
            setFormOpen(false);
          }}
        />
      )}
    </InstanceWindow>
  );
}

function ReceiverServerDialog({
  t,
  lead,
  alone,
  defaults,
  onClose,
  onDone,
}: {
  t: T;
  lead?: string;
  alone: boolean;
  defaults: { port: number; hostMountRoot: string };
  onClose: () => void;
  onDone: (server: ReceiverServer, fresh: Fresh) => void;
}) {
  const { push } = useToast();
  const [folder, setFolder] = useState("");
  const [port, setPort] = useState(defaults.port);
  const [host, setHost] = useState("");
  const [saving, setSaving] = useState(false);

  const canSave = folder.trim() !== "" && Number.isFinite(port) && !saving;

  async function submit() {
    setSaving(true);
    try {
      const r = await setUpReceiverServer({ folder: folder.trim(), port, host: host.trim() });
      if (!r.ok || !r.server) {
        push(r.code === "own-data-folder" ? t("runReason.ownDataFolder") : (r.error ?? t("receiver.server.setUpFailed")), "fail");
        return;
      }
      onDone(r.server, { password: r.password ?? "", template: r.template ?? "none" });
    } catch (e) {
      push(e instanceof Error ? e.message : t("receiver.server.setUpFailed"), "fail");
    } finally {
      setSaving(false);
    }
  }

  return (
    <InstanceWindow
      closeOnBackdrop={false}
      title={t("receiver.server.setUp")}
      onClose={onClose}
      footer={
        <>
          <Button label={t("common.cancel")} labelKey="common.cancel" tone="neutral" onClick={onClose} disabled={saving} />
          <Button
            label={t(lead ? "receiver.server.startContinue" : "receiver.server.start")}
            labelKey={lead ? "receiver.server.startContinue" : "receiver.server.start"}
            tone="accent"
            onClick={() => void submit()}
            disabled={!canSave}
            busy={saving}
          />
        </>
      }
    >
      {lead && <p className="text-sm text-stone-text">{lead}</p>}
      <p className="text-xs text-stone-textSub">{t(alone ? "receiver.server.formIntroNodes" : "receiver.server.formIntro")}</p>
      <FolderBrowser
        label={t("receiver.server.folder")}
        hint={t(alone ? "receiver.server.folderTipNodes" : "receiver.server.folderTip")}
        value={folder}
        hostMountRoot={defaults.hostMountRoot}
        onChange={setFolder}
        placeholder="user/restic"
        inDialog
      />
      <Rows>
        <SettingRow label={t("receiver.server.port")} hint={t("receiver.server.portTip")} htmlFor="bv-receiver-server-port">
          <NumberField
            id="bv-receiver-server-port"
            wrapperClassName="w-28"
            min={1}
            max={65535}
            value={port}
            onChange={(e) => setPort(parseInt(e.target.value, 10))}
            className={`${INPUT} w-full`}
          />
        </SettingRow>
        {!alone && (
          <SettingRow label={t("receiver.server.host")} hint={t("receiver.server.hostTip")} htmlFor="bv-receiver-server-host">
            <input
              id="bv-receiver-server-host"
              type="text"
              value={host}
              onChange={(e) => setHost(e.target.value)}
              placeholder={t("receiver.server.hostPlaceholder")}
              spellCheck={false}
              autoComplete="off"
              dir="ltr"
              className={`${INPUT} w-72 max-w-full font-mono text-start`}
            />
          </SettingRow>
        )}
      </Rows>
    </InstanceWindow>
  );
}
