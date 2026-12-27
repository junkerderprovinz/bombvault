# VMs on TrueNAS

## Set it up {#truenas-socket}

1. Turn on the SSH service under **System > Services**.
2. Copy the public key from **Settings > Integrations > Host SSH** in BombVault. Add it to **root** under **Credentials > Users**.
3. Set `LIBVIRT_URI` in the app's YAML, with the address of your TrueNAS:

    ```sh
    LIBVIRT_URI=qemu+ssh://root@192.168.1.30/system?socket=/run/truenas_libvirt/libvirt-sock
    ```

4. Give the app the `SETPCAP` capability. The [YAML for TrueNAS](install-truenas.md#custom-app) has it.
5. Click **Test connection** under **Settings > Integrations > Host SSH**.

You need no `LIBVIRT_HOST`, `LIBVIRT_SSH_USER` or `LIBVIRT_SSH_PORT`. BombVault takes them from the address. For another user than root, use an admin account with sudo. ZFS datasets then need [more rights](zfs-datasets.md#truenas).

!!! warning "TrueNAS expects its own tools"
    BombVault changes VMs with `virsh`, past the TrueNAS interface. TrueNAS may overwrite such a change later.

## Disks on zvols {#truenas-zvols}

BombVault takes a ZFS snapshot, reads the disk from it and removes the snapshot. Unchanged blocks are not stored again.

Before a restore overwrites a zvol, BombVault takes a snapshot `<dataset>@bombvault-before-restore-<time>`. Remove it with `zfs destroy` once the VM works.

- **Export VM** leaves zvols out.
- **On another server**, a restore needs a target pool. The window has no field for it. Use the parameter `zvolPool` of `POST /api/foreign/restore`.

## TPM {#truenas-vtpm}

The state of an emulated TPM, as Windows 11 guests have it, is not in the backup. The run says so. Keep the BitLocker recovery key.

## Names {#truenas-names}

TrueNAS gives VMs internal names, such as `1_debian`, or a UUID on TrueNAS 26. The list shows the name you chose. If TrueNAS 26 creates a VM again, it counts as a new entry.
