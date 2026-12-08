// Where the files of a folder set go back to, on a node or on the computer the
// tray runs on: next to the original, into a folder picked in the node's own
// tree, or over the original after a backup of what is there now.
import { useT } from "../../lib/i18n";
import { ToggleRow } from "../../pages/settings/shared";
import { FolderBrowser } from "../FolderBrowser";
import { WhereOption } from "./WhereOption";

export type FilesWhere = "beside" | "folder" | "replace";

const WHERES: FilesWhere[] = ["beside", "folder", "replace"];

export function WhereChoices({
  where,
  onPick,
  folder,
  onFolder,
  hostMountRoot,
  node,
  backupFirst,
  onBackupFirst,
}: {
  where: FilesWhere;
  onPick: (where: FilesWhere) => void;
  folder: string;
  onFolder: (folder: string) => void;
  /** The root the node's folder picker starts at, as its browse answers it. */
  hostMountRoot: string;
  /** The node whose folders are picked, absent where the page runs on it. */
  node?: string;
  backupFirst: boolean;
  onBackupFirst: (on: boolean) => void;
}) {
  const { t } = useT();
  const text: Record<FilesWhere, [string, string]> = {
    beside: [t("restoreWindow.beside"), t("restoreWindow.untouched")],
    folder: [t("restore.mode.toFolder"), t("restoreWindow.folderSub")],
    replace: [t("restoreWindow.replace"), t(backupFirst ? "restoreWindow.replaceSubBackup" : "restoreWindow.replaceSub")],
  };
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-2">
        <h3 className="text-sm font-semibold text-stone-textSub">{t("restoreWindow.where")}</h3>
        <div role="radiogroup" aria-label={t("restoreWindow.where")} className="flex flex-col gap-2">
          {WHERES.map((w) => (
            <WhereOption
              key={w}
              where={w}
              on={w === where}
              title={text[w][0]}
              sub={text[w][1]}
              kept={backupFirst}
              disabled={false}
              onPick={() => onPick(w)}
            />
          ))}
        </div>
      </div>
      {where === "folder" && <FolderBrowser label={t("restore.targetPath")} value={folder} hostMountRoot={hostMountRoot} onChange={onFolder} node={node} />}
      {where === "replace" && (
        <ToggleRow label={t("restoreWindow.backupFirst")} hint={t("restoreWindow.backupFirstHint")} checked={backupFirst} onChange={onBackupFirst} />
      )}
    </div>
  );
}

/** The restore options a choice sends with the folder set's restore call. */
export function whereOptions(where: FilesWhere, folder: string, backupFirst: boolean) {
  return {
    targetPath: where === "folder" ? folder : "",
    confirm: where === "replace",
    opts: where === "beside" ? { target: "beside" as const } : where === "replace" ? { backupFirst } : undefined,
  };
}
