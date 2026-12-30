# Desktop app

The desktop app backs up folders on a Windows, Linux or macOS computer. On Windows and Linux it can also take [images of whole disks](desktop-images.md).

## Install it {#install}

| System | File |
|---|---|
| Windows 10 and 11 | [Installer](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-installer.exe) |
| Windows 11 on ARM | [Installer](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-windows-arm64-installer.exe) |
| Linux, x86-64 | [AppImage](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-x86_64.AppImage) or [Flatpak](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-amd64.flatpak) |
| Linux, ARM64 | [AppImage](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-aarch64.AppImage) or [Flatpak](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-linux-arm64.flatpak) |
| macOS 11 or newer, Apple silicon | [Disk image](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-macos-arm64.dmg) |
| macOS 11 or newer, Intel | [Disk image](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-macos-x86_64.dmg) |

A checksum shows whether a download arrived intact. Print it in a terminal and compare it with the line in [SHA256SUMS](https://github.com/junkerderprovinz/bombvault/releases/latest/download/SHA256SUMS): on Windows with `certutil -hashfile <file> SHA256`, on Linux with `sha256sum <file>`, on macOS with `shasum -a 256 <file>`.

=== "Windows"

    Run the installer and confirm the administrator prompt. Tick **Start BombVault in the tray when I sign in**. To install without a window, run `bombvault-windows-installer.exe /S` in the Command Prompt.

    It also installs [WinFsp](https://github.com/winfsp/winfsp) (GPLv3), which opens disk images as drives. You can untick it.

=== "Linux AppImage"

    You need GTK 3 and WebKitGTK 4.1.

    ```sh
    chmod +x bombvault-linux-x86_64.AppImage
    ./bombvault-linux-x86_64.AppImage
    ```

    To start it when you sign in, run `./bombvault-linux-x86_64.AppImage install-unit` once. Repeat that if you move the file.

=== "Flatpak"

    ```sh
    flatpak install --user ./bombvault-linux-amd64.flatpak
    flatpak run io.github.junkerderprovinz.bombvault
    ```

    Add `install-unit` to the second line to start it when you sign in. The Flatpak cannot take disk images, write the rescue stick or read folders only an administrator may read. It reaches your home folder, `/media`, `/run/media` and `/mnt`.

=== "macOS"

    1. Drag BombVault to **Applications** and open it. macOS blocks it, because it is not signed by Apple.
    2. Open **System Settings > Privacy & Security** and click **Open Anyway**.

    For protected folders, allow **Full Disk Access** there too. To start it when you sign in, run `/Applications/BombVault.app/Contents/MacOS/BombVault install-unit` once.

The app does not update itself, except as a Flatpak with `flatpak update`. **Settings > Info** tells you about a new release. Install it over the old one.

## First backup {#first-start}

1. Choose **Just this computer** or **Connect to my server**.
2. On the **Backup** page, add a folder.
3. Set **Plan for every folder**.
4. Under **Storage locations**, add a second place, such as a USB disk or a server.

!!! warning "The first place is on this computer"
    Without a second storage location, a dead disk takes the backups with it.

Closing the window keeps BombVault in the tray, where **Back up now** and **Quit** are. If the computer was off, a missed backup runs about two minutes after the start. On Windows, map a network share as a drive before you pick a folder on it.

## Get files back {#restore}

Open **Restore**, click the folder, then pick the backup and the files. They land in `BombVault/Restored` in your home folder, so nothing is overwritten.

**The computer is lost?** Install BombVault on the new one, open **Restore** and follow **Computer lost or set up again?** For that you need the recovery kit. Download it right after setup under **Settings > Restore** and keep it somewhere other than this computer. No password is needed for it.

## Firefox and Thunderbird {#programs}

To back one of them up, click **Add** on the **Backups** page and choose a folder. The window lists the programs under **Found on this computer**, so click the one you want. It can stay open during the backup, and your passwords, bookmarks and mail are included. If a profile is in another folder, BombVault tells you, and you add that folder as well. Do the same if you moved your Thunderbird mail somewhere else yourself, otherwise it is missing from the backup.

To get everything back, close the program and open **Restore**. Click the program's entry, pick a backup and choose **Replace original**. BombVault first renames the folder you have now and shows you its new name, which ends in `.bombvault-before-restore`. Delete the renamed folder once everything works. To go back to it instead, close the program, delete the restored folder and take the ending off again.

On a new computer, **Replace original** creates the folder if your user name is the same as before. With a different user name, start Firefox or Thunderbird there once and close it, so it creates its own folder. Then restore as described above, but choose **To a folder** and pick the new folder. BombVault renames that one first too. On Linux, take whichever of the two is there:

| | Firefox | Thunderbird |
|---|---|---|
| Windows | `%APPDATA%\Mozilla\Firefox` | `%APPDATA%\Thunderbird` |
| macOS | `~/Library/Application Support/Firefox` | `~/Library/Thunderbird` |
| Linux | `~/.mozilla/firefox` or `~/.config/mozilla/firefox` | `~/.thunderbird` or `~/.config/thunderbird` |

On Linux, the Flatpak of BombVault cannot see a Firefox or Thunderbird that was installed as a Flatpak as well. Use the BombVault AppImage for those.

Chrome and Edge are not on the list, because on Windows they tie saved passwords to your Windows account and another computer cannot read them. You can still add their folder yourself, for example to keep the bookmarks.

## Connect it to your server {#join}

1. On the server, open **Settings > Instances > Open**. Pick **Add > Computer** and click **Show phrase**. The first time, the button is called **Generate phrase**.
2. In the desktop app, choose **Connect to my server**, or **Settings > Pairing > Enter phrase** later. Enter the twelve words.
3. On the server, click **Next**. Leave **Let this server plan it** on if the server should decide what the computer backs up, when and where to. See [Nodes](nodes.md#add).

**Disconnect** in the app ends it.

## Whole-disk images {#images}

How to take an image, write it back and make a rescue stick is on [Disk images](desktop-images.md).

## Where the files are {#files}

| | Windows | Linux | macOS |
|---|---|---|---|
| Data | `%LOCALAPPDATA%\BombVault Desktop\Data` | `~/.local/state/bombvault-desktop` | `~/Library/Application Support/BombVault/Data` |
| Backups | `%LOCALAPPDATA%\BombVault Desktop\Backups` | `~/.local/share/bombvault-desktop` | `~/Library/Application Support/BombVault/Backups` |
| Key | Credential Manager | Secret Service, such as KWallet | Keychain |

Without a key store, the key is in `app.key`: in the data folder on Windows, in `~/.config/bombvault-desktop` on Linux and in `BombVault/Config` on macOS. The Flatpak keeps everything in `~/.var/app/io.github.junkerderprovinz.bombvault`.

**BombVault does not start and misses its key?** Unlock the key store or put `app.key` back.

## Uninstall {#uninstall}

| System | How |
|---|---|
| Windows | **Settings > Apps** |
| AppImage | `./bombvault-linux-x86_64.AppImage uninstall-unit`. If you took disk images, then also `./bombvault-linux-x86_64.AppImage uninstall-imager`. Quit BombVault and delete the file. |
| Flatpak | `flatpak run io.github.junkerderprovinz.bombvault uninstall-unit`, then `flatpak uninstall io.github.junkerderprovinz.bombvault` |
| macOS | `/Applications/BombVault.app/Contents/MacOS/BombVault uninstall-unit` in Terminal. Quit the app and drag it to the Bin. |

Your backups and the key stay, so a new install picks up where you left off.

!!! danger "Flatpak: do not delete the app's data"
    `flatpak uninstall --delete-data` also deletes the key and every backup in the app's own folder.
