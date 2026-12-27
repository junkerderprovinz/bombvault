# Save and move your settings

BombVault can write all its settings to one file, to move to a new server or to undo a mistake.

## Automatic {#automatic}

Every day at 03:00, BombVault saves its settings and keeps the last seven files. Change this under **Settings > System > Automatic backups**.

![The Automatic backups card: daily at 03:00, seven files kept, with Export settings and Import settings below.](assets/screenshots/settings/export-import-dark.png#only-dark)
![The Automatic backups card: daily at 03:00, seven files kept, with Export settings and Import settings below.](assets/screenshots/settings/export-import-light.png#only-light)

## Move to a new server {#portable-settings-export-and-import}

1. On the old server, open **Settings > System** and click **Export settings**. Switch on **Credentials** to take the sign-ins along.
2. On the new server, set the old `APP_KEY` in the template before the first start.
3. Click **Import settings**, check **This file contains** and confirm.

!!! warning "The key is not in the file"
    With another `APP_KEY`, your repositories say **wrong password**. Nothing is lost. Set the old key, or take it over with the [Emergency wizard](emergency.md).

- With a login password, the file is locked with it. Without one, it never holds credentials.
- An older BombVault cannot read a locked file.
- An import changes no backups. While a ZFS replica runs, it is refused.
- Links to storage locations that no longer exist are left out, and the preview names them.
