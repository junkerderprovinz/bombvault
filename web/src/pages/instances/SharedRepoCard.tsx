// SharedRepoCard is the shared repository this instance holds for its group,
// as a card of the Instances page. Its window has how the repository stands
// and what it saves, the members that copy into it, and how it is tidied up.
// Only this instance prunes it, so a member can add snapshots there and
// delete none.

import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { EmptyState } from "@glimstone/react/EmptyState";

import {
  checkSharedRepo,
  copyIntoOwnSharedRepo,
  decideSharedJoin,
  forgetSharedFormer,
  getReceiverServer,
  giveUpSharedRepo,
  removeSharedMember,
  setUpSharedRepo,
  takeBackSharedRepo,
  type SharedHolding,
  type SharedFormer,
  type SharedJoinAsk,
  type SharedMember,
  type SharedServer,
} from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import { isolateLtr } from "../../lib/ltrFragments";
import { formatTs, relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { Badge } from "../../components/Badge";
import { Button } from "../../components/Button";
import { ConfirmButton } from "../../components/ConfirmButton";
import { FolderBrowser } from "../../components/FolderBrowser";
import { IconConfirm, IconInfo, IconPrune, IconUnlink } from "../../components/glyphs";
import { IconDashboard, IconFleet, IconTabStorage } from "../../components/navGlyphs";
import { InfoBubble } from "../../components/InfoBubble";
import { NumberField } from "../../components/NumberField";
import { Rows, SettingRow } from "../../components/storage/rows";
import { GlyphMark, InstanceCard } from "./InstanceCard";
import { InstanceWindow, WindowSection, WindowTabs } from "./InstanceWindow";
import { CheckRow, checkBadge } from "./ReceiverServerWindow";
import { SharedSpace } from "./SharedSpace";
import { SharedUpkeepSection, useSharedUpkeep } from "./SharedUpkeepSection";
import type { SharedRepoState } from "./useSharedRepo";

type T = ReturnType<typeof useT>["t"];

/** While a server's backups are being forgotten, the window asks again this often. */
const FORGETTING_POLL_MS = 5000;

const INPUT = "rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus";

function memberNote(m: SharedMember, t: T): string {
  const keys = m.keys?.length ?? 0;
  return [
    m.host,
    keys > 0 && t("shared.keys", keys),
    m.lastSnapshotAt ? t("shared.lastBackup").replace("{time}", () => relativeTime(t, m.lastSnapshotAt!)) : t("shared.noBackup"),
  ]
    .filter(Boolean)
    .join(" · ");
}

function formerNote(f: SharedFormer, t: T): string {
  return [
    f.host,
    f.snapshots > 0 && t("shared.former.backups", f.snapshots),
    t("shared.former.left").replace("{time}", () => relativeTime(t, f.leftAt)),
  ]
    .filter(Boolean)
    .join(" · ");
}

/** What stands against the repository, for the line of its card. */
function problemOf({ error, server, holdings }: SharedRepoState, t: T): string | undefined {
  if (error !== null) return error || t("shared.loadError");
  if (!server) return undefined;
  const takenBy = holdings.find((h) => h.takenBy)?.takenBy;
  if (takenBy) return t("shared.takenOver").replaceAll("{name}", () => takenBy);
  return server.check === "protected" ? undefined : server.checkDetail || undefined;
}

export function SharedRepoCard({ shared, name, index }: { shared: SharedRepoState; name: string; index: number }) {
  const { t } = useT();
  const [formOpen, setFormOpen] = useState(false);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const { server } = shared;
  const asks = server?.joins.filter((ask) => ask.state === "asked").length ?? 0;
  const newest = Math.max(0, ...(server?.members ?? []).map((m) => m.lastSnapshotAt ?? 0));

  return (
    <>
      <InstanceCard
        cardKey="shared:own"
        data-new="shared-repo"
        name={name}
        kind="shared"
        index={index}
        mark={
          <GlyphMark>
            <IconTabStorage />
          </GlyphMark>
        }
        badges={
          server && (
            <>
              {asks > 0 && (
                <Badge tone="warn" size="large">
                  {t("instances.requests", asks)}
                </Badge>
              )}
              {server.present ? (
                checkBadge(server, t, "large")
              ) : (
                <Badge tone="fail" size="large">
                  {t("receiver.server.gone")}
                  <InfoBubble tip={t("shared.goneTip")} onAccent />
                </Badge>
              )}
            </>
          )
        }
        facts={[server ? (server.url ? isolateLtr(server.url) : server.needsHost && t("shared.needsHost")) || undefined : shared.loaded ? t("shared.none") : undefined]}
        problem={problemOf(shared, t)}
        figures={
          server
            ? [
                { value: String(server.members.length), label: t("shared.members") },
                { value: newest > 0 ? relativeTime(t, newest) : t("receiver.never"), label: t("containers.lastBackup") },
              ]
            : undefined
        }
        actions={
          server ? (
            <span data-new-way="shared-repo-details" className="flex">
              <Button label={t("fleet.details")} labelKey="fleet.details" glyph={<IconInfo />} tone="neutral" onClick={() => setDetailsOpen(true)} />
            </span>
          ) : (
            shared.loaded && (
              <Button label={t("shared.setUp")} labelKey="shared.setUp" tone="accent" onClick={() => setFormOpen(true)} className="glim-btn-wrap" />
            )
          )
        }
      />
      {detailsOpen && server && <SharedRepoWindow shared={shared} server={server} onClose={() => setDetailsOpen(false)} />}
      {formOpen && (
        <SharedRepoDialog
          t={t}
          defaultPort={shared.defaultPort}
          onClose={() => setFormOpen(false)}
          onDone={(s) => {
            shared.setServer(s);
            setFormOpen(false);
          }}
        />
      )}
    </>
  );
}

type Tab = "overview" | "members" | "upkeep";

/** What the (i) of the window's heading says about the open tab. */
const HINTS: Record<Tab, TranslationKey[]> = {
  overview: ["shared.hint"],
  members: ["shared.membersTip", "shared.prunes", "shared.readable"],
  upkeep: ["sharedUpkeep.tip"],
};

function SharedRepoWindow({ shared, server, onClose }: { shared: SharedRepoState; server: SharedServer; onClose: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const [checking, setChecking] = useState(false);
  const [busy, setBusy] = useState("");
  const navigate = useNavigate();
  const ownLogin = useOwnLogin();
  const [tab, setTab] = useState<Tab>("overview");
  const upkeep = useSharedUpkeep(t, server.id);
  const { error, reload } = shared;

  const forgetting = server.former.some((f) => f.forgetting);
  useEffect(() => {
    if (!forgetting) return;
    const id = setInterval(() => void reload(), FORGETTING_POLL_MS);
    return () => clearInterval(id);
  }, [forgetting, reload]);

  async function runCheck() {
    setChecking(true);
    try {
      const r = await checkSharedRepo();
      if (r.ok && r.server) shared.setServer(r.server);
      else push(r.error ?? t("shared.loadError"), "fail");
    } catch (e) {
      push(e instanceof Error ? e.message : t("shared.loadError"), "fail");
    } finally {
      setChecking(false);
    }
  }

  // An answer that did not reach the member says so, since the member keeps
  // waiting until it asks again.
  async function change(id: string, call: () => ReturnType<typeof removeSharedMember>, done: string, name: string) {
    setBusy(id);
    try {
      const r = await call();
      if (!r.ok || !r.server) {
        push(r.error ?? t("settings.error"), "fail");
        return;
      }
      shared.setServer(r.server);
      push(done, "success");
      if (r.told === false) push(t("shared.notTold").replace("{name}", () => name), "warn");
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    } finally {
      setBusy("");
    }
  }

  const own = server.members.find((m) => m.self);
  const others = server.members.filter((m) => !m.self);
  const named = (key: TranslationKey, name: string) => t(key).replaceAll("{name}", () => name);

  const decide = (ask: SharedJoinAsk, decision: "allow" | "refuse") =>
    change(
      `${ask.memberId}:${decision}`,
      () => decideSharedJoin(ask.memberId, decision),
      named(decision === "allow" ? "shared.allowed" : "shared.refused", ask.name),
      ask.name,
    );

  async function takeBack(h: SharedHolding) {
    setBusy(`${h.repo}:back`);
    try {
      const r = await takeBackSharedRepo(h.repo);
      if (!r.ok) {
        push(r.error ?? t("settings.error"), "fail");
        return;
      }
      push(t("shared.takenBack"), "success");
      await shared.reload();
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    } finally {
      setBusy("");
    }
  }

  async function copyIn() {
    setBusy("own");
    try {
      const r = await copyIntoOwnSharedRepo();
      if (!r.ok || !r.server) {
        push(r.error ?? t("settings.error"), "fail");
        return;
      }
      shared.setServer(r.server);
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    } finally {
      setBusy("");
    }
  }

  async function forget(id: string, f: SharedFormer) {
    setBusy(`${f.host}:forget`);
    try {
      const r = await forgetSharedFormer(id, f.host, f.name);
      if (ownLogin.handled(r)) return;
      if (!r.ok) {
        push(r.error ?? t("settings.error"), "fail");
        return;
      }
      push(named("shared.former.started", f.name), "success");
      await reload();
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    } finally {
      setBusy("");
    }
  }

  async function giveUp() {
    setBusy("giveUp");
    try {
      const r = await giveUpSharedRepo();
      if (ownLogin.handled(r)) return;
      if (!r.ok) {
        push(r.error ?? t("settings.error"), "fail");
        return;
      }
      push(t("shared.givenUp"), "success");
      if (r.untold?.length) push(t("shared.giveUpUntold").replace("{names}", () => r.untold!.join(", ")), "warn");
      onClose();
      await reload();
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    } finally {
      setBusy("");
    }
  }

  async function remove(m: SharedMember) {
    await change(`${m.memberId}:remove`, () => removeSharedMember(m.memberId), named("shared.removed", m.name), m.name);
  }

  return (
    <>
      <InstanceWindow
        title={t("shared.title")}
        hint={HINTS[tab].map((key) => t(key)).join(" ")}
        onClose={onClose}
        footer={
          <>
            <span data-new="shared-give-up" className="flex">
              <ConfirmButton
                label={t("shared.giveUp")}
                labelKey="shared.giveUp"
                glyph={<IconUnlink />}
                tone="neutral"
                hint={t("shared.giveUpNote")}
                question={t("shared.giveUpAsk")}
                warning={t("shared.giveUpWarn")}
                onConfirm={() => void giveUp()}
                disabled={busy !== ""}
                busy={busy === "giveUp"}
              />
            </span>
            <Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={onClose} />
          </>
        }
      >
        {error !== null && <p className="text-sm text-statusFail wrap-break-word">{error || t("shared.loadError")}</p>}

        {shared.holdings.map((h) => (
          <div key={h.repo} className="flex flex-col gap-2">
            {h.takenBy && (
              <div className="flex flex-wrap items-center gap-3 rounded-card bg-statusWarnBg p-3 text-sm text-statusWarn">
                <span className="min-w-0 flex-[1_1_14rem] wrap-anywhere">{named("shared.takenOver", h.takenBy)}</span>
                <ConfirmButton
                  label={t("shared.takeBack")}
                  labelKey="shared.takeBack"
                  tone="neutral"
                  question={t("shared.takeBackAsk")}
                  warning={named("shared.takeBackWarn", h.takenBy)}
                  onConfirm={() => void takeBack(h)}
                  disabled={busy !== ""}
                  busy={busy === `${h.repo}:back`}
                  className="ms-auto"
                />
              </div>
            )}
            {(h.proofKeys ?? 0) > 0 && (
              <p className="text-xs text-stone-textSub wrap-anywhere">{t("shared.proofKeys", h.proofKeys ?? 0)}</p>
            )}
            {h.stillToTell && h.stillToTell.length > 0 && (
              <p className="text-xs text-stone-textSub wrap-anywhere">
                {t("shared.stillToTell").replace("{names}", () => (h.stillToTell ?? []).join(", "))}
              </p>
            )}
          </div>
        ))}

        <div data-new-way="shared-repo-tabs" className="flex flex-col gap-6">
          <WindowTabs
            items={[
              { id: "overview", label: t("nav.overview"), icon: <IconDashboard /> },
              { id: "members", label: t("shared.members"), icon: <IconFleet /> },
              { id: "upkeep", label: t("integrity.prune"), icon: <IconPrune /> },
            ]}
            label={t("shared.title")}
            active={tab}
            onChange={(id) => setTab(id as Tab)}
          >
            {tab === "overview" && (
              <>
                {server.joins.length > 0 && (
                  <Rows as="ul" plain>
                    {server.joins.map((ask) => (
                      <SettingRow
                        key={ask.memberId}
                        as="li"
                        attention={ask.state === "asked"}
                        label={ask.name}
                        name={
                          <span className="flex min-w-0 flex-wrap items-center gap-2">
                            {ask.name}
                            {ask.state === "asked" && <Badge tone="warn">{t("instances.request")}</Badge>}
                          </span>
                        }
                        note={
                          <>
                            <span>
                              {named(ask.state === "asked" ? "shared.joinAsk" : "shared.joinAllowed", ask.name)}
                              {" · "}
                              {relativeTime(t, ask.askedAt)}
                            </span>
                            {ask.expiresAt && <span>{named("shared.joinExpires", ask.name).replace("{time}", () => formatTs(ask.expiresAt!))}</span>}
                          </>
                        }
                      >
                        {ask.state === "asked" ? (
                          <>
                            <Button
                              label={t("zfs.receive.decline")}
                              labelKey="zfs.receive.decline"
                              tone="neutral"
                              onClick={() => void decide(ask, "refuse")}
                              disabled={busy !== ""}
                              busy={busy === `${ask.memberId}:refuse`}
                            />
                            <Button
                              label={t("zfs.receive.allow")}
                              labelKey="zfs.receive.allow"
                              glyph={<IconConfirm />}
                              tone="accent"
                              onClick={() => void decide(ask, "allow")}
                              disabled={busy !== ""}
                              busy={busy === `${ask.memberId}:allow`}
                            />
                          </>
                        ) : (
                          <Button
                            label={t("shared.tellAgain")}
                            labelKey="shared.tellAgain"
                            tone="neutral"
                            onClick={() => void decide(ask, "allow")}
                            disabled={busy !== ""}
                            busy={busy === `${ask.memberId}:allow`}
                          />
                        )}
                      </SettingRow>
                    ))}
                  </Rows>
                )}
                {upkeep.repo && <SharedSpace t={t} space={upkeep.repo.space} />}
                <Rows>
                  <CheckRow t={t} server={server} goneTip={t("shared.goneTip")} checking={checking} onCheck={() => void runCheck()} />
                  <SettingRow label={t("receiver.server.address")}>
                    <bdi dir="ltr" className="font-mono text-xs text-stone-text break-all text-start">
                      {server.url || t(server.needsHost ? "shared.needsHost" : "receiver.server.noAddress")}
                    </bdi>
                  </SettingRow>
                  <SettingRow label={t("storage.folder")}>
                    <bdi dir="ltr" className="font-mono text-xs text-stone-text break-all text-start">{server.hostPath}</bdi>
                  </SettingRow>
                </Rows>
              </>
            )}
            {tab === "members" && (
              <>
                {server.members.length === 0 && (
                  <EmptyState nested art="empty-connections" title={t("shared.noMembers")} />
                )}
                <Rows as="ul">
                  {own ? (
                    <SettingRow
                      as="li"
                      newId="shared-repo-own"
                      label={own.name}
                      name={
                        <span className="flex min-w-0 flex-wrap items-center gap-2">
                          {own.name}
                          <Badge tone="neutral">{t("shared.own.self")}</Badge>
                        </span>
                      }
                      hint={t("shared.own.on")}
                      note={<bdi dir="ltr">{memberNote(own, t)}</bdi>}
                    >
                      <Button
                        label={t("shared.member.openStorage")}
                        labelKey="shared.member.openStorage"
                        glyph={<IconTabStorage />}
                        tone="neutral"
                        onClick={() => navigate("/storage")}
                      />
                    </SettingRow>
                  ) : (
                    <SettingRow as="li" newId="shared-repo-own" label={t("shared.own.self")} note={t("shared.own.offer")}>
                      <Button
                        label={t("shared.own.start")}
                        labelKey="shared.own.start"
                        hint={t("shared.own.tip")}
                        tone="neutral"
                        onClick={() => void copyIn()}
                        disabled={busy !== ""}
                        busy={busy === "own"}
                      />
                    </SettingRow>
                  )}
                  {others.map((m) => (
                    <SettingRow key={m.memberId} as="li" label={m.name} note={<bdi dir="ltr">{memberNote(m, t)}</bdi>}>
                      <ConfirmButton
                        label={t("shared.remove")}
                        labelKey="shared.remove"
                        tone="neutral"
                        verb="remove"
                        warning={named("shared.removeWarn", m.name)}
                        onConfirm={() => void remove(m)}
                        disabled={busy !== ""}
                        busy={busy === `${m.memberId}:remove`}
                      />
                    </SettingRow>
                  ))}
                </Rows>

                {server.former.length > 0 && (
                  <WindowSection title={t("shared.former")} hint={t("shared.formerTip")} hueIndex={0}>
                    <Rows as="ul">
                      {server.former.map((f) => (
                        <SettingRow
                          key={f.host}
                          as="li"
                          label={f.name}
                          note={
                            <>
                              <bdi dir="ltr">{formerNote(f, t)}</bdi>
                              {f.forgetError && (
                                <span className="text-statusFail">{t("shared.former.failed").replace("{error}", () => f.forgetError ?? "")}</span>
                              )}
                            </>
                          }
                        >
                          <ConfirmButton
                            label={t("shared.former.forget")}
                            labelKey="shared.former.forget"
                            tone="neutral"
                            question={t("shared.former.ask")}
                            warning={named("shared.former.warn", f.name)}
                            onConfirm={() => void forget(server.id, f)}
                            disabled={busy !== "" || f.forgetting}
                            busy={f.forgetting || busy === `${f.host}:forget`}
                          />
                        </SettingRow>
                      ))}
                    </Rows>
                  </WindowSection>
                )}
              </>
            )}
            {tab === "upkeep" && <SharedUpkeepSection t={t} {...upkeep} />}
          </WindowTabs>
        </div>
      </InstanceWindow>
      {ownLogin.dialog}
    </>
  );
}

function SharedRepoDialog({
  t,
  defaultPort,
  onClose,
  onDone,
}: {
  t: T;
  defaultPort: number;
  onClose: () => void;
  onDone: (server: SharedServer) => void;
}) {
  const { push } = useToast();
  const [folder, setFolder] = useState("");
  const [port, setPort] = useState(defaultPort);
  const [hostMountRoot, setHostMountRoot] = useState("/host/user");
  const [saving, setSaving] = useState(false);

  // The folder picker starts where the receiving server's did.
  useEffect(() => {
    let alive = true;
    getReceiverServer()
      .then((r) => alive && r.ok && r.hostMountRoot && setHostMountRoot(r.hostMountRoot))
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);

  const canSave = folder.trim() !== "" && Number.isFinite(port) && !saving;

  async function submit() {
    setSaving(true);
    try {
      const r = await setUpSharedRepo({ folder: folder.trim(), port });
      if (!r.ok || !r.server) {
        push(r.code === "own-data-folder" ? t("runReason.ownDataFolder") : (r.error ?? t("shared.setUpFailed")), "fail");
        return;
      }
      onDone(r.server);
    } catch (e) {
      push(e instanceof Error ? e.message : t("shared.setUpFailed"), "fail");
    } finally {
      setSaving(false);
    }
  }

  return (
    <InstanceWindow
      title={t("shared.setUp")}
      onClose={onClose}
      footer={
        <>
          <Button label={t("common.cancel")} labelKey="common.cancel" tone="neutral" onClick={onClose} disabled={saving} />
          <Button
            label={t("receiver.server.start")}
            labelKey="receiver.server.start"
            tone="accent"
            onClick={() => void submit()}
            disabled={!canSave}
            busy={saving}
          />
        </>
      }
    >
      <p className="text-xs text-stone-textSub">{t("shared.formIntro")}</p>
      <FolderBrowser
        label={t("shared.folder")}
        hint={t("shared.folderTip")}
        value={folder}
        hostMountRoot={hostMountRoot}
        onChange={setFolder}
        placeholder="user/restic-shared"
        inDialog
      />
      <Rows>
        <SettingRow label={t("receiver.server.port")} hint={t("shared.portTip")} htmlFor="bv-shared-repo-port">
          <NumberField
            id="bv-shared-repo-port"
            wrapperClassName="w-28"
            min={1}
            max={65535}
            value={port}
            onChange={(e) => setPort(parseInt(e.target.value, 10))}
            className={`${INPUT} w-full`}
          />
        </SettingRow>
      </Rows>
    </InstanceWindow>
  );
}
