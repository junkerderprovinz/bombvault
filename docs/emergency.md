# Emergency wizard

Use this when your server is gone or was set up again.

One of these is enough: the old server's login password, its [recovery kit](recovery-kit.md), or a [key keeper](key-keeper.md), which is another server that holds the key for you.

## Step by step {#emergency}

![The Emergency wizard at its first step. It asks for the old server's password and where its backups are.](assets/screenshots/offsite/emergency-dark.png#only-dark)
![The Emergency wizard at its first step. It asks for the old server's password and where its backups are.](assets/screenshots/offsite/emergency-light.png#only-light)

1. Install BombVault on the new server and click **I already have backups**. On a running server, use **Restore > Emergency**.
2. **Open:** type the **Password of the old server** and say where the backups are. For a disk, naming the disk is enough. Or choose **I have the recovery kit** or **Ask my group**. Then click **Open**.
3. **Wait.** BombVault takes over the old key and settings and restarts. You keep signing in with this server's password. Passkeys have to be set up again.
4. **Restore:** the list shows what was found. All containers and VMs that this server does not have yet are already selected. Change the selection if you like and click **Restore**.
5. Start your databases first, then the apps. **Leave stopped afterwards** is on, so nothing starts by itself.
6. **Download a new recovery kit.** The old one belongs to the old install.

ZFS datasets are restored later on the **Restore** page.

The field for the password also takes the old server's 64-character key.

## When it stops {#stops}

| Message | What to do |
|---|---|
| A storage location did not open | Fix what it says and click **Try again**, or go on without it. |
| A sign-in is missing | Enter it, then **Try again**. |
| This server is already set up | Decide whether the old settings may replace its own. |
| This server has backups of its own | It keeps its key. Use [From an old backup folder](restore-other-server.md#old-backup-folder) instead. |

**Undo the takeover** brings back this server's own key, as long as no backup has run.

## Example: a new server from the recovery kit {#example-emergency}

TOWER died with its disks. It had 23 containers and 2 VMs with copies at Backblaze B2. You have the recovery kit and a new Unraid box.

1. Install BombVault. VMs need a connection to the server itself (**Host SSH**). [Set it up first](vm-backup-ssh-setup.md), it takes about five minutes.
2. Click **I already have backups**, then **I have the recovery kit**, and drop the file.
3. The wizard says that the local folder did not open, because the disk is gone. B2 is open, so click **Continue**.
4. Wait for the restart. Storage locations, plans and rules are back.
5. The list shows 23 containers and 2 VMs. Click **Restore**. At the end it says **25 restored, 0 failed**.
6. Download the new recovery kit and click **Done**.
7. Start the databases, then the apps. Open the **Overview** and deal with what is under **Needs you**. Once all works, click **Back up everything now** there.

## If the self-backup is missing {#no-self-backup}

Your settings do not come back then, and you set up plans and rules again. From an off-site copy, containers and VMs come back **only as files**, because their settings are in the self-backup. To prevent this, switch on a place outside your home for the **Self-backup** too, under **Settings > Storage locations**.

After such a rebuild, BombVault copies nothing to your other storage locations until you [release the copies](offsite-copies.md#after-a-rebuild).

## Moving to a new server on purpose {#planned-move}

If the old server still runs, export its [settings file](settings-file.md) and import it on the new one.
