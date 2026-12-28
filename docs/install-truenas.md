# Install on TrueNAS SCALE

There are two ways. Take the custom app if you want ZFS dataset backups.

## From the catalog {#catalog}

Open **Apps > Discover Apps**, search for BombVault and install it. This app cannot back up ZFS datasets, because the catalog does not allow the mount setting they need.

## As a custom app {#custom-app}

1. Open **Apps > Discover Apps**, then **Install via YAML** in the menu beside **Custom App**.
2. Paste this and put your pool in place of `tank`:

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        hostname: bombvault
        restart: unless-stopped
        cap_drop: [ALL]
        cap_add: [CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETPCAP, SETUID, SYS_CHROOT]
        environment:
          PLATFORM: truenas
          TZ: Europe/Berlin # your time zone, for the plans
          HOST_SOURCE_ROOT: /mnt/tank
          HOST_MOUNT_ROOT: /mnt/tank
          # For VM backups:
          # LIBVIRT_URI: qemu+ssh://root@<truenas-ip>/system?socket=/run/truenas_libvirt/libvirt-sock
        volumes:
          - /mnt/tank/apps/bombvault:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - type: bind
            source: /mnt/tank
            target: /mnt/tank
            bind:
              propagation: rslave
        ports:
          - "30624:3443"
    ```

3. Open `https://<truenas-ip>:30624/`.

Keep all seven rights under `cap_add`. VM backups fail without `SETPCAP`. Without `SYS_CHROOT`, the backup leaves out Docker volumes outside Host Data. BombVault then also cannot read containers from a ZFS snapshot, so they stay [stopped for the whole backup](stop-containers.md#snapshot-instead-of-stop).

## Before you rely on it {#data}

!!! warning "Data in an ixVolume is not backed up"
    An app with ixVolume storage keeps its data under `/mnt/.ix-apps`, which BombVault cannot reach. It then saves only the app's definition and names the folders it left out. Set the storage to **Host Path** for every app whose data you want backed up. Pick a folder in the pool you gave BombVault, so below `/mnt/tank` in the example above.

## VMs and ZFS datasets {#ssh}

BombVault reaches TrueNAS over SSH as root.

1. Turn on the SSH service under **System > Services**.
2. Copy the public key from **Settings > Integrations > Host SSH** in BombVault.
3. Add it to the root user under **Credentials > Users**.
4. For VMs, also remove the `# ` before `LIBVIRT_URI` in the YAML above and put in the IP address of your TrueNAS.

More on this: [VMs on TrueNAS](vm-truenas.md) and [ZFS datasets on TrueNAS](zfs-datasets.md#truenas). A [replica](zfs-replica.md) uses a key of its own, which its dialog shows.

## Restoring an app {#restore}

- **A deleted app:** reinstall it in TrueNAS under the same name first, then restore its data in BombVault. Before that, the restore does not start and says that the app's network is missing.
- **A copy:** if you choose **Next to the original** when you restore, the copy runs as a normal Docker container. TrueNAS does not list it on the **Apps** page.
- **A database dump:** if the database's data folder is a dataset of its own, BombVault copies the old data to a folder beside it during the [import](database-dumps.md#import). Make sure the parent dataset has enough free space. Otherwise the import does not start.

What else differs from Unraid is under [Install with Docker](install-docker.md#differences).
