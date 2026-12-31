# Privacy policy: BombVault Android app

Last updated: 31 December 2026. This policy applies to app releases from that
date on.

## The short version

The app backs up your phone to a place you choose, and it shows and controls the
BombVault servers you run yourself. You can use either one alone. It has no
accounts, no advertising and no analytics of its own. Your backups are encrypted
on the phone and never pass through us.

It talks to your servers directly, the way a browser does. Once it is paired
with your group, it also reaches them through a relay operated by the party
named under "Who is responsible". What the app and your servers say to each
other over the relay is encrypted with a key that only your own devices hold,
so the relay passes it along without being able to read it. The relay does see
that a phone is connected, from which IP address, and which server a message is
addressed to.

## Backing up this phone

If you choose **Back up this phone**, the app runs BombVault on the phone as a
service with a notification, together with restic and rclone. It listens only on
the phone's loopback address, so nothing on the network can reach it.

- **What it reads:** the list of installed apps, the app files of those you back
  up and the folders you choose. Android shows other apps' data to nobody, so
  settings, accounts and saved games of your apps and the saved Wi-Fi networks
  are only read when you allow root access.
- **Messages, calls, contacts and calendar:** each has its own switch under **Back
  up**. The app reads your text and picture messages, call log, contacts or
  events only while that switch is on, and only to put them into your backup.
  Contacts and events of accounts such as Google need a second switch. All of it
  goes to your storage place like everything else, encrypted, and to nobody else.
- **Where it goes:** to the storage place you choose, which can be the phone
  itself, an SD card or USB stick, a server on your network, a cloud service or
  object storage. restic encrypts everything on the phone before it leaves.
- **Who can read it:** whoever has the recovery key of twelve words. The app
  makes the key on your phone and sends it to nobody, so we cannot help you if it
  is lost.

## What is stored on your phone

We get none of this, and uninstalling the app deletes all of it.

- Your server list: for each server of your group its name, its address, its
  instance ID and the SHA-256 fingerprint of a certificate you chose to trust.
- Your group's key, derived from the twelve words. It is sealed with a key that
  never leaves the Android keystore. The words themselves are not stored.
- A random device ID such as `9f2c41d07a6e85b3c0d4e1f2a7b8c9d0`. It contains
  nothing about you or your phone. The group uses it to recognise this phone.
- What the app's web view keeps for each server whose full interface you open, as
  a browser would: the session cookie once you sign in, and the interface
  settings the server's own pages store.
- For a server opened through the relay, the files of its interface (scripts,
  styles, fonts) in the app's cache, so they come through the relay only once.
  Android may clear this cache at any time.
- If the phone backs itself up: the recovery key, sealed like the group key, the
  address and login of your storage place, your plans and the history of your
  backups. The database that holds all but the key is encrypted.
- Your settings, such as the look, the app lock and whether notifications stay
  quiet.

The app takes no part in Android's own backup. If you export your settings, the
file lands in your Downloads folder. It holds your servers and settings, and your
logins only when you lock the file with a password.

## What leaves your phone

### To your own servers

The app asks each paired server what runs there while it is open, and opens the
server's full interface when you tap it. It goes to the server's own address over
HTTPS or HTTP, as the address says, and sends its session cookie the way a
browser does.

If you turn on **May change schedule and selection** for a server, the app also
sends that server the names of your apps and folders, your plans and what you
chose to back up, so it can offer them to you there. This goes over the relay,
encrypted like everything else on it. When you turn the switch off, the app tells
the server to delete all of this as soon as it reaches it. When you unpair the
server, the app asks once. If the server is off at that moment, remove the phone
from the server's **Instances** page to delete it there.

### To your storage place

Backups go straight from the phone to the place you chose, with the login you
entered. For Google Drive, OneDrive, Dropbox and similar services you sign in on
their own page in your browser. The service then hands the app a token, which
stays on the phone, and some services also tell it the name of the account so the
app can show you which one is connected. For what a service does with the
encrypted files, its own privacy policy applies.

### To the relay

The app connects to the relay only while it is paired with a group. The relay
is ParleyPort at `parleyport.halleluja.design`, on a server in Germany. Every
connection to it carries:

- A group key derived from your phrase with a one-way hash. It cannot be turned
  back into the words. Whoever presents this key joins your group, so it works
  like a password for the group.
- Your random device ID, and the ID of the server a message is for, which the
  relay needs for routing.
- Encrypted messages (AES-256-GCM, with a second key derived from your phrase
  that the relay never receives). The relay cannot read their content, which
  includes the phone's name, what runs on your servers and, when a server does
  not answer at its own address, the pages of its interface the app opens
  through the relay instead.
- Your IP address, as with any connection on the internet.

The relay keeps no record of who connects or what they send, and its error log
never contains IP addresses. The one exception is a connection that fails the
relay's own handshake, for example one that closes or stalls before it
identifies itself: its IP address is held in memory to slow down repeated
failures, and deleted within 61 minutes of that address's last failed attempt.

### When you scan a QR code

The QR code beside your phrase can be scanned instead of typing the words. The
app reads the camera picture on the phone with the free jsQR library, and
neither stores nor sends it. No one else takes part.

### When you open a link or donate

The links to the manual, GitHub, Discord, Shizuku and the version numbers open in
your browser. The app itself sends nothing there.

**Buy me a coffee** and **PayPal** open the service's own page in a window of the
app. It loads only when you tap the button. The service sees your IP address and
what you type there, and it can leave cookies in the app, as it would in a
browser. BombVault does not read any of it. For what the service does with it,
its own privacy policy applies. **Crypto** copies a Bitcoin address to the
clipboard.

**Bug report** saves a ZIP file wherever you choose, for you to attach to a bug
report. It holds the app and Android versions, the phone model, the language,
the look, the app's settings and the engine's log. Passwords, keys, the phrase
and the names and addresses of your servers stay out, and so do passwords and
tokens in the addresses the log names. Nothing is sent.

The app makes no other network requests.

## Permissions

| Permission | Used for |
| --- | --- |
| Internet and network state | Reaching your servers, the relay and your storage place, and backing up only on Wi-Fi if you want that. |
| Camera | Scanning the QR code of your phrase. Asked for when you open the scanner. |
| Biometrics | The app lock. Android checks your fingerprint or face and tells the app only whether it matched. |
| Notifications | The notification that shows BombVault is running on the phone. |
| Foreground service, start at boot and keeping the phone awake | Backing up on schedule while the app is closed, also after a restart. |
| Battery optimisation | Asking you to leave BombVault out of it, so Android does not stop a backup. |
| List of installed apps | Showing which apps you can back up. |
| All files | Backing up and restoring your folders. You allow it on Android's own page. |
| Installing apps | Bringing apps back from a backup. Android asks you about each one. |
| SMS, call log, contacts and calendar | Backing them up and adding them again on a restore. Asked for one by one, when you turn on the switch or restore them. |

Root and Shizuku are no Android permissions. The app uses them only after you
turned on **Use root** or connected Shizuku and allowed it there. With root it
reads and writes the data of other apps, the device ID of your apps and the
saved Wi-Fi networks. With Shizuku it installs apps and gives them back their
permissions without asking you about each one. You can withdraw both at any time.

Android lets only the SMS app write text messages. To bring yours back without
root or Shizuku, the app asks to be your SMS app for that moment and then hands
the role back. A message that arrives meanwhile is saved to your inbox as usual.

The app asks for no location or microphone permission. If you only
control servers, it runs nothing in the background.

## What the app does not do

- It has no analytics, telemetry or crash reporting of its own.
- It shows no advertising, and we do not sell data or share it with anyone.
- It never sends your backups, your recovery key or your logins to us.

## Keeping your data safe and deleting it

- Everything between the app and your servers over the relay is encrypted as
  described above, and the connection to the relay uses TLS.
- **Unpair a server** in Settings to remove it from the phone. Unpairing the last
  one leaves the group.
- **Uninstall the app** to delete everything it stored. Backups in your storage
  place stay there until you delete them.
- **Relay data:** while a connection is open, the relay holds what it needs to
  route it (your IP address, the group key, your device ID and the encrypted
  messages passing through) and drops all of it when the connection closes.
  Beyond that it holds nothing about you except the rate-limit entry described
  above. For any question about it, or to exercise your rights, write to the
  contact address below.

The phrase belongs to your whole group. Leaving the group on one phone does not
change the phrase on your servers. To lock a lost phone out, remove its card on
the Instances page and pair your servers again with new words.

## Who is responsible

The relay and this policy are the responsibility of:

Georg Düringer (Halleluja Design)
privacy@halleluja.design

The relay runs on a server rented from Hetzner Online GmbH, Germany, which
processes this data on our behalf.

Under the EU General Data Protection Regulation, forwarding your messages rests
on Art. 6(1)(b), because it is the service you use the app for, and the
short-lived rate-limit entry rests on Art. 6(1)(f), our interest in keeping the
relay available. You have the right to access, correct and delete your data, to
restrict or object to its processing, to receive it in a portable format, and to
complain to a data protection supervisory authority.

## Children

The app is a tool for backups and for operating your own server software. It is
not directed at children.

## Changes

When this policy changes, the date at the top changes with it, and every change
is visible in the repository's history.

## Source

The app is free software under the AGPL-3.0. Everything described here can be
checked against the source:
https://github.com/junkerderprovinz/bombvault/tree/main/android
