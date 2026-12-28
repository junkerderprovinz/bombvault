# Your servers in the app

Start and check backups from your phone, at home and away.

## Pair the phone {#pairing}

1. On a server, open **Settings > Pairing** and click **Show phrase**, or **Generate phrase** the first time. A QR code shows beside the words.
2. In the app, open **Settings > Instances**, tap **Pair instance**, then **Scan QR code**.
3. On the server, click **Approve** under **Waiting for approval**.

The phone gets every server of the group. If you run your own [relay](pairing.md#relay), a server that passes messages on when you are away, use the QR code. Only it carries the relay's address. **Unpair** removes a server from the phone.

## Use it {#switch}

The **Instances** tab shows one server with its jobs and last runs. Start or cancel a job there, or tap the name to switch servers. **Open the full interface** opens the server's own pages, already signed in.

Away from home, this goes through the relay.

## What a phone may do {#sign-in}

| In the app, without a password | Only in a browser: open the server's address and sign in with the password |
|---|---|
| Look at everything | Change settings and storage locations |
| Start and cancel backups | Delete backups |
| Restore, with a backup of the current state first | Keys and recovery kit |
| Put an entry on the schedule or take it off | Add entries, manage [nodes](nodes.md) (other BombVaults this server plans) |
| Acknowledge [anomalies](anomalies.md), which closes a warning about an unusual backup | Save files, except database dumps |

- A restore to a folder goes into the server's restore folder.
- If you acknowledge an anomaly on the phone, BombVault still deletes no old backups of that entry. That ends when you click **Stop keeping old backups** on the **Anomalies** page in a browser.
- Over the relay, no files can be saved.

## A lost phone {#instances}

On the **Instances** page of every server, click **Remove** on the phone's card. The phone still knows the twelve words, though. To lock it out for good:

1. On every server, open **Settings > Pairing** and click **Leave group**.
2. [Pair the servers again](pairing.md#pairing). This makes new words.

## A certificate or key changed {#certificates}

The app remembers each server's certificate and key. If one changes, it warns you. Trust the new one only if you know why, for example after a reinstall.

If a server turns away your phone, open that server in a browser, choose **Forget key** on the phone's card, confirm, and open the app again. If it happens a second time, someone else has your twelve words. Then pair everything again with new words.

## Without the app {#browser}

In Chrome or Edge, you can install BombVault's web interface as an app.
