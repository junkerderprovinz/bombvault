# Install BombVault

## What you need {#requirements}

| Requirement | Details |
|---|---|
| **Unraid 6.12 or newer** | Or another Docker host, see [Generic Docker host](install-docker.md) and [TrueNAS SCALE](install-truenas.md). |
| **Room for the backups** | A folder on the array or a pool, a share, or a cloud service. |
| **VMs or ZFS datasets** (optional) | An SSH link to the host, see [VM backups](vm-backup-ssh-setup.md). |
| **Phone** (optional) | Android 10 or newer, see [Android app](android.md). |

## Install on Unraid {#install-on-unraid}

1. Open the **Apps** tab and search for **BombVault**.
2. Click **Install**, then **Apply**. You do not have to fill in anything.
3. Open `https://<your-unraid-ip>:3443` and accept the certificate warning. BombVault makes its own certificate.
4. Go on with your [first backup](first-backup.md).

The template mounts the Docker socket, the flash drive and `/mnt` for you.

??? tip "Without Community Applications"
    Go to **Docker > Add Container > Template repositories**, add `https://github.com/junkerderprovinz/unraid-apps`, then pick **BombVault** from the templates.

## Generic Docker host {#generic-docker-host}

A plain Docker host, ZimaOS, CasaOS, MOS, Synology and Proxmox are on [Install with Docker](install-docker.md).

## TrueNAS SCALE {#truenas}

The catalog app and the YAML with its `cap_add` list are on [Install on TrueNAS SCALE](install-truenas.md).

## Your key {#the-one-required-setting}

On the first start BombVault makes a 32-byte secret, the `APP_KEY`, and keeps it in `/config/app.key`. The password of your backups is derived from it, so keep the `/config` folder.

If you set `APP_KEY` yourself, BombVault takes it over on the first start, and you can remove the variable afterwards. If the variable and the file hold different keys, BombVault refuses to start and changes nothing.

!!! danger "Do not lose the key"
    Without the key, the recovery kit or a login password, encrypted backups are lost. Set a login password and [download the recovery kit](recovery-kit.md) as soon as the first backup is done.

## Update {#update}

Update when no backup or restore is running. Your settings and backups stay as they are.

- **Unraid:** on the **Docker** tab, click **Check for Updates**, then **apply update** beside BombVault.
- **Docker Compose:** run `docker compose pull`, then `docker compose up -d`, in the folder with your compose file.
- **TrueNAS SCALE, ZimaOS, CasaOS, MOS:** update the app on the host's app page.

**Settings > Info** tells you when a newer release is out. **What's new** shows its notes.

## Finding your way {#navigation}

![Settings as tiles, with the cards of the chosen tile beside them.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Settings as tiles, with the cards of the chosen tile beside them.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

| Page | What you do there |
|---|---|
| [Overview](overview.md) | See whether everything is backed up and what needs you. |
| [Anomalies](anomalies.md) | Check backups that look wrong. |
| [Backups](backups.md) | See every entry, start a backup, change its settings. |
| [Restore](restore.md) | Get something back. |
| [Storage locations](storage-locations.md) | Set where backups go. |
| [Instances](roles.md) | Look after paired servers. Shows once **Multiple servers** is on. |
| [Snapshots](snapshots.md) | See ZFS, btrfs and VM snapshots. Shows while VMs or ZFS datasets are on. |
| [Settings](settings.md) | Everything else, in fifteen tiles. |

- Changes save themselves. There is no Save button on the pages.
- The **(i)** beside a control explains it.
- Press `/` in the settings to search them. Ctrl+K (Cmd+K on a Mac) searches pages, settings and entries.
- On a phone, the bar at the bottom holds the four main pages and the gear opens the settings.

![The settings on a phone, with the bar at the bottom.](assets/screenshots/getting-started/phone-more-dark.png#only-dark)
![The settings on a phone, with the bar at the bottom.](assets/screenshots/getting-started/phone-more-light.png#only-light)
