# Restore a disk image with restic

You can write a [disk image](desktop-images.md) back with `restic`, `tar` and `dd`, on Linux or Windows, also when BombVault is gone. If you still have BombVault, [Write back](desktop-images.md#write-back) is easier, because it can grow partitions and repair the start.

!!! danger "The target disk is overwritten"
    Check the disk's name and size twice before you write.

## Restore on Linux {#linux}

Start the computer with a Linux live system, a Linux that runs straight from a USB stick. Open a terminal there as root. On Ubuntu and Debian, install the programs you need with `apt update && apt install -y restic jq gdisk parted cifs-utils`. The target disk must be at least as big as the original.

1. Create a file with the restic password from the [recovery kit](recovery-kit.md):

    ```sh
    echo '<password>' > /root/restic-password
    export RESTIC_PASSWORD_FILE=/root/restic-password
    ```

    The kit also names the place of your images and the sign-in for it. Run only the lines that fit that place, with your own values:

    ```sh
    # Folder on a connected disk
    export RESTIC_REPOSITORY=/mnt/backup/images

    # Network share
    mkdir -p /mnt/backup
    mount -t cifs //192.168.1.10/backups /mnt/backup -o username=<user>
    export RESTIC_REPOSITORY=/mnt/backup/images

    # rest-server
    export RESTIC_REST_USERNAME=<user> RESTIC_REST_PASSWORD=<password>
    export RESTIC_REPOSITORY=rest:http://192.168.1.10:8000/bombvault/images

    # S3
    export AWS_ACCESS_KEY_ID=<key> AWS_SECRET_ACCESS_KEY=<secret>
    export RESTIC_REPOSITORY=s3:https://s3.example.com/bucket/images
    ```

2. Find the snapshot. Take the newest one with a tag that starts with `disk:`, not `disk-partial:`:

    ```sh
    restic snapshots
    restic ls <snapshot> /
    ```

    Put the ID from the first column in place of `<snapshot>`. `restic ls` shows a folder per disk, for example `/SNA`. Repeat the next steps for each disk.

3. Check that the target is big enough. `lsblk` on its own lists all disks. Put yours in place of `/dev/sdX`. The number under `SIZE` must not be smaller than the number from the first line:

    ```sh
    restic dump <snapshot> /SNA/bombvault-disk.json | jq .size
    lsblk -b -d -o NAME,SIZE,MODEL /dev/sdX
    ```

4. Write the image:

    ```sh
    restic dump <snapshot> /SNA/seg | tar -xO | dd of=/dev/sdX bs=4M conv=fsync status=progress
    ```

5. Read the new partition table:

    ```sh
    partprobe /dev/sdX
    sgdisk -p /dev/sdX
    ```

6. Remove the stick and start the computer from the disk.

To write into a file instead, for example for a virtual machine:

```sh
truncate -s <size> disk.img
restic dump <snapshot> /SNA/seg | tar -xO | dd of=disk.img bs=4M conv=notrunc,sparse
```

## Restore on Windows {#windows}

The Linux way above is the best choice for a Windows disk too.

To do it on Windows, you need `restic.exe` from [restic.net](https://restic.net). You cannot write to the disk that Windows is running from. So connect the target disk to a second computer, or start from a USB stick with Windows PE, a small Windows for repairs.

1. Save this as `write-disk.ps1`. It writes the image to the disk:

    ```powershell
    param([Parameter(Mandatory)][string]$Target)
    $in = [Console]::OpenStandardInput()
    $out = New-Object System.IO.FileStream($Target, [IO.FileMode]::OpenOrCreate, [IO.FileAccess]::Write, [IO.FileShare]::ReadWrite, 4096, [IO.FileOptions]::WriteThrough)
    $buf = New-Object byte[] (4MB)
    $total = 0L
    while ($true) {
        $n = 0
        while ($n -lt $buf.Length) {
            $r = $in.Read($buf, $n, $buf.Length - $n)
            if ($r -le 0) { break }
            $n += $r
        }
        if ($n -eq 0) { break }
        $out.Write($buf, 0, $n)
        $total += $n
        if ($n -lt $buf.Length) { break }
    }
    $out.Flush()
    $out.Dispose()
    [Console]::Error.WriteLine("wrote $total bytes to $Target")
    ```

2. Open the Command Prompt as administrator and use `cd /d <folder>` to go to the folder with `restic.exe` and `write-disk.ps1`. Do not use PowerShell, it would damage the data on the way. Put in your storage location and password file and find the snapshot as on Linux:

    ```bat
    set RESTIC_REPOSITORY=D:\backup\images
    set RESTIC_PASSWORD_FILE=C:\restic-password.txt
    restic snapshots
    restic ls <snapshot> /
    ```

3. List the disks and find your target disk by its size:

    ```bat
    diskpart
    list disk
    ```

4. Empty the target disk. Put its number in place of `2`, because `clean` erases the selected disk at once and without asking:

    ```bat
    select disk 2
    clean
    exit
    ```

5. Write the image. Put the number of your disk in `PhysicalDrive2` as well:

    ```bat
    restic dump <snapshot> /SNA/seg | tar -xOf - | powershell -NoProfile -ExecutionPolicy Bypass -File write-disk.ps1 -Target \\.\PhysicalDrive2
    ```

6. Open `diskpart` again and run `rescan`.

## Bigger or second disk {#bigger-disk}

- **Bigger disk:** the extra space is unallocated at first. On Linux, run `sgdisk -e /dev/sdX`, then grow the last partition, for example with `growpart` and `resize2fs`. On Windows, use Disk Management.
- **Copy beside the original:** both disks have the same IDs, so Windows takes the second one offline. Run `sgdisk -G /dev/sdX` before you attach both to one computer. Do not do this to a disk you want to start Windows from, because the start entries use the old IDs.

## What is in the snapshot {#layout}

```text
/bombvault-disks.json            the disks of the set
/<disk>/bombvault-disk.json      size and segment size of this disk
/<disk>/layout/head.bin          the first 34 sectors, with the partition table
/<disk>/layout/tail.bin          the last 33 sectors, with the backup GPT
/<disk>/layout/layout.json       partitions as BombVault read them
/<disk>/seg/000/00000000         segment 0 of the disk
/<disk>/seg/000/00000001         segment 1, and so on
```

- `<disk>` is the disk's serial number. There is one folder per disk.
- The segments in name order are the whole disk, partition table included. A segment is 8 MiB on disks up to 512 GiB and larger above that.
- Space the file systems did not use comes back as zeros.
