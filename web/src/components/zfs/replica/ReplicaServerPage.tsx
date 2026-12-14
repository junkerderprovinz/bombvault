import { useEffect, useState } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";

import {
  deleteZFSReplicaServer,
  forgetZFSReplicaHostKey,
  listZFSDatasets,
  patchZFSReplicaServer,
  testZFSReplicaServer,
} from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { useConfirm } from "../../../lib/useConfirm";
import { useTestVerdict } from "../../../lib/useTestVerdict";
import { useToast } from "../../../lib/toast";
import { zfsCodeSentence } from "../../../lib/zfsCodes";
import { SubCard } from "../../../pages/settings/shared";
import { Badge } from "../../Badge";
import { Button } from "../../Button";
import { Rows, SettingRow } from "../../storage/rows";
import { TestButton, VerdictLine } from "../../TestButton";
import { Toggle } from "../../Toggle";
import { IconKeyRevoke } from "../../glyphs";
import { IconZFS } from "../../navGlyphs";
import { AddReplicaServerDialog } from "./AddReplicaServerDialog";
import { ReplicaStatePill } from "./ReplicaStatePill";
import { examplePath, isRunning, rootMember, serverFree, targetName, testFailure } from "./replicaModel";
import { useGroup, useReplica, useReplicaServers } from "./replicaStore";
import { EmptyArt } from "../../emptyArt";

function EntryRow({ itemId, dataset }: { itemId: string; dataset: string }) {
  const { replica, progressActive } = useReplica(itemId);
  const { servers } = useReplicaServers();
  const group = useGroup();
  // The server names the folder, which keeps the name of the first run and
  // has the characters ZFS refuses replaced.
  const path = replica ? rootMember(replica, dataset)?.targetPath : undefined;
  return (
    <SettingRow
      as="li"
      label={dataset}
      name={
        <bdi dir="ltr" className="min-w-0 text-start wrap-anywhere">
          {dataset}
        </bdi>
      }
      glyph={
        <span className="text-stone-textSub" aria-hidden="true">
          <IconZFS />
        </span>
      }
      note={
        path && (
          <bdi dir="ltr" className="font-mono text-caption text-start wrap-anywhere">
            {path}
          </bdi>
        )
      }
    >
      {replica && (
        <ReplicaStatePill
          replica={replica}
          running={isRunning(replica.state, progressActive)}
          peerName={targetName(replica, servers, group?.members ?? [])}
        />
      )}
    </SettingRow>
  );
}

/** ReplicaServerPage is one ZFS server: its connection and root, whether
 *  BombVault sends to it, and the items that replicate there. It never shows
 *  restic settings, because no backup lands on it. */
export function ReplicaServerPage({ serverId, onBack }: { serverId: string; onBack: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const { confirm, confirmDialog } = useConfirm();
  const { servers, reload } = useReplicaServers();
  const group = useGroup();
  const [datasets, setDatasets] = useState<ReadonlyMap<string, string>>(new Map());
  const [editing, setEditing] = useState(false);
  const [enabledBusy, setEnabledBusy] = useState(false);
  const [mountBusy, setMountBusy] = useState(false);
  const [forgetting, setForgetting] = useState(false);
  const server = servers.find((s) => s.id === serverId);
  const check = useTestVerdict([server?.host, server?.user, server?.port], t("common.networkError"));

  useEffect(() => {
    listZFSDatasets()
      .then((res) => setDatasets(new Map((res.datasets ?? []).map((d) => [d.id, d.dataset]))))
      .catch(() => undefined);
  }, []);

  if (!server) return null;
  const users = server.usedBy.map((id) => ({ id, dataset: datasets.get(id) ?? id }));
  const ownName = group?.name || "<server>";

  async function setEnabled(next: boolean) {
    setEnabledBusy(true);
    try {
      const res = await patchZFSReplicaServer(serverId, { enabled: next });
      if (res.ok) reload();
      else push(res.code ? zfsCodeSentence(t, res.code) : (res.error ?? t("settings.error")), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    } finally {
      setEnabledBusy(false);
    }
  }

  async function setMountReadOnly(next: boolean) {
    setMountBusy(true);
    try {
      const res = await patchZFSReplicaServer(serverId, { mountReadOnly: next });
      if (res.ok) reload();
      else push(res.code ? zfsCodeSentence(t, res.code) : (res.error ?? t("settings.error")), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    } finally {
      setMountBusy(false);
    }
  }

  function test() {
    void check.run(async () => {
      const r = await testZFSReplicaServer(serverId);
      return r.ok ? { ok: true } : { ok: false, reason: testFailure(t, r) };
    });
  }

  const forgetHostKey = async () => {
    const question = `${t("zfs.replica.server.forgetHostKeyQuestion").replace("{name}", () => server.name)} ${t(
      "zfs.replica.server.forgetHostKeyText",
    )}`;
    if (!(await confirm(question, { confirmKey: "zfs.replica.server.forgetHostKeyConfirm" }))) return;
    setForgetting(true);
    try {
      const res = await forgetZFSReplicaHostKey(serverId);
      if (res.ok) push(t("zfs.replica.server.hostKeyForgotten"), "success");
      else push(res.code ? zfsCodeSentence(t, res.code) : (res.error ?? t("settings.error")), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    } finally {
      setForgetting(false);
    }
  };

  const remove = async () => {
    const question = `${t("zfs.replica.server.removeQuestion").replace("{name}", () => server.name)} ${t(
      "zfs.replica.server.removeText",
    )}`;
    if (!(await confirm(question, { confirmKey: "zfs.replica.server.removeConfirm" }))) return;
    try {
      const res = await deleteZFSReplicaServer(serverId, server.usedBy.length > 0);
      if (!res.ok) {
        push(res.code ? zfsCodeSentence(t, res.code) : (res.error ?? t("common.removeFailed")), "fail");
        return;
      }
      push(t("zfs.replica.server.removed"), "success");
      reload();
      onBack();
    } catch (err) {
      push(err instanceof Error ? err.message : t("common.removeFailed"), "fail");
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-start gap-3 flex-wrap">
        <span className="mt-0.5 text-stone-textSub" aria-hidden="true">
          <IconZFS />
        </span>
        <div className="flex-1 min-w-0 flex flex-col">
          <span className="font-semibold text-stone-text">{server.name}</span>
          <span className="text-xs text-stone-textMuted">
            {t("zfs.replica.servers.title")}
            {" · "}
            {users.length > 0
              ? t("zfs.replica.server.usedBy").replace("{names}", () => users.map((u) => u.dataset).join(", "))
              : t("zfs.replica.servers.unused")}
          </span>
        </div>
        {server.enabled ? (
          <span className="glim-num text-xs text-stone-textSub">{serverFree(t, server)}</span>
        ) : (
          <Badge tone="neutral">{t("zfs.replica.servers.off")}</Badge>
        )}
      </div>

      <SubCard title={t("zfs.replica.server.connection")}>
        <Rows>
          <SettingRow label={t("zfs.replica.server.address")}>
            <span dir="ltr" className="font-mono text-xs text-stone-text">{`${server.user}@${server.host}:${server.port}`}</span>
          </SettingRow>
          <SettingRow
            label={t("zfs.replica.server.root")}
            hint={t("zfs.replica.server.rootHint")}
            note={
              <bdi dir="ltr">
                {t("zfs.replica.server.example").replace("{path}", () => examplePath(server.root, server.folder || ownName))}
              </bdi>
            }
          >
            <span dir="ltr" className="font-mono text-xs text-stone-text">{server.root}</span>
          </SettingRow>
          <SettingRow label={t("zfs.replica.server.enabled")} hint={t("zfs.replica.server.enabledHint")}>
            <Toggle
              hideLabel
              label={t("zfs.replica.server.enabled")}
              checked={server.enabled}
              onChange={(next) => void setEnabled(next)}
              disabled={enabledBusy}
            />
          </SettingRow>
          <SettingRow label={t("zfs.replica.server.mount")} hint={t("zfs.replica.server.mountHint")} newId="zfs-server-mount">
            <Toggle
              hideLabel
              label={t("zfs.replica.server.mount")}
              checked={server.mountReadOnly}
              onChange={(next) => void setMountReadOnly(next)}
              disabled={mountBusy}
            />
          </SettingRow>
        </Rows>
      </SubCard>
      <div className="flex flex-col gap-3">
        <VerdictLine verdict={check.verdict} />
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button
            label={t("zfs.replica.server.forgetHostKey")}
            labelKey="zfs.replica.server.forgetHostKey"
            glyph={<IconKeyRevoke />}
            tone="neutral"
            hint={t("zfs.replica.server.forgetHostKeyHint")}
            onClick={() => void forgetHostKey()}
            disabled={forgetting}
            busy={forgetting}
          />
          <TestButton
            label={t("zfs.replica.server.test")}
            labelKey="zfs.replica.server.test"
            test={check}
            onClick={test}
          />
        </div>
      </div>

      <SubCard title={t("zfs.replica.server.entries")}>
        {users.length === 0 ? (
          <EmptyState nested glyph={<EmptyArt name="replica" />} title={t("zfs.replica.server.entriesEmpty")} />
        ) : (
          <Rows as="ul" label={t("zfs.replica.server.entries")}>
            {users.map((u) => (
              <EntryRow key={u.id} itemId={u.id} dataset={u.dataset} />
            ))}
          </Rows>
        )}
      </SubCard>

      <div className="flex flex-wrap items-center justify-end gap-2">
        <Button label={t("common.back")} labelKey="common.back" tone="neutral" onClick={onBack} />
        <Button
          label={t("zfs.replica.server.remove")}
          labelKey="zfs.replica.server.remove"
          tone="neutral"
          onClick={() => void remove()}
        />
        <Button
          label={t("zfs.replica.server.edit")}
          labelKey="zfs.replica.server.edit"
          tone="neutral"
          onClick={() => setEditing(true)}
        />
      </div>

      {editing && (
        <AddReplicaServerDialog
          server={server}
          onClose={() => setEditing(false)}
          onSaved={() => {
            setEditing(false);
            reload();
          }}
        />
      )}
      {confirmDialog}
    </div>
  );
}
