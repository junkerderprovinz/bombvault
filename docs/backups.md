# The Backups list

**Backups** lists everything BombVault can back up. The tiles on top pick a kind.

![The Backups list: every row shows its last backup and its last runs as a strip.](assets/screenshots/backups/list-dark.png#only-dark)
![The Backups list: every row shows its last backup and its last runs as a strip.](assets/screenshots/backups/list-light.png#only-light)

## Back up now {#back-up-now}

- **Everything:** click **Back up everything now** at the bottom right.
- **One entry:** click it, then **Back up now**.
- **A few:** select them, then **Back up selected**. See [Select several entries](#select).

A run goes on when you close the browser. You can cancel it safely, because no half backup is left behind.

## Read a row {#list}

Each row shows the last ten runs as small squares and a status, such as **Protected**, **Not protected** or **Deferred**. Point at the row for details. **Changed since backup** beside a container's name means it was recreated with other settings since its last backup.

**Filters**, **Sort** and **Search** narrow the list down. Entries that are gone from the server but still have backups are under **Not installed (backups only)**. You can restore them or delete their backups.

**More** at the bottom right has:

- **Discover backups:** finds entries from the backups in your storage locations, for example after a fresh install.
- **ZFS connection to this server:** checks whether BombVault reaches the server. You need it for [ZFS datasets](zfs-datasets.md) only.
- **Replicate all now:** sends the latest state of every ZFS entry to its [second ZFS server](zfs-replica.md). It shows while the ZFS tile is picked.

## Select several entries {#select}

Select rows as in a file manager: Ctrl+click, Shift+click, Ctrl+A, or a long press on a phone. The bar above the list then offers **Back up selected**, **Pause schedule** and **Resume schedule**.

![Two containers picked, with the bar above the list.](assets/screenshots/backups/bulk-dark.png#only-dark)
![Two containers picked, with the bar above the list.](assets/screenshots/backups/bulk-light.png#only-light)

To restore several entries together, use the [Restore page](restore.md#several).

## Add a folder or a ZFS dataset {#add}

Containers, VMs and the flash drive show up by themselves. Folders and datasets you pick yourself:

1. Click **Add**.
2. Choose **One folder** or **A ZFS dataset**.
3. For a folder, pick a share or any folder below Host Data, which is `/mnt` on Unraid. Give the entry a name, such as `Documents`. The name cannot change after the first backup.

For datasets, see [ZFS datasets](zfs-datasets.md#items-and-children).

## Leave an entry out {#dont-back-up}

| Choice | What happens |
|---|---|
| **Pause schedule** | No scheduled backups. The entry counts as not protected. **Back up now** still works. |
| **Don't back up** | The entry no longer counts as missing. It is on the entry's page under **More**, as long as no schedule backs the entry up. **No longer exclude** in the same place brings it back. |

## What is saved {#what-is-saved}

| Section | Details |
|---|---|
| **Containers** | The app's data (appdata) and the settings the container was created with. You choose the folders on the entry's page. Docker volumes are saved too. Other folders outside Host Data are not saved, and the run names them. |
| **VMs** | Disks, definition and NVRAM. See [VM backups](vm-backup-ssh-setup.md). |
| **Flash** | The whole `/boot`. Unraid only. |
| **Self-backup** | BombVault's `/config`: settings, sign-ins, SSH keys and certificates. |
| **Folders** | The folder with everything in it, minus your exclude patterns. |
| **ZFS datasets** | Every dataset of the tree, from one snapshot. |

If you built a container's image yourself and it is in no registry, BombVault backs up the image too. It saves the image again only when it has changed. On a new server, the restore loads the image from the backup. Images from a registry are not saved, because Docker can download them again.

BombVault never backs up or stops its own container.

On a phone the list looks like this:

![The Backups list on a phone.](assets/screenshots/backups/list-phone-dark.png#only-dark)
![The Backups list on a phone.](assets/screenshots/backups/list-phone-light.png#only-light)
