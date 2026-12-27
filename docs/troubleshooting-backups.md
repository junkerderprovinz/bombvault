# Problems with backups

## Data outside Host Data was not backed up {#data-outside-host-data}

The container keeps data where BombVault cannot see it, for example in an ixVolume on TrueNAS. The **Backup folders** card marks these folders in red.

- **You need the data:** map the folder to a path below Host Data. For a Docker volume, give BombVault's container `SYS_CHROOT`.
- **You do not:** add its path to **Exclude patterns**. The warning stops.

## A backup says Deferred {#deferred-backups}

The app is busy, and BombVault tries again by itself. **Back up now** does not wait. If it never gets through:

| Problem | What to do |
|---|---|
| Plex, Jellyfin or Emby does not answer | The log says why. Switch on **Back up when the server does not answer**. |
| Jellyfin or Emby refuses | Check the API key. |
| A paused film blocks it | Set **Ignore paused sessions after**. |
| The traffic check never lets it through | Raise **Busy from** above what the app sends when idle. |

See [When the app is busy](app-busy.md).

## Repository is already locked {#a-backup-failed-with-repository-is-already-locked}

BombVault removes a lock left by a restart by itself after ten minutes, and tries again. If the message stays, open **Settings > Verify > Check backups**, then **More > Unlock** for the section. A lock another program still uses stays.

## On no mounted pool or share {#no-mounted-pool}

The folder lies in memory and would be gone after a reboot. Mount the pool and run the backup again.

## A backup ran out of memory {#a-large-backup-was-killed-for-running-out-of-memory}

Set **Memory limit per backup** under **Settings > System > Performance**, well below what the container may use.

## A live VM snapshot did not run {#a-live-vm-snapshot-did-not-run}

The disk has to be on `/mnt/cache` or `/mnt/diskX`, not on `/mnt/user`. See [Pick a method](vm-methods.md#per-vm-method).

## A VM backup names a missing file {#vm-chain}

A file of a snapshot is gone or lies outside `/mnt`. Check in the VM Manager that the snapshot is still there.

## A database dump failed {#a-database-dump-failed}

The backup itself is fine. The reason is on the dump's own run:

| Reason | What to do |
|---|---|
| Login refused | Check the password variable on the database container, such as `POSTGRES_PASSWORD`. |
| Missing privileges | Set a real root password instead of a random one. |
| System tables need an upgrade | Set `MARIADB_AUTO_UPGRADE=1` and restart the container. |
| No dump tool | Use the official image, or switch the dump off. |
| Time limit | Raise `DB_DUMP_MAX_HOURS`. If it made no progress, the app holds a lock. |
| Container paused or restarting | Look at its log. |

If a dump is marked as damaged, delete it from the list.

## An import failed {#an-import-failed}

Your old data is safe in `<data folder>.bombvault-before-import-<timestamp>`. To go back:

1. Stop the container.
2. Rename the current data folder.
3. Rename the kept folder to the original name.
4. Start the container.

If the data folder is a ZFS dataset, move the contents instead of renaming.

## A restore did not start {#a-restore-aborted-before-it-started}

Nothing was changed. The message names the reason:

- **Port or IP is taken:** free it and try again.
- **The network is missing:** set up `br0` or another macvlan network in the Docker settings. For a deleted TrueNAS app, reinstall the app under the same name first.

## Old backups are not deleted {#retention-stopped-deleting-old-backups-of-one-entry}

An open anomaly keeps them. Look at it on the [Anomalies](anomalies.md) page. If data is missing, restore first. Then acknowledge it.

## An entry stays at Learning N/10 {#an-entry-stays-at-learning-n10}

It needs 10 successful backups. The count starts again after **Mark as expected** or when you change its folders. An entry without a plan does not learn.

If the **Anomalies** card says a repository could not be read, BombVault tries again once a day.

## An export failed {#a-plain-export-failed-instead-of-writing-a-file}

Your exports are still sealed for age keys of your own, and none of them is valid. Remove them under **Settings > System**. A login password locks exports without keys.
