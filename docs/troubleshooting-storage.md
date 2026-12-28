# Problems with storage

## The off-site copy did not run {#my-off-site-copy-did-not-happen-after-a-backup}

1. Look under **Needs you** on the overview. A failed copy says why.
2. Check when the section is due to copy. You set that under **Settings > Schedule > Off-site copies per section**. Without a plan there, the copy runs after every backup.
3. Start it yourself: under **Settings > Storage locations**, click **Replicate now** in the **Off-site copies** card.

## Copies wait for a decision {#copies-paused}

BombVault was set up again and does not know which entries you left out. See [After a rebuild](offsite-copies.md#after-a-rebuild).

## The off-site copy of the last backup is still running {#copy-still-running}

Wait until the overview no longer says **Off-site copy running**. A first copy can take hours.

## A location cannot be saved {#location-refused}

A repository is the encrypted folder that holds backups.

| Reason | What to do |
|---|---|
| It lies inside another repository, or contains one | Pick another folder. |
| It is a section's own folder | Pick another place. A copy onto itself makes no sense. |
| It is already listed under **Settings > Storage locations > Repositories** | Pick another place, or remove the repository there first. |
| A full path such as `/mnt/user/backups` | Enter `user/backups`. |
| "That off-site storage location does not exist in this domain" | An entry still points to a location you deleted. Update BombVault, and the link goes away. |

## The repository is gone {#repository-gone}

Usually the far disk is not mounted. Mount it and run the backup again. Only if you emptied it on purpose, open the location's page and click **Start a new repository here**.

## A certificate is not trusted {#a-rest-servers-certificate-is-not-trusted}

Copy the server's certificate as a PEM file into `/config/certs` (`appdata/bombvault/certs` on Unraid) and test again.

## A cloud sign-in expired {#cloud-sign-in-expired}

On the location's page, click **Change** in the **Connection** card and sign in again. Your backups stay.

- **iCloud Drive** ends every sign-in after 30 days.
- **OneDrive** may ask which drive to use.

## The free space looks wrong {#the-disk-space-warning-does-not-match-the-unraid-dashboard}

For `/mnt/user` it is the free space of the whole array. S3, B2 and rest-servers do not report any, so they say **Size unknown**.

## A ZFS replica stops because the target is newer {#replica-target-newer}

The **Replica** card names a snapshot under **Roll the target back to**. In the target server's terminal, run `zfs rollback -r <snapshot>` with that name. This deletes all newer snapshots there. Then click **Replicate now**. See [Roll both sides back](zfs-replica-use.md#rollback).

## Another user cannot read the local backups {#repository-permissions}

Update BombVault. Only the self-backup stays readable by root alone, the server's administrator account, because it holds your settings.
