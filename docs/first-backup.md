# Your first backup

This takes about ten minutes, plus the time the first backup runs.

## Step by step {#first-run}

1. Open BombVault. A new install shows what it found on your server. Click **Let's go**.

    ![The welcome page of a new install, with what BombVault found on the server.](assets/screenshots/getting-started/welcome-dark.png#only-dark)
    ![The welcome page of a new install, with what BombVault found on the server.](assets/screenshots/getting-started/welcome-light.png#only-light)

2. **Choose sections.** Switch on what you want to back up, such as Containers and Flash. **Choose** opens the list of a section. If an entry should not be backed up, click it there and then **Pause schedule**.

    ![The First steps card with its three steps, the second one open.](assets/screenshots/getting-started/first-steps-dark.png#only-dark)
    ![The First steps card with its three steps, the second one open.](assets/screenshots/getting-started/first-steps-light.png#only-light)

3. **Add storage location.** You can do this now on this card, or later under **Settings > Storage locations**. Your backups already have a folder on this server, below `/mnt/user/bombvault`. Add a second place outside the house, such as rented storage like a Hetzner Storage Box or [Backblaze B2](example-backblaze.md).
4. **First backup.** Open **Backups** and click **Back up everything now**, or wait for the night. The overview counts along.

    ![The status head while a backup runs, with the progress ring and its stations.](assets/screenshots/getting-started/status-ring-dark.png#only-dark)
    ![The status head while a backup runs, with the progress ring and its stations.](assets/screenshots/getting-started/status-ring-light.png#only-light)

5. **Check it.** When the overview says **Everything backed up**, open **Backups** and click an entry. Its **Backups** tab lists the first snapshot, which is what a single backup is called. A few minutes later, **Verify** shows a restore check.
6. **Protect the key.** Your backups are encrypted by default, and the recovery kit holds the key to them. Set a login password under **Settings > Security**. Then click **Download recovery kit** under **Settings > Restore**, store the file off the server and click **I've stored it safely** on the overview.

From now on everything runs each night. The first backup reads all data, later ones store only what changed.

!!! note "Containers stop for a moment"
    A container is stopped while its data is read and starts again right after. If its data lies on ZFS and the [SSH link](vm-backup-ssh-setup.md) is set up, it is down only for a few seconds. See [How containers are stopped](stop-containers.md).

## You used BombVault before {#existing-backups}

Click **I already have backups** on the welcome page. The [Emergency wizard](emergency.md) brings back settings, containers, VMs and folders.

## Next steps {#next-steps}

1. [Add an off-site storage location](storage-locations.md), so a dead server does not take the backups with it.
2. [Set up notifications](notifications.md), so you hear about a failed backup.
3. [Change the schedule](schedules.md) if the preset time does not suit you.
