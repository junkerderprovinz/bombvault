# Notifications

BombVault tells you when a backup fails, is overdue or succeeds. Set it up under **Settings > Notifications**.

![Settings, Notifications with the Gotify channel filled in.](assets/screenshots/notifications/gotify-dark.png#only-dark)
![Settings, Notifications with the Gotify channel filled in.](assets/screenshots/notifications/gotify-light.png#only-light)

## Add a channel {#channels}

1. In **Channels**, click **Add channel** and pick a service.
2. Fill in the fields.
3. Choose under **Notify** when it speaks up: **Never**, **Only on failure** or **On success and failure**. A new channel starts on **Only on failure**. A backup that left something out counts as a failure too.
4. Switch the channel on.
5. Click **Send test**. The line below says whether it worked.

| Channel | What you need |
|---|---|
| **Unraid notifications** | The [SSH link to the host](vm-backup-ssh-setup.md). Unraid only. |
| **ntfy** | The address with your topic, a channel name you make up. A token only for protected topics. |
| **Gotify** | Server address and app token |
| **Discord**, **Slack** | A webhook address |
| **Matrix** | Homeserver, access token, room ID. The account must be in the room. |
| **Email (SMTP)** | Server, port, sign-in and addresses |
| **Apprise** | For **Apprise API URL**, the address of your Apprise API container. If your services are saved there, it ends in `/notify/<key>`, and **Tags** picks some of them. Otherwise it ends in `/notify`, and you enter the services under **Apprise addresses**, such as `tgram://` for Telegram. |
| **Webhook** | Any address, see [below](#webhook) |
| **Healthchecks** | A ping address, see [below](#healthchecks) |

You can add several channels of one kind. A failed message is tried up to three times.

## What is reported {#what}

| Switch | What it does |
|---|---|
| **Summarise scheduled runs** | Sends one message per run instead of one per entry. Urgent ones, such as a frozen VM, still go out at once. |
| **Notify on container update** | Tells you when a container was updated after its backup. |
| **Report overdue backups** | Checks daily at 09:00 for entries whose last good backup is more than twice as old as their plan allows. |
| **Weekly digest** | Sends a summary once a week. |

Which anomalies are reported is set under [Anomalies](anomalies.md#settings).

## Example: Gotify on your phone {#example-gotify}

Failures should ring, successes should stay quiet.

1. In Gotify, open **Apps**, create `BombVault` and copy its token.
2. In BombVault, switch on **Summarise scheduled runs**.
3. Click **Add channel** and pick **Gotify**.
4. Enter `https://gotify.example.com` as **Server URL** and paste the token into **App token**.
5. Set **Notify** to **On success and failure**. Leave the priorities at 8 for failures and 5 for successes. Gotify's Android app makes a sound from 8 up.
6. Switch the channel on and click **Send test**.

## Example: ntfy without an account {#example-ntfy}

1. Click **Add channel** and pick **ntfy**.
2. Enter an address with a topic that is hard to guess, such as `https://ntfy.sh/bombvault-tower-7f3k`. Anyone who knows it can read it.
3. Subscribe to the same topic in the ntfy app.
4. Switch the channel on and click **Send test**.

## Healthchecks {#healthchecks}

[Healthchecks.io](https://healthchecks.io) raises the alarm when BombVault goes silent. Add a **Healthchecks** channel and paste the **Ping URL**. BombVault pings it at the start and the end of every backup.

All sections use the same address and so the same check, which is what Healthchecks calls a task it watches. It stays red until the failed entry has a good backup or you acknowledge the failure under **Needs you**. To give a section its own check, click **Exception** in this channel's settings and enter that check's ping URL.

## Webhook {#webhook}

Choose **Method**, **Headers** and **Body**. These placeholders work in the address, the headers and the body:

| Placeholder | Becomes |
|---|---|
| `%%title%%`, `%%body%%` | The title and the text |
| `%%ok%%` | `true`, or `false` for a failure |
| `%%event%%` | What happened, such as `container.failed` |
| `%%severity%%` | `info`, `success`, `warning`, `failure` or `critical` |
| `%%importance%%` | `normal`, `warning` or `alert` |
| `%%key%%` | The section, such as `container` |
| `%%link%%` | A link, if there is one |
| `%%time%%` | The time in UTC |
| `%%source%%` | `BombVault` |

The default body is `{"title":"%%title%%","message":"%%body%%","ok":%%ok%%}`.

## Good to know {#secrets}

Tokens and passwords are stored encrypted and never shown again. If you change a channel's address, enter its token again.

Nothing arrives? See [Notifications do not arrive](troubleshooting.md#notifications-do-not-arrive).
