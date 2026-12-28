# Manage a storage location

Click a location under **Settings > Storage locations** to open its page. It shows only the cards that apply.

![The page of a storage location: Own folders, Connection and Sign-in.](assets/screenshots/storage/location-page-dark.png#only-dark)
![The page of a storage location: Own folders, Connection and Sign-in.](assets/screenshots/storage/location-page-light.png#only-light)

## The cards {#location-page}

| Card | What you do there |
|---|---|
| **Own folders** | See which sections (such as containers or VMs) back up here first, and [move one](own-folder.md). |
| **Backs up straight here** | See what backs up here at once, without putting a backup on your server first. See [Direct repositories](placement.md#direct-repositories). |
| **Connection** | Rename the location, change its address, set compression, [storage class and connections](offsite-copies.md#connection). **Available** off stops all writes here. |
| **Sign-in** | Change the key or password of an S3 service or rest-server. For all other locations, click **Change** in the **Connection** card. |
| **rclone.conf** | Read the configuration of an rclone location. You cannot change it here. |
| **Delete protection** | Switch it on and test it. See [Delete protection](delete-protection.md). |
| **Copy** | Set when copies run and how fast. See [Off-site copies](offsite-copies.md). |
| **How long to keep** | Set the [keep rule](retention.md). |
| **Already under this storage location** | The card shows when you [typed an address by hand](own-folder.md#remote-primary-repositories) for a section and it lies in this location. **Take over** gives the section this location's sign-in and delete protection. The data stays where it is. |
| **Rules per section** | Give one section its own repository, keep rule or compression here. **Reset to the storage location** undoes it. |

A picture shows how full the location is and when it will be full. Places that report no size say **Size unknown**.

## Move a section's copy {#move}

Click **Move**, then pick the section and the new location. The whole history goes along, and the old place keeps its backups. It takes about 9 minutes per 100 GB between local disks and hours over a slow line.

## Remove a location {#move-remove}

1. Click **Remove storage location**.
2. Choose:
    - **Remove storage location, keep the backups.** You can still read them later with [From an old backup folder](restore-other-server.md#old-backup-folder).
    - **Remove storage location and delete the backups there.** The window lists what goes and what exists nowhere else.
3. If the location holds a section's own folder, pick a new folder for it.
4. Confirm.

!!! danger "Deleted backups are gone"
    The window lists the entries that lose their only backup. They go too when you confirm with **Really delete, last copies included?**

## When BombVault refuses to write {#refusals}

| Message | What to do |
|---|---|
| The repository is gone | On the device that holds the storage location, the disk may not be mounted. Mount it there again. Click **Start a new repository here** only if you emptied it on purpose. |
| **This bucket does not exist on the server** | Check the bucket's name. BombVault does not create it. |
| **There is already a restic repository here, and this instance's key does not open it** | The backups belong to another BombVault. Pick another folder. |

If you add a location again that still holds your backups, they show under **Restore** right away. New copies go there only once you tick a section under **For which sections** while adding it, or switch it on later in the **Storage locations per section** card.

![The same page on a phone.](assets/screenshots/storage/location-page-phone-dark.png#only-dark)
![The same page on a phone.](assets/screenshots/storage/location-page-phone-light.png#only-light)
