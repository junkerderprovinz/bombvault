# Add a storage location

A storage location is a place backups go: a folder, a NAS, a server or a cloud service. You set it up once and use it for any section.

![The Storage locations page: the list of locations and the flow of which section goes where.](assets/screenshots/storage/locations-dark.png#only-dark)
![The Storage locations page: the list of locations and the flow of which section goes where.](assets/screenshots/storage/locations-light.png#only-light)

## Step by step {#add}

1. Open **Settings > Storage locations** and click the kind of place under **Add storage location**.
2. **Provider:** pick the service.

    ![Add storage location: the first step, with the cloud services as tiles.](assets/screenshots/storage/add-providers-dark.png#only-dark)
    ![Add storage location: the first step, with the cloud services as tiles.](assets/screenshots/storage/add-providers-light.png#only-light)

3. **Sign in:** enter the keys or the password and click **Test connection**. For cloud drives such as Google Drive you see a command instead. Install [rclone](https://rclone.org) on your computer, run the command in a terminal there and sign in through the browser. rclone then prints a long text, the token. Paste it under **Token**.

    ![Add storage location: the sign-in step after a successful test.](assets/screenshots/storage/add-signin-dark.png#only-dark)
    ![Add storage location: the sign-in step after a successful test.](assets/screenshots/storage/add-signin-light.png#only-light)

4. **Folder:** pick an empty folder or create one with **New folder**. BombVault makes one folder per section in it.
5. **Protection:** switch on **Delete protection (append-only)** only if the far side really refuses deletes. See [Delete protection](delete-protection.md).
6. **For which sections:** tick the sections that back up here, then save.

If you already have backups, the first copy takes all the older ones to the new place too. Full examples: [Backblaze B2](example-backblaze.md) and [a rest-server you run yourself](example-rest-server.md).

## Which place suits {#kinds}

| Kind | Examples | Good to know |
|---|---|---|
| **Local folder** | A second disk, a mounted NFS share | Does not survive a fire |
| **NAS or server** | rest-server, Hetzner Storage Box, SFTP, SMB, WebDAV | A rest-server can refuse deletes |
| **S3 service** | Backblaze B2, Wasabi, Cloudflare R2, Hetzner, Amazon S3, or a server of your own such as Garage | Fast, and you pay for what you use |
| **Cloud storage** | OneDrive, Google Drive, Dropbox, pCloud, Nextcloud | Slows down under many requests, cannot refuse deletes |
| **From your group** | A paired BombVault | See [Receiving server](receiver.md#receiving-server) |

For anything else, **Own rclone configuration** takes remotes pasted from an `rclone.conf`. You can delete a remote there once nothing uses it.

## Notes per service {#service-notes}

| Service | What to know |
|---|---|
| **SFTP, Storage Box** | **Add key** installs BombVault's key with your account password, which is used once and not stored. BombVault remembers the server's fingerprint and refuses a different one later. |
| **S3 with a key for one bucket** | Type the bucket's name into **Bucket**. |
| **S3 addresses** | Paste an address with the bucket on it and BombVault splits it. IDrive e2 needs the endpoint from its dashboard. |
| **Google Drive, OneDrive** | Pruned data skips the trash, where it would use up your quota. A Google shared drive goes under **More settings**. |
| **SMB** | If the server does not list its shares, type the name into **Share**. |
| **WebDAV, Nextcloud, ownCloud, OpenCloud** | The server address is enough, such as `https://cloud.example.com`. BombVault finds the WebDAV path itself. If the cloud runs in a folder of the server, enter the full WebDAV address. For Nextcloud that is `https://example.com/cloud/remote.php/dav/files/USER/` with your user name at the end. |
| **FTP** | Choose the **Encryption** the server offers. |
| **NFS** | Mount it on the host and add it as **Local folder**. |
| **Own certificate** | Put the PEM file into `/config/certs` (`appdata/bombvault/certs` on Unraid). No restart needed. |

!!! warning "Do not mount an SMB share for this"
    Do not add a share from Windows or a NAS as **Local folder**. restic, the program behind the backups, advises against it. Use the **SMB** tile under **NAS or server**. It needs no mount.

## Change a saved sign-in {#sign-ins}

![The Sign-ins card: each saved sign-in with what uses it, and the star on the default.](assets/screenshots/storage/signins-dark.png#only-dark)
![The Sign-ins card: each saved sign-in with what uses it, and the star on the default.](assets/screenshots/storage/signins-light.png#only-light)

The **Sign-ins** card holds the keys of S3 services and rest-servers. One sign-in can serve several locations.

- **Edit** changes it for all of them. **Test** tries it first.
- The star marks the default. BombVault uses it wherever you picked no other sign-in.
- You can remove a sign-in only when nothing uses it.

You change the sign-ins for SMB, WebDAV, SFTP and cloud drives on the location's page. Click **Change** in the **Connection** card there.

What you can do with a location afterwards is under [Manage a storage location](manage-storage.md).
