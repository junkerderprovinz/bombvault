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

You need Android 10 or newer. To back up the phone itself, it needs a 64-bit ARM processor, which almost every phone has. Servers need version 9.7.0 or newer.

To control your servers from the phone, see [Your servers in the app](android-server.md).

## Back up the phone {#phone}

1. Open the app and choose **Back up this phone**.
2. Pick a **Storage place** (table below).
3. On **Back up**, choose apps and folders, and what else goes along.
4. Write down the **Recovery key**.
5. On the **Overview**, tap **Back up now**.

After that, the app backs up by itself. By default it does so daily at 02:00, when the phone is on Wi-Fi and charging. You change that under **Settings > Schedule**.

!!! danger "Write the twelve words on paper"
    You find them under **Settings > Recovery key**. Without them, nobody can open the backup once the phone is gone, not even you.

| Storage place | Examples |
|---|---|
| **Phone** | Phone storage, SD card, USB stick |
| **Network** | SMB, SFTP, WebDAV |
| **Cloud** | Google Drive, OneDrive, Dropbox, Nextcloud, MEGA, Proton Drive |
| **Object storage** | Amazon S3, Backblaze B2, Azure, **Custom S3** |

When the place is full, **Make room** lists backups you can delete. Protected backups and the newest one stay.

Once a month, the phone reads back part of your backups and checks that everything is whole. It does so after a backup, while it charges and is on Wi-Fi without a data limit. You only hear about it when something is damaged. To turn this off, use **Check once a month** under **Settings > Storage place**.

**Data sample** in the same place sets how much each check reads, including one you start yourself. It starts at 5%, so with one check a month everything has been read once after 20 months. With values such as 7% or 30%, which don't split everything into equal parts, the check picks at random and can miss things for a long time. At 100%, it reads everything every time. If your backups are in a cloud, the phone downloads what it reads, and some providers charge for that.

## What is backed up {#plans}

- **Apps you installed.** With root also their data and permissions. Root is full access to the phone. If you never unlocked it yourself, you do not have it. Apps that came with the phone are not backed up.
- **Folders** you pick.
- **SMS, the call log, contacts and calendar.** Turn each one on under **Back up**. Without root, Android asks you to allow it.
- **Wi-Fi networks.** They need root.

More on this: [Phone backups in detail](phone-backups.md).

BombVault keeps the last three backups of each app and all backups of a folder. If your phone backs up several times a day, it also keeps the newest backup of each of the last three days. To use another number than three, set it under **Settings > Schedule** in **Backups to keep**. It then counts for folders too. In **History**, you can protect a backup or add a note.

If the stick or card is not plugged in, the backup waits and starts once it is.

!!! note "Android 12 and older, with root"
    BombVault closes each app before it saves the app's data. On these versions, Android then drops the app's alarms and reminders until you open it again. So after a backup, open your alarm clock, your messenger and anything else that should alert you by itself.

## Let it run in the background {#access}

Under **Settings > Access**:

| Setting | Why |
|---|---|
| **All files** | Without it, BombVault cannot see your folders. |
| **Battery optimisation** | Turn it off for BombVault, or Android may stop a backup at night. |
| **Phone background rules** | Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung and Asus have rules of their own. Allow BombVault there. |
| **Root** | Backs up the data of apps too. |
| **Shizuku** | A separate app for phones without root. With it, BombVault installs restored apps without asking each time. See [Shizuku](phone-backups.md#shizuku). |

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

- **Appearance** changes colours and layout on this phone.
- **Notifications** sets which messages the app sends you.
- **App lock** asks for your fingerprint, face or screen lock. You choose the picture it shows under **Appearance**.
- **Back up now tile** adds a button to the quick settings.
- **Settings backup** saves the app's settings to a file.
- **Info** has the version and a **Bug report**. The report holds no passwords or keys.

The app has no accounts, no ads and no analytics. See the [privacy policy](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md).
