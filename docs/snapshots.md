# Snapshots

BombVault can take plain ZFS, btrfs and VM snapshots by plan. They let you go back a few hours quickly.

!!! warning "A snapshot is not a backup"
    It lies on the same disk as the data and is lost with it.

1. Open **Settings > Snapshots** and add a schedule.
2. Pick a dataset, a subvolume or a VM.
3. Set how often, and how many snapshots stay.

    ![The Snapshot schedules card with a plan for a ZFS dataset and one for a VM.](assets/screenshots/settings/snapshots-dark.png#only-dark)
    ![The Snapshot schedules card with a plan for a ZFS dataset and one for a VM.](assets/screenshots/settings/snapshots-light.png#only-light)

The **Snapshots** page lists all snapshots on the server, also those of other tools. You can take, rename, hold and delete them there. A schedule removes only snapshots it took itself, and none that you hold or renamed.

**Also show in the sidebar** pins the page.
