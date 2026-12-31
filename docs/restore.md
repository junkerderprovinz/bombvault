# Restore

A restore puts the backup next to the original by default, so nothing you have now is changed.

![The Restore page with the sections as tiles, the search, and the Stacks card.](assets/screenshots/restore/page-dark.png#only-dark)
![The Restore page with the sections as tiles, the search, and the Stacks card.](assets/screenshots/restore/page-light.png#only-light)

## Step by step {#window}

1. Open **Restore** and pick a section.
2. Type a name into **What do you want to bring back?** and click the entry.
3. **Backup:** the best one is already picked. That is the newest. If BombVault reported something suspicious, an [anomaly](anomalies.md), it is the last one before that. **Compare** shows what changed between two backups.
4. **Source:** if the backup lies in several places, choose one. **Local** is fastest.
5. **What:** take **All**, or **Individual files** and tick what you need.
6. **Where to:** see below.
7. Read **What happens**, then click **Restore**.

![The restore window at the What step, with single files ticked.](assets/screenshots/restore/window-what-dark.png#only-dark)
![The restore window at the What step, with single files ticked.](assets/screenshots/restore/window-what-light.png#only-light)

| Where to | What it does |
|---|---|
| **Next to the original** | The default. You get a second container `<name>-restored` with ports of its own, or a folder that ends in `-restored`. |
| **Replace original** | Overwrites what is there. **Back up the current state first** is on, so you can go back. If that backup fails, the restore does not start. |
| **To a folder** | Writes just the files. |
| **Download as ZIP** | For the flash, the USB stick Unraid starts from. BombVault never writes a whole backup to the stick that is running. |
| **Into a new dataset**, **Restore into the dataset** | For ZFS, see [Restore a dataset](zfs-restore.md). |

While **Restore** is locked, its (i) says why, for example because the target is too full or a port is taken. The window also lists which files are new, replaced or unchanged. Files at the target that are not in the backup stay.

You can close the window. The restore goes on under **Running now**, and you can cancel it there.

## Example: get one file back {#example-single-file}

Someone edited Nextcloud's `config.php`, and Nextcloud no longer starts. The backup from 03:00 has the good file.

1. Open **Restore**, pick **Containers** and type `nextcloud`.
2. Click `nextcloud`. The backup from 03:00 is picked.
3. Leave **Source** at **Local**.
4. Under **What**, choose **Individual files**, open the folders down to `config` and tick `config.php`.
5. Under **Where to**, choose **To a folder** and pick `user/restore`.
6. Click **Restore**.

The file is in `/mnt/user/restore/config.php`. Use it to replace the old `config.php` in Nextcloud's appdata folder, on Unraid usually `/mnt/user/appdata/nextcloud`. Your server's file manager can do that. Then restart Nextcloud.

To write it straight back, choose **Replace original** in step 5. BombVault stops Nextcloud, writes only the ticked file and starts Nextcloud again.

![The restore window at What happens, with Replace original picked.](assets/screenshots/restore/window-replace-dark.png#only-dark)
![The restore window at What happens, with Replace original picked.](assets/screenshots/restore/window-replace-light.png#only-light)

If a restore fails partway, the container stays stopped, because a file may be half written. The run says so.

## Several entries at once {#several}

1. Pick the entries with Ctrl+click, Shift+click or **Select**.
2. Click **Restore**.
3. **Which backup:** **Recommended**, or **One moment for all** with a date and time. Each entry then uses its newest backup up to that moment.
4. **Where to:** **Next to the original** or **Replace original**.

They run one after another. **Stop after this one** ends the run early, and **Retry failed** repeats only what failed. ZFS datasets are restored one at a time. The self-backup, which holds BombVault's own settings, comes back through the [Emergency wizard](emergency.md).

![Restoring several entries: one row per entry with its progress.](assets/screenshots/restore/several-dark.png#only-dark)
![Restoring several entries: one row per entry with its progress.](assets/screenshots/restore/several-light.png#only-light)

## A whole stack {#stacks}

The **Stacks** card lists Compose projects with at least two backed-up containers. Click one to open a window. There you pick the source and see what the check found. Only **Restore stack** starts, and it replaces all containers of the project and its project folder with the latest backup. To keep the current state, back up the containers first. With **Start in dependency order after restore**, databases start before the apps that need them.

If the project folder cannot be restored, the containers come back but stay stopped. A database that has only a dump and no files stays stopped too, with everything that depends on it. Start it, [import the dump](database-dumps.md#import), then start the rest.

## Afterwards {#after}

- A second container next to the original is not backed up by itself. If you keep it, open it under **Backups** and switch on **On schedule** in its **Settings** tab.
- What ran during the backup starts again. What was stopped stays stopped.
- If a container or VM should stay off after **Replace original**, switch on **Leave stopped afterwards** under **Where to** in the window.

## Where files land {#folders}

**Settings > Restore > Restore folders** sets the **Default restore folder**, with an exception per section if you like. Until you choose one, files usually land beside your backups, in a folder named `restore`. BombVault refuses a folder that is not on mounted storage, because on Unraid it would be gone after a reboot.

## More ways to restore {#page}

| You want | Go to |
|---|---|
| a file whose place you forgot | [Find a file](find-a-file.md) |
| to know what exactly comes back | [What comes back](restore-kinds.md) |
| a new server from your backups | [Emergency wizard](emergency.md) |
| backups of another server | [Restore from another server](restore-other-server.md) |
| backups of another program | [Import from other tools](import.md) |
