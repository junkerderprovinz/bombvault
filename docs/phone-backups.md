# Phone as its own backup

BombVault on an Android phone backs up the folders of its shared storage and, on a rooted phone, the apps with their data. It runs inside the Android app with its own schedule and its own storage locations, and its interface opens in the app. Nobody else on the network can reach it.

## Folders {#folders}

The folder window starts at the root of the shared storage and offers DCIM, Pictures, Documents, Download and WhatsApp media as shortcuts. BombVault sees your files once you allow file access in the Android app. Until then the page says so.

Storage locations that work on a phone are a folder on the phone, a rest-server, SFTP and any rclone remote. A phone has no SMB or NFS mounts, no containers, no VMs and no disk images.

## Apps {#apps}

App backups need root. Without it the Apps page says so and backs up nothing.

Root works with Magisk and its forks, KernelSU, KernelSU-Next, SukiSU-Ultra, APatch and SuperSU. The root switch in the app is always there. KernelSU, APatch and their forks show su only to apps you added, so open your root manager first, allow BombVault there and turn the switch on again. Magisk and SuperSU ask when the switch is turned on. With root, the engine runs in the init mount namespace and reads the app folders on shared storage straight from /data/media, because Android hides other apps' Android/data and Android/obb behind the storage layer.

Each app has up to five parts, and each part is a backup of its own:

| Part | What it holds |
| --- | --- |
| App | The APK and its split APKs |
| Data | The app's data folder |
| Protected data | The device protected data folder |
| Shared data | `Android/data/<package>` on the shared storage |
| Media and OBB | `Android/media/<package>` and `Android/obb/<package>` |

A backup stops the app first, so nothing writes while its files are read. A restore installs the APKs, stops the app, writes the data back, gives it to the app's user again and resets its security labels. Apps that keep keys in the Android keystore are restored like every other app, so such an app may ask you to sign in again.

## Templates {#templates}

A template is a named rule: which apps, which parts, where to and when. It covers all your apps, all system apps, apps you pick, or apps with a word in their name, in any mix. Apps you install later that fit the rule join the next run.

Three templates come ready: **Apps only**, **Apps and data** and **Everything**. They cannot be changed, only copied. Each template keeps the last few backups of every part, three unless you say otherwise.
