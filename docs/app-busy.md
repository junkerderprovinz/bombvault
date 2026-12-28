# When the app is busy

A backup stops its container. With this card, a scheduled backup waits while someone uses the app and tries again later. A backup you start yourself never waits.

![The When the app is busy card of a Plex container with the activity check set up.](assets/screenshots/backups/app-busy-dark.png#only-dark)
![The When the app is busy card of a Plex container with the activity check set up.](assets/screenshots/backups/app-busy-light.png#only-light)

## Set it up {#app-busy}

Open the container under **Backups**, then its **Settings** tab, and go to **When the app is busy**.

| Setting | What it does |
|---|---|
| **Activity check** | Asks Plex, Jellyfin or Emby whether someone is watching. For Plex you enter nothing else. For Jellyfin and Emby, create an API key in their dashboard, which is a password for programs, and enter it in **API key**. |
| **Ignore paused sessions after** | A paused film stops counting after this time. |
| **Back up when the server does not answer** | On: the backup runs. Off: it waits. |
| **Wait while the container sends data** | For other apps. The backup waits until the container has sent hardly any data for a while. You set the limit in **Busy from** and the minutes in **Quiet for**. |
| **Try again every** | The time between two tries. |
| **Try only within a time window** | Limits the tries to these hours. |
| **Wait at most** | The longest wait. |
| **At the end of the wait** | **Give up** skips it and reports that on the overview under **Needs you**. **Back up anyway** stops the container. |

A waiting backup says **Deferred** with the time of the next try. The rest of the run goes on. You get one message when the wait starts and one when it ends.

## Example: Plex waits while someone watches {#example-plex}

The full backup runs at 03:00. Nobody should see a film stop, but Plex should be backed up before the morning.

1. Open **Backups**, click `plex`, then **Settings**.
2. Set **Activity check** to **Plex**.
3. Set **Ignore paused sessions after** to `30` min.
4. Set **Try again every** to `15` min.
5. Switch on **Try only within a time window** and set it to `22:00` and `06:00`.
6. Set **Wait at most** to `3` h and **At the end of the wait** to **Back up anyway**.

Someone still watches at 03:00, so the backup waits. The film ends at 04:10, and the try at 04:15 backs up Plex. If the film ran until 06:00, Plex would be backed up then anyway.

## Your own check {#own-check}

Do you know a command that tells whether the app is busy? Then enter it on the same tab under **Commands before and after**, in **Pre-backup command**. It runs inside the container. This example is for a game server that writes its number of players to the file `/tmp/players`:

```sh
[ "$(cat /tmp/players)" = 0 ] || exit 75
```

Replace `cat /tmp/players` with a command that prints `0` when nobody uses the app. If it prints anything else, the line ends with code 75 and the backup waits. Any other code except 0 fails the backup.

## A simpler way {#idle}

**Wait until the app is idle** on the same tab starts the backup as soon as the app is quiet. What counts as quiet is set under **Settings > Schedule > Idle before backup**: **CPU below**, **Traffic below** and **For at least**. For a container on the host network, only the CPU counts.

Something does not work? See [A backup says Deferred](troubleshooting-backups.md#deferred-backups).
