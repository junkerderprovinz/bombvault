// Restoring a folder set on a node from one of its backups. A computer gets
// its files next to the originals unless someone picks otherwise, since the
// person at it may still be working in them. A server starts on the original.
import { useEffect, useState } from "react";

import { browse, restoreFileSet, type NodeView, type Snapshot } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { inNode } from "../../lib/nodeScope";
import { secretsSentence } from "../../lib/secretsRefusal";
import { useToast } from "../../lib/toast";
import { isComputer } from "../../lib/useNodes";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { IconRestore } from "../navGlyphs";
import { WhereChoices, whereOptions, type FilesWhere } from "./WhereChoices";

export function NodeRestoreWindow({
  node,
  setId,
  name,
  snapshot,
  when,
  onClose,
}: {
  node: NodeView;
  setId: string;
  name: string;
  snapshot: Snapshot;
  /** The backup's time as the page shows it. */
  when: string;
  onClose: () => void;
}) {
  const { t } = useT();
  const { push } = useToast();
  const ownLogin = useOwnLogin();
  const [where, setWhere] = useState<FilesWhere>(isComputer(node) ? "beside" : "replace");
  const [folder, setFolder] = useState("");
  const [root, setRoot] = useState("");
  const [backupFirst, setBackupFirst] = useState(true);
  const [busy, setBusy] = useState(false);

  // The folder picker starts at the node's own root, which only it knows.
  useEffect(() => {
    let alive = true;
    inNode(node.id, () => browse(""))
      .then((res) => alive && setRoot(res.root ?? ""))
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [node.id]);

  async function start() {
    const { targetPath, confirm: replaces, opts } = whereOptions(where, folder, backupFirst);
    setBusy(true);
    try {
      const res = await inNode(node.id, () => restoreFileSet(setId, snapshot.id, replaces, targetPath, undefined, opts));
      if (res.ok) {
        push(t("nodes.restoreStarted").replace("{name}", () => name), "success");
        onClose();
        return;
      }
      if (ownLogin.handled(res)) return;
      push(secretsSentence(t, res.code) ?? res.error ?? t("settings.error"), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    } finally {
      setBusy(false);
    }
  }

  return (
    <InstanceWindow
      title={t("nodes.restoreFrom").replace("{time}", () => when)}
      facts={t("nodes.onNode").replace("{name}", () => node.name)}
      onClose={onClose}
      footer={
        <>
          <Button label={t("common.cancel")} labelKey="common.cancel" tone="neutral" onClick={onClose} disabled={busy} />
          {where === "replace" ? (
            <ConfirmButton
              label={t("snapshots.restore")}
              labelKey="snapshots.restore"
              tone="accent"
              glyph={<IconRestore />}
              question={t("nodes.replaceAsk").replace("{name}", () => name)}
              busy={busy}
              disabled={busy}
              onConfirm={() => void start()}
            />
          ) : (
            <Button
              label={t("snapshots.restore")}
              labelKey="snapshots.restore"
              glyph={<IconRestore />}
              tone="accent"
              busy={busy}
              disabled={busy || (where === "folder" && folder.trim() === "")}
              onClick={() => void start()}
            />
          )}
        </>
      }
    >
      <WhereChoices
        where={where}
        onPick={setWhere}
        folder={folder}
        onFolder={setFolder}
        hostMountRoot={root}
        node={node.id}
        backupFirst={backupFirst}
        onBackupFirst={setBackupFirst}
      />
      {ownLogin.dialog}
    </InstanceWindow>
  );
}
