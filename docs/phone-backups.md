# Phone backups in detail

What is saved depends on whether your phone has root, which is full access to the system. Phones are sold without it, and BombVault works without it too. How to set up the backup is on [Android app](android.md#phone).

## Parts of an app {#apps}

| Part | What it holds | Needs root |
|---|---|---|
| App | The app's install files (APK) | No |
| Data | Settings, accounts, saved games | Yes |
| Protected data | What the app needs before the first unlock, such as the alarms of a clock | Yes |
| Shared data | `Android/data/<package>` | Yes |
| Media and OBB | Large game data and media: `Android/media/<package>` and `Android/obb/<package>` | Yes |
| Permissions | The permissions you gave, and the device ID | Yes |

You can bring back each part on its own.

Apps that came with the phone are left out.

With root, BombVault stops an app before it reads its files.

## Messages, calls, contacts and calendar {#records}

These work with and without root. Each has a switch under **Back up**.

| Switch | What is saved | What stays out |
|---|---|---|
| **SMS** | Received and sent texts, picture messages (MMS) and group messages, with everything attached | Drafts, unsent messages and MMS you never downloaded |
| **Call log** | Number, time and length of each call | |
| **Contacts** | Contacts saved only on the phone, with photo | Contact groups, and contacts of an account such as Google unless you turn on **Also from accounts** |
| **Calendar** | Events saved only on the phone, with reminders and guests | Calendars of an account such as Google unless you turn on **Also from accounts** |

An account brings its own contacts and events back when it syncs. To save them too, turn on **Also from accounts** below the switch. A restore then adds what is missing on the phone, but not to the account. On a new phone, sign in to the account and let it sync first, or some entries show up twice.

If the phone cannot read a picture, BombVault saves the message without it. The history then says how many are missing.

While BombVault backs up your messages, copies of the pictures lie on the phone. If the phone is too full for that, the backup of your messages fails and says how much space is missing.

If a switch says **Not allowed by Android**, turn it on again. Android then asks once more, or opens the settings page of the app, where you allow it under **Permissions**. If you take a permission away later, the backup fails and says which one is missing.

## Restoring an app {#restore}

Pick the backup and the app on **Restore**, as described in [Android app](android.md#restore). BombVault installs the app, stops it and writes its data back. Some apps ask you to sign in again. Without root, Android asks you to confirm each app, and BombVault has to stay open.

## Root {#root}

Magisk and its forks, KernelSU, KernelSU-Next, SukiSU-Ultra, APatch and SuperSU work.

- **Magisk, SuperSU:** turn on **Use root** under **Settings > Access** and confirm.
- **KernelSU, APatch and forks:** allow BombVault in the root manager first, then turn **Use root** on.

## Shizuku {#shizuku}

Without root, [Shizuku](https://shizuku.rikka.app/) installs restored apps without asking each time. It also gives back permissions that an earlier backup with root saved. App data still needs root. Start Shizuku again after every restart of the phone.

Its last release is from May 2025. For new Android versions, try [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) or [the fork by HSSkyBoy](https://github.com/HSSkyBoy/Shizuku).

## Permissions and device ID {#permissions}

An app gets back the permissions it had, if it still asks for them. The run log names any the system refused.

Some apps recognise the phone by its device ID. With root you can take the old ID along: when you restore, turn on **Take over the device ID of the apps** under **For advanced users**. Once everything is back, the phone restarts once.

## Wi-Fi networks {#wifi}

With root, saved networks and passwords are backed up, except company networks with a user name. A restore adds the ones the phone does not know. Android 10 cannot do this.
