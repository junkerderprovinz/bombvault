# Desktop app

The desktop app backs up folders on a Windows or Linux computer. BombVault runs inside the app with its own schedule and its own storage locations, and its interface opens in the app's window. Nobody else on the network can reach it. The computer can also join your BombVault server with the server's twelve-word phrase and show up there next to your other instances.

The whole disk and the system are not backed up, only the folders you pick.

## Installing {#install}

Every release has the desktop app on its [release page](https://github.com/junkerderprovinz/bombvault/releases/latest):

| File | For |
| --- | --- |
| [`bombvault-windows-installer.exe`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-installer.exe) | Windows 10 and 11, installed for everyone on the computer |
| [`bombvault-windows-portable.exe`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-portable.exe) | Windows, the program alone without an installer |
| [`bombvault-linux-x86_64.AppImage`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-x86_64.AppImage) | Linux on x86-64 with GTK 3 and WebKitGTK 4.1 |
| [`SHA256SUMS`](https://github.com/junkerderprovinz/bombvault/releases/latest/download/SHA256SUMS) | The checksums of the three files |

restic and rclone are built into the program, so nothing else needs to be installed.

**Windows installer:** run it and confirm the administrator prompt. It installs BombVault to `C:\Program Files\BombVault` and adds an entry under **Apps**, plus a Start menu entry and a desktop shortcut if you want them. Tick **Start BombVault in the tray when I sign in** to have it start with Windows. For a silent install, run it with `/S`.

**Windows portable:** put `bombvault-windows-portable.exe` in a folder of your choice and start it. To have it start in the tray when you sign in, run `bombvault-windows-portable.exe install-unit` once.

**Linux:** make the AppImage executable and start it:

```sh
chmod +x bombvault-linux-x86_64.AppImage
./bombvault-linux-x86_64.AppImage
```

To have it start in the tray when you sign in, run `./bombvault-linux-x86_64.AppImage install-unit` once. If you move the AppImage later, run it again from the new place.

The desktop app doesn't update itself. **Settings, Info** says when a new release is out, and you install it over the old one the same way.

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

Under **Storage locations** you can add others: a folder on another drive, such as a USB disk, or a remote that restic or rclone reaches, such as `rest:`, `s3:` or `rclone:`. With more than one location, BombVault copies each backup to the others right after it is made. **Copies on their own plan** gives the copies a schedule of their own instead.

A storage location on a drive you unplugged is reported as missing. Plug the drive in again and back up once more.

## Restore {#restore}

Open **Restore**. **Your backups** lists every folder with its newest backup. Open one, then pick the backup and the files you want back. They are restored into `BombVault\Restored` in your home folder, so nothing in place is overwritten. **Settings, Restore** sets another folder.

If the computer was lost or set up again, install BombVault, open **Restore** and follow **Computer lost or set up again? Bring it back with your recovery kit**. The recovery kit opens the backups in your storage locations without the old computer.

## Joining a server {#join}

A computer can join a BombVault server, so the server lists it under **Instances** and sees whether its backups are current. Your backups stay where they are.

1. On the server, open **Instances**, choose **Add**, pick **Computer** and choose **Next**. **Show phrase** shows the server's twelve words after you sign in again. They are also under **Settings, Pairing**.
2. In the desktop app, choose **Connect to my server** on the first start, or **Enter phrase** under **Settings, Pairing** later, and enter the twelve words.
3. The server's window says the computer has joined. **Next** leads to the plan, where the server can take over the computer's folders, schedule and storage location, see [Adding a node](nodes.md#add).

Without that, the computer keeps its own folders and schedule. To have the server plan its backups later, turn on **Let this server plan it** on the computer's card on the server. **Disconnect** under **Settings, Pairing** or on the server's card under **Instances** in the desktop app takes the computer out again, and it goes on with its own plan.

## Where the files are {#files}

| | Windows | Linux |
| --- | --- | --- |
| Database, logs, restic and rclone | `%LOCALAPPDATA%\BombVault Desktop\Data` | `~/.local/state/bombvault-desktop` |
| APP_KEY | `%LOCALAPPDATA%\BombVault Desktop\Data\app.key` | `~/.config/bombvault-desktop/app.key` |
| Backups, until you pick another place | `%LOCALAPPDATA%\BombVault Desktop\Backups` | `~/.local/share/bombvault-desktop` |
| Restored files | `%USERPROFILE%\BombVault\Restored` | `~/BombVault/Restored` |

## Uninstalling {#uninstall}

**Windows installer:** uninstall BombVault under **Settings, Apps**. The uninstaller also removes the sign-in start.

**Windows portable and Linux:** run the program with `uninstall-unit` once to remove the sign-in start, quit it from the tray and delete the file.

Uninstalling leaves your backups, the database and the APP_KEY where they are, so a new install picks up where the old one left off. To remove everything, delete the folders in the table above as well. Delete the backups only if you need nothing in them any more.
