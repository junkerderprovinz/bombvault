# BombVault

![The overview: the status head, what needs you, the protection of each section and the storage locations.](assets/screenshots/overview/home-dark.png#only-dark)
![The overview: the status head, what needs you, the protection of each section and the storage locations.](assets/screenshots/overview/home-light.png#only-light)

BombVault backs up your server and brings it back: Docker containers, KVM virtual machines, folders, ZFS datasets and the Unraid flash drive. It runs as one Docker container on Unraid, TrueNAS SCALE, ZimaOS or any other Docker host, and you use it in the browser. Backups go through [restic](https://restic.net), so they are encrypted, incremental and deduplicated.

## Where to start {#quick-start}

- **New here?** [Install BombVault](getting-started.md), then run your [first backup](first-backup.md).
- **Need something back?** Go to [Restore](restore.md). If the whole server is gone, go to the [Emergency wizard](emergency.md).
- **Want a second copy elsewhere?** [Add a storage location](storage-locations.md).
- **Something is not working?** [Troubleshooting](troubleshooting.md) lists the usual causes.
- **Like to follow along?** The [worked examples](guides.md) go through real jobs with names and numbers.

## What it backs up {#what-bombvault-protects}

| Section | What is saved |
|---|---|
| **Containers** | The appdata folder and the container definition: image, variables, ports, labels, volumes. |
| **VMs** | Disk images, XML definition and UEFI NVRAM, read over SSH. |
| **Flash** | The whole Unraid USB flash (`/boot`): license, array config, shares, network, plugins. |
| **Folders** | Any folder on the server. |
| **ZFS datasets** | A dataset with every dataset below it, read from one snapshot. |
| **Self-backup** | BombVault's own settings and sign-ins. |

Each container, VM, folder set or dataset is an **entry** with a page of its own. More words are explained in the [glossary](glossary.md).

## What a restore gives you {#restore-is-the-star}

A container comes back in the Docker tab with its image, settings and data. A VM comes back in the VM Manager with its disks and NVRAM, even if it was deleted. By default the backup lands next to the original, and nothing changes on the original. **Replace original** backs up the current state first, so you can go back.

!!! warning "Keep two things in mind"
    - **Save your recovery kit.** Without the key, your login password or the kit, nobody can open the encrypted backups. See [Recovery kit](recovery-kit.md).
    - **Keep the web interface private.** Through the Docker socket and SSH, whoever opens it effectively has root on the host. Set a login password and keep the port off the internet. See [Security](security.md).

## How it works {#how-it-works}

```
Browser --HTTPS--> BombVault container
                   |- /var/run/docker.sock  -> stops, inspects and recreates containers
                   |- qemu+ssh://host       -> VMs, over SSH
                   |- /mnt/ -> /host/user   -> appdata, VM disks and local backups
                   |- /boot/ -> /host/boot  -> Unraid flash
                   |- /config               -> BombVault's own settings
                   '- storage locations     -> restic repositories, local or remote
```

## Credits {#credits}

- [VolumeVault](https://github.com/Darkdragon14/VolumeVault) by [@Darkdragon14](https://github.com/Darkdragon14) (Apache-2.0) gave BombVault its starting idea: one-click backup and automatic reinstall of Docker containers.
- [restic](https://restic.net/) is the backup engine, and [rclone](https://rclone.org/) provides the cloud backends.
- The list of [Mackup](https://github.com/lra/mackup) (GPL-3.0) tells the desktop app where programs on Linux and macOS keep their settings.
- Most button glyphs come from the free Core Solid set by [Streamline](https://streamlinehq.com) ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), [source](https://github.com/webalys-hq/streamline-vectors)). The others come from Font Awesome Free, Material Design Icons, Simple Icons and Tabler Icons, or were drawn for the project.

## License {#license}

Copyright (C) 2026 Junker der Provinz. BombVault is free software under the [GNU Affero General Public License v3.0](https://github.com/junkerderprovinz/bombvault/blob/main/LICENSE). You may run, study, share and change it. If you distribute it, or run a changed version as a network service, you must publish your source under the same license and keep the copyright and attribution notices.

The name "BombVault", its logo and its branding are not covered by the license. A fork needs a name and branding of its own.

## Links {#links}

- [Source code](https://github.com/junkerderprovinz/bombvault) and [issues](https://github.com/junkerderprovinz/bombvault/issues)
- [Unraid support thread](https://forums.unraid.net/topic/199509-support-junkerderprovinz-bombvault/)
