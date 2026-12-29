# Disk images

An image holds a whole disk with all its partitions, so you can bring back a computer that no longer starts. This works with the [desktop app](desktop.md#install) on Windows and Linux. On Linux, use the AppImage, because the Flatpak cannot take images.

## Take an image {#images}

1. Open the desktop app on the computer you want to back up, and there **Backup > Images**.
2. Click **Set it up** once. BombVault installs a small helper, because reading a disk needs administrator rights.
3. Pick the disks and set a plan.

After the first image, only changed blocks are stored. A run waits while the computer is on battery.

On Windows, only an administrator can set up the helper.

## Make a rescue stick {#rescue}

Under **Backup > Images**, click **BombVault Rescue** in the **Rescue stick** card. The app downloads it and writes it to a USB stick or saves it as an ISO file. Everything on the stick is erased. Do this before you need it.

A computer started from the stick can write an image back to its own system disk, or copy single files out. It finds your backups with your [recovery kit](recovery-kit.md) file. With a [key keeper](key-keeper.md), the twelve words of your [group](pairing.md) and a recovery code of the server work too. You can also point it at a local disk, SMB, a rest-server or S3.

Secure Boot can stay on. Turn it off only to restore a ZFS pool, and on again afterwards.

## Write an image back {#write-back}

1. Click **Write back** on the image.
2. Pick the target disk: the original, a new one or a bigger one.
3. Check the partitions and read the plan.
4. Start it and confirm.

!!! danger "The target disk is overwritten"
    Check its name and size.

- The disk your running system uses can be written only from the rescue stick.
- On a bigger disk, the system partition grows. BombVault then repairs the start.
- You can also write back a single partition.
- If your Linux is spread over several disks (LVM or RAID), pick a target for each one. If it is encrypted with LUKS, enter its passphrase.

Without BombVault, use [restic, tar and dd](restore-images-with-restic.md).

## Test an image {#check}

**Check image** reads it back and checks the partition table, a sample of blocks and the boot files. **Start test** starts it as a temporary VM on your server and keeps a picture of the screen.
