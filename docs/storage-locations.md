# Add a storage location

A storage location is a place backups go: a folder, a NAS, a server or a cloud service. You set it up once and use it for any section.

![The Storage locations page: the list of locations and the flow of which section goes where.](assets/screenshots/storage/locations-dark.png#only-dark)
![The Storage locations page: the list of locations and the flow of which section goes where.](assets/screenshots/storage/locations-light.png#only-light)

## Step by step {#add}

1. Open **Settings > Storage locations** and click the kind of place under **Add storage location**.
2. **Provider:** pick the service.

    ![Add storage location: the first step, with the cloud services as tiles.](assets/screenshots/storage/add-providers-dark.png#only-dark)
    ![Add storage location: the first step, with the cloud services as tiles.](assets/screenshots/storage/add-providers-light.png#only-light)

3. **Sign in:** enter the keys or the password and click **Test connection**. A cloud drive shows a command to run on a computer with a browser. Paste the token it prints.

    ![Add storage location: the sign-in step after a successful test.](assets/screenshots/storage/add-signin-dark.png#only-dark)
    ![Add storage location: the sign-in step after a successful test.](assets/screenshots/storage/add-signin-light.png#only-light)

4. **Folder:** pick an empty folder or create one with **New folder**. BombVault makes one folder per section in it.
5. **Protection:** switch on **Delete protection (append-only)** only if the far side really refuses deletes. See [Delete protection](delete-protection.md).
6. **For which sections:** tick the sections that back up here, then save.

The first copy brings the whole history along. Full examples: [Backblaze B2](example-backblaze.md) and [a rest-server you run yourself](example-rest-server.md).

## Which place suits {#kinds}

| Kind | Examples | Good to know |
|---|---|---|
| **Local folder** | A second disk, a mounted share | Does not survive a fire |
| **NAS or server** | rest-server, Hetzner Storage Box, SFTP, SMB, WebDAV | A rest-server can refuse deletes |
| **S3 service** | Backblaze B2, Wasabi, Cloudflare R2, Hetzner, Amazon S3, or a server of your own such as Garage | Fast, and you pay for what you use |
| **Cloud storage** | OneDrive, Google Drive, Dropbox, pCloud, Nextcloud | Slows down under many requests, cannot refuse deletes |
| **From your group** | A paired BombVault | See [Receiving server](receiver.md#receiving-server) |

For anything else, **Own rclone configuration** takes remotes pasted from an `rclone.conf`.

## Notes per service {#service-notes}

| Service | What to know |
|---|---|
| **SFTP, Storage Box** | **Add key** installs BombVault's key with your account password, which is used once and not stored. BombVault remembers the server's fingerprint and refuses a different one later. |
| **S3 with a key for one bucket** | Type the bucket's name into **Bucket**. |
| **S3 addresses** | Paste an address with the bucket on it and BombVault splits it. IDrive e2 needs the endpoint from its dashboard. |
| **Google Drive, OneDrive** | Pruned data skips the trash, where it would use up your quota. A Google shared drive goes under **More settings**. |
| **SMB** | If the server does not list its shares, type the name into **Share**. |
| **FTP** | Choose the **Encryption** the server offers. |
| **NFS** | Mount it on the host and add it as **Local folder**. |
| **Own certificate** | Put the PEM file into `/config/certs` (`appdata/bombvault/certs` on Unraid). No restart needed. |

!!! warning "Do not mount an SMB share for this"
    restic advises against repositories on a mounted CIFS share. Use the **SMB** tile, which needs no mount.

## Change a saved sign-in {#sign-ins}

![The Sign-ins card: each saved sign-in with what uses it, and the star on the default.](assets/screenshots/storage/signins-dark.png#only-dark)
![The Sign-ins card: each saved sign-in with what uses it, and the star on the default.](assets/screenshots/storage/signins-light.png#only-light)

The **Sign-ins** card holds the keys of S3 services and rest-servers. One sign-in can serve several locations.

- **Edit** changes it for all of them. **Test** tries it first.
- The star marks the default. It is used for addresses typed by hand.
- You can remove a sign-in only when nothing uses it.

SMB, WebDAV, SFTP and cloud drives keep theirs in the **rclone.conf** card of the location.

What you can do with a location afterwards is under [Manage a storage location](manage-storage.md).
