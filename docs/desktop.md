# Desktop app

The desktop app backs up folders on a Windows, Linux or macOS computer. BombVault runs inside the app with its own schedule and its own storage locations, and its interface opens in the app's window. Nobody else on the network can reach it. The computer can also join your BombVault server with the server's twelve-word phrase and show up there next to your other instances.

It backs up the folders you pick and, on Windows and Linux, if you like, images of whole disks, see [Whole-disk images](#images).

## Installing {#install}

Every release has the desktop app on its [release page](https://github.com/junkerderprovinz/bombvault/releases/latest):

| File | For |
| --- | --- |
| [`bombvault-windows-installer.exe`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-installer.exe) | Windows 10 and 11, installed for everyone on the computer |
| [`bombvault-windows-arm64-installer.exe`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-arm64-installer.exe) | Windows 11 on ARM, installed for everyone on the computer |
| [`bombvault-linux-x86_64.AppImage`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-x86_64.AppImage) | Linux on x86-64 with GTK 3 and WebKitGTK 4.1 |
| [`bombvault-linux-aarch64.AppImage`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-aarch64.AppImage) | Linux on ARM64 with GTK 3 and WebKitGTK 4.1 |
| [`bombvault-linux-amd64.flatpak`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-amd64.flatpak) | Linux on x86-64 with Flatpak, without disk images |
| [`bombvault-linux-arm64.flatpak`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-arm64.flatpak) | Linux on ARM64 with Flatpak, without disk images |
| [`bombvault-macos-arm64.dmg`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-macos-arm64.dmg) | macOS 11 or newer on Apple silicon |
| [`bombvault-macos-x86_64.dmg`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-macos-x86_64.dmg) | macOS 11 or newer on an Intel Mac |
| [`SHA256SUMS`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/SHA256SUMS) | The checksums of all the files |

restic and rclone are built into the program, so nothing else needs to be installed.

The Windows installer also brings [WinFsp](https://github.com/winfsp/winfsp), which opens a disk image as a drive, and installs it only on a computer that has none. Untick it on the options page to skip it, and an uninstall leaves it in place for other programs. WinFsp - Windows File System Proxy, Copyright (C) Bill Zissimopoulos. It is GPLv3 with an exception for free and open source software, and its licence text goes into the install folder as `LICENSE-winfsp.txt`.

**Windows installer:** run it and confirm the administrator prompt. It installs BombVault to `C:\Program Files\BombVault` and adds an entry under **Apps**, plus a Start menu entry and a desktop shortcut if you want them. Tick **Start BombVault in the tray when I sign in** to have it start with Windows. For a silent install, run it with `/S`.

**Linux:** make the AppImage executable and start it:

```sh
chmod +x bombvault-linux-x86_64.AppImage
./bombvault-linux-x86_64.AppImage
```

To have it start in the tray when you sign in, run `./bombvault-linux-x86_64.AppImage install-unit` once. If you move the AppImage later, run it again from the new place. On an ARM64 computer, use `bombvault-linux-aarch64.AppImage` the same way.

**Flatpak:** open the file with your software app, or install it in a terminal:

```sh
flatpak install --user ./bombvault-linux-amd64.flatpak
flatpak run io.github.junkerderprovinz.bombvault
```

Flatpak fetches the runtime from Flathub the first time, and `flatpak update` brings new releases of BombVault. To have it start in the tray when you sign in, run `flatpak run io.github.junkerderprovinz.bombvault install-unit` once. It backs up folders in your home folder and on drives under `/media`, `/run/media` and `/mnt`. Flatpak keeps every app away from whole disks and administrator rights, so disk images, folders only an administrator may read and the rescue stick come with the AppImage only.

**Windows on ARM:** use the files with `arm64` in their names. The installer refuses to install on a computer of the other kind, so you can't pick the wrong one by accident.

**macOS:** open the disk image and drag BombVault to **Applications**. The app isn't signed with an Apple developer certificate and isn't notarized, so macOS blocks it the first time:

1. Open BombVault from **Applications**. macOS says it can't check the app for malicious software.
2. Open **System Settings, Privacy & Security**, scroll to the message about BombVault and choose **Open Anyway**. Confirm with your password.

On macOS 10.15 and 11 to 14, a right click on the app and **Open** does the same. You only do this once. If you prefer a terminal, `xattr -dr com.apple.quarantine /Applications/BombVault.app` lifts the block. To have BombVault start in the tray when you sign in, run `/Applications/BombVault.app/Contents/MacOS/BombVault install-unit` once.

On a Mac the app backs up folders only. It has no whole-disk images and doesn't write the rescue stick. It asks for access to folders such as Documents or Desktop the first time it reads them, and a backup of folders macOS protects needs **Full Disk Access** for BombVault under **System Settings, Privacy & Security**.

Apart from the Flatpak, the desktop app doesn't update itself. **Settings, Info** says when a new release is out, and you install it over the old one the same way, with the file for your system and processor.

## First start {#first-start}

The first start asks how this computer should back up:

- **Just this computer** opens the Backup page with a new folder to pick. BombVault backs it up without a server.
- **Connect to my server** asks for your server's twelve words, see [Joining a server](#join).

**Skip** opens the app without either. You can add folders and join a server later.

Closing the window leaves BombVault running in the tray, so backups keep running on schedule. The tray icon has **Open**, **Back up now** and **Quit**.

## Backups {#backups}

Each folder you add on the **Backup** page is backed up on its own. Pick it in the folder list or type its path. A folder on a network share can't be backed up directly. On Windows, map the share as a drive first and pick the folder on that drive.

- **Plan for every folder** decides when the folders back up. A folder can have a plan of its own instead.
- If the computer was off when a backup was due, BombVault runs it about two minutes after it starts.
- **Back up now** in the tray or on the folder runs a backup right away.

## Storage locations {#storage}

Until you pick another place, backups go to a folder on this computer:

- Windows: `%LOCALAPPDATA%\BombVault Desktop\Backups`
- Linux: `~/.local/share/bombvault-desktop`
- macOS: `~/Library/Application Support/BombVault/Backups`

Under **Storage locations** you can add others: a folder on another drive, such as a USB disk, or a remote that restic or rclone reaches, such as `rest:`, `s3:` or `rclone:`. With more than one location, BombVault copies each backup to the others right after it is made. **Copies on their own plan** gives the copies a schedule of their own instead.

A storage location on a drive you unplugged is reported as missing. Plug the drive in again and back up once more.

## Restore {#restore}

Open **Restore**. **Your backups** lists every folder with its newest backup. Open one, then pick the backup and the files you want back. They are restored into `BombVault\Restored` in your home folder, so nothing in place is overwritten. **Settings, Restore** sets another folder.

If the computer was lost or set up again, install BombVault, open **Restore** and follow **Computer lost or set up again? Bring it back with your recovery kit**. The recovery kit opens the backups in your storage locations without the old computer.

## Whole-disk images {#images}

Besides folders, the desktop app takes images of whole disks under **Backup, Images**: every partition of the disks you pick, on a schedule and keep rule of their own. After the first image, only the blocks that changed are stored. A run waits while the computer is on battery. The macOS app takes no images.

### The disk helper {#imager}

Reading a whole disk needs administrator rights, so the first time the **Images** card offers to set up a small helper:

- **Windows:** the helper is a service that reads the disks with full rights. **Set it up** shows the Windows administrator prompt once. The service only answers members of the Administrators group, so on an account that isn't an administrator the card says who can set it up. It can only be set up from BombVault installed in `C:\Program Files\BombVault`.
- **Linux:** **Set it up** asks for the administrator password once, through pkexec. BombVault copies the helper into a folder only root can write to and starts it through a systemd socket that only your user can open.

If you turn the prompt down, nothing changes and the card offers it again. In a terminal, `install-imager` and `uninstall-imager` do the same. The Windows uninstaller removes the service along with the app.

### Writing an image back {#write-back}

**Write back** on an image leads through the image, the target disk, its partitions and a plan to read before anything is written. You start it by typing the disk's name. The target can be the original disk, a new one or a bigger one, where the system partition grows. A quick return onto the original writes only the blocks that differ. Afterwards BombVault repairs the start, so the computer finds its system on the disk.

The same wizard writes one partition of an image onto a partition of another disk.

Without BombVault, an image can also be written back with `restic`, `tar` and `dd`, see [Restore a disk image with restic](restore-images-with-restic.md).

An image of a Linux system whose volume group or software RAID array spans several disks comes back onto one disk for each, and the wizard asks for a target for every disk of the image. RAID arrays are created again with their UUID and name. Writing back LUKS volumes asks for their passphrases, and a volume group or pool whose name is already taken on the computer comes back under a free name, with fstab, crypttab and the kernel command line following it.

When you start, BombVault checks the target once more. It turns down a disk or partition the running system starts from or is using, a partition smaller than the one in the image and a disk that changed since the plan, and says why. The disk the system runs from can be written back from the rescue stick.

### Checking an image {#check}

**Check image** reads the newest image back and checks its partition table, a sample of blocks and the system's boot files. **Start test** has your server write the image into a throwaway virtual machine and start it, and keeps a picture of the screen once the system is up.

### The rescue stick {#rescue}

**Rescue media** downloads BombVault Rescue for your version, checks its signature and writes it onto a USB stick, or saves the ISO. The stick starts with Secure Boot on. A computer started from it joins the network, finds your backups with the twelve words and the recovery code, an emergency kit file, a local disk, an SMB share, a rest-server or S3, and writes an image back onto the disk you name, the system disk included. The stick also copies single files out of an image and backs up a disk while nothing runs from it.

Restoring a ZFS pool needs the stick's ZFS module, which no key in the firmware signs, so Secure Boot keeps it from loading. For such a restore, turn Secure Boot off once in the firmware settings and on again afterwards. The stick tells you before it writes anything.

## Joining a server {#join}

A computer can join a BombVault server, so the server lists it under **Instances** and sees whether its backups are current. Your backups stay where they are.

1. On the server, open **Instances**, choose **Add**, pick **Computer** and choose **Next**. **Show phrase** shows the server's twelve words after you sign in again. They are also under **Settings, Pairing**.
2. In the desktop app, choose **Connect to my server** on the first start, or **Enter phrase** under **Settings, Pairing** later, and enter the twelve words.
3. The server's window says the computer has joined. **Next** leads to the plan, where the server can take over the computer's folders, schedule and storage location, see [Adding a node](nodes.md#add).

Without that, the computer keeps its own folders and schedule. To have the server plan its backups later, turn on **Let this server plan it** on the computer's card on the server. **Disconnect** under **Settings, Pairing** or on the server's card under **Instances** in the desktop app takes the computer out again, and it goes on with its own plan.

## Where the files are {#files}

| | Windows | Linux | macOS |
| --- | --- | --- | --- |
| Database, logs, restic and rclone | `%LOCALAPPDATA%\BombVault Desktop\Data` | `~/.local/state/bombvault-desktop` | `~/Library/Application Support/BombVault/Data` |
| APP_KEY | Credential Manager, or `%LOCALAPPDATA%\BombVault Desktop\Data\app.key` without it | the Secret Service, or `~/.config/bombvault-desktop/app.key` without it | the Keychain, or `~/Library/Application Support/BombVault/Config/app.key` without it |
| Backups, until you pick another place | `%LOCALAPPDATA%\BombVault Desktop\Backups` | `~/.local/share/bombvault-desktop` | `~/Library/Application Support/BombVault/Backups` |
| restic's cache | in the data folder | in the data folder | `~/Library/Caches/BombVault` |
| Restored files | `%USERPROFILE%\BombVault\Restored` | `~/BombVault/Restored` | `~/BombVault/Restored` |

The Flatpak keeps its database, key file and backups in `~/.var/app/io.github.junkerderprovinz.bombvault` instead, the backups in `data/bombvault-desktop` there. Pick a folder outside of it for your backups, see [Uninstalling](#uninstall).

## Where the key is kept {#key}

The desktop app keeps its APP_KEY in the system's key store: Credential Manager on Windows, the Keychain on macOS, and the Secret Service on Linux, which GNOME Keyring, KWallet and KeePassXC provide. The entry is named BombVault, and its account is the path of the key file in the table above. On the next start, an `app.key` from an earlier version moves into the key store. The file is removed only after the key store gives the key back unchanged.

Where no key store answers, as on a Linux computer without a desktop session, the key stays in the file, which on Windows is sealed for this computer. If the database exists but neither the key store nor the file holds a key, for instance because the key store is locked or its entry was deleted, BombVault does not start. A new key could not open the database. Unlock the key store or put `app.key` back, then start again.

## Uninstalling {#uninstall}

**Windows installer:** uninstall BombVault under **Settings, Apps**. The uninstaller also removes the sign-in start of every account, the disk helper and the firewall rule the installer added for UDP 8751 and 8753, so your server can find the computer on a private network.

**Linux:** run the AppImage with `uninstall-unit` once to remove the sign-in start, and with `uninstall-imager` if you set up the disk helper, quit it from the tray and delete the file.

**Flatpak:** run `flatpak run io.github.junkerderprovinz.bombvault uninstall-unit` once, quit BombVault from the tray and run `flatpak uninstall io.github.junkerderprovinz.bombvault`.

!!! warning "Deleting the app's data deletes the backups in it"
    `flatpak uninstall --delete-data`, and the same choice in a software app, removes everything below `~/.var/app/io.github.junkerderprovinz.bombvault`. That includes the database, the key file and every backup that still goes to the first folder BombVault picked. Move those backups to another folder first.

**macOS:** run `/Applications/BombVault.app/Contents/MacOS/BombVault uninstall-unit` once to remove the sign-in start, quit BombVault from the menu bar icon and drag the app to the Bin.

Uninstalling leaves your backups, the database and the APP_KEY where they are, so a new install picks up where the old one left off. To remove everything, delete the folders in the table above and the BombVault entry in the key store as well. Delete the backups only if you need nothing in them any more.
