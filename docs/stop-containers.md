# How containers are stopped

A container is stopped while its data is read, so files do not change halfway. The settings on this page shorten the stop or add steps around it.

## Stop only for a snapshot {#snapshot-instead-of-stop}

If all of a container's data lies on ZFS, BombVault stops it only for a snapshot, usually a few seconds. The backup is then read from the snapshot. This is on by default: **Settings > Schedule > Stop containers on ZFS only for a snapshot**.

It needs the [SSH link to the host](vm-backup-ssh-setup.md), and on TrueNAS the permission (capability) `SYS_CHROOT`. The [YAML for TrueNAS](install-truenas.md#custom-app) already has it. A container with some data elsewhere is stopped for the whole backup, and the run says why.

## Stop other containers too {#commands}

Open the container under **Backups**, then its **Settings** tab:

- **Stop other containers** names containers to stop along with this one, such as its database.
- **Commands before and after** run inside the container. Enter only the command itself. BombVault puts `sh -c` in front. If the command before the backup fails, the backup does not run.

Afterwards, what other containers need starts first, such as the database before the app. The order is set under `depends_on` in the Compose file, which describes containers that belong together. By default each one has to report healthy before the next starts. **Wait for dependencies to be healthy before starting the next** and its **Per-container health timeout** (120 s, from 5 to 3600 s) are in **Settings > Schedule > Order**.

Containers that share a network with a stopped one, such as apps behind a VPN container, stop and start with it.

A container that does not start again is named on the run and in a notification.

## Whole stacks at once {#whole-stacks}

**Settings > Schedule > Back up stacks as a whole** is off by default. With it on, a scheduled run stops all containers of a Compose stack, backs them up one after another and starts the stack again.

- The stack is down until its last container is copied. If all its data lies on ZFS, it is down only for the snapshots.
- Running containers of the stack that are not on the schedule stop too.
- If one app is busy, the whole stack waits.
- **Back up now** on one container leaves the rest of the stack running.

## Update after the backup {#updates}

| Setting under **Settings > Schedule** | What it does |
|---|---|
| **Update containers after a successful backup** | Pulls a newer image once the backup is done. Off by default. If the new image does not start, the container goes back to the old one. |
| **Remove the old image after an update** | Deletes the old image unless another container uses it. |
| **Refresh Unraid's update status after updating a container** | Clears Unraid's update notice. |

You can set the update differently on a container's own page.
