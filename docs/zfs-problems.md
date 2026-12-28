# ZFS problems

The run and the entry's page name a problem with a code. Most show the fix beside it.

## Check the connection {#mountinfo}

**Test snapshot access** on the entry's **Settings** tab takes a snapshot, looks for it and removes it. To look yourself, enter this in the server's terminal, on Unraid with the `>_` icon at the top right:

```sh
docker exec BombVault grep zfs /proc/self/mountinfo
```

Each dataset should have a line with `master:` and a number. If not, open the settings of BombVault on Unraid's **Docker** tab (**Edit**). Set the access mode of **Host Data** to **Read/Write - Slave** there and restart BombVault.

## Codes {#reason-codes}

### Connection to the server {#codes-connection}

All **Host SSH** fields and the **Host Data** field are in the container settings of BombVault, on Unraid under **Docker** > BombVault > **Edit**.

| Code | What to do |
|---|---|
| `ssh-missing` | Set up the [SSH link](vm-backup-ssh-setup.md). |
| `host-placeholder` | Set **Host SSH: Address** to the server's IP. |
| `host-fallback` | Nothing. The placeholder is still set, but the link works. |
| `ssh-unreachable` | Check address, port and whether SSH is on. |
| `ssh-auth` | Open **Backups > More > ZFS connection to this server** and run the command from there once on the server. |
| `zfs-not-found` | Point **Host SSH: Address** at the machine with the pools. |
| `zfs-permission` | Set **Host SSH: User** to `root`, or [give the user rights](zfs-datasets.md#truenas). |
| `uri-mismatch` | The variable [`LIBVIRT_URI`](configuration.md#environment-variables) is the full address for VMs. It names a different server or user than the SSH fields. Clear **Host SSH: Address** and **Host SSH: User**, and BombVault takes both from the variable. |
| `propagation-missing`, `snapshot-loop` | Set **Host Data** to **Read/Write - Slave** and restart BombVault. |
| `zfs-error` | Read the message in the details. |

### A dataset was skipped {#codes-skipped}

| Code | What to do |
|---|---|
| `canmount-off` | Fine for a dataset that only holds others. If it holds data, run `zfs set canmount=on <dataset>` and then `zfs mount <dataset>` on the server. |
| `legacy-mount`, `no-mountpoint` | On the server, give it a folder below `/mnt`: `zfs set mountpoint=/mnt/<pool>/<name> <dataset>`. |
| `not-mounted` | Run `zfs mount <dataset>` on the server. To keep it that way after a restart, also run `zfs set canmount=on <dataset>`. |
| `key-not-loaded` | Run `zfs load-key <dataset>` and then `zfs mount <dataset>` on the server. |
| `snapdir-disabled` | Run `zfs set snapdir=hidden <dataset>`. |
| `not-visible` | Its folder (mountpoint) is outside Host Data. Move it with `zfs set mountpoint=/mnt/<pool>/<name> <dataset>`. Apps that use it then need the new path. |
| `shfs-only` | On Unraid, map `/mnt`, not `/mnt/user`, as Host Data. |
| `snapshot-not-visible` | Run **Test snapshot access**. |
| `zvol`, `not-filesystem` | It is a volume. See [What is in the backup](zfs-datasets.md#volumes). |
| `gone`, `not-found` | The dataset no longer exists. Its backups can still be restored. |

### Adding or changing an entry {#codes-entry}

| Code | What to do |
|---|---|
| `invalid-name` | Rename the dataset. |
| `name-too-long` | Rename the dataset named in the message. If you cannot, add single datasets with shorter names as entries instead of the whole tree. |
| `invalid-exclude` | Fix the pattern. To leave out a child dataset, switch it off instead. |
| `overlaps-item` | The dataset is already in [another entry](zfs-datasets.md#overlap). |
| `docker-storage` | Add the datasets below, such as `appdata`. |
| `container-unknown`, `container-is-self` | Take the container off the list. |

### The backup failed {#codes-backup}

| Code | What to do |
|---|---|
| `nothing-readable` | Look at the codes of the skipped datasets. |
| `snapshot-failed`, `backup-failed` | Read the message in the run. |
| `containers-busy` | Try again later. A container backup was running. |
| `consistency-stop-failed` | A container did not stop. Check it or take it off the list. |
| `pre-snapshot-failed` | The command you set in the entry under **Command before the snapshot** failed. The run shows its output. |
| `not-reached` | Run the backup again. |
| `leftover-snapshots` | Click **Remove now**. See below. |

### The restore failed {#codes-restore}

| Code | What to do |
|---|---|
| `read-only-mount` | Set **Host Data** to **Read/Write - Slave**, or restore to a folder. |
| `destination-not-mounted` | Pick a folder on a pool or share. |
| `not-enough-space` | Free up space or pick another folder. |
| `safety-snapshot-failed` | Read the message. Nothing was restored. |
| `safety-name-too-long` | Switch the safety snapshot off, or restore to a folder. |
| `dataset-exists` | Pick a new name. |
| `create-failed` | Check that the dataset above it exists. |
| `new-dataset-not-visible` | Mount the new dataset below Host Data and restore into it. |
| `set-properties-failed` | Read the message. Nothing was restored. |
| `set-limits-failed` | The files are back. Set quota or reservation yourself. |

## Leftover snapshots {#leftover-snapshots}

BombVault removes its backup snapshots, such as `cache/appdata@bombvault-20260924021500`, right after the backup. If one stays, it goes with the next backup or the next start, or when you click **Remove now** on the entry. By hand:

```sh
zfs destroy -r cache/appdata@bombvault-20260924021500
```

Names with `bombvault-replica-` belong to a [replica](zfs-replica.md), names with `bombvault-prerestore-` are [safety snapshots](zfs-restore.md#safety-snapshot). Your own snapshots are never touched.

## Anomalies {#anomalies}

Every dataset is watched on its own. A dataset the last run could read and this one could not counts as emptied. Only that dataset's old backups are kept while the finding is open. See [Anomalies](anomalies.md).
