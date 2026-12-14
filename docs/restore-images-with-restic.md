# Restore a disk image with restic

A disk image from the desktop app or the rescue stick is an ordinary restic snapshot. You can write it back to a disk with `restic`, `tar` and `dd`, without BombVault. This page shows how, for a Linux computer and for Windows. It also works if BombVault is gone or you only have a shell.

The result is a copy of the disk as it was imaged: partition table, boot partition, system partition and data. Blocks the file systems did not use were not stored and come back as zeros. [Write back](desktop.md#write-back) in BombVault does more: it can move partitions, grow the system partition onto a bigger disk and repair the start. With the steps here you do that yourself, see [Bigger or second disk](#bigger-disk).

## What is in the snapshot {#layout}

An image is one restic snapshot, tagged `disk:` followed by the number of the image set. Its root looks like this:

```text
/bombvault-disks.json            the disks of the set
/<disk>/bombvault-disk.json      size and segment size of this disk
/<disk>/layout/head.bin          the first 34 sectors, with the partition table
/<disk>/layout/tail.bin          the last 33 sectors, with the backup GPT
/<disk>/layout/layout.json       partitions as BombVault read them
/<disk>/seg/000/00000000         segment 0 of the disk
/<disk>/seg/000/00000001         segment 1, and so on
```

The folder `<disk>` is named after the disk's serial number. A set with several disks has one such folder per disk.

- Each disk is one stream. The segments are consecutive slices of the whole disk, `segment` bytes each (8 MiB for disks up to 512 GiB, more for bigger ones), the last one possibly shorter. Put together in file name order, they are the raw disk.
- The partition table is in the stream. The first and the last segment hold the table and its backup copy, so you need no separate `sgdisk` step. `head.bin` and `tail.bin` are only copies of those regions.
- Gaps are zeros. Unused blocks were left out. restic hands them back as zeros, so reading the segments gives the full disk size.
- The manifest is optional. `bombvault-disk.json` holds the disk size. Everything else the restore needs is the file names.

## Restore on Linux {#linux}

Start a Linux live system, or the rescue stick's shell, and install `restic` and `tar` if they are missing. The target disk must be at least as big as the disk in the image. Everything on it is overwritten.

1. Point restic at the repository and give it the repository password. The repository can be a folder, `sftp:`, `rest:`, `s3:` or anything else restic reads:

    ```sh
    export RESTIC_REPOSITORY=/mnt/backup/images
    export RESTIC_PASSWORD_FILE=/root/restic-password
    ```

2. Find the snapshot. Image snapshots carry a tag that starts with `disk:`. Take the newest one that is not tagged `disk-partial:` and note its ID:

    ```sh
    restic snapshots
    restic ls <snapshot> /
    ```

    `restic ls` shows the disk folders, for example `/SNA`. With more than one disk, repeat the next steps for each folder and each target disk.

3. Read the disk size, then check the target disk is not smaller. Replace `/dev/sdX` with the target. `lsblk` lists the disks, so check the name twice:

    ```sh
    restic dump <snapshot> /SNA/bombvault-disk.json | jq .size
    lsblk -b -d -o NAME,SIZE,MODEL /dev/sdX
    ```

4. Write the segments to the disk. `restic dump` of a folder streams a tar archive that lists the segments in order, and `tar -xO` prints their contents one after another:

    ```sh
    restic dump <snapshot> /SNA/seg | tar -xO | dd of=/dev/sdX bs=4M conv=fsync status=progress
    ```

5. Let the kernel read the new table and look at it:

    ```sh
    partprobe /dev/sdX
    sgdisk -p /dev/sdX
    ```

The disk now holds the same partitions as the image. Remove the stick and start the computer from the disk.

To write into a file instead, for example to start the image in a virtual machine, make it as big as the disk first and tell `dd` to leave it that size:

```sh
truncate -s <size> disk.img
restic dump <snapshot> /SNA/seg | tar -xO | dd of=disk.img bs=4M conv=notrunc,sparse
```

## Restore on Windows {#windows}

The sturdiest way to write a Windows disk is the Linux route above from a live stick or the BombVault rescue stick. Windows cannot get in the way of a raw write there.

Windows itself has `tar` since Windows 10, and `restic.exe` is a single file from [restic.net](https://restic.net). Windows has no `dd`, so a short PowerShell script writes the stream to the disk. Use a second computer or a boot into Windows setup or Windows PE for the target, because Windows refuses raw writes to a disk with mounted volumes.

1. Save this as `write-disk.ps1`. It reads standard input and writes whole 4 MiB blocks to the disk, which raw disk access needs:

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

2. Open an administrator Command Prompt. Not PowerShell, because PowerShell 5.1 damages binary data between two programs. Set the repository and find the snapshot:

    ```bat
    set RESTIC_REPOSITORY=D:\backup\images
    set RESTIC_PASSWORD_FILE=C:\restic-password.txt
    restic snapshots
    restic ls <snapshot> /
    ```

3. Find the number of the target disk and empty it. `clean` removes its partition table, which also lets Windows drop its hold on the old volumes. Check the disk number against its size in the list before you type it:

    ```bat
    diskpart
    list disk
    select disk 2
    clean
    exit
    ```

4. Write the segments to the disk:

    ```bat
    restic dump <snapshot> /SNA/seg | tar -xOf - | powershell -NoProfile -ExecutionPolicy Bypass -File write-disk.ps1 -Target \\.\PhysicalDrive2
    ```

5. Open `diskpart` again and run `rescan`, or reattach the disk. Windows then reads the new partition table.

## Bigger or second disk {#bigger-disk}

The image carries its partition table as it was, so a plain write has two consequences:

- A bigger target disk shows the extra space as unallocated, and the backup partition table still sits at the old end. On Linux, `sgdisk -e /dev/sdX` moves it to the end of the disk. Then grow the last partition and its file system with the tools of the system, for example `growpart` and `resize2fs`, or Disk Management on Windows.
- A copy next to the original has the same disk and partition GUIDs, and Windows puts the second disk offline for that reason. `sgdisk -G /dev/sdX` gives the copy new GUIDs. Do that before you attach both disks to one computer, and not on a disk you want to start Windows from without a repair, because the boot entries name the old GUIDs.

BombVault's own [write back](desktop.md#write-back) handles both cases and repairs the start of Windows, so it is the easier way when BombVault is still available.
