# Phone as its own backup

BombVault on an Android phone backs up the folders of its shared storage and, on a rooted phone, the apps with their data. It runs inside the Android app with its own schedule and its own storage locations, and its interface opens in the app. Nobody else on the network can reach it.

## Folders {#folders}

The folder window starts at the root of the shared storage and offers DCIM, Pictures, Documents, Download and WhatsApp media as shortcuts. BombVault sees your files once you allow file access in the Android app. Until then the page says so.

Storage locations that work on a phone are a folder on the phone, a rest-server, SFTP and any rclone remote. A phone has no SMB or NFS mounts, no containers, no VMs and no disk images.

## Apps {#apps}

The apps themselves, their APK files with every split, are backed up without root. Their data, and later their permissions and the Wi-Fi networks, need root. The Apps page greys out the parts that need root on a phone without it.

Root works with Magisk and its forks, KernelSU, KernelSU-Next, SukiSU-Ultra, APatch and SuperSU. The root switch in the app is always there. KernelSU, APatch and their forks show su only to apps you added, so open your root manager first, allow BombVault there and turn the switch on again. Magisk and SuperSU ask when the switch is turned on. With root, the engine runs in the init mount namespace and reads the app folders on shared storage straight from /data/media, because Android hides other apps' Android/data and Android/obb behind the storage layer.

Each app has up to six parts, and each part is a backup of its own:

| Part | What it holds |
| --- | --- |
| App | The APK and its split APKs |
| Data | The app's data folder |
| Protected data | The device protected data folder |
| Shared data | `Android/data/<package>` on the shared storage |
| Media and OBB | `Android/media/<package>` and `Android/obb/<package>` |
| Permissions | The runtime permissions the app was granted |

A backup stops the app first, so nothing writes while its files are read. A restore installs the APKs, stops the app, writes the data back, gives it to the app's user again and resets its security labels. Apps that keep keys in the Android keystore are restored like every other app, so such an app may ask you to sign in again.

### Apps without root {#no-root}

The Android app lists each app's APK files, which every app may read, and the engine backs them up like any other files. An APK backup does not stop the app. To restore one, the engine puts the APKs in a folder of the Android app, and the app hands them to the system installer. Android shows its own confirmation for each app, and the first time it asks you to allow BombVault to install apps. The Apps page shows how many apps wait for that confirmation, and the installer only runs while BombVault is open.

### Shizuku {#shizuku}

With [Shizuku](https://shizuku.rikka.app/) running and allowed for BombVault, a phone without root installs restored apps without a confirmation for each one and gets their runtime permissions back with `pm grant`. The phone card shows whether Shizuku is missing, not running, waiting for your permission or ready, with a button to ask for it. Shizuku has to be started again after every reboot of the phone. App data still needs root, because the shell rights Shizuku gives reach it only on Android 10 and older.

## Templates {#templates}

A template is a named rule: which apps, which parts, where to and when. A rule can take your apps, system apps, apps with a word in their name, apps that carry a label and apps updated in the last few days. These narrow each other: "your apps with the label Banking, updated in the last 30 days" is exactly that. Apps you pick by hand always join, and the preview in the editor lists the installed apps the rule takes right now. Apps you install later that fit the rule join the next run. Each template card shows its rule as one sentence.

Three templates come ready: **Apps only**, **Apps and data** and **Everything**. They cannot be changed, only copied. Each template keeps the last few backups of every part, three unless you say otherwise. Protected versions are kept on top of that.

## Versions {#versions}

Every backup of a part stays a version of the app until the keep rule ages it out. Open an app on the Apps page to see its versions with the part, the time and the size. Each version has a note, for example "before the update", and a switch to protect it. A protected version is never forgotten by the keep rule, however old it gets. BombVault marks its snapshot with the tag `protected` in the repository and removes the mark when you turn protection off. A storage location that is append-only refuses the mark and the cleanup alike, so nothing is forgotten there anyway.

**Restore this version** puts that one part back, with the same second press as every restore.

## Labels {#labels}

An app can carry several labels, such as Banking or Work. Add them as chips in the details of an app. Labels are kept when an app is uninstalled, so a reinstalled app finds them again. Templates can pick apps by label, and a label matches in any case.

## Schedule conditions {#conditions}

A template with a schedule can wait for the phone: only while it charges, only on an unmetered Wi-Fi, only with the battery above a level you set, only while the phone is idle. A run that comes due while a condition fails is held back and starts as soon as all of them hold. A run you start yourself ignores the conditions.

The engine cannot read the battery or the network, so the Android app writes them to `conditions.json` next to `apps.json` and refreshes the file every few seconds while the engine runs. When the file is missing or older than three minutes the conditions count as unknown and a template that has conditions does not run. Templates without conditions never look at it.

## Permissions {#permissions}

The permissions part saves which runtime permissions an app was granted, such as camera or contacts, as read from `dumpsys package`. A restore grants them with `pm grant` after the app and its data are back, and only those the installed version of the app declares. The run log lists the ones that were skipped or that the system refused. Backing up permissions needs root. Restoring them also works without root when [Shizuku](#shizuku) is ready.

### Device ID {#ssaid}

With root, the permissions part also records the app's device ID, the per-app `Settings.Secure.ANDROID_ID` that Android keeps in `/data/system/users/<user>/settings_ssaid.xml`. The file is binary XML from Android 12 on and plain XML before, and BombVault reads both. A backup only reads it and never restarts anything.

The restore option **Take the device ID along** is on by default when the phone has root. After every app of the run is restored, the engine writes all chosen device IDs into the file in one go and restarts the Android interface once, with `setprop ctl.restart zygote`. The phone is away for about half a minute and nothing is lost, but every app is closed. Android keeps the IDs in memory, so a value only holds after that restart. An ID is only put back for an app that is installed, and the run log names the apps that were skipped. The ID belongs to the app's signature, so restore it only for the same app.
## Wi-Fi networks {#wifi}

A card on the Apps page backs up the networks the phone has saved, with their security type and passphrase, read as root from `WifiConfigStore.xml` (Android 11 and newer keep it below `/data/misc/apexdata/com.android.wifi`, Android 10 in `/data/misc/wifi`). Enterprise networks and networks named by a hex string are left out. The passphrases go into the backup only. The page shows the number of networks and the time of the last backup, never a passphrase.

A restore never writes the system file. It adds each network that the phone does not know yet with `cmd wifi add-network` and never switches Wi-Fi off or on. Android 10 has no such command, so a restore there only reports that it cannot add networks.
