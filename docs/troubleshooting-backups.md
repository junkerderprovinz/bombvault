# Problems with backups

## Data outside Host Data was not backed up {#data-outside-host-data}

The container keeps data where BombVault cannot see it, for example in an ixVolume on TrueNAS. The **Backup folders** card marks these folders in red.

- **You need the data:** [Host Data](configuration.md#mounts) is the folder of your server that BombVault sees, usually `/mnt`. In the container's settings, change the host path to a folder below it and move the data there. A Docker volume can stay. For that, BombVault needs the Docker permission `SYS_CHROOT`, which on TrueNAS has to be listed [under `cap_add`](install-truenas.md).
- **You do not:** add the path to the left of the arrow in that card to **Exclude patterns**. The warning stops.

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

## A check found damage {#check-found-damage}

Part of the stored backups is damaged, often by a failing disk or an interrupted transfer. Your own files are not affected, and most damage can be repaired. Take your time.

**Look at the disk first.** Check its cable and its SMART values, which show the health of a drive. On Unraid, click the disk on the **Main** page to see them. A repair on a failing disk only adds damage. In that case copy the storage location, the folder with your backups, to a good disk first and keep its path the same, so BombVault still finds it. On Unraid, a path such as `/mnt/user/backups` stays the same whichever disk of the array holds the folder. If the disk is fine, make a spare copy of the folder anyway if you have room, because a repair deletes what can no longer be read.

**Then click Repair** at the section under **Settings > Verify > Check backups**. BombVault reads everything, saves what is still readable and backs everything up again. That brings back whatever is still on your server. It can take hours, and you can close the window meanwhile. Before BombVault deletes anything, it shows you what goes and waits for your answer. The red mark disappears once the last check is clean.

If one of the new backups failed, the window names it. Look up the reason in the log, fix it and click **Back up again** before you remove anything.

### Repair by hand {#repair-by-hand}

The **Repair** button is missing where BombVault may not repair: at a storage location that allows no deleting, at one that other servers write to as well, and for a received repository. There you do it yourself.

Open restic, the program behind the backups. Pick a time when no scheduled backup is due, and type this in your server's terminal:

```sh
docker exec -it BombVault bash
cd /tmp
export RESTIC_CACHE_DIR=/config/cache/restic
export RESTIC_PASSWORD='<password>'
export RESTIC_REPOSITORY='<repo>'
```

The [recovery kit](recovery-kit.md) has what goes in place of `<password>` and `<repo>`. Keep the quotes. If the backups are on S3 or a REST server, the kit also lists sign-in lines. Enter each of them with `export` in front. If your backups are not encrypted, type `alias restic='restic --insecure-no-password'` instead of the password line.

Leave the terminal open. If it closes, enter the lines above again and go on where you stopped. Please keep to this order. Step 6 shortens old backups that step 5 could still have saved.

| Step | What it does | Deletes something? |
|---|---|---|
| 1. `restic repair index` | Rebuilds the list of what is stored where. | No |
| 2. `restic check --read-data` | Reads everything, which can take hours. If it ends with `no errors were found`, you are done. Otherwise it says which of steps 3 and 4 you need. If it names no command, skip both. | No |
| 3. `restic --no-cache repair snapshots --forget <ID>` | Only if step 2 printed `restic repair snapshots --forget` with a long ID after it. Type the command as it is here, with `--no-cache` and that ID. If there are several, put a space between them. A printed line without an ID is step 6 and has to wait. | **Yes,** each backup you name. It was already unreadable. |
| 4. `restic repair packs <IDs>` | Only if step 2 printed this line. Copy it as it is. It saves what is still readable in the damaged files. | **Yes,** the damaged files. A copy of each stays in the container's `/tmp`, with a name that starts with `pack-`. You can delete them once step 7 is clean. |
| 5. **Back up everything now** in BombVault, under **Backups** | Stores the missing pieces again from your files. Wait until it is done. That also makes old backups whole. The warning `storing the file again` is the repair at work. | No |
| 6. `restic repair snapshots --forget` | Cleans up what step 5 could not bring back, such as files you no longer have. Add `--dry-run` at the end to see first what it would change. | **Yes.** It cuts the lost parts out of old backups. A backup with nothing left goes completely. |
| 7. `restic check --read-data` | Has to end with `no errors were found`. | No |

The red mark in BombVault goes when its own next check finds nothing.

**The damage is in an off-site copy or a received repository?** Skip step 5. Between steps 6 and 7, click **Replicate now** under **Settings > Storage locations > Off-site copies**. For a received repository, do that on the server that sends it. This brings the backups back whole, as long as the original still has them. A received repository opens with the password from the sending server's kit.

**A REST server answers `403 Forbidden`?** It does not allow deleting. Use restic on the machine that holds the folder, and install it there if it is missing. Enter the `export` lines there with the folder's path on that machine as `<repo>`, leave out the sign-in lines and go on with the step that was refused.

**BombVault does not run in Docker?** Install [restic](https://restic.net), open a terminal in an empty folder and sign in [as the recovery kit describes](recovery-kit.md#restic).

**Step 7 still finds errors, or restic cannot open the folder?** Keep the folder, set up a new storage location and back up there. Your new backups are safe from then on, and older ones may still be whole in another copy.

## On no mounted pool or share {#no-mounted-pool}

The folder lies in memory and would be gone after a reboot. Mount the pool and run the backup again.

## A backup ran out of memory {#a-large-backup-was-killed-for-running-out-of-memory}

Set **Memory limit per backup** under **Settings > System > Performance**. It has to be well below what BombVault's container may use. `docker stats` in the server's terminal shows that in the `LIMIT` column.

## A live VM snapshot did not run {#a-live-vm-snapshot-did-not-run}

The disk's path has to start with `/mnt/cache` or `/mnt/diskX`, not with `/mnt/user`. Stop the VM, edit it in Unraid and enter the path where the file really is. **Graceful (shutdown)** works with `/mnt/user` too. See [Pick a method](vm-methods.md#per-vm-method).

## A VM backup names a missing file {#vm-chain}

A file of a snapshot is gone or lies outside `/mnt`. Check in the VM Manager that the snapshot is still there.

## A database dump failed {#a-database-dump-failed}

The backup itself is fine. The reason is on the dump's own run:

| Reason | What to do |
|---|---|
| Login refused | Check the password variable on the database container, such as `POSTGRES_PASSWORD`. For Redis and Valkey, set `REDIS_PASSWORD`. |
| Missing privileges | Set a real root password instead of a random one. |
| System tables need an upgrade | Set `MARIADB_AUTO_UPGRADE=1` and restart the container. |
| No dump tool | Use the official image, or switch the dump off. |
| Time limit | Raise `DB_DUMP_MAX_HOURS` on BombVault's container. |
| Stopped making progress | Usually the database's app blocks it. The next backup tries again. |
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

Your exports are set to use your own keys for the encryption program age, and age does not accept them. Under **Settings > System**, click **Remove** next to **Your own age keys**. After that, your login password protects the exports. Without a password they are not encrypted.
