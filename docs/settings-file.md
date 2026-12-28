# Save and move your settings

BombVault can write all its settings to one file, to move to a new server or to undo a mistake.

## Automatic {#automatic}

If something changed, BombVault saves its settings at 03:00 and keeps the last seven files. Set this under **Settings > System > Automatic backups**.

The files are in `/config/settings-copies`, which on Unraid is `/mnt/user/appdata/bombvault/settings-copies`. To undo a mistake, copy one of them to your computer and pick it with **Import settings**.

![The Automatic backups card: daily at 03:00, seven files kept, with Export settings and Import settings below.](assets/screenshots/settings/export-import-dark.png#only-dark)
![The Automatic backups card: daily at 03:00, seven files kept, with Export settings and Import settings below.](assets/screenshots/settings/export-import-light.png#only-light)

## Move to a new server {#portable-settings-export-and-import}

1. On the old server, set a login password under **Settings > Security** if it has none. It locks the file.
2. Open **Settings > System**, switch on **Credentials** and click **Export settings**.
3. On the new server, click **Import settings** before the first backup. Enter the password, check **This file contains** and confirm.

!!! warning "Without a password or credentials, the key is missing"
    Only a locked file with credentials also holds the key of your backups. Without it, your repositories say **wrong password**. Nothing is lost. Take the key over with the [Emergency wizard](emergency.md).

- An older BombVault cannot read a locked file.
- An import changes no backups. If a [ZFS replica](zfs-replica.md) is being sent, wait until it is done.
- Links to storage locations that no longer exist are left out, and the preview names them.
