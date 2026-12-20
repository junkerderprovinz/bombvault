# Phone backups in detail

What a backup of your phone holds depends on root, and Shizuku makes restoring easier. How to set the backup up is described under [Android app](android.md#phone).

## What goes into the backup {#apps}

BombVault backs up the folders you pick and the apps you installed. Without root that is the app itself, its APK with every split. With root the other parts come along:

| Part | What it holds |
| --- | --- |
| App | The APK and its split APKs |
| Data | The app's data folder, with settings, accounts and saved games |
| Protected data | The device protected data folder |
| Shared data | `Android/data/<package>` on the shared storage |
| Media and OBB | `Android/media/<package>` and `Android/obb/<package>` |
| Permissions | The permissions you gave the app, and its device ID |

Each part is a backup of its own, so you can bring back a single one later.

Apps that came with the phone are left out, and with them your text messages, contacts and call log.

With root, BombVault stops an app before it reads the files, so nothing is written in the meantime. A backup of the app alone doesn't stop it.

## Restoring an app {#restore}

A restore installs the app, stops it, writes its data back and hands the files to the app again. An app that keeps its keys in the Android keystore may ask you to sign in again.

Without root, Android asks you to confirm each app, and the first time also whether BombVault may install apps. This only works while BombVault is open.

## Root {#root}

BombVault works with Magisk and its forks, KernelSU, KernelSU-Next, SukiSU-Ultra, APatch and SuperSU. Magisk and SuperSU ask you as soon as you turn on **Use root** under **Settings, Access**. KernelSU, APatch and their forks don't ask, so open your root manager first, allow BombVault there and then turn the switch on.

## Shizuku {#shizuku}

With [Shizuku](https://shizuku.rikka.app/) running and allowed for BombVault, a phone without root installs restored apps without asking about each one. It also gives them back the permissions an earlier backup with root has saved. Start Shizuku again after every restart of the phone. The data of your apps still needs root.

## Permissions and device ID {#permissions}

A restore gives an app back the permissions it had, such as camera or contacts, as long as the installed version still asks for them. The run log names the ones the system refused.

Android gives every app a device ID of its own, and some apps recognise the phone by it. With root you can take the IDs over when you restore. BombVault writes them all in one go at the end and restarts the Android interface once, because Android reads them only then. The phone is away for about half a minute, nothing is lost, and every app is closed. An ID belongs to the app's signature, so it only fits the same app.

## Wi-Fi networks {#wifi}

With root, BombVault backs up the saved Wi-Fi networks with their passwords. Company networks with a user name are left out. A restore adds the networks the phone doesn't know yet and never switches Wi-Fi off. Android 10 has no command for this, so there BombVault only reports that it can't add them.
