# Receive and fetch backups

## Run a receiving server {#receiving-server}

A receiving server takes the other servers' copies and refuses deletes. BombVault starts it as the container `rest-server`.

1. Under **Settings > Instances**, switch on **Instances** in the **Multiple servers** card. The page is then in the menu.
2. On the **Instances** page, open **Receiving server** on this server's card.
3. Pick a folder on a share and a port. The default is 8000.
4. Confirm. BombVault starts the container and tests that it refuses deletes.

    ![The Receiving server window: append-only, with its address, its folder and one partner with a login.](assets/screenshots/offsite/receiver-dark.png#only-dark)
    ![The Receiving server window: append-only, with its address, its folder and one partner with a login.](assets/screenshots/offsite/receiver-light.png#only-light)

The other servers find it in **Add storage location** under **From your group**. Each gets its own login and folder. **Revoke login** takes one away, and its copies stay.

- **The BombVault container has its own IP address**, on Unraid for example with the network `br0`: enter your server's IP address in **Address for partners**, not the container's. Partners are the other servers.
- **The other server is somewhere else:** it must reach this address directly, for example over a VPN. The relay carries no backups.
- **A server outside your group** can use **Login outside the group**. Its password shows once.

## Watch what arrives {#receiver}

The server that receives the copies can check them itself. You then notice when nothing more comes from the other one. Do these steps on the receiving server:

1. Switch on **Receiver** under **Settings > Instances**.
2. On the **Instances** page, open the **Details** of the server that sends the copies.
3. Click **Add received repo** and enter a name. A repository is the folder that holds the backups. Pick yours under **Locations that instance reports**. You need no key, because the group provides it.

You see what has arrived and how old it is. BombVault warns you when the repository is damaged, cannot be read, or got nothing within the time you set. It never writes to it.

## Fetch instead of receive {#fetcher}

With **Pull**, a server gets another server's backups by itself. Do these steps on the server that should fetch:

1. Switch on **Pull** under **Settings > Instances**.
2. On the **Instances** page, open the other server's **Details** and click **Add source**.
3. Enter a name and pick what to fetch under **Locations that instance reports**. Then set the kind of backup and the schedule, and save.
4. Wait for the schedule, or click **Pull now**.

- The other server does not have to run. Only the place that holds its backups must be reachable.
- Places with an address that starts with `rclone:` do not work here. Cloud drives such as Google Drive are among them.
- A failed fetch is tried again the next day, and you get one message.
- Fetched copies only grow, because BombVault does not clean them up. They lie in the [own folder](own-folder.md) of that kind of backup, in the subfolder `pulled/<source id>`. To start over, delete only this subfolder. To see which `id` belongs to which source, open `https://tower:3443/api/pull/sources` in the browser you are signed in with. Put your server in place of `tower`.

To get something back, see [Fetched backups](restore-other-server.md#fetched).
