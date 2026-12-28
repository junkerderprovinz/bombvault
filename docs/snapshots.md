# Snapshots

BombVault can take plain ZFS, btrfs and VM snapshots by plan. They get you back to the state of a few hours ago quickly.

!!! warning "A snapshot is not a backup"
    It lies on the same disk as the data and is lost with it.

1. Open **Settings > Snapshots** and click **Add a schedule**.
2. Pick a dataset (an area on a ZFS pool), a subvolume (an area on a btrfs disk) or a VM.
3. Set how often, and how many snapshots stay.

    ![The Snapshot schedules card with a plan for a ZFS dataset and one for a VM.](assets/screenshots/settings/snapshots-dark.png#only-dark)
    ![The Snapshot schedules card with a plan for a ZFS dataset and one for a VM.](assets/screenshots/settings/snapshots-light.png#only-light)

The **Snapshots** page lists all snapshots on the server, also those of other tools. You can take, rename, hold and delete them there. A schedule removes only snapshots it took itself, and none that you hold or renamed.

You go back in the server's terminal, because BombVault itself cannot do that:

- **ZFS:** single files are in the hidden folder `.zfs/snapshot/<name>` of the dataset. [`zfs rollback`](zfs-restore.md#safety-snapshot) takes the whole dataset back.
- **btrfs:** copy the files from the folder `.bombvault-snapshots` on the same disk.
- **VM:** `virsh snapshot-revert <vm> <name>` takes it back. Everything that changed since then is lost.

**Also show in the sidebar** pins the page.
