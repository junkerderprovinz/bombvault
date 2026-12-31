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

## Plan the phone from a server {#phone-plan}

A server can set when your phone [backs itself up](android.md#phone) and what goes in. The phone has to agree first.

1. In the app, open **Settings > Instances** and turn on **May change schedule and selection** under the server.
2. On that server, open **Instances** and click **Schedule and selection** on the phone's card.
3. Change what you like and click **Save**.

The phone fetches the change as soon as you open its app. It also looks after each backup, and about once an hour while it is charging on Wi-Fi. Until then it backs up the old way, and you can click **Take back**. Afterwards the window says whether the phone took the change over, and if not, why. A quiet notification on the phone tells you too.

| A server you allowed this can | It can never |
|---|---|
| See your list of apps, your folders and the names of your plans | See or change passwords and keys |
| Change when a backup runs, and the conditions for it: charging, Wi-Fi, battery level | Change where backups go or how many are kept |
| Choose apps, folders, SMS, call log, contacts, calendar and Wi-Fi networks | Delete or restore backups, or give the app permissions |

- If you change something on the phone after you opened the window on the server, the phone wins. It leaves out your whole change from the server, and you make it again.
- If you choose something BombVault may not read on the phone yet, such as SMS, only that part waits. The app's overview then shows what is missing, with an **Allow** button.
- When you turn the switch off, the server can change nothing from that moment, and a change that was still waiting is dropped. The same happens when you unpair the server.

## A lost phone {#instances}

On the **Instances** page of every server, click **Remove** on the phone's card. The phone still knows the twelve words, though. To lock it out for good:

1. On every server, open **Settings > Pairing** and click **Leave group**.
2. [Pair the servers again](pairing.md#pairing). This makes new words.

## A certificate or key changed {#certificates}

The app remembers each server's certificate and key. If one changes, it warns you. Trust the new one only if you know why, for example after a reinstall.

If a server turns away your phone, open that server in a browser, choose **Forget key** on the phone's card, confirm, and open the app again. If it happens a second time, someone else has your twelve words. Then pair everything again with new words.

## Without the app {#browser}

In Chrome or Edge, you can install BombVault's web interface as an app.
