# Find a file

Use this when you know a file's name but not where it was.

1. Open **Restore**.
2. Type the name into **Find a file** and click **Search**.

    ![The Find a file card with two files found and the backups that hold each.](assets/screenshots/restore/find-file-dark.png#only-dark)
    ![The Find a file card with two files found and the backups that hold each.](assets/screenshots/restore/find-file-light.png#only-light)

3. Click a backup in the results. The restore window opens with the file ticked.

| You type | It finds |
|---|---|
| `invoice` | Every name that contains it, such as `Invoice-2024.pdf` |
| `*.pdf` | Every PDF. With `*` or `?` the pattern must match the whole name. |

Type only the name, without a folder. A search lists the first 200 files. A backup marked **unchanged** holds the same file as the one before it.

## What is searched {#scope}

Containers, folder sets, ZFS datasets and the flash drive are searched. VMs are not, because their disks are saved whole. The self-backup and other servers' backups are left out as well.

BombVault reads the places on your server and in your network. Switch on **Also search off-site places** to add S3, B2 or SFTP. That can take long, and some providers charge for the download.

A place marked **could not be read** says why in its (i). The others are still searched.
