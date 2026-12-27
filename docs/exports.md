# Exports

An export is a plain copy that needs neither BombVault nor restic.

| What you want | Where |
|---|---|
| The container or VM as it is right now | **More > Export container** or **Export VM** on the entry's page |
| A stored backup as tar, zip or a restic repository | The menu of a backup, **Export** |
| Every flash backup as a ZIP | **Flash zip export** on the flash drive's **Settings** tab |

![The Export window of a stored backup, with the format and the folder on the server.](assets/screenshots/backups/export-dark.png#only-dark)
![The Export window of a stored backup, with the format and the folder on the server.](assets/screenshots/backups/export-light.png#only-light)

A VM export can be started again with `virsh define`. VM disks on zvols are left out.

## Open a locked export {#exports}

With a login password set, tar and ZIP files end in `.age` and are locked with that password. A key file named `open-with-password-….key` lies beside them. Keep it with the export.

1. Install [age](https://age-encryption.org) 1.3 or newer.
2. Run this and type your password:

    ```bash
    age -d -i open-with-password-1a2b3c4d.key -o plex.tar.gz plex.tar.gz.age
    ```

After a password change, older exports still open with their own key file and the old password. Without a login password, exports are plain files.

Exporting a flash backup or a self-backup needs a login password, because both hold keys.
