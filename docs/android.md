# Android app

The app backs up the phone itself and controls your BombVault servers. Use either one or both.

![The Android app at its first start.](assets/screenshots/android/start-dark.png#only-dark)
![The Android app at its first start.](assets/screenshots/android/start-light.png#only-light)

## Install it {#install}

| From | Good to know |
|---|---|
| [Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design) | Same signature as the APK, so you can switch between the two. |
| [APK](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) | **Settings > Apps** on your server shows a QR code for it. |
| [F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/) | A few days later than the others. Uninstall the APK before you switch. |

You need Android 10 or newer, and a 64-bit ARM phone for backing up the phone. Servers need version 9.7.0 or newer.

To control your servers from the phone, see [Your servers in the app](android-server.md).

## Back up the phone {#phone}

1. Open the app and choose **Back up this phone**.
2. Pick a **Storage place** (table below).
3. On **Back up**, choose apps and folders, and what else goes along.
4. Set the plan. It can wait for Wi-Fi, the charger or enough battery.
5. Write down the **Recovery key**.

!!! danger "Write the twelve words on paper"
    You find them under **Settings > Recovery key**. Without them, nobody can open the backup once the phone is gone, not even you.

| Storage place | Examples |
|---|---|
| **On this phone** | Phone storage, SD card, USB stick |
| **On the network** | SMB, SFTP, WebDAV |
| **In the cloud** | Google Drive, OneDrive, Dropbox, Nextcloud, MEGA, Proton Drive |
| **Object storage** | Amazon S3, Backblaze B2, Azure, **Custom S3** |

When the place is full, **Make room** lists backups you can delete. Protected backups and the newest one stay.

## What is backed up {#plans}

- **Apps you installed.** With root also their data and permissions. Apps that came with the phone are not backed up.
- **Folders** you pick.
- **SMS, the call log, contacts and calendar.** Turn each one on under **Back up**. Without root, Android asks you to allow it.
- **Wi-Fi networks.** They need root.

More on this: [Phone backups in detail](phone-backups.md).

The last three backups of an app and every backup of a folder are kept. Change the number in the plan. In **History**, you can protect a backup or add a note.

If the stick or card is not plugged in, the backup waits and starts once it is.

!!! note "Android 12 and older, with root"
    Open your messenger and your alarm clock once after a backup. Android holds back their alarms until you do.

## Let it run in the background {#access}

Under **Settings > Access**:

| Setting | Why |
|---|---|
| **All files** | Without it, BombVault cannot see your folders. |
| **Battery optimisation** | Turn it off for BombVault, or Android may stop a backup at night. |
| **Background rules of the phone** | Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung and Asus have rules of their own. Allow BombVault there. |
| **Root** | Backs up the data of apps too. |
| **Shizuku** | Installs restored apps without asking each time. |

## Restore {#restore}

On **Restore**, pick a backup and choose what comes back, to the original place or into a folder.

- An app's data comes back as it was. What the app saved since then is gone.
- SMS, calls, contacts and events are added to what is on the phone, and nothing appears twice.
- For SMS without root, Android asks whether BombVault may be your SMS app. Say yes. Your own SMS app takes over again right after. With Shizuku, this question does not come up.
- Wi-Fi networks come back on Android 11 and newer.
- Without root or Shizuku, Android asks you about each app.

## Move to a new phone {#move}

1. Install the app on the new phone and tap **Move from an old phone**.
2. Plug in the card or stick, or connect to the storage place.
3. Enter the twelve words of the old phone.
4. Pick what to bring over.

## Settings of the app {#settings}

- **Appearance** changes the look on this phone and switches kinds of notifications off.
- **App lock** asks for your fingerprint, face or screen lock.
- **Back up now tile** adds a button to the quick settings.
- **Settings backup** saves the app's settings to a file.
- **Info** has the version and a **Bug report**. The report holds no passwords or keys.

The app has no accounts, no ads and no analytics. See the [privacy policy](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md).
