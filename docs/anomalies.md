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

Warnings close by themselves once their cause is gone. Critical findings about lost data or a filling disk stay until you act.

## Old backups are kept meanwhile {#retention-hold}

While a finding about lost or rewritten data is open, BombVault deletes no old backups of that entry.

!!! warning "Restore first, then close"
    Once you close the finding in a browser, the next clean-up deletes old backups by the keep rules again. If you close it on the phone, they stay. Then click **Stop keeping old backups** in a browser, under **Closed in the last 30 days**.

## What is checked {#checks}

- How much new data a backup stored
- How big the source is and how many files it has
- How long the backup took
- Backups and restore checks that fail
- How soon a storage location is full. S3, B2 and rest-servers do not report free space.

An entry learns from its first 10 backups. An almost empty source, rewritten data and failures are reported from the start. **Learning progress** shows how far each entry is.

A ZFS entry can hold several datasets, which are separate areas of a ZFS storage. BombVault checks each one by itself. See [ZFS problems](zfs-problems.md#anomalies).

## Settings {#settings}

**Settings > Verify > Anomalies**:

| Setting | Default | What it does |
|---|---|---|
| **Detect anomalies** | On | Off also hides the page. |
| **Sensitivity** | Balanced | Strict reports smaller changes, Permissive only large ones. |
| **Send a notification for** | Critical findings only | The lowest level that sends a message. |
| **Keep old backups when a source shrinks sharply or is rewritten** | On | See above. |

An entry can have a sensitivity of its own on its **Verify** tab.
