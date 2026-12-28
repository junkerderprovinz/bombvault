# Import from other tools

All of this is on the **Restore** page under **Other sources**.

## Appdata.Backup plugin {#appdata-backup}

1. Back up each container once in BombVault. This way BombVault knows the container's settings.
2. Click **Import from the Appdata.Backup plugin** and pick the plugin's backup folder.

Each archive becomes a restore point with its old date. The archives themselves are not changed, and a second import skips what is already there. Keep rules never delete imported restore points, so remove them yourself when you no longer need them.

## Jobs from Duplicati, Duplicacy or Borg {#jobs}

BombVault takes over the settings of these jobs as folder sets, and then makes a first backup of its own. It does not read the old backups. Those stay with the old tool.

1. Click **Jobs from Duplicati, Duplicacy or Borg**.
2. Pick the files or the folder:

    | Tool | What to pick |
    |---|---|
    | **Duplicati** | Each job, exported as `.json`. Do not encrypt the file when you export it. If you let Duplicati write the stored passwords into it, you do not have to enter the sign-in again. |
    | **Duplicacy** | The Duplicacy Web folder with `duplicacy.json`, or a folder with `.duplicacy`. |
    | **borgmatic** | The configuration folder, such as `/etc/borgmatic.d`. |
    | **Vorta** | Each profile exported as `.json` without its password. |

3. Check the preview. Pick a folder by hand where BombVault did not find it, and enter a sign-in where one is missing.

    ![The preview of a Duplicati job, with its folder, its schedule and where it backs up to.](assets/screenshots/restore/import-jobs-dark.png#only-dark)
    ![The preview of a Duplicati job, with its folder, its schedule and where it backs up to.](assets/screenshots/restore/import-jobs-light.png#only-light)

4. Confirm.

Folders, most excludes, the size limit and the schedule come along. Sets from borgmatic follow the plan for folders. Notes under each job say what did not come along.

The new backups go into a folder `bombvault` that BombVault creates at the old destination. This works if that is a local folder, S3, B2, SFTP or rclone. For Borg, the new folder lies beside the old repository, and a Borg server has to offer SFTP.

## An old BombVault {#old-bombvault}

See [From an old backup folder](restore-other-server.md#old-backup-folder).
