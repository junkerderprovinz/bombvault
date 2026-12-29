# VMs on TrueNAS

## Set it up {#truenas-socket}

1. In TrueNAS, turn on the SSH service under **System > Services**.
2. In BombVault, copy the public key from **Settings > Integrations > Host SSH**. Then edit the user **root** in TrueNAS under **Credentials > Users** and paste it into the field for the public SSH key.
3. In TrueNAS, open **Apps**, pick BombVault and click **Edit**. In the YAML, add this line with your TrueNAS IP under `environment:`, indented like the others there:

    ```yaml
    LIBVIRT_URI: qemu+ssh://root@192.168.1.30/system?socket=/run/truenas_libvirt/libvirt-sock
    ```

4. Give the app the `SETPCAP` capability. The [YAML for TrueNAS](install-truenas.md#custom-app) has it.
5. Click **Test connection** under **Settings > Integrations > Host SSH**.

You need no `LIBVIRT_HOST`, `LIBVIRT_SSH_USER` or `LIBVIRT_SSH_PORT`. BombVault takes them from the address. If you do not want to use root, take an admin account that may run commands as the administrator (`sudo`). ZFS datasets then need [more rights](zfs-datasets.md#truenas).

!!! warning "Check a restored VM in TrueNAS"
    BombVault restores VMs past the TrueNAS interface, and TrueNAS may overwrite the settings later. Open the VM in TrueNAS after a restore. If a setting is missing there, enter it again.

## Disks on zvols {#truenas-zvols}

TrueNAS usually stores the disks of VMs as zvols, volumes directly in ZFS instead of files. BombVault takes a ZFS snapshot, reads the disk from it and removes the snapshot. Only what has changed is stored.

Before a restore overwrites a zvol, BombVault takes a snapshot `<dataset>@bombvault-before-restore-<time>`. Remove it with `zfs destroy` once the VM works.

- **Export VM** leaves zvols out.
- **On another server**, the ZFS pool of the disks may not exist. When you restore the VM [from an old backup folder](restore-other-server.md#old-backup-folder), its row then lists the pools of this server. Pick the one the disks should go into. Their path inside the pool stays the same. If the server has only one pool, it is already selected.

## TPM {#truenas-vtpm}

The state of an emulated TPM, as Windows 11 guests have it, is not in the backup. The run says so. Keep the BitLocker recovery key.

## Names {#truenas-names}

TrueNAS gives VMs internal names, such as `1_debian`, or a UUID on TrueNAS 26. The list shows the name you chose. If TrueNAS 26 creates a VM again, it counts as a new entry.
