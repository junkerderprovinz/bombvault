# Use a replica

On the entry's **Backups** tab, click the **ZFS replica** row. It lists the snapshots on the target and shows these commands with your real names.

## Get one file {#file}

If **Keep on this server** holds the snapshot, copy the file in the terminal of the server with BombVault:

```sh
cp /mnt/cache/appdata/.zfs/snapshot/bombvault-replica-20261103014100/plex/Preferences.xml /mnt/user/restore/
```

On the target, make a clone. Unraid and TrueNAS show it at `/mnt/backup/bombvault-replica/clone-appdata`, elsewhere `zfs list` names the folder. It takes no space, and `zfs destroy` removes it again:

```sh
zfs clone backup/bombvault-replica/tower/cache/appdata@bombvault-replica-20261006014100 backup/bombvault-replica/clone-appdata
```

## Bring a dataset back {#bring-back}

Click **Bring back as a new dataset**. BombVault sends it back beside the original as `<dataset>-bombvault-restore-<time>`. The original is not touched.

## Work on the target when the server is lost {#replica-use}

This makes the copy a normal, writable dataset:

```sh
zfs inherit -r readonly backup/bombvault-replica/tower/cache/appdata && zfs list -rH -o name -t filesystem backup/bombvault-replica/tower/cache/appdata | xargs zfs set canmount=on && zfs mount -a
```

!!! warning "The replica ends there"
    BombVault does not write to a copy you changed. To replicate there again, save what you need first. Then `zfs destroy -r <dataset>` deletes it on the target with all its snapshots. The next run sends everything anew.

## Roll both sides back {#rollback}

!!! danger "This destroys every newer snapshot"
    Use a clone or **Bring back as a new dataset** if you only need to look.

First stop all containers and VMs that use the dataset. Otherwise their files change while they run. Start them again only after the rollback.

To go back to the newest replica snapshot, `zfs rollback` on this server is enough. For an older one:

1. Run this on this server. The first line takes the newest replica snapshot, the second the one you want to go back to:

    ```sh
    zfs release -r bombvault-replica cache/appdata@bombvault-replica-20261008014200
    zfs rollback -r cache/appdata@bombvault-replica-20261006014100
    ```

2. Click **Replicate now**. It stops and names the snapshot both sides share.
3. On the target, roll back to the snapshot it named. That one can be older, because the target has its own keep rules:

    ```sh
    zfs rollback -r backup/bombvault-replica/tower/cache/appdata@bombvault-replica-20261005014000
    ```

4. Repeat this for each child dataset you want back, then click **Replicate now**.

## Remove replica snapshots by hand {#remove}

Switching the replica off or deleting the entry removes its snapshots on this server. If the server could not be reached, do it yourself:

```sh
zfs release -r bombvault-replica <dataset>@<snapshot>
zfs destroy <dataset>@<snapshot>
```
