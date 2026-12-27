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

To undo, copy files from `.zfs/snapshot/bombvault-prerestore-<time>`, or run `zfs rollback <dataset>@bombvault-prerestore-<time>`. A rollback works only while it is the newest snapshot.

!!! warning "`zfs rollback -r` deletes newer snapshots"
    That includes your automatic ones.

Safety snapshots stay until you delete them on the entry's page. They take up space, and BombVault warns you after 30 days.

## Properties {#new-dataset}

A new dataset gets the saved properties, such as compression and quota. The mountpoint, `canmount`, `readonly` and encryption are not taken over. Below an encrypted dataset it is encrypted too.

For an existing dataset, switch on **Also set these properties**.

To move to a new pool, create it and restore each dataset with **Into a new dataset**.
