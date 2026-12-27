# Import from other tools

All of this is on the **Restore** page under **Other sources**.

## Appdata.Backup plugin {#appdata-backup}

1. Back up each container once in BombVault, so it knows the settings.
2. Click **Import from the Appdata.Backup plugin** and pick the plugin's backup folder.

Each archive becomes a restore point with its old date. The archives themselves are not changed, and a second import skips what is already there. Keep rules never delete imported restore points, so remove them yourself when you no longer need them.

## Jobs from Duplicati, Duplicacy or Borg {#jobs}

BombVault takes over the settings of these jobs as folder sets, and then makes a first backup of its own. It does not read the old backups. Those stay with the old tool.

1. Click **Jobs from Duplicati, Duplicacy or Borg**.
2. Pick the files or the folder:

    | Tool | What to pick |
    |---|---|
    | **Duplicati** | Each job exported as `.json` without a password on the file. An export that includes passwords brings the sign-in along. |
    | **Duplicacy** | The Duplicacy Web folder with `duplicacy.json`, or a folder with `.duplicacy`. |
    | **borgmatic** | The configuration folder, such as `/etc/borgmatic.d`. |
    | **Vorta** | Each profile exported as `.json` without its password. |

3. Check the preview. Pick a folder by hand where BombVault did not find it, and enter a sign-in where one is missing.

    ![The preview of a Duplicati job, with its folder, its schedule and where it backs up to.](assets/screenshots/restore/import-jobs-dark.png#only-dark)
    ![The preview of a Duplicati job, with its folder, its schedule and where it backs up to.](assets/screenshots/restore/import-jobs-light.png#only-light)

4. Confirm.

Folders, most excludes, the size limit and the schedule come along. Sets from borgmatic follow the plan for folders. Notes under each job say what did not come along.

The backups go into a new folder `bombvault` inside the old destination: a local folder, S3, B2, SFTP or rclone. For Borg it lies beside the repository, and a Borg server has to offer SFTP.

## An old BombVault {#old-bombvault}

See [From an old backup folder](restore-other-server.md#old-backup-folder).
