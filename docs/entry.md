# The page of an entry

Click a row under **Backups** to open the entry. The head shows its state and its buttons. The page has three tabs.

## Backups tab {#backups-tab}

![The Backups tab of a container: a bar per day, and the storage locations that hold each snapshot.](assets/screenshots/backups/entry-backups-dark.png#only-dark)
![The Backups tab of a container: a bar per day, and the storage locations that hold each snapshot.](assets/screenshots/backups/entry-backups-light.png#only-light)

- **Click a snapshot**, which is one single backup, to restore it. Click a storage location inside a snapshot to restore from exactly there.
- **The menu of a snapshot** labels it with **Add tag**, compares it with another snapshot, exports it or deletes it at one place.
- **Storage locations** shows how many backups each place holds. BombVault reads off-site places only when you click **Check**. That can take a while.
- **Earlier backups only** marks a place the entry no longer backs up to. You can still restore from it.
- **Database dumps** have a list of their own. See [Database dumps](database-dumps.md).

How many snapshots stay is a setting of the storage location. See [How long to keep](retention.md).

## Settings tab {#settings-tab}

![The Settings tab of a container, with Own plan in the first card.](assets/screenshots/backups/entry-settings-dark.png#only-dark)
![The Settings tab of a container, with Own plan in the first card.](assets/screenshots/backups/entry-settings-light.png#only-light)

The first card is the same for every entry:

| Setting | What it does |
|---|---|
| **On schedule** | Takes the entry in or out of scheduled runs. |
| **Own plan** | Gives this entry times of its own. See [Schedules](schedules.md#own-plan). |
| **Storage locations** | Picks where its backups go. See [Choose where an entry goes](placement.md). |
| **Stored on** | Shows where the entry's backups are written first. From the first backup on, you cannot change it for this entry. If you change the [whole section](placement.md#placement-defaults), the entry moves along as long as it follows the default. |

The other cards depend on the kind:

| Kind | What you can set |
|---|---|
| Container | [Folders and excludes](excludes.md), [stopping and commands](stop-containers.md), [database dumps](database-dumps.md), [waiting for a busy app](app-busy.md) |
| VM | The [method](vm-methods.md) |
| Folder set | The folder, [exclude patterns](excludes.md), **Skip files larger than** |
| Flash drive | **Flash zip export**: also writes each backup as a plain ZIP to a folder you pick |
| ZFS dataset | [Child datasets, containers to stop](zfs-datasets.md) and the [replica](zfs-replica.md) |

## Verify tab {#verify-tab}

![The Verify tab of a container with Size by folder open.](assets/screenshots/backups/entry-verify-dark.png#only-dark)
![The Verify tab of a container with Size by folder open.](assets/screenshots/backups/entry-verify-light.png#only-light)

| Card | What it does |
|---|---|
| **Checks** | **Check restore** restores a sample of the newest backup (up to 100 files and 256 MB) into a temporary folder and reads it back. This also runs by itself after the first backup. |
| **Start test** | Starts a copy of the container from its newest backup. See below. |
| **Anomalies** | Sets the sensitivity for this entry. See [Anomalies](anomalies.md). |
| **Size by folder** | Shows what takes the space and what the last backup added. |
| **Recent runs** | Lists the last runs. A slow run says what held it back, such as a busy disk. |

**Start test** runs the copy in an isolated network without access to your LAN, with 1 CPU and 2 GB of memory. It passes when the copy reports healthy, answers on its port or keeps running. The original is not touched, and the copy is removed afterwards. Containers that use the host network, devices, privileged mode or another container cannot be tested.

If the container has [database dumps](database-dumps.md), the test then starts the same image once more, with an empty data folder and no network at all, and loads the newest dump into it. It passes when every database and at least some of the tables, collections or keys are there. If they are not, the result says what is missing or why the import stopped. A dump needs free space in the restore folder for about twice its size.

## Rarely needed actions {#entry-page}

These buttons are at the top beside the entry's name. Which ones there are depends on its kind.

- **Export container** and **Export VM:** write plain files. See [Exports](exports.md).
- **Link to a former entry:** takes over the backups of a container or VM you renamed. The button appears only while the new name has no backup yet.
- **Delete backups everywhere:** see below.

### Delete backups everywhere {#delete-everywhere}

!!! danger "This cannot be undone"
    **Delete backups everywhere** deletes the entry's backups at every storage location, off-site copies included.

The window lists each place with its number of backups before you confirm. Append-only locations keep theirs. The entry and its settings stay.
