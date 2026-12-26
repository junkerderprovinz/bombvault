# Settings

**Settings** are fifteen tiles. Each tile is a page of cards, and every change is written as you make it, with a short flash on the control, or a shake when the server refuses it. A few windows keep a **Save** button because saving them half-done would be unsafe, such as a sign-in or the login password. Explanations sit in the (i) bubbles beside each control.

Press `/` anywhere in the settings to search all of them, also by the names pages had in earlier versions. Ctrl+K (Cmd+K on a Mac) opens the quick search over all pages, settings and entries. The order of the tiles can be changed under **Look**. Where a column of tiles beside the page would squeeze it, as in a window about 1200 pixels wide, the tiles become a strip above the page that scrolls sideways. On a phone the tiles are a list, and each one opens a page of its own.

![Settings with the General tile open.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Settings with the General tile open.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

This page lists every tile and its cards, and links to the page that explains each one in depth.

## General {#general}

- **Sections** switches each section on or off: **Containers**, **VMs**, **Flash**, **Folders**, **ZFS datasets** and **Self-backup**. A section that is off is not backed up on any schedule, an entry's own plan included, and its entries do not count. **Back up now** still works. **Flash** shows on Unraid only.
    - **Automatic database dumps** applies to every container. Anything that affects one container is on its page. See [Database dumps](backups.md#database-dumps).

## Look {#look}

- **Appearance**: **Language** (42 languages), **Show speeds in** (**MB/s** or **Mbit/s**), **Theme** (**Dark**, **Light** or **System**) with **OLED** below it, which gives OLED and AMOLED screens true black while the dark theme shows, **Corners**, **Animation** (**Off**, **Subtle**, **Wild** or **Storm**), **Quiet notifications**, which hides success notices such as save confirmations, and **Order of the settings pages**, where you hold a tile and drag it into place, or use Alt and the arrow keys.
- **Labels**: how much of a control is shown, separately for **Buttons**, **Sidebar**, **Tabs** and **Bottom bar**: **Text**, **Text and symbol**, **Symbol**, or **Reactive**, which shows the symbol alone and slides the words in when you point at it. **Sidebar** affects the desktop layout only and **Bottom bar** the phone layout only.
- **Colors**: one **Accent color**, or **Rainbow Mode**, where each row of a list gets its own colour from a palette of eight. Rainbow Mode adds **Disco Mode**, where the colours glide slowly to the next one, **Reactive Mode**, where a row's colour shows only while you point at it, runs or is selected, **Colour Rotation** and the **Colour palette** itself. The wand at the start of the accent colors, **System color**, takes your device's own color: Material You in the Android app from Android 12 on, and the system color in Firefox and Safari. It shows only where the device has such a color.

BombVault keeps the look on the server. A browser that comes for the first time takes it over. **OLED** and **System color** are the exception: each device keeps them for itself, since they depend on its screen. When your system asks for less motion, that always wins over **Animation**.

## Notifications {#notifications}

**Notifications** with the summaries, **Report overdue backups** and the **Weekly digest**, and **Channels**, a list of Unraid, ntfy, Gotify, Discord, Slack, Matrix, email, Apprise, webhook and Healthchecks channels, each with its own switch, **Notify** and **Send test**. See [Notifications](notifications.md).

## Schedule {#schedule}

**Week**, **Full backup**, **Plans per section**, **Off-site copies per section**, **Scheduled entries**, **Order**, **Containers** and **Idle before backup**. See [Schedules](schedules.md).

## Storage locations {#storage-locations}

- The list of your storage locations, with **Add storage location**. A click opens a location's page, see [The page of a storage location](offsite-recovery.md#location-page).
    - **Also show in the sidebar** pins the Storage locations page to the sidebar.
- **Sign-ins**: the saved sign-ins with the default star, see [Sign-ins](offsite-recovery.md#sign-ins).
- **Storage locations per section**: the 3-2-1 flow, where every line is a switch, see [Defaults per section](offsite-recovery.md#placement-defaults).
- **Repositories**: repositories made for single entries, see [Placement per entry](offsite-recovery.md#placement).
- **How long to keep** shows **What the next run would remove**, per repository and per entry, before it happens. It changes nothing and locks nothing, so it answers even while a backup runs.
- **Off-site copies**: one row per section with **Test connection**, **Replicate now** and **Set up** or **Edit**, and **No off-site copies** while no section copies off-site, see [Off-site copies](offsite-recovery.md#off-site-copies).
- **Off-site bandwidth**: **Upload limit** and **Download limit** for every copy. 0 means unlimited.

The **Streaming** card, which lowers the upload limit while Plex, Jellyfin or Emby stream, sits on the Storage locations page itself.

## Restore {#restore}

- **Restore folders**: the **Default restore folder** for a restore into a folder, with **Subfolder per section** and an **Exception** per section. See [Where a restore into a folder goes](restore.md#folders).
- **Container registries**: sign-ins for private registries, such as a sponsor-gated `ghcr.io` image. A restore uses them to pull a missing image, and an update after the backup to check for a newer one. Public images are pulled without one. **Add registry** offers public registries, self-hosted ones, those at a cloud provider and **Other registry** for any address.
- **For emergencies**: **Download recovery kit**, which needs a login password. See [Recovery kit](offsite-recovery.md#recovery-kit).
    - A link to the **Restore** page.

## Verify {#verify}

- **Check backups**: the result of the last `restic check` per section, with **Unlock** and **Prune** under **More** in each row. **Unlock** clears a stale lock and leaves one that is still being refreshed, and **Prune** applies the keep rules on demand.
- **Automatic checks**: the scheduled restore check with its **Data sample** and test targets, **Start test**, which also restores one container into an isolated copy and starts it, the **Scheduled off-site DR drill** and **Check delete protection**, the scheduled tamper test. See [DR drills](offsite-recovery.md#dr-drills) and [Tamper test](offsite-recovery.md#tamper-test).
- **Anomalies**: detection, sensitivity and which findings send a message. See [Anomalies](anomalies.md).

## Snapshots {#snapshots}

- **Snapshot schedules** take snapshots of a ZFS dataset, a btrfs subvolume or a VM and keep the newest ones. A schedule only removes snapshots it took itself, and never one you hold or have renamed.
- A link to the **Snapshots** page, which lists every ZFS, btrfs and VM snapshot on the server, including those of other tools. There you take, rename, hold and delete them. A snapshot stays on the same disk as the data and is lost with it, so it does not replace a backup.
    - **Also show in the sidebar** pins the Snapshots page to the sidebar.

## Instances {#instances}

- **Multiple servers** switches on the parts of a group: **Instances**, the page with a card for every member, **Receiver** and **Pull**. See [Instances and roles](offsite-recovery.md#roles).
    - A link to the Instances page, with the parts that are on.
    - **Also show in the sidebar** pins the Instances page to the sidebar.

## Security {#security}

The **Sign-in** card:

- **Password**: the login password, of any length. Below 12 characters the page suggests a longer one. Changing or clearing it asks for the current one and, with two-factor authentication on, the code.
- **Two-factor authentication**: a code from an authenticator app on top of the password, with eight recovery codes shown once.
- **Passkeys**: sign in with a key on your phone, laptop or security stick. They need a real domain name and a certificate the browser trusts.
- With a password set, **Require sign-in** can be turned off, so everyone on your network opens BombVault without it. What it keeps stays encrypted.
- **Address of this instance**: where you open this instance, such as `https://bombvault.example.com`. Passkeys and sign-in services go by it.

The **Encryption** card:

- Whether the password encrypts what BombVault keeps itself, and the recovery codes that open it on another machine. See [One password for everything](configuration.md#one-password).
- **Encrypt backups**, on by default.
- **Open backups with your password**, on by default: after a total loss your password is enough to get at the backups. The card says which storage locations still wait for it. See [Opening backups with the password](configuration.md#password-opens-backups).
- **Recovery kit**: **Open** leads to **Settings, Restore**, where you download it.

Several things need a login password, such as the recovery kit and key deposits. See [Security model](configuration.md#security-model).

## Pairing {#pairing}

**Pairing** with the step cards and **Generate phrase** or **Enter phrase**. Once BombVault is on a phrase, the **This instance** card holds its name, **Show phrase** and **Change**, and the same words bring your instances, your phones and the other apps of the family in. **Leave group** takes BombVault out of the group, and the pairing with your other devices and apps ends. Below it come the devices that wait for **Approve**, the members as the cards of the Instances page, the other apps of the group with a switch for every permission between the apps and **Give backups back to apps**, and the **Relay** card with its three forms and **What the relay sees**. See [Pairing instances](offsite-recovery.md#pairing) and [Other apps in the group](offsite-recovery.md#fortress).

## Integrations {#integrations}

- **MCP server**: keys for AI assistants, **Choose a client** and each key's log. See [MCP server](mcp.md).
- **API tokens**: named tokens for scripts and dashboards. See [Tokens](api.md#tokens).
- **Services**: **Home Assistant** over MQTT, **Find on the network** (mDNS as `bombvault.local`) and **Expose /metrics** for Prometheus, with a **Scrape token (optional)**. See [Home Assistant](api.md#home-assistant) and [Find BombVault on the network](api.md#mdns).
- **Dashboard widget**: a read-only token and an address for any dashboard that shows an iframe, such as Homepage or Heimdall, with just the live activity log. See [Dashboard widget](api.md#dashboard-widget).
- **Host SSH**: BombVault's public key and **Test connection**, for VM and ZFS dataset backups and Unraid notifications. See the [VM backup guide](vm-backup-ssh-setup.md).

## Apps {#apps}

- **Android app**: the APK for the release your server runs with a QR code, and the F-Droid listing. See [Android app](android.md#install).
- **ParleyPort**: the relay container with its Unraid template and the Docker command that starts it.
- **TollRoll**: one tile on the Unraid Dashboard for BombVault and the other apps of your group. Install it from Community Applications and let it join the group. It reads the apps through the group and needs no token. See [Other apps in the group](offsite-recovery.md#fortress).

## System {#system}

- **Automatic backups**: BombVault backs up its own settings every day at 03:00 and keeps the last seven files. The card changes the days, the time, the number and the folder. **Export settings** and **Import settings** do the same by hand: your whole configuration as a portable JSON file, with or without the credentials. Import shows **This file contains** first and leaves out links to storage locations that are gone. With a login password set, the file is locked with it, and the **Credentials** switch decides whether they go along. See [Portable settings](configuration.md#portable-settings-export-and-import).
- **Performance**: **CPU threads**, **Cache size limit** for restic's cache under `/config`, and **Memory limit per backup**, a soft limit that makes a large backup slow down instead of being killed for running out of memory.

## Info {#info}

- **Version**: BombVault's version and where its updates stand. **Check for updates** asks GitHub for the newest release. **What's new** counts the changes you have not seen yet and opens a window that lists them. While a newer release waits, it shows that release's notes instead, and **How to update** opens [Update](getting-started.md#update).
- **Components**: rclone, restic and GlimStone, with the versions this release ships. Each number opens its project's newest release.
- **Help**: **Manual** opens this documentation, and **Bug report** downloads a redacted ZIP for a GitHub issue. It needs a login password.
- **About**: the project, its licence and how to reach the author.
