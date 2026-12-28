# Restore a dataset

## Step by step {#restore}

1. Open **Restore**, pick **ZFS** and click the entry.
2. Pick the backup, then the **Dataset**.
3. Under **What**, take everything or tick single files.
4. Choose **Where to**:

    | Target | What happens |
    |---|---|
    | **Restore into the dataset** | Files with the same name are overwritten, others stay. The dataset is not rolled back. |
    | **To a folder** | Works without SSH and for datasets that are gone. |
    | **Into a new dataset** | Creates `<dataset>-restored` with the saved properties. |

5. Click **Restore**.

A restore into the dataset does not touch child datasets inside it. Restore those on their own, or pick **All datasets of this backup** and a folder.

## Example: one file {#example-zfs-file}

1. Open **Restore**, pick **ZFS** and click `cache/appdata`.
2. Pick the backup and the dataset that holds the file.
3. Under **What**, choose **Individual files** and tick it.
4. Choose **To a folder** and pick `user/restore`.
5. Click **Restore**. The file lies directly in that folder.

## The safety snapshot {#safety-snapshot}

Before it writes into a dataset, BombVault takes a snapshot `bombvault-prerestore-<time>`. **Keep a ZFS snapshot of the current state first** is on by default.

This is how you undo the restore. The exact name of the snapshot is on the entry's page, on the **Settings** tab in the card of the safety snapshots. Enter the commands in the server's terminal.

- **Single files:** copy them back from the hidden folder `.zfs/snapshot` in the dataset:

    ```sh
    cp /mnt/cache/appdata/.zfs/snapshot/bombvault-prerestore-<time>/plex/Preferences.xml /mnt/cache/appdata/plex/
    ```

- **The whole dataset:** stop every container and VM that uses the dataset, run `zfs rollback <dataset>@bombvault-prerestore-<time>` and start them again. Everything that changed since then is lost too. This works only while there is no newer snapshot.

!!! warning "`zfs rollback -r` deletes newer snapshots"
    If there are newer ones, the rollback works only with `-r`. They are all gone afterwards, including your automatic ones.

Safety snapshots stay until you delete them on the entry's page. They take up space, and BombVault warns you after 30 days.

## Properties {#new-dataset}

A new dataset gets the saved properties, such as compression and quota. The mountpoint, `canmount`, `readonly` and encryption are not taken over. Below an encrypted dataset it is encrypted too.

An existing dataset keeps its properties. If you want the saved ones back there too, switch on **Also set these properties**.

To move to a new pool, create it and restore each dataset with **Into a new dataset**.
