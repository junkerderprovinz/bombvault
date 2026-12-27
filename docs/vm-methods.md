# How VMs are backed up

Open a VM under **Backups**, then **Settings**. The **VM** card holds the choices.

## Pick a method {#per-vm-method}

| Method | What happens | Needs |
|---|---|---|
| **Graceful (shutdown)** | The VM shuts down, is backed up and starts again. The default, always consistent. | A guest that shuts down within 10 minutes |
| **Live snapshot** | The VM keeps running. | Its disk on `/mnt/cache` or `/mnt/diskX`, not `/mnt/user`. The qemu guest agent makes it cleaner. |

BombVault never forces a VM off. If the guest does not shut down, the backup fails and says so. If a live snapshot is not possible, it fails too, and the VM keeps running.

## Read only what changed {#changed-blocks}

**Changed blocks only** makes backups of large VMs fast. The first run reads everything, later ones only what changed. Every backup is still complete.

It needs:

- qcow2 disks. Unraid creates raw ones by default.
- a VM that runs during the backup
- libvirt with the backup API, as on Unraid 7.3
- up to 4 GiB free under `/config`

If something is missing, BombVault uses the method above. The card says which way the last run took and why.

A restore gives you one flat qcow2 file with the same content, without Unraid snapshots. It needs room for each disk at full size, twice for qcow2.

!!! note "Checkpoints of other tools"
    If another tool left libvirt checkpoints on the VM, delete them before you restore it.

## What a backup leaves out {#left-out}

The run names these:

- **Disks passed through from outside**, such as a `lun` or network disk, and read-only disks. A plain block device makes the backup fail. ZFS zvols work.
- **The state of an emulated TPM.** Windows with BitLocker may then ask for its recovery key after a restore. Keep that key.

## Restoring a VM {#restore-fails}

- BombVault writes the disks first and the VM's settings last.
- If a restore fails after the disks changed, the VM stays off. Restore the same backup again.
- Snapshots made with `virsh` block a restore in place. Delete them first. [Unraid's snapshots](vm-snapshots.md) are fine.
- Thin disks stay thin. While one is being written, it can take its full size.
