# ZFS datasets

BombVault backs up a dataset with everything below it from one snapshot. You can browse the backups and restore single files.

## Before you start {#requirements}

- The [SSH link to the server](vm-backup-ssh-setup.md), the same one VMs use.
- Unraid 6.12 or newer, or TrueNAS SCALE.
- **Host Data**, the folder of your server that BombVault sees. On Unraid, `/mnt` with the access mode **Read/Write - Slave** is the default. You see it when you edit the BombVault container. For TrueNAS [see below](#truenas).

## Add a dataset {#items-and-children}

1. Switch on **ZFS datasets** under **Settings > General**.
2. On the **Backups** page, open **More > ZFS connection to this server** and test it.
3. Click **Add > A ZFS dataset** and pick the top dataset, for example `cache/appdata`.
4. Switch off children you do not want.

    ![The Add ZFS datasets window with one dataset picked and one of its children switched off.](assets/screenshots/zfs/add-dark.png#only-dark)
    ![The Add ZFS datasets window with one dataset picked and one of its children switched off.](assets/screenshots/zfs/add-light.png#only-light)

5. Open the entry's **Settings** tab and click **Test snapshot access**.

New child datasets are included by themselves. A dataset BombVault cannot read is skipped and named on the run. The [reason codes](zfs-problems.md#reason-codes) say what to do.

**A dataset can be in one entry only.**{#overlap} To turn several entries into one, click **Remove from the list** on each and choose **Only remove from the list**. Their backups stay. Then add the dataset above them. The history goes on.

## Stop apps for the snapshot {#consistency}

On the entry's **Settings** tab:

- **Stop these containers for the snapshot** stops them for a few seconds. If one cannot be stopped, the backup fails and the others start again.
- **A command before and after the snapshot** runs in a container you pick, for example to dump a database. If the first command fails, no backup is made.

!!! warning "No automatic database dumps here"
    Dumps run only with a container's own backup. If you back up a database only through its dataset, stop it or give it a command.

A container that is also backed up on its own is stored twice.

## What is in the backup {#contents}

Files, folders, owners, permissions, times, extended attributes and the ZFS properties you set.

Not in it:

- **Volumes (zvols).**{#volumes} A VM's volume is saved with the VM. BombVault does not back up other volumes.
- Your own ZFS snapshots.
- The owner and mode of each dataset's top folder.
- **Docker's image storage.** If the dataset you pick contains it, BombVault refuses that dataset. Add the datasets inside it one by one instead, such as `cache/appdata` rather than `cache`.

Check that NFSv4 ACLs of TrueNAS SMB shares come back the way you need. This has not been confirmed.

## Encrypted datasets {#encryption}

They are backed up only while their key is loaded and they are mounted. To do that, type `zfs load-key <dataset>` and then `zfs mount <dataset>` in the server's terminal. The data in the backup is protected by BombVault's own encryption, if that is on.

## On TrueNAS {#truenas}

- The SSH service must be on. In BombVault, copy the public key under **Settings > Integrations > Host SSH**, then enter it in TrueNAS at **root** under **Credentials > Users**.
- **Host Data** is the path of your pool here, such as `/mnt/tank`. In the YAML, enter it wherever it says `/mnt/tank`. See [Install on TrueNAS SCALE](install-truenas.md).
- For another user than root, run this on the top dataset:

    ```sh
    zfs allow <user> snapshot,destroy,mount <dataset>
    ```

    A restore into a new dataset also needs `create` on the dataset above it.

## More {#replica}

| You want to | Go to |
|---|---|
| get data back | [Restore a dataset](zfs-restore.md) |
| copy datasets to a second ZFS server | [ZFS replica](zfs-replica.md) |
| solve a problem | [ZFS problems](zfs-problems.md) |
