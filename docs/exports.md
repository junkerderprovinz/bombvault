# Exports

An export is a plain copy that needs neither BombVault nor restic.

| What you want | Where |
|---|---|
| The container or VM as it is right now | **More > Export container** or **Export VM** on the entry's page |
| A stored backup as tar, zip or a restic repository | The menu of a backup, **Export** |
| Every flash backup as a ZIP | **Flash zip export** on the flash drive's **Settings** tab |

![The Export window of a stored backup, with the format and the folder on the server.](assets/screenshots/backups/export-dark.png#only-dark)
![The Export window of a stored backup, with the format and the folder on the server.](assets/screenshots/backups/export-light.png#only-light)

A VM export lies on the server in the folder `export` beside the container backups, on Unraid usually `/mnt/user/bombvault/export`. To bring the VM back:

1. Shut the VM down if it still exists. Its disks are overwritten.
2. If the files end in `.age`, [open them first](#exports).
3. Run this in the server's terminal, in that folder. `/mnt` stands for your Host Data:

    ```bash
    tar -xzf <name>.tar.gz -C /mnt
    virsh define <name>.xml
    ```

Virtual disks stored as a ZFS volume (zvol) are left out of the export. The normal backup includes them.

## Open a locked export {#exports}

With a login password set, tar and ZIP files end in `.age` and are locked with that password. A key file named `open-with-password-….key` lies beside them. Keep it together with the exported file.

1. Install [age](https://age-encryption.org) 1.3 or newer.
2. Open a terminal in the folder with the two files. Run this with your file names and type your password:

    ```bash
    age -d -i open-with-password-1a2b3c4d.key -o plex.tar.gz plex.tar.gz.age
    ```

After a password change, older exports still open with their own key file and the old password. Without a login password, exports are plain files.

Exporting a flash backup or a self-backup needs a login password, because both hold keys.
