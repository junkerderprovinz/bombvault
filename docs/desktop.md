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

## Programs {#programs}

Click **Add** on the **Backup** page and choose **One program**. BombVault shows the programs it found on this computer. Pick one, and BombVault fills in its folder and skips what the program makes again by itself, such as its cache. Then click **Create**. On the **Backup** page your programs have a card of their own, **Programs**. The restore was tried by hand with these browsers and mail programs:

- Browsers: Firefox, LibreWolf, Waterfox, Floorp, Zen, Google Chrome, Chromium, Microsoft Edge, Brave, Vivaldi, Opera and Opera GX.
- Mail programs: Thunderbird, Betterbird and Mailspring.

A program keeps each user's data in a profile. If one of its profiles is in another folder, BombVault tells you. Then click **Add** again and choose **One folder** for it. Do the same if you moved your Thunderbird mail somewhere else yourself, otherwise it is missing from the backup.

### All other programs {#programs-other}

For the other programs BombVault looks at what is installed on this computer and at the list of [Mackup](https://github.com/lra/mackup). It recognises their folder by its name. Nobody has tried a restore with them yet, and the form says so. Check that the folder belongs to the program before you click **Create**.

- **Windows:** everything in the list of installed apps that has a folder or an entry in the Start menu, and apps from the Microsoft Store.
- **macOS:** the apps in the **Applications** folders and the programs in Mackup's list. Apple's own apps are only offered if they have a folder. Apps that keep their data in `Library/Containers` are not offered, since macOS guards that folder against other programs. Many apps also keep settings in a `.plist` file in `Library/Preferences`, which is not part of their folder.
- **Linux:** the programs in your application menu, Flatpaks, Snaps and the programs in Mackup's list. Settings, system tools and programs that run in a terminal are only offered if they are in the list. Programs made for GNOME, KDE or another desktop are only offered if they have a folder. If you installed BombVault as a Flatpak, it cannot see programs installed for all users, except those in the list. A Snap keeps part of its data in a folder numbered by version. After an update of the Snap, restored settings may be in the folder of the older version.

If BombVault finds no folder for a program, choose it with **Browse folders**. Behind the (i) the form says where to look.

For these programs BombVault only leaves out caches and lock files. It cannot tell if one is open, so close it before each backup, or files in use may be missing or incomplete. Close it before a restore too, also if it only runs in the background. Otherwise it may overwrite the restored files. If the program keeps more in other places BombVault knows, the form names them. Add those afterwards with **One folder**. Saved passwords and sign-ins may not work on another computer.

A folder that several programs use, such as `.ssh` in your home folder, is not offered here. Add it with **One folder**.

### What comes back from browsers and mail programs {#programs-limits}

Firefox, LibreWolf, Waterfox, Floorp, Zen, Thunderbird and Betterbird come back complete, on another computer too, with saved passwords, bookmarks and mail. Only card numbers saved in a browser may have to be entered again there. These programs can stay open during the backup.

Chrome, Chromium, Edge, Brave, Vivaldi, Opera and Opera GX lock saved passwords to the computer they were saved on, and also what keeps you signed in to websites. On the same computer everything comes back. On another one you get your bookmarks and browsing history, but you sign in to websites again, and you may have to turn your extensions back on. If you are moving to a new computer, export the passwords in the old browser's password settings first and import that file in the new one.

On Windows, close these browsers before each backup, scheduled ones included. While one is open, BombVault cannot read your open tabs or what keeps you signed in. The backup still runs, and its entry in BombVault says that files are missing.

Mailspring asks for the passwords of your mail accounts again on another computer.

### Bring it back {#programs-restore}

Close the program and open **Restore**. Click the program's entry, pick a backup and choose **Replace original**. The folder you have now is not lost: BombVault renames it first and shows you where it is. Its new name ends in `.bombvault-before-restore`. Delete it once everything works. To go back to it instead, close the program, delete the restored folder in your file manager and remove `.bombvault-before-restore` from the name of the other one. If you chose the folder of a program yourself, BombVault does not rename it. The restored files then replace those of the same name, and all others stay.

On a new computer, **Replace original** creates the folder if your user name is the same as before. If it is different:

1. Start the program on the new computer once and close it, so it creates its own folder.
2. In BombVault, click **Add**, choose **One program** and pick it. Note what the **Folder** field says, then close the window.
3. Open **Restore**, click the program's entry and pick a backup. This time choose **To a folder** and pick the folder you noted. BombVault renames the folder that is there first, just like above.

On Linux, the Flatpak of BombVault cannot see programs that were installed as a Flatpak as well. Use the BombVault AppImage for those.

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
