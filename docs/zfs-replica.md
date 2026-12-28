# ZFS replica

A replica is a copy of your datasets on a second ZFS server, kept current with `zfs send`. You can use it at once when the first server fails.

Keep making backups, because a replica holds only a few recent states.

![The Replica card of a ZFS entry.](assets/screenshots/zfs/replica-dark.png#only-dark)
![The Replica card of a ZFS entry.](assets/screenshots/zfs/replica-light.png#only-light)

## Two ways {#two-ways}

| Target | When |
|---|---|
| **ZFS server over SSH** | Any machine with ZFS. BombVault does not have to run there. BombVault can write there, and delete too. |
| **Paired instance** | BombVault runs there too. The sender cannot delete anything on it. |

## Send to a ZFS server {#replica-push}

1. Open the entry under **Backups**, then **Settings**. In the **Replica** card, click **Add ZFS server**.
2. Enter address, user and port.
3. Add the key it shows to that user on the server. On Unraid that is **Users > root > SSH keys**, on TrueNAS **Credentials > Users**. This is a different key from the Host SSH one.
4. Test the connection and pick a pool.
5. Pick the server under **Replicates to** and click **Replicate now**.

For a user other than root, run the first line on the target and the second on this server:

```sh
zfs allow <user> receive,create,mount,rollback,destroy,userprop,readonly,canmount <pool>
zfs allow <user> send,snapshot,hold,release,bookmark,destroy,mount <dataset>
```

If you reinstall the target, click **Forget host key** on its page.

## Send to a paired instance {#replica-receive}

1. In the **Replica** card, pick the [paired](pairing.md) instance.
2. On that instance, open **Instances** and the request's **Details**. Pick the pool and how many snapshots stay, then click **Allow**.

The paired instance must answer over HTTPS. It takes nothing more if its pool would end up over nine tenths full. **Revoke access** there ends it, and the copies stay.

## Settings {#replica-retention}

| Setting | What it does |
|---|---|
| **When** | **After every backup** or **Own plan** |
| **Keep on the target** | 7 daily and 3 weekly snapshots by default |
| **Keep on this server** | How many replica snapshots stay here too, for quick access. They take up space. |
| **Replica only, no backup** | Applies to all ZFS entries: they only send replicas and are not backed up. |

**More > Replicate all now** on the Backups page sends every replica.

## Where the copy lies {#replica-target}

At `<root>/<server>/<pool>/<path>`, for example `backup/bombvault-replica/tower/cache/appdata`. It is read-only and not mounted. On a ZFS server over SSH, **Mount read only on the server** mounts it.

After you set up BombVault again, **Take over the folder** continues the old copy. Do this only if no other BombVault writes there.

## What goes in {#replica-contents}

Everything in the entry, and volumes too. Mountpoint, share settings and reservations stay behind. Encrypted datasets are sent encrypted, so keep their key.

If another BombVault sent a dataset here as a copy, your entry does not send it on and says so. Switch that dataset off in the entry.

## Example: a replica to a second Unraid box {#example-replica}

`tower` holds `cache/appdata`. The second box at `192.168.1.20` has a pool `backup` and no BombVault.

1. Open **Backups**, click `cache/appdata`, then **Settings**. In **Replica**, click **Add ZFS server**.
2. Enter `192.168.1.20`, `root` and `22`.
3. On the second box, paste the key under **Users > root > SSH keys** and click **Apply**.
4. Test, pick the pool `backup` and keep the suggested folder.
5. Set **Keep on this server** to `7`.
6. Click **Replicate now**. 300 GB take at least 40 minutes over 1 Gbit/s.

The card then says **Replicated** with the time. To get data out of it, see [Use a replica](zfs-replica-use.md).
