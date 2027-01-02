# Off-site copies

After each backup, BombVault copies the new snapshots to your other storage locations. A copy that fails never harms the local backup.

## Set up a copy {#set-up}

1. [Add a storage location](storage-locations.md) outside your house.
2. In the last step, **For which sections**, tick what should go there.
3. Wait for the next backup, or click **Replicate now** in the **Off-site copies** card under **Settings > Storage locations**.

A section can copy to several locations at once.

## When copies run {#when}

- **One location:** open its page and set **When to copy** in the **Copy** card: **After every backup** or a plan.
- **One section:** click **Exception** under **Settings > Schedule > Off-site copies per section**, pick the section and set its plan.

## Limit the speed {#bandwidth}

- **Everywhere:** **Off-site bandwidth** under **Settings > Storage locations**.
- **One location:** **Upload limit** and **Download limit** in its **Copy** card.

An empty field means no limit. 1024 KB/s are 1 MB/s.

### Slow down while someone streams {#streaming}

In the **Streaming** card, switch on **Slow off-site copies while streaming** and set **Upload limit while streaming**. Plex, Jellyfin and Emby are found by their image name, and **Media servers** lets you choose others. The normal speed returns a few minutes after the stream ends.

If your media server runs on the `host` network, BombVault cannot tell that someone is streaming, because Docker counts no traffic there. A copy over SFTP or to a local folder cannot be slowed down halfway. There the limit applies from the next part of the copy.

## Storage class, compression, connections {#connection}

These are in the **Connection** card of a location.

| Setting | What it does |
|---|---|
| **Storage class** | S3 only. Picks a cheaper class. Glacier Flexible Retrieval and Deep Archive are not offered, because restic cannot restore from them. |
| **Compression** | **Off**, **Automatic** or **Maximum**. |
| **Simultaneous connections** | 1 to 32, empty means 5. Try more on a distant line, fewer if the provider slows you down. |

## Copy to a smaller disk {#smaller-disk}

If a disk is smaller than your data, send only some [entries](glossary.md) there, such as the folder set with your photos:

1. If only part of a large folder set should go there, first open **Folders**, click **Add folder set** and make a second set with just those folders.
2. [Add the disk](storage-locations.md) as a storage location. Leave every section unticked in the last step, or the whole section goes there.
3. Open an entry that should go there. In its **Settings** tab, switch the disk on in the **Schedule and storage location** card. Repeat this for each entry.
4. On the disk's page, choose under [**How long to keep**](retention.md) how many backups stay there.

### When the space runs out {#almost-full}

BombVault stops a copy before the storage location is full. 2% of its size stays free, and from 500 GB on it is always 10 GB. The run then says that the location is almost full. BombVault still removes the old backups your keep rule no longer needs there, and the next copy continues with what is missing.

This works where BombVault sees the free space: on disks, over SFTP and with most cloud drives. S3 services, Backblaze B2 and a rest-server do not report it. Set a [growth budget](#growth-budget) for those, which warns you but does not stop a copy.

## Get a warning before it grows too big {#growth-budget}

In **Off-site copies**, click **Edit** in the section's row and set **Growth budget**. BombVault warns you above that size and deletes nothing. If a copy has delete protection, always set it, because BombVault does not clean up there and the copy keeps growing.

## Keep everything in the house {#no-off-site}

Switch on **No off-site copies** at the end of the **Off-site copies** card. The overview then shows the missing copy in grey.

## After a rebuild {#after-a-rebuild}

After **Discover backups** or an emergency without the old settings, BombVault does not know which entries were meant to stay in the house. The copies of the affected sections therefore wait until you decide.

![Needs you after a rebuild: the folder sets found backups from before this database, and their off-site copies wait for the decision.](assets/screenshots/offsite/copy-decision-dark.png#only-dark)
![Needs you after a rebuild: the folder sets found backups from before this database, and their off-site copies wait for the decision.](assets/screenshots/offsite/copy-decision-light.png#only-light)

1. On the overview, under **Needs you**, click **Check the rules first** and see where each entry goes.
2. Click **Take them as this server's own**. It shows what the next run copies. Tick names that have no entry here if they should not be copied.

Importing a [settings file](settings-file.md) brings the rules back, but you still have to confirm.
