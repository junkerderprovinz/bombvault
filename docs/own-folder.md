# Move a section's own folder

A section is everything of one kind, such as all containers or all VMs. Each section backs up to its own folder first. From there, BombVault copies the backups to your other storage locations. New installs keep it on this server below `/mnt/user/bombvault`. You can move it to a NAS, a rest-server or a bucket. Backups then go straight there.

## Step by step {#move-own-folder}

1. Open the storage location that should hold it.
2. Click **Use as own folder** and tick the sections.
3. Read **What happens**. It says where new backups go and what is copied first.
4. Leave **Copy the backups already made** on.
5. Click **Switch**.

![The window that moves an own folder, with What happens filled in for one section.](assets/screenshots/storage/move-own-folder-dark.png#only-dark)
![The window that moves an own folder, with What happens filled in for one section.](assets/screenshots/storage/move-own-folder-light.png#only-light)

BombVault copies the old backups in the background and then switches. The old folder stays, and nothing in it is deleted.

- **You switch the copying off:** the old backups are no longer listed on the entry. You can still read them with [From an old backup folder](restore-other-server.md#old-backup-folder).
- **Keep less? appears:** the new place keeps fewer backups. To carry today's rule along, switch on **Keep the current values for Containers under Rules per section** in the same window. In place of "Containers" it names your section.
- **From then on** the new location's sign-in, delete protection, speed limits and keep rule apply.

To move several sections at once, open the **Local** location and click **Move own folders**.

## Example: Containers move to a NAS {#example-own-folder}

The cache pool fills up. You already have a storage location `nas`, an SMB share on a second box. Containers have 61 backups on this server and copies at Backblaze B2.

1. Open **Storage locations**, then `nas`, and click **Use as own folder**.
2. Tick **Containers**.
3. **What happens** says that new backups go to `nas`, that the 61 backups are copied there first, and that copies keep going to B2.
4. Click **Switch**.

The next backup lands on `nas`, and the copy to B2 goes out from there. The old folder on this server stays.

## Type an address by hand {#remote-primary-repositories}

In the **Connection** card of the **Local** location, click **Change** beside a section and choose **Remote**. It takes a restic address such as `s3:...`, `rest:http://host:8000/repo`, `sftp:user@host:/repo` or `rclone:remote:bucket/path`, and signs in with the default sign-in. A storage location with **Use as own folder** is easier, because it checks your backups first.
