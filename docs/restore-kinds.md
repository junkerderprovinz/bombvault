# What comes back

## Containers {#containers}

The container is created again with its saved settings and the image it ran at the time. A missing image is pulled, with the sign-in from **Settings > Restore > Container registries**. On Unraid it shows in the Docker tab as a normal app.

- **Stop first:** anything that uses its static IP or its ports right now. A missing `br0` or other macvlan or ipvlan network has to be set up again by you. A missing bridge network is created for you.
- **No GPU in this server?** Pick **Restore without GPU and runtime**.
- **A folder you unticked after the backup** stays as it is if it holds files. Get the saved state with **Individual files** or **To a folder**. If the folder is empty or missing, it comes back by itself.
- **A container that takes volumes from another** (`--volumes-from`) needs that other container first.
- **A folder other containers use too** gets a warning. The restore still runs.

If a restore fails after the old container was removed, BombVault puts that container back, stopped.

## VMs {#vms}

The VM is defined again with its disks and NVRAM, also when you had deleted it. More under [VM backups](vm-backup-ssh-setup.md).

## Folder sets {#folder-sets}

Files come back with owner, permissions and times. Under `/mnt/user` the owner often cannot be set. The run then tells you. It does no harm, the files are still complete. BombVault compares the files afterwards, and a missing one makes the restore fail.

## Flash drive {#flash}

Click **Flash** under **Restore** and choose **Download as ZIP** at **Where to**. You get `flash-<id>.zip` and write it to a stick with the Unraid USB Creator. The file holds your key, so the download needs a login password.

The same window also lists the **Plugins** in the backup, under **What**. You can put a single one back into the running flash drive. Unraid installs it at the next boot, or right away under **Plugins > Install Plugin**.

## ZFS datasets {#zfs}

They come back with their properties. See [Restore a dataset](zfs-restore.md).

## Database dumps {#dumps}

A dump is the content of a database as a file. It is never loaded by itself. Download it, save it or [import it](database-dumps.md#import).

## Self-backup {#self-backup}

BombVault's own settings come back only through the [Emergency wizard](emergency.md).
