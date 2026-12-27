# Your servers in the app

Start and check backups from your phone, at home and away.

## Pair the phone {#pairing}

1. On a server, open **Settings > Pairing** and click **Show phrase**. A QR code shows beside the words.
2. In the app, open **Settings > Instances**, tap **Pair instance**, then **Scan QR code**.
3. On the server, click **Approve** under **Waiting for approval**.

The phone gets every server of the group. If you run a **Self-hosted** relay, use the QR code, because only it carries the relay's address. **Unpair** removes a server from the phone.

## Use it {#switch}

The **Instances** tab shows one server with its jobs and last runs. Start or cancel a job there, or tap the name to switch servers. **Open the full interface** opens the server's own pages, already signed in.

Away from home, this goes through the [relay](pairing.md#relay).

## What a phone may do {#sign-in}

| Without a password | Needs the password at the server's own address |
|---|---|
| Look at everything | Change settings and storage locations |
| Start and cancel backups | Delete backups |
| Restore, with a backup of the current state first | Keys and recovery kit |
| Put an entry on the schedule or take it off | Add entries, manage [nodes](nodes.md) |
| Acknowledge anomalies | Save files, except database dumps |

- A restore to a folder goes into the server's restore folder.
- If you acknowledge an anomaly on the phone, the old backups stay until someone clicks **Stop keeping old backups** at the server.
- Over the relay, no files can be saved.

## A lost phone {#instances}

On the **Instances** page of every server, click **Remove** on the phone's card. The phone still knows the twelve words, so to lock it out for good, click **Leave group** on every server and pair them again with new words.

## A certificate or key changed {#certificates}

The app remembers each server's certificate and key. If one changes, it warns you. Trust the new one only if you know why, for example after a reinstall.

If a server turns away your phone, open that server in a browser, choose **Forget key** on the phone's card, confirm, and open the app again. If it happens a second time, someone else has your twelve words. Then pair everything again with new words.

## Without the app {#browser}

In Chrome or Edge, you can install BombVault's web interface as an app.
