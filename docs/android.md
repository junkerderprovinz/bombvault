# Android app

The Android app does two things, and you can use either one or both. It backs up the phone itself, with its apps and folders, and it controls the BombVault instances of your group. When you open it for the first time, it asks whether you want to **Back up this phone**, **Control an instance** or both. You can add the other one later in the settings.

The tabs at the bottom are **Overview**, **Back up**, **Restore**, **History** and **Instances**. The overview shows the last and the next backup, how your instances are doing and, under **This needs you**, what is still open, such as a recovery key you haven't written down.

## Getting the app {#install}

- **Settings, Apps:** the Android app's card offers the APK for the release your server runs, with a QR code to scan from the phone, and links the F-Droid listing.
- **APK:** every release has `bombvault-android.apk` on its release page, and [this link](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) always downloads the latest build. It needs Android 10 or later, and Android asks once whether the app you open the file with may install apps.
- **Google Play:** [BombVault on Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). It is signed with the same key as the APK, so either one installs over the other.
- **F-Droid:** [BombVault on F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid builds the app from the source and signs it with its own key, so a new release reaches it a few days later. To switch between the F-Droid app and the APK, uninstall the other one first.

Pair the app with servers on version 9.7.0 or later. A server on an older version can be in the same group, but it shows the phone as a plain instance.

## BombVault on the phone {#phone}

BombVault runs on the phone itself and needs no server for this. It takes a 64-bit ARM phone. restic and rclone come with the app, and every backup is encrypted.

While BombVault runs, a notification keeps it alive, and it starts again after a restart of the phone. Android asks once to allow notifications.

### Storage place {#storage}

Choose it under **Settings, Storage place**:

- **On this phone:** a folder in the phone storage, on an SD card or on a USB stick.
- **On the network:** SMB, SFTP or WebDAV.
- **In the cloud:** Google Drive, OneDrive, Dropbox and others with a sign-in in the browser, services such as MEGA and Proton Drive with your login, others with an API key or token from your account, and Nextcloud, ownCloud, OpenCloud, OxiCloud or Seafile on your own server. If your account uses two-factor sign-in, you can also enter the code for MEGA, Proton Drive, iCloud Drive and Internxt.
- **Object storage:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift and many more, with **Custom S3** for any other service that works like S3.

BombVault connects before it saves anything, so a wrong address or password shows up right away. When the place gets full, the overview says so and **Make room** lists the backups you can delete. Protected backups and the newest one always stay.

### Apps, folders and plans {#plans}

On **Back up** you choose the apps and folders, and what else of the phone goes along: the saved Wi-Fi networks, SMS, the call log and the contacts. The main plan backs everything up on the schedule you set. If you like, it waits for Wi-Fi, for the charger or for enough battery. You can add plans of your own for apps, folders or the phone, and a plan that deletes the backups of apps you removed long ago. The **Back up now** tile in the quick settings starts a backup without opening the app.

With root, the permissions of each app are backed up too. Tap an app in the list to leave its permissions out. Apps that came with the phone are not backed up. BombVault leaves itself out as well, its settings go along with the backup on their own.

SMS, the call log and the contacts need root too, because the app asks Android for none of these permissions. Received and sent text messages are backed up, but pictures and other attachments are not. Contacts that belong to an account, such as Google, come back with its sync, so BombVault takes only those that live on the phone alone. Contact groups stay behind.

The last three backups of each app and every backup of a folder are kept until you choose a number of your own in the plan. In **History** you can write a note on a backup and protect it. A protected backup stays whatever the number says.

When a backup fails or is overdue, BombVault tells you with a notification. You can turn off each kind of notification in the app's settings under Appearance. If your backups go to a stick or card that isn't plugged in, a due backup waits and starts within a minute once you plug it in.

With root, BombVault stops an app while it reads its data, so nothing changes halfway. On Android 13 and later the app keeps its alarms and scheduled jobs. On older versions Android holds them back until you open the app again, so open your messenger and your alarm clock once after a backup there.

### Access {#access}

**Settings, Access** shows what BombVault may do on the phone:

- **All files:** without it BombVault can't see your folders. Android opens the page where you allow it.
- **Root:** Android lets no app read the data of another one, so without root only the apps themselves are backed up. With root their settings, accounts and saved games come along, and so do the Wi-Fi networks, SMS, the call log and the contacts. Your root manager asks you once, and you can turn root off again on the same page. Some root managers, such as APatch and KernelSU, don't ask. Allow BombVault in their app list first.
- **Shizuku:** installs restored apps without root and without asking you about each one. You start it yourself after every restart of the phone. The app lists the editions you can choose from and opens the one you pick. [Shizuku](https://shizuku.rikka.app/download/) itself had its last release in May 2025. Forks that are still looked after, such as [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) and [the one by HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), work too and suit newer Android versions better.
- **Battery optimisation:** turn it off for BombVault, or Android may stop a backup at night.
- **Background rules of the phone:** phones from Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung and Asus have rules of their own for apps in the background. The button takes you there. Allow BombVault, or a planned backup may not start.

### Recovery key {#key}

The key is twelve words. Write them on paper under **Settings, Recovery key** and keep the note somewhere safe. Without them nobody can open the backup once the phone is gone, not even you. Before the app ticks this off, it asks you for three of the words.

### Restoring {#restore}

On **Restore** you pick a backup and bring back everything, all apps, all folders or single entries. You decide which parts of an app come back and whether they go to the original place or into a folder of your choice. Without root Android asks you about each app it installs, unless Shizuku runs.

The data of an app comes back exactly as it was backed up, and what the app saved since then is gone. Files in the shared folders of an app, such as the pictures of a messenger, stay. Wi-Fi networks come back on Android 11 and later. SMS, calls and contacts are added to what is on the phone, and nothing appears twice.

If an app doesn't run on this phone, BombVault says so before you start. When you install an app again that still has data in a backup, a notification offers to bring it back. This needs root.

With root you can also take over the device ID of the apps. The phone then restarts once at the end.

### Moving to a new phone {#move}

Install the app on the new phone and tap **Move from an old phone**. Plug in the SD card or USB stick, or connect to the place where the backup is. Then enter the twelve words of the old phone. BombVault shows what it found, and you bring over all of it or a selection, together with your plans and settings.

## Pairing by QR code {#pairing}

1. On any server of your group, open **Settings, Pairing** and choose **Show phrase**. The twelve words appear with a QR code beside them.
2. In the app, open **Settings, Instances** and tap **Pair instance**. Tap **Scan QR code** and point the phone at the code, or paste or type the words. Android asks for the camera the first time you open the scanner.
3. The phone then waits in the **Waiting for approval** card under **Settings, Pairing** on the servers of the group. Press **Approve** on one of them. The words alone let no new device in, see [Pairing instances](offsite-recovery.md#pairing).

The phone joins the group like another instance and gets every server in it. It reads what runs on each server through the group without a sign-in, at home directly and away from home over the relay. How the group itself works is described under [Pairing instances](offsite-recovery.md#pairing).

The app joins the group through its relay, also at home. If your instances use a **Self-hosted** relay, scan the code: it carries the relay's address, and the twelve words alone don't. With **This instance**, the phone follows your instances to that relay and uses **ParleyPort** while that relay is down.

**Unpair** beside an instance takes it off the phone. When you unpair the last one, the phone leaves the group.

## Away from home {#away}

The app first tries a server at its own address. When that does not answer, as on the mobile network, it opens the server's interface through the group's relay instead. A server of the group whose address the app does not know yet opens the same way. If neither the address nor the relay answers, the **Instances** tab shows it as **Unreachable**.

Over the relay the page reaches what a paired phone reaches at home, described below. Signing in with the password and saving files work only at the server's own address. Progress bars update every two seconds instead of continuously. The interface's files stay on the phone after the first visit, so later visits load faster. A server older than 10.0.0 opens only at its own address.

The app takes an answer only when the server signed it with the key the app pinned when it first met that server. If the server later answers with another key, the app shows you the new key's fingerprint, and the page opens only after you trust it.

## Switching instances {#switch}

The **Instances** tab shows one instance at a time, with its jobs, its latest runs and whether it is **Connected** or **Unreachable**. You can start a job there, or cancel one that runs. If you have more than one instance, tap its name at the top to switch.

**Open the full interface** opens the instance's own pages in a window, directly at home and through the relay otherwise. The back arrow beside the instance's name closes it.

## Signed in on a paired phone {#sign-in}

A phone paired with your group opens each of its servers already signed in. Before it loads a page, it asks that server over the group for a session, and a server hands one only to a member that is a phone.

A paired phone does not get everything a password does. Its session reaches a fixed list of what the app shows: the overview, the runs and the activity log, the backups to look at, start, check and restore, the anomalies, the update check and the Instances page to look at, without the received repositories and pull sources of its members. On the backups and entry pages it can also take an entry into the schedule or out of it, decline it, tag a backup, sweep a ZFS tree and look for entries in the backup storage. Adding an entry stays with the web interface, because the new entry is picked from the server's folders. Storage locations, ZFS servers and commands come back with their addresses, logins and secrets removed.

A restore that replaces the original backs up the current state first: a container, a VM, a folder set, a whole Compose stack with its project folder, a flash plugin (the flash is backed up) and a database dump imported into the live database (the container is backed up). If that backup fails, nothing is replaced. A restore into a folder, and a database dump saved to a folder, goes into a new folder inside the restore folder set under **Settings, Restore**, and the window offers no other.

Under **Other sources**, **From an old backup folder** opens the repository of another instance with its key or recovery kit. A repository on the network opens with the sign-in you type, which is used for that session only and never sent back. A folder on the server opens only from inside the restore folder, and every entry comes back as files in a new folder there: a container or a VM is not recreated from the phone. **Import from the Appdata.Backup plugin** and **Jobs from Duplicati, Duplicacy or Borg** need a sign-in at the server itself, because they read folders anywhere on the server or create storage locations and sign-ins.

An anomaly acknowledged or marked as expected on the phone keeps the old backups it holds until someone signs in with the password and chooses **Stop keeping old backups** among the closed findings. Keys, the recovery kit, key deposits, settings and deleting backups stay with a sign-in at the server itself, and everything else answers that it needs that sign-in. Over the relay the same list applies, also on a server without a password.

Every phone the group has let in signs in by itself, and there is no switch for it. A password reset signs every phone out, and the phones sign in again by themselves. To keep one phone out, remove it on the Instances page.

## Certificates {#certificates}

A self-signed certificate is trusted once by its SHA-256 fingerprint. The app asks when you first open the server's full interface. When the server later shows a different certificate, the app warns you and opens it only after you trust the new one.

## The phone on the Instances page {#instances}

The phone gets its own card on the Instances page of every server in the group, marked as an Android app and with the name the phone has in Android's settings. It has no scorecard, because the phone keeps its own backups to itself. **Remove** takes it off the page and ends its session at once, as does switching off **Poll this instance** under **Monitoring** in its details. **Remove** also takes back the login the phone got for this server's receiver. Its backups there stay, and once you switch the phone on again, it can sign in to the receiver from its overview. Switching a phone off keeps that login. The phone still knows the words, so it shows up again when its app opens, but switched off, and it gets no session until someone switches it on. For a lost phone remove its card on every server, or let every instance **Leave group** and pair them again with new words. Leaving the group takes back the receiver logins of all its phones as well.

A phone paired before 10.0.0 starts signing its calls on its first visit after the update, and each server keeps the first key it gets for the phone. If someone else who knows the group's words gets there first while the phone is offline, that server turns the phone away from then on, and the app can no longer open it over the relay. To fix this, sign in to that server in a browser, choose **Forget key** on the phone's card on the Instances page and then **Confirm forget**, and open the app again. The server takes the phone's own key on its next call. If the phone is turned away again, someone else has the words: let every instance **Leave group** and pair them again with new words, as for a lost phone.

## Nodes {#nodes}

[Nodes](nodes.md) are looked after in the web interface. A paired phone's session does not reach them, so the app shows no node cards on the Instances page, no **Nodes** card on the overview and no node sections under **Backups**, and **Show phrase** in the **Add** window answers that it needs a sign-in at the server itself. Open the server in a browser and sign in with the password to add a node, change where its backups go or restore one of its entries.

## Settings {#settings}

The gear opens the app's settings. Besides storage place, schedule, recovery key, access and instances you find there:

- **Appearance:** light or dark, colours, corners, labels, animation and more. The look belongs to this phone and leaves your instances as they are. Notices you closed come back here too.
- **App lock:** asks for your screen lock when you open the app, with a fingerprint or face if you like, and again after the time you choose.
- **Back up now tile:** adds the tile to the quick settings.
- **Settings backup:** saves your instances and the app's settings in a file and brings them back. With a password the whole file is encrypted and can hold your logins. Before anything is replaced, the app shows what the file contains. The **Automatic backups** card writes such a file on its own every few days and keeps as many as you set.
- **Info:** the version, **What's new**, the components, and a **Bug report** to save as a ZIP file when something goes wrong. It holds no password, key or phrase.

The app speaks the language of your phone.

## Downloads and uploads {#files}

A paired phone's session saves one kind of file: a database dump downloads into the phone's Downloads folder when the app opens the server at its own address. For everything else sign in with the password at the server's own address first. Signed in that way, exports, recovery kits and flash ZIPs land in the phone's Downloads folder, as they would from a browser, and a settings import opens the phone's file picker. Over the relay no file is saved.

## On a touch screen {#touch}

Nothing hovers under a finger, so a control dims while it is held, and a button with a brand logo lights up in its brand colour until the finger lifts. A long press on a button counts as a slow tap and opens no link menu. A tap on a greyed-out button shows why it is greyed out, until you tap somewhere else.

## In a browser instead {#browser}

Chrome and Edge can install BombVault's web interface as an app in its own window, on a phone as on a computer. Nothing is cached, so an update shows at once.

## Privacy {#privacy}

The app has no accounts, no advertising and no analytics. It runs in the background only to back up the phone, when you asked for that. Its [privacy policy](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) lists what it stores and what it sends where.
