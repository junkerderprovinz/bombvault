# Problems with storage

## The off-site copy did not run {#my-off-site-copy-did-not-happen-after-a-backup}

1. Look under **Needs you** on the overview. A failed copy says why.
2. Open the location's page and check **When to copy**. The section may also have a plan under **Settings > Schedule > Off-site copies per section**.
3. Click **Replicate now** in the **Off-site copies** card.

## Copies wait for a decision {#copies-paused}

BombVault was set up again and does not know which entries you left out. See [After a rebuild](offsite-copies.md#after-a-rebuild).

## The off-site copy of the last backup is still running {#copy-still-running}

Wait until the overview no longer says **Off-site copy running**. A first copy can take hours.

## A location cannot be saved {#location-refused}

| Reason | What to do |
|---|---|
| It lies inside another repository, or contains one | Pick another folder. |
| It is a section's own folder | Pick another place. A copy onto itself makes no sense. |
| It is a repository you set up | Pick another place, or remove that repository first. |
| A full path such as `/mnt/user/backups` | Enter `user/backups`. |
| Not an off-site target of this domain | Update BombVault. |

## The repository is gone {#repository-gone}

Usually the far disk is not mounted. Mount it and run the backup again. Only if you emptied it on purpose, click **Start a new repository here**.

## A certificate is not trusted {#a-rest-servers-certificate-is-not-trusted}

Copy the server's certificate as a PEM file into `/config/certs` (`appdata/bombvault/certs` on Unraid) and test again.

## A cloud sign-in expired {#cloud-sign-in-expired}

Click **Change connection** on the location's page and sign in again. Your backups stay.

- **iCloud Drive** ends every sign-in after 30 days.
- **OneDrive** may ask which drive to use.

## The free space looks wrong {#the-disk-space-warning-does-not-match-the-unraid-dashboard}

For `/mnt/user` it is the free space of the whole array. S3, B2 and rest-servers do not report any, so they say **Size unknown**.

## A ZFS replica stops because the target is newer {#replica-target-newer}

The **Replica** card names a snapshot under **Roll the target back to**. Run `zfs rollback -r` to it on the target, then click **Replicate now**. See [Roll both sides back](zfs-replica-use.md#rollback).

## Another user cannot read the local backups {#repository-permissions}

Update BombVault. Only the self-backup stays readable by root alone, because it holds your settings.
