import { useT } from "../../lib/i18n";
import { AddTile } from "../glim-local/AddTile";
import type { AddGroup } from "./AddLocationWindow";

/**
 * AddTiles are the ways to add a storage location, one tile for each group of
 * the add window, which opens on the tile's group. The tile for the group's own
 * receivers waits until an instance offers one.
 */
export function AddTiles({ fromGroup, onAdd }: { fromGroup: boolean; onAdd: (group: AddGroup) => void }) {
  const { t } = useT();
  return (
    <div data-new="card-foot" data-new-way="add-location" className="grid grid-cols-[repeat(auto-fit,minmax(9rem,1fr))] gap-3">
      <AddTile art="local" title={t("storage.localFolder")} sub={t("storage.add.localTip")} onClick={() => onAdd("local")} />
      <AddTile art="cloud" title={t("dest.group.cloud")} sub={t("targetRows.cloudSub")} onClick={() => onAdd("cloud")} />
      <AddTile art="s3" title={t("storage.add.groupS3")} sub={t("targetRows.s3Sub")} onClick={() => onAdd("storage")} />
      <AddTile art="server" title={t("storage.add.groupServer")} sub={t("targetRows.serverSub")} onClick={() => onAdd("protocol")} />
      {fromGroup && <AddTile art="group" title={t("dest.group.fromGroup")} sub={t("targetRows.groupSub")} onClick={() => onAdd("fromGroup")} />}
      <AddTile art="rclone" title={t("storage.add.ownRclone")} sub={t("targetRows.rcloneSub")} onClick={() => onAdd("rclone.conf")} />
    </div>
  );
}
