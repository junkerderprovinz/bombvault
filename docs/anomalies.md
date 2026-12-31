# Anomalies

BombVault compares every backup with the earlier ones of the same entry. If suddenly most data is new or gone, it warns you. That can be ransomware, a broken app, or something you did yourself.

![The Anomalies page with one critical finding open.](assets/screenshots/anomalies/page-dark.png#only-dark)
![The Anomalies page with one critical finding open.](assets/screenshots/anomalies/page-light.png#only-light)

## What to do with a finding {#closing}

1. Open the finding on the **Anomalies** page.
2. Click **Compare with the backup before**. It lists the folders where files went away, appeared or changed.
3. Decide:

| It was | Do this |
|---|---|
| damage or an attack | Restore from the last good backup first. The finding links to it. Then **Acknowledge**. |
| you, for example after a clean-up | **Mark as expected**. The new size becomes normal after 10 backups. |
| nothing important | **Acknowledge**. While the cause stays, BombVault does not warn you again. If it goes away and returns, you get a new warning. |

Warnings close by themselves once their cause is gone. Critical findings about lost data or a filling disk stay until you act. A finding about a damaged SQLite file closes by itself as soon as a backup holds a sound file again.

## Old backups are kept meanwhile {#retention-hold}

While a finding about lost data, rewritten data or a damaged SQLite file is open, BombVault deletes no old backups of that entry.

!!! warning "Restore first, then close"
    Once you close the finding in a browser, the next clean-up deletes old backups by the keep rules again. If you close it on the phone, they stay. Then click **Stop keeping old backups** in a browser, under **Closed in the last 30 days**.

## What is checked {#checks}

- How much new data a backup stored
- How big the source is and how many files it has
- How long the backup took
- Backups and restore checks that fail
- Whether the [SQLite files](#sqlite) in a backup are damaged
- How soon a storage location is full. S3, B2 and rest-servers do not report free space.

An entry learns from its first 10 backups. An almost empty source, rewritten data and failures are reported from the start. **Learning progress** shows how far each entry is.

A ZFS entry can hold several datasets, which are separate areas of a ZFS storage. BombVault checks each one by itself. See [ZFS problems](zfs-problems.md#anomalies).

## Damaged SQLite files {#sqlite}

Sonarr, Radarr, Home Assistant and many other apps keep everything in one SQLite file. If it breaks, the app can run on for days while every new backup holds the broken file. BombVault looks for that in the backups of containers and folder sets.

After a backup, it copies the database files out of the backup into the restore folder and lets SQLite check them there. It never opens the app's own file. The finding names the file and, if BombVault knows it, the last backup in which the file was fine.

What to do: stop the app, restore the last good backup, then start the app again. Do that even if the app still seems to work. If the finding names no last good backup, BombVault has never seen the file intact or no longer has that backup. Then restore an older backup, start the app and back it up again. If the finding stays open, that backup held the damaged file too, so go further back.

BombVault checks a file again only if it has changed since the last check. How often depends on the size of the file and on where its backup is:

| Size of the file | Backup on a local storage location | Backup on a remote storage location |
|---|---|---|
| Up to 100 MB | After every backup | Once a week |
| 100 MB to 200 MB | After every backup | Never |
| 200 MB to 4 GB | Once a week | Never |
| Larger than 4 GB | Never | Never |

Where the table says once a week, BombVault does not wait that long with a damaged file. It checks that file again after the next backup in which it changed, so you soon see whether it is fine again.

If an app writes to its file while the backup reads it, BombVault skips the file and tries again after the next backup.

BombVault looks for files that end in `.db`, `.db3`, `.sqlite` or `.sqlite3`, and watches the 200 largest of each entry. It checks a new file from the second backup on. If an app writes all the time, let BombVault [stop it for the backup](stop-containers.md), and its file can be checked too.

## Settings {#settings}

**Settings > Verify > Anomalies**:

| Setting | Default | What it does |
|---|---|---|
| **Detect anomalies** | On | Off also hides the page. |
| **Sensitivity** | Balanced | Strict reports smaller changes, Permissive only large ones. |
| **Send a notification for** | Critical findings only | The lowest level that sends a message. |
| **Keep old backups while a serious anomaly is open** | On | Serious means lost data, rewritten data or a damaged SQLite file. |

An entry can have a sensitivity of its own on its **Verify** tab.
