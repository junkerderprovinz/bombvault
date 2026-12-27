<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/bombvault-banner-dark.png">
    <img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/bombvault-banner.png" alt="BombVault" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/junkerderprovinz/bombvault/actions/workflows/build.yml"><img src="https://img.shields.io/github/actions/workflow/status/junkerderprovinz/bombvault/build.yml?branch=main&label=Build&style=for-the-badge&logo=githubactions&logoColor=white" alt="Build" height="36"></a>&nbsp;
  <a href="https://github.com/junkerderprovinz/bombvault/actions/workflows/lint.yml"><img src="https://img.shields.io/github/actions/workflow/status/junkerderprovinz/bombvault/lint.yml?branch=main&label=Lint&style=for-the-badge&logo=githubactions&logoColor=white" alt="Lint" height="36"></a>&nbsp;
  <a href="https://hub.docker.com/r/junkerderprovinz/bombvault"><img src="https://img.shields.io/docker/pulls/junkerderprovinz/bombvault?style=for-the-badge&logo=docker&logoColor=white&label=Pulls&color=1d99f3" alt="Docker Pulls" height="36"></a>&nbsp;
  <a href="https://github.com/junkerderprovinz/bombvault/pkgs/container/bombvault"><img src="https://img.shields.io/badge/Arch-amd64%20%7C%20arm64-success?style=for-the-badge&logo=linux&logoColor=white" alt="Arch" height="36"></a>&nbsp;
  <a href="https://restic.net"><img src="https://img.shields.io/badge/Engine-restic-CE4844?style=for-the-badge&logoColor=white" alt="restic" height="36"></a>&nbsp;
  <a href="https://go.dev"><img src="https://img.shields.io/badge/Language-Go-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go" height="36"></a>&nbsp;
  <a href="https://react.dev"><img src="https://img.shields.io/badge/Framework-React-20232A?style=for-the-badge&logo=react&logoColor=61DAFB" alt="React" height="36"></a>&nbsp;
  <a href="https://wails.io"><img src="https://img.shields.io/badge/Desktop-Wails-DF0000?style=for-the-badge&logo=wails&logoColor=white" alt="Wails" height="36"></a>&nbsp;
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue?style=for-the-badge&logo=gnu&logoColor=white" alt="License: AGPL-3.0" height="36"></a>&nbsp;
  <a href="https://junkerderprovinz.github.io/bombvault/"><img src="https://img.shields.io/badge/Docs-online-526CFE?style=for-the-badge&logo=materialformkdocs&logoColor=white" alt="Documentation" height="36"></a>
</p>

<br>

<p align="center">
<b>Backs up everything, even itself.</b><br>
<br>
A backup tool that can't save its own skin is a hobby project. BombVault seals the containers, VMs,
datasets and folders on your server in a vault, along with your computers and the phone in your pocket.
Drop a backup, detonate a restore, and your containers and VMs come back already configured. Every
snapshot is deduplicated and encrypted with <a href="https://restic.net">restic</a> before it leaves the
box, and off-site copies can be append-only, which is a polite way of saying ransomware is welcome to
knock.
</p>

<br>

<!-- docs-button: written by scripts/gen_download_buttons.py -->
<p align="center">
  <a href="https://junkerderprovinz.github.io/bombvault/"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(-23.082,-20.153,1056.444,285.606))" alt="Read the documentation" width="200.773" height="54.278"></a>
</p>
<!-- /docs-button -->

<br>

<p><a id="table-of-contents" href="#table-of-contents"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/table-of-contents-dark.svg"><img src=".github/assets/sections/table-of-contents.svg" alt="Table of Contents" width="100%"></picture></a></p>

1. [Download](#1-download)
2. [Support](#2-support)
3. [Screenshots](#3-screenshots)
4. [What it does](#4-what-it-does)
5. [How it compares](#5-how-it-compares)
6. [Getting started](#6-getting-started)
7. [Documentation](#7-documentation)
8. [How AI is used here](#8-how-ai-is-used-here)

<br>

<p><a id="1-download" href="#1-download"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/1-download-dark.svg"><img src=".github/assets/sections/1-download.svg" alt="1. Download" width="100%"></picture></a></p>

<!-- download-buttons: written by scripts/gen_download_buttons.py -->
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/group-server-dark.svg"><img src=".github/assets/sections/group-server.svg" alt="Server" width="100%"></picture>
</p>
<p align="center">
  <a href="https://ca.unraid.net/apps/bombvault-06cz2zq1itlcy2"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(1059.918,-20.153,888.064,285.606))" alt="Install from Unraid&#x27;s Community Applications" width="168.773" height="54.278"></a>
  <a href="https://mos-official.net/apps.html?search=BombVault"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(1973.918,-20.153,888.064,285.606))" alt="Install from the MOS Hub" width="168.773" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/zimaos-apps#bombvault"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(2887.918,-20.153,888.064,285.606))" alt="Install from the ZimaOS and CasaOS store" width="168.773" height="54.278"></a>
  <a href="https://apps.truenas.com/catalog/bombvault_community/"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(3801.918,-20.153,888.064,285.606))" alt="Install from the TrueNAS app catalog" width="168.773" height="54.278"></a>
  <br>
  <a href="#proxmox-ve"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(4715.918,-20.153,888.064,285.606))" alt="Run it on Proxmox VE" width="168.773" height="54.278"></a>
  <a href="#synology"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(5629.918,-20.153,888.064,285.606))" alt="Run it on a Synology NAS" width="168.773" height="54.278"></a>
  <a href="#qnap"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(6543.918,-20.153,888.064,285.606))" alt="Run it on a QNAP NAS" width="168.773" height="54.278"></a>
  <a href="#ugreen"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(7457.918,-20.153,888.064,285.606))" alt="Run it on a UGREEN NAS" width="168.773" height="54.278"></a>
  <br>
  <a href="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/deploy/docker-compose.generic.yml"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(8371.918,-20.153,888.064,285.606))" alt="Download the docker-compose file" width="168.773" height="54.278"></a>
</p>
<br>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/group-desktop-dark.svg"><img src=".github/assets/sections/group-desktop.svg" alt="Desktop" width="100%"></picture>
</p>
<p align="center">
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-installer.exe"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(9285.918,-20.153,864.982,285.606))" alt="Download for Windows" width="164.387" height="54.278"></a><a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-arm64-installer.exe"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(10223,-20.153,480.865,285.606))" alt="Download for Windows on ARM" width="91.387" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(10729.918,-20.153,888.064,285.606))" alt="Download for macOS on Apple silicon or Intel" width="168.773" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-x86_64.AppImage"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(11643.918,-20.153,864.982,285.606))" alt="Download the AppImage" width="164.387" height="54.278"></a><a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-aarch64.AppImage"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(12581,-20.153,480.865,285.606))" alt="Download the AppImage for ARM" width="91.387" height="54.278"></a>
  <br>
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-amd64.flatpak"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(13087.918,-20.153,864.982,285.606))" alt="Download the Flatpak" width="164.387" height="54.278"></a><a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-arm64.flatpak"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(14025,-20.153,480.865,285.606))" alt="Download the Flatpak for ARM" width="91.387" height="54.278"></a>
</p>
<p align="center"><sub>* Flatpak keeps every app away from whole disks and administrator rights. That is why disk images, protected folders and the rescue stick only come with the AppImage.</sub></p>
<br>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/group-android-dark.svg"><img src=".github/assets/sections/group-android.svg" alt="Android" width="100%"></picture>
</p>
<p align="center">
  <a href="https://play.google.com/store/apps/details?id=bombvault.halleluja.design"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(14531.918,-20.153,888.064,285.606))" alt="Get it on Google Play" width="168.773" height="54.278"></a>
  <a href="https://f-droid.org/packages/bombvault.halleluja.design/"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(15445.918,-20.153,888.064,285.606))" alt="Get it on F-Droid" width="168.773" height="54.278"></a>
  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22bombvault.halleluja.design%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Fjunkerderprovinz%2Fbombvault%22%2C%22author%22%3A%22junkerderprovinz%22%2C%22name%22%3A%22BombVault%22%7D"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(16359.918,-20.153,888.064,285.606))" alt="Get it on Obtainium" width="168.773" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(17273.918,-20.153,888.064,285.606))" alt="Download the Android app" width="168.773" height="54.278"></a>
</p>
<br>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/group-works-with-dark.svg"><img src=".github/assets/sections/group-works-with.svg" alt="Works with" width="100%"></picture>
</p>
<p align="center">
  <a href="https://github.com/junkerderprovinz/parleyport"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(18187.918,-20.153,888.064,285.606))" alt="Get ParleyPort, the relay for apps that pair their instances" width="168.773" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/tollroll"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(19101.918,-20.153,888.064,285.606))" alt="Get TollRoll, the tile for the Unraid dashboard" width="168.773" height="54.278"></a>
</p>
<!-- /download-buttons -->

<br>

<p><a id="2-support" href="#2-support"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/2-support-dark.svg"><img src=".github/assets/sections/2-support.svg" alt="2. Support" width="100%"></picture></a></p>

<p align="center">
A one-knight job: I build it, keep it running, work through the issues and add what people ask for, until nothing is missing. It is free, with no accounts, no telemetry, no ads and no paid tier. No asterisk anywhere. Nothing readable ever leaves your own walls. Forged on evenings and weekends, with heart and stubbornness.
</p>

<p align="center">
If it has earned a place on your server or computer, toss a coin to your knight: it helps cover the costs and keeps the project alive. It also makes this knight's heart beat a little faster. Three ways below, whichever suits you.
</p>

<br>

<!-- give-buttons: written by scripts/gen_download_buttons.py -->
<p align="center">
  <a href="https://buymeacoffee.com/junkerderprovinz"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(20015.918,-20.153,888.064,285.606))" alt="Buy me a coffee" width="168.773" height="54.278"></a>
  <a href="https://www.paypal.com/donate/?hosted_button_id=76FVV52TKXTUS"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(20929.918,-20.153,888.064,285.606))" alt="PayPal" width="168.773" height="54.278"></a>
  <a href="https://junkerderprovinz.github.io/junkerderprovinz/"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(21843.918,-20.153,888.064,285.606))" alt="Donate with crypto" width="168.773" height="54.278"></a>
</p>
<!-- /give-buttons -->

<br>

<p><a id="3-screenshots" href="#3-screenshots"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/3-screenshots-dark.svg"><img src=".github/assets/sections/3-screenshots.svg" alt="3. Screenshots" width="100%"></picture></a></p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/dashboard.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/dashboard-light.png" alt="BombVault overview: whether everything is backed up, the protection of each section and the storage locations" width="100%"></picture><br>
  The overview tells you whether everything is backed up, when the next run starts and how full each storage location is.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/recovery.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/recovery-light.png" alt="BombVault Restore: one page to pick a section, an entry and a backup" width="100%"></picture><br>
  Restore is one page for everything: search for an entry, pick a backup and bring it back.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/containers.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/containers-light.png" alt="BombVault Backups: one list of every container, VM, folder set, flash drive and ZFS dataset" width="100%"></picture><br>
  Containers, VMs, folders, the flash drive and ZFS datasets share one list, each with its last ten runs.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/settings.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/settings-light.png" alt="BombVault Settings: fifteen tiles from General to Info" width="100%"></picture><br>
  Settings save as you change them, and a search finds the one you need.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/receiver.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/receiver-light.png" alt="BombVault Instances: a paired server as receiver, with a received off-site copy and an independent check" width="100%"></picture><br>
  Pair two servers and each can keep the other's off-site copy and check it on its own hardware.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/desktop.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/desktop-light.png" alt="BombVault on a computer: the folders Documents, Music, Pictures and Projects with their last runs, the image of the Windows disk and the rescue stick" width="100%"></picture><br>
  The desktop app backs up the folders of your Windows, Linux or Mac computer and waits in the tray.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/desktop-disks.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/desktop-disks-light.png" alt="A whole-disk image in the BombVault desktop app: the Windows disk with its partitions, the weekly schedule and how long images are kept" width="100%"></picture><br>
  On Windows and Linux it also saves whole disks as images, so the computer can start from them again.
</p>

<br><br>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/android.png"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/screenshots/android-light.png" alt="The Android app on three phones: the apps and folders it backs up, the overview with the last and the next backup, and the tab of a paired server" width="100%"></picture><br>
  The Android app backs up your phone by itself, and a paired server gets a tab of its own.
</p>

<br>

<p><a id="4-what-it-does" href="#4-what-it-does"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/4-what-it-does-dark.svg"><img src=".github/assets/sections/4-what-it-does.svg" alt="4. What it does" width="100%"></picture></a></p>

- **Backs up the whole server.** Containers with their appdata and definition, VMs with their disks, XML and NVRAM, the Unraid flash, any folder, ZFS datasets with their children, and BombVault's own settings. PostgreSQL, MySQL and MariaDB containers are dumped first. [Features](https://junkerderprovinz.github.io/bombvault/features/)
- **Backs up your phone too.** The Android app saves photos, folders and your apps with their data and permissions to any storage place, on a schedule or from a quick settings tile. Root works with Magisk, KernelSU, APatch and the others, and without root Shizuku installs your restored apps in one go. Each backup shows how long it took, what changed and who started it, and a new phone takes the backups of the old one over step by step. [Android app](https://junkerderprovinz.github.io/bombvault/android/)
- **Restores to a running state.** A container comes back in the Docker tab with its image, settings and data, a VM in the VM tab with its disks and NVRAM. By default the copy lands next to the original and the original stays as it is: a second, stopped container named `<name>-restored`, a VM's disks in a folder of their own, a folder beside the old one. When a restore replaces the original, BombVault first backs up what is there now unless you switch that off, and if that backup fails, the restore does not start. Every restore shows what it will change before it starts. [Features](https://junkerderprovinz.github.io/bombvault/features/)
- **Copies off site, entry by entry.** Encrypted, to one or more storage locations that can be append-only. A storage location is set up once, from tiles that know S3 storage services, your own servers and every cloud drive rclone supports. A picture shows 3-2-1 for every section, and each entry says how many sites hold it and whether 3-2-1 is met. A ZFS dataset can also keep a replica as real datasets on a second ZFS host or a paired BombVault, sent incrementally with `zfs send`. [Off-site & recovery](https://junkerderprovinz.github.io/bombvault/offsite-recovery/), [ZFS replica](https://junkerderprovinz.github.io/bombvault/zfs-datasets/#replica)
- **Proves that restores work.** A restore check after each entry's first backup, scheduled drills, and a start test that runs a restored container in an isolated network. [Features](https://junkerderprovinz.github.io/bombvault/features/)
- **Notices when a backup looks wrong.** Much more new data than usual, a source that shrank, a run that took far longer. When a source shrinks sharply, its old backups are kept until you acknowledge the finding. [Features](https://junkerderprovinz.github.io/bombvault/features/)
- **Survives losing the server.** A new install reads the old backups without the old APP_KEY in its template. The Emergency wizard takes the login password of the old server, its recovery kit, a key keeper in your group or the key typed in, tries it on every storage location, and restores settings, containers, VMs and folders. A key keeper is another server of your group that holds a sealed copy of the recovery kit. It cannot open the copy itself, only your recovery code does, and it hands the copy out only after someone there presses **Allow**. [Emergency wizard](https://junkerderprovinz.github.io/bombvault/offsite-recovery/#emergency), [Key keeper](https://junkerderprovinz.github.io/bombvault/offsite-recovery/#key-keeper)
- **Lets you back in without the password.** **Forgot password?** on the login page writes a code to the container log, and that code sets a new password. The reset also switches two-factor authentication off, removes every passkey, revokes API tokens, MCP keys and OAuth sign-ins and signs out every other session and paired phone. Anyone who can read the container log can do this, so give log access only to people you would trust with the password. [Login](https://junkerderprovinz.github.io/bombvault/configuration/#login)
- **Keeps everything in one list.** The sidebar holds Overview, Anomalies, Backups, Restore, Storage locations and Settings, and Instances and Snapshots join in when your server uses them. Backups shows every container, VM, folder set, the flash drive, every ZFS dataset and the self-backup in one list, and each entry has a page with its backups, its settings and its checks. Restore is one page for all of them, and Settings are fifteen tiles with a search. [Finding your way](https://junkerderprovinz.github.io/bombvault/getting-started/#navigation)
- **Fits into the rest of your setup.** Servers pair by twelve words and take on roles for each other: receiver, fetcher, ZFS server and key keeper. A new server or phone waits on the **Instances** card until you approve it, and receiver, fetcher and ZFS server start only after someone at the other server presses **Allow**. In a group BombVault also works with the other apps of the family: ShipLog and TowerTorch ask it for a backup before they update or service a container, FireSquire checks when the flash was last backed up, apps that can back themselves up hand that backup over before their container is saved, and [TollRoll](https://github.com/junkerderprovinz/tollroll) shows it all in one tile on the Unraid dashboard. Once paired, the Android app shows every server of the group and opens each one from any network, at home at its own address and elsewhere through the relay. AI assistants, scripts and Home Assistant read the status over MCP, an HTTP API and MQTT. [Instances and roles](https://junkerderprovinz.github.io/bombvault/offsite-recovery/#roles), [Other apps in the group](https://junkerderprovinz.github.io/bombvault/offsite-recovery/#fortress), [Android app](https://junkerderprovinz.github.io/bombvault/android/), [MCP server](https://junkerderprovinz.github.io/bombvault/mcp/), [API and integrations](https://junkerderprovinz.github.io/bombvault/api/)
- **Backs up a VPS from home.** A VPS or another server running BombVault joins your BombVault at home with the twelve-word phrase under **Instances, Add**. Home then plans the node's backups, sends them to its receiving server, a storage location or the node itself, and lists the node's containers next to your own. The node reaches home over the relay and needs no open port. [Nodes](https://junkerderprovinz.github.io/bombvault/nodes/)

It runs as one Docker container on Unraid, TrueNAS Scale or a plain Docker host and stores everything with [restic](https://restic.net). The interface comes in 42 languages and the documentation in 26. The idea of one-click backup with automatic reinstall comes from [**VolumeVault**](https://github.com/Darkdragon14/VolumeVault) by [@Darkdragon14](https://github.com/Darkdragon14); BombVault is a separate implementation (see [Credits](https://junkerderprovinz.github.io/bombvault/#credits)).

<br>

<p><a id="5-how-it-compares" href="#5-how-it-compares"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/5-how-it-compares-dark.svg"><img src=".github/assets/sections/5-how-it-compares.svg" alt="5. How it compares" width="100%"></picture></a></p>

On Unraid, backups usually run through [**Appdata.Backup**](https://github.com/Commifreak/unraid-appdata.backup), a CA plugin that archives appdata folders, or through a general engine such as [Duplicati](https://duplicati.com), [Duplicacy](https://duplicacy.com), [Kopia](https://kopia.io) or [BorgBackup](https://borgbackup.readthedocs.io). They save files well, but a restore gives you files back, not a running container or VM.

The closest counterpart is [**Vault**](https://github.com/tinkerologie/vault) by [@ruaan-deysel](https://github.com/ruaan-deysel), a native Unraid plugin built on the same idea: it recreates containers and re-defines VMs on restore, and it has a good deal of what BombVault has, down to changed-block VM backups and Home Assistant. BombVault is ahead on getting data back: restic reads its backups without BombVault, the off-site copy can be append-only, and restores are tested for real, up to starting a restored container in isolation. Worth a look.

<!-- comparison-table: written by .github/assets/gen-comparison-table.mjs -->
<p><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/comparison/comparison-dark.svg"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/comparison/comparison.svg" alt="BombVault compared with six other Unraid backup tools on 34 points. It has 33 of them and one with a catch. Vault comes closest with 19, then Kopia with 12 and Duplicati with 11. The same table follows as text." width="100%"></picture></p>

The other tools were checked against their code and docs on 25 September 2026, the start-test row and Vault's cells for idle waiting, mDNS, Home Assistant and changed-block VM backups again on 28 September 2026, the rows for placement, 3-2-1 and the Android app on 4 October 2026, every Vault cell on 20 October 2026, the Duplicacy column and the rows for deduplication across servers and for taking over backups from other tools on 10 November 2026, every Vault cell again on 21 November 2026 against Vault 2026.11.03, the row for taking over backups from other tools again on 6 December 2026, the row for whole-disk images on 11 December 2026, the Duplicacy and Kopia cells for open-source tooling, immutability and live progress on 14 December 2026, and every Vault cell again on 15 December 2026 against Vault 2026.12.00. Duplicacy's command line is free for personal use, and its Web Edition needs a licence to make backups.

<details>
<summary>The table as text</summary>

| | **BombVault** | Vault (plugin) | Appdata.Backup (CA) | Duplicati | Duplicacy | Kopia | BorgBackup |
|---|:---:|:---:|:---:|:---:|:---:|:---:|:---:|
| Restore brings a container back whole (image, env, ports, labels) | ✅ | ✅ | ⚠️ templates only, containers re-added by hand | ❌ | ❌ | ❌ | ❌ |
| Restore re-defines a VM, not only its disks | ✅ | ✅ | ⚠️ | ❌ | ❌ | ❌ | ❌ |
| VM backups read only changed blocks | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Database dumps for recognised database containers | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ⚠️ through Borgmatic |
| Installed Unraid plugins | ✅ | ✅ | ⚠️ only inside the flash zip backup | ❌ | ❌ | ❌ | ❌ |
| ZFS datasets as a source | ✅ | ✅ | ❌ | ❌ | ❌ | ⚠️ only through before/after scripts | ⚠️ through Borgmatic |
| Deduplication | ✅ | ✅ | ❌ | ✅ | ✅ | ✅ | ✅ |
| Deduplication across several servers | ✅ | ❌ | ❌ | ❌ | ✅ | ✅ | ⚠️ shared repository possible, not recommended |
| Client-side encryption | ✅ | ✅ | ❌ | ✅ | ✅ | ✅ | ✅ |
| Backups readable with a standard open-source CLI | ✅ | ⚠️ classic archives only, not the dedup repository | ✅ | ⚠️ AES Crypt files, restore needs its tools | ❌ | ✅ | ✅ |
| Append-only or immutable off-site copy | ✅ | ❌ | ❌ | ✅ | ❌ | ✅ | ✅ |
| Scheduled backup waits until the app is idle | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Scheduled test restores, not only a checksum read | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ⚠️ Borgmatic dry-run extract check only |
| Start test: a restored container is started in isolation and checked | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Off-site upload slows down while a media server streams | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Several off-site targets, each with its own credentials | ✅ | ⚠️ one destination per job | ❌ | ✅ | ✅ | ⚠️ one sync-to run per target | ⚠️ through Borgmatic |
| Each item chooses which off-site targets get a copy | ✅ | ⚠️ set per job, not per item | ❌ | ⚠️ set per job, not per item | ⚠️ copy jobs per backup ID, not per item | ❌ | ⚠️ one Borgmatic config per destination |
| Each item chooses local only, local and off-site, or off-site only | ✅ | ⚠️ one destination per job | ❌ | ⚠️ first target main, rest synced per job | ⚠️ separate jobs per storage | ❌ | ⚠️ one Borgmatic config per destination |
| Shows how many sites hold each item and whether 3-2-1 is met | ✅ | ⚠️ dashboard widget, not per item | ❌ | ❌ | ❌ | ❌ | ❌ |
| Pre/post-backup hooks | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ⚠️ through Borgmatic |
| Live progress and cancel, backup and restore | ✅ | ✅ | ⚠️ live log and abort, no progress bar | ✅ | ⚠️ | ✅ | ⚠️ command line progress only |
| Notifications | ✅ | ✅ | ✅ | ✅ | ⚠️ email only, set per schedule | ✅ | ⚠️ through Borgmatic |
| Anomaly detection (size, duration, shrink) | ✅ | ✅ | ❌ | ⚠️ Console only, paid plans | ❌ | ❌ | ❌ |
| AI assistant access (MCP) | ✅ | ✅ | ❌ | ⚠️ experimental, off by default | ⚠️ third party only | ❌ | ❌ |
| Documented HTTP API for scripts, with its own tokens | ✅ | ✅ | ❌ | ⚠️ documented API is hosted Console only | ⚠️ web API unofficial, no tokens | ⚠️ API undocumented, basic auth only | ❌ |
| Home Assistant integration | ✅ | ✅ | ❌ | ⚠️ third party only | ⚠️ third party only | ⚠️ third party only | ⚠️ third party only |
| Announces itself on the network (mDNS) | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Takes over backups or jobs from other tools | ✅ | ⚠️ Appdata.Backup history only | ❌ | ❌ | ❌ | ❌ | ❌ |
| Backs up desktops and laptops | ✅ | ❌ | ❌ | ✅ | ✅ | ✅ | ⚠️ no native Windows, GUI is third party |
| Whole-disk images written back from a rescue stick | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ⚠️ by hand with dd and --read-special |
| Runs outside Unraid | ✅ | ⚠️ replica container and recover CLI only | ❌ | ✅ | ✅ | ✅ | ✅ |
| In Unraid Community Applications | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| Android app | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Track record | ⚠️ first release June 2026 | ⚠️ first release March 2026 | ⚠️ since 2023, 67 stars | ✅ | ✅ | ✅ | ✅ |

✅ yes · ⚠️ with a catch: files or XML only, through Borgmatic, a third party, a paid edition, one per job or not recommended · ❌ no · ❓ undocumented.

</details>
<!-- /comparison-table -->

If you only want to back up a Windows, Linux or macOS computer, these are the desktop programs next to the BombVault desktop app.

<!-- comparison-table desktop: written by .github/assets/gen-comparison-table.mjs -->
<p><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/comparison/comparison-desktop-dark.svg"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/comparison/comparison-desktop.svg" alt="The BombVault desktop app compared with six other desktop backup programs on 22 points. It has 17 of them and four with a catch. Acronis True Image comes next with 16, then Macrium Reflect Home with 13. The same table follows as text." width="100%"></picture></p>

The other programs were checked against their documentation and pricing pages on 13 December 2026, and Clonezilla's image check again on 14 December 2026.

<details>
<summary>The table as text</summary>

| | **BombVault** | Acronis True Image | Macrium Reflect Home | Veeam Agent (Free) | Clonezilla | Duplicati | Kopia |
|---|:---:|:---:|:---:|:---:|:---:|:---:|:---:|
| Platforms | ✅ | ⚠️ Windows and macOS only | ⚠️ Windows only | ✅ | ✅ | ✅ | ✅ |
| Folder backups on a schedule | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ | ✅ |
| Whole-disk and system images | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ |
| Incremental images | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ | ❌ |
| Restore from a rescue stick | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ |
| Restore to a bigger disk | ✅ | ✅ | ✅ | ✅ | ⚠️ needs -k1 and -r options by hand | ❌ | ❌ |
| Restore onto different hardware | ⚠️ boot repair only, no driver injection | ✅ | ✅ | ⚠️ drivers loaded by hand at restore | ⚠️ | ❌ | ❌ |
| Restore a single partition | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ |
| Image check or start test | ⚠️ start test needs your server | ✅ | ✅ | ❌ | ✅ | ❌ | ❌ |
| Client-side encryption | ✅ | ✅ | ✅ | ✅ | ⚠️ optional, through ecryptfs | ✅ | ✅ |
| Deduplication | ✅ | ⚠️ | ⚠️ | ⚠️ | ❌ | ✅ | ✅ |
| Backups readable with an open-source command line tool | ✅ | ❌ | ⚠️ | ❌ | ✅ | ⚠️ AES Crypt files, restore needs its tools | ✅ |
| Remote and cloud targets | ✅ | ✅ | ⚠️ | ⚠️ no object storage in the free edition | ⚠️ SSH, SMB, NFS and WebDAV only | ✅ | ✅ |
| Central management by a server you run | ✅ | ❌ | ❌ | ⚠️ needs Community Edition server | ❌ | ⚠️ hosted console, self-hosting not free | ⚠️ |
| Clone a disk straight to another disk | ✅ | ✅ | ✅ | ❌ | ✅ | ❌ | ❌ |
| Mount an image or snapshot to browse it | ✅ | ✅ | ✅ | ⚠️ | ❌ | ❌ | ✅ |
| Back up phones | ⚠️ Android only, with the BombVault phone app | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Protects backups from ransomware | ✅ | ✅ | ✅ | ⚠️ immutability needs object storage, not in Free | ❌ | ⚠️ needs lock-capable backend | ⚠️ needs object lock bucket |
| Continuous backup | ❌ | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Open source | ✅ | ❌ | ❌ | ❌ | ✅ | ✅ | ✅ |
| Price | ✅ | ⚠️ yearly subscription only | ⚠️ yearly plan, restore-only after lapse | ✅ | ✅ | ✅ | ✅ |
| Track record | ⚠️ first release June 2026 | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |

✅ yes · ⚠️ with a catch: one platform missing, a manual step, a paid plan, only in part or not documented · ❌ no · ❓ undocumented.

</details>
<!-- /comparison-table desktop -->

On a phone, these backup apps come closest to the BombVault app. Swift Backup charges for schedules and most cloud backups, Seedvault ships with some custom Android systems, Neo Backup and DataBackup need root, and Google's own backup is already on most phones.

<!-- comparison-table phone: written by .github/assets/gen-comparison-table.mjs -->
<p><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/comparison/comparison-phone-dark.svg"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/comparison/comparison-phone.svg" alt="The BombVault app for Android compared with Swift Backup, Seedvault, Neo Backup, DataBackup and Google's own backup on 18 points. It has 15 of them and two with a catch. Seedvault has 10, Swift Backup and Google's backup six each, Neo Backup and DataBackup five each. The same table follows as text." width="100%"></picture></p>

Without root, BombVault backs up your apps, photos, folders, SMS, call log, contacts and calendar. With root, app data, permissions and Wi-Fi networks come along too. The other apps were checked against their source code, documentation and store pages on 22 December 2026.

<details>
<summary>The table as text</summary>

| | **BombVault** | Swift Backup | Seedvault | Neo Backup | DataBackup | Google backup |
|---|:---:|:---:|:---:|:---:|:---:|:---:|
| Installs on a phone as it is | ✅ | ✅ | ❌ part of custom Android systems | ⚠️ needs root | ⚠️ needs root | ✅ already there |
| Open source | ✅ | ❌ | ✅ | ✅ | ✅ | ❌ |
| App data without root | ❌ | ❌ | ✅ | ❌ | ❌ | ⚠️ 25 MB per app at most |
| Data of apps that opt out of Android's backup | ✅ with root | ✅ with root | ⚠️ most of them | ✅ | ✅ | ❌ |
| Photos and other folders | ✅ | ✅ | ⚠️ beta | ❌ | ✅ | ⚠️ photos, through Google Photos |
| SMS and call log | ✅ without pictures | ✅ | ✅ | ⚠️ off by default, marked as needing tests | ❌ | ✅ |
| Contacts kept only on the phone | ✅ | ⚠️ with root, as a system app's data | ✅ | ❌ | ❌ | ⚠️ they become Google contacts |
| Saved Wi-Fi networks | ⚠️ with root, back on Android 11 and later | ✅ with root or Shizuku | ✅ | ⚠️ off by default, needs a restart | ❌ | ✅ |
| App permissions come back | ✅ with root | ✅ with root or Shizuku | ❌ planned | ✅ | ✅ | ✅ |
| Offers an app its data when you install it again | ✅ with root | ❓ | ✅ without asking | ❌ | ❌ | ✅ without asking |
| Encryption | ✅ always | ⚠️ the app files stay readable | ✅ always | ⚠️ optional, the app files stay readable | ❌ | ⚠️ only some of it with your screen lock |
| Saves the same data only once | ✅ | ⚠️ paid, unchanged files in folders | ✅ | ❌ | ❌ | ❓ |
| Network and cloud storage built in | ✅ | ⚠️ paid for apps and folders | ⚠️ WebDAV only | ❌ through other apps | ✅ | ⚠️ Google only |
| Several schedules | ✅ | ⚠️ paid | ❌ | ✅ | ❌ no schedules | ❌ |
| Waits for Wi-Fi or the charger | ✅ | ⚠️ paid | ✅ | ❌ | ❌ | ✅ |
| You choose how many backups stay | ✅ | ⚠️ paid, up to 10 | ❌ fixed | ✅ | ⚠️ you can lock single ones | ❌ only the latest |
| Checks a backup in the app | ✅ | ❓ | ✅ | ❌ | ❌ only right after saving | ❓ |
| Readable on a computer without the app | ⚠️ with restic, after deriving the password | ❌ | ⚠️ with a third-party tool | ⚠️ only without encryption | ✅ | ❌ |
| Around since | 2026 | 2017 | 2017 | 2019 | 2021 | 2010 |

✅ yes · ⚠️ with a catch: only in part, paid, off by default or needing an extra step · ❌ no · ❓ undocumented.

</details>
<!-- /comparison-table phone -->

<br>

<p><a id="6-getting-started" href="#6-getting-started"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/6-getting-started-dark.svg"><img src=".github/assets/sections/6-getting-started.svg" alt="6. Getting started" width="100%"></picture></a></p>

On Unraid, install **BombVault** from [Community Applications](https://unraid.net/community/apps?q=bombvault). It makes its own key on the first start and keeps it in `/config/app.key`. Download the recovery kit under **Settings, Restore** and keep it somewhere other than the server, because after a total loss only the kit or your login password opens the encrypted backups. An `APP_KEY` you set yourself still works and is copied to `/config/app.key` on the first start. Then open `https://<server-ip>:3443`. BombVault starts without a password, so everyone who reaches that port can do everything until you set one under **Settings, Security**. You never have to open the port to the internet: once paired, the phone app and your other servers come in over the relay. A new install opens on a welcome page with what BombVault found, and **Let's go** leads to three first steps: choose sections, add a storage location, run the first backup. After that it runs every night by itself. Then set a login password and download the recovery kit under **Settings, Restore**, or let another server of your group keep it as key keeper. If the install replaces a lost server, **I already have backups** on the welcome page opens the Emergency wizard.

On TrueNAS Scale, install BombVault from the app catalog under **Apps, Discover Apps**, or as a custom app when you want ZFS dataset backups. On any other Docker host, take [`deploy/docker-compose.generic.yml`](deploy/docker-compose.generic.yml), set the Host Data volume, and run `docker compose up -d`. VM and ZFS backups reach the host over SSH, so BombVault's public key has to be added there once. [Getting started](https://junkerderprovinz.github.io/bombvault/getting-started/) and [Configuration](https://junkerderprovinz.github.io/bombvault/configuration/) cover the template, the mounts, every variable and the SSH setup.

- **Synology:** see [Synology](#synology) below.
- **QNAP:** see [QNAP](#qnap) below.
- **UGREEN:** see [UGREEN](#ugreen) below.
- **Proxmox:** see [Proxmox VE](#proxmox-ve) below.
- **MOS:** install BombVault from the [MOS Hub](https://mos-official.net/apps.html?search=BombVault). It runs there as `PLATFORM=generic` with Host Data on `/mnt/cache`.
- **ZimaOS and CasaOS:** add the [community store](https://github.com/junkerderprovinz/zimaos-apps#install) and install BombVault from it. It runs there as `PLATFORM=generic` with Host Data on `/DATA`.

### Proxmox VE

BombVault backs up the Docker containers of the host it runs on, so it needs Docker and its socket. On Proxmox VE 9.2 this line creates a Debian container with Docker, puts the compose file in `/opt/bombvault` inside it and starts BombVault, tested there:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/junkerderprovinz/proxmox-apps/main/compose.sh) install bombvault
```

The data stays in the container, so Proxmox backs it up with it. BombVault makes its key on the first start. Download the recovery kit under **Settings, Restore** and keep it somewhere other than the server, because without the key nobody can read the backups. To update BombVault and the Docker inside the container, run the same line with `update` in place of `install`.

### Synology

In Container Manager (DSM 7.2 or newer), open **Project** and click **Create**. Pick a folder for BombVault and upload [`deploy/docker-compose.generic.yml`](deploy/docker-compose.generic.yml). Container Manager does not create missing folders, so create the ones the file names under `volumes` in File Station first.

### QNAP

In Container Station, open **Applications** and click **Create**. Paste [`deploy/docker-compose.generic.yml`](deploy/docker-compose.generic.yml) and point the folders under `volumes` at a share, for example `/share/Container/bombvault`.

### UGREEN

In the Docker app of UGOS Pro, open **Project** and click **Create**. Pick a folder for BombVault and paste [`deploy/docker-compose.generic.yml`](deploy/docker-compose.generic.yml).

BombVault needs `/var/run/docker.sock`, which the file mounts.

<sub>The Synology logo is a trademark of Synology Inc. and the QNAP logo a trademark of QNAP Systems, Inc., both registered in Taiwan and other regions.</sub>

### Android app

<!-- app-buttons: written by scripts/gen_download_buttons.py -->
<p align="center">
  <a href="https://play.google.com/store/apps/details?id=bombvault.halleluja.design"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(14531.918,-20.153,888.064,285.606))" alt="Get it on Google Play" width="168.773" height="54.278"></a>
  <a href="https://f-droid.org/packages/bombvault.halleluja.design/"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(15445.918,-20.153,888.064,285.606))" alt="Get it on F-Droid" width="168.773" height="54.278"></a>
  <a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22bombvault.halleluja.design%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2Fjunkerderprovinz%2Fbombvault%22%2C%22author%22%3A%22junkerderprovinz%22%2C%22name%22%3A%22BombVault%22%7D"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(16359.918,-20.153,888.064,285.606))" alt="Get it on Obtainium" width="168.773" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(17273.918,-20.153,888.064,285.606))" alt="Download the Android app" width="168.773" height="54.278"></a>
</p>
<!-- /app-buttons -->

Every release has the app as `bombvault-android.apk`. It backs up your phone by itself and needs no server for that. Without root it takes your folders, the apps themselves, SMS, the call log, contacts and calendar, with root also the data and permissions of your apps and the saved Wi-Fi networks. [Shizuku](https://shizuku.rikka.app/) spares you the question Android asks for each app you bring back. SMS, calls, contacts and calendar each have a switch of their own. Pictures in messages are not backed up. The backup goes to the phone's storage, an SD card, a NAS, a cloud or S3 storage, encrypted with a key of twelve words that only you have.

To look after your servers from the phone, open **Settings, Pairing** on any of them, choose **Show phrase** and scan the QR code with the app. Press **Approve** on the server, and the app gets a tab with every server of your group. Each server opens already signed in, at home at its own address and from any other network through the relay, where the server signs every answer. A paired phone reaches what the app shows. Keys, settings and deleting backups still need the password at the server itself. The app is on [F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/) and [Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). The [Android app](https://junkerderprovinz.github.io/bombvault/android/) page has the details, and the [privacy policy](android/PRIVACY.md) lists what the app stores and sends.

### Desktop app

<!-- desktop-buttons: written by scripts/gen_download_buttons.py -->
<p align="center">
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-installer.exe"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(9285.918,-20.153,864.982,285.606))" alt="Download for Windows" width="164.387" height="54.278"></a><a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-arm64-installer.exe"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(10223,-20.153,480.865,285.606))" alt="Download for Windows on ARM" width="91.387" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(10729.918,-20.153,888.064,285.606))" alt="Download for macOS on Apple silicon or Intel" width="168.773" height="54.278"></a>
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-x86_64.AppImage"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(11643.918,-20.153,864.982,285.606))" alt="Download the AppImage" width="164.387" height="54.278"></a><a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-aarch64.AppImage"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(12581,-20.153,480.865,285.606))" alt="Download the AppImage for ARM" width="91.387" height="54.278"></a>
  <br>
  <a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-amd64.flatpak"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(13087.918,-20.153,864.982,285.606))" alt="Download the Flatpak" width="164.387" height="54.278"></a><a href="https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-arm64.flatpak"><img src="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/download-buttons/buttons.svg?v=a56205566c3a#svgView(viewBox(14025,-20.153,480.865,285.606))" alt="Download the Flatpak for ARM" width="91.387" height="54.278"></a>
</p>
<p align="center"><sub>* Flatpak keeps every app away from whole disks and administrator rights. That is why disk images, protected folders and the rescue stick only come with the AppImage.</sub></p>
<!-- /desktop-buttons -->

The desktop app backs up folders on a Windows, Linux or macOS computer, with BombVault running inside it on its own schedule and to its own storage locations. It stays in the tray while the window is closed. Its interface is open to this computer only. With your server's twelve words, under **Instances, Add, Computer** or **Settings, Pairing**, the computer joins the server and shows up on its Instances page. It also takes images of whole disks, copies a disk onto a new one, mounts an image as a drive or folder, writes a disk back from its image or from the BombVault Rescue stick, and checks that an image starts. A protected folder keeps its backups out of ransomware's reach. Images need the installed Windows app or the AppImage, and the first one asks once for administrator rights. The macOS app backs up folders only.

Every release has the Windows installer as `bombvault-windows-installer.exe` and the AppImage for x86-64 Linux as `bombvault-linux-x86_64.AppImage`, with the rescue stick as `bombvault-rescue-<version>-amd64.iso` next to them. The ARM64 builds carry `arm64` or `aarch64` in their names, and macOS comes as `bombvault-macos-arm64.dmg` and `bombvault-macos-x86_64.dmg`, not signed with an Apple developer certificate. restic and rclone are built in. The [desktop app](https://junkerderprovinz.github.io/bombvault/desktop/) page covers installing, the first start, storage locations, restoring, joining a server and uninstalling.

<br>

<p><a id="7-documentation" href="#7-documentation"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/7-documentation-dark.svg"><img src=".github/assets/sections/7-documentation.svg" alt="7. Documentation" width="100%"></picture></a></p>

The [documentation](https://junkerderprovinz.github.io/bombvault/), in 26 languages, has what this page leaves out:

- [Getting started](https://junkerderprovinz.github.io/bombvault/getting-started/): requirements, the Unraid template, other Docker hosts and TrueNAS Scale, the welcome page and the first backup, the sidebar and the settings tiles, and building from source
- [Android app](https://junkerderprovinz.github.io/bombvault/android/): backing up the phone, storage places, what root and Shizuku add, restoring, moving to a new phone, pairing by QR code, opening a server from any network and what a paired phone may do
- [Desktop app](https://junkerderprovinz.github.io/bombvault/desktop/): installing on Windows, Linux and macOS, the first start, backups and storage locations, restoring, joining a server and uninstalling
- [Features](https://junkerderprovinz.github.io/bombvault/features/): everything BombVault backs up, restores, checks and reports
- [Configuration](https://junkerderprovinz.github.io/bombvault/configuration/): environment variables, mounts, the security model with the login and the password reset, phones and group members, the APP_KEY and a taken-over backup key, VM backup over SSH and the off-site setup
- [Off-site & recovery](https://junkerderprovinz.github.io/bombvault/offsite-recovery/): storage locations and moving or removing them, placement per entry, append-only copies, tamper tests, pairing and the four roles, the other apps in the group, the Emergency wizard, the key keeper and the recovery kit
- [ZFS datasets](https://junkerderprovinz.github.io/bombvault/zfs-datasets/): entries and child datasets, restores, the safety snapshot and the replica on a second ZFS host or a paired BombVault
- [MCP server](https://junkerderprovinz.github.io/bombvault/mcp/): connecting AI assistants, keys and limits
- [API and integrations](https://junkerderprovinz.github.io/bombvault/api/): the HTTP API, Home Assistant and mDNS
- [Troubleshooting](https://junkerderprovinz.github.io/bombvault/troubleshooting/): failed backups, locks, a lost APP_KEY or password, a phone on the login page, VM connections and a container that restarts
- [VM backup over SSH](docs/vm-backup-ssh-setup.md): the full SSH and networking guide, including TrueNAS Scale

<br>

<p><a id="8-how-ai-is-used-here" href="#8-how-ai-is-used-here"><picture><source media="(prefers-color-scheme: dark)" srcset=".github/assets/sections/8-how-ai-is-used-here-dark.svg"><img src=".github/assets/sections/8-how-ai-is-used-here.svg" alt="8. How AI is used here" width="100%"></picture></a></p>

One knight builds this, and AI is one of the tools I work with, the same way I work with an editor or a compiler. It helps me write code and documentation and it checks my work, and that saves me a good many evenings. It does not make the decisions, though. I read and understand everything before it ships, and if something here breaks, that is on me and not on the tool.

You do not have to take my word for it. The code is open and every release note is written by hand. The issue tracker shows how problems actually get handled, including the ones I got wrong the first time. If you find something that is not right, open an issue and I will look at it.

<br>

Questions, bugs, ideas or feature requests? Please [open a GitHub issue](https://github.com/junkerderprovinz/bombvault/issues).
