# Receive and fetch backups

## Run a receiving server {#receiving-server}

A receiving server takes the other servers' copies and refuses deletes. BombVault starts it as the container `rest-server`.

1. On the **Instances** page, open **Receiving server** on this server's card.
2. Pick a folder on a share and a port. The default is 8000.
3. Confirm. BombVault starts the container and tests that it refuses deletes.

    ![The Receiving server window: append-only, with its address, its folder and one partner with a login.](assets/screenshots/offsite/receiver-dark.png#only-dark)
    ![The Receiving server window: append-only, with its address, its folder and one partner with a login.](assets/screenshots/offsite/receiver-light.png#only-light)

The other servers find it in **Add storage location** under **From your group**. Each gets its own login and folder. **Revoke login** takes one away, and its copies stay.

- **BombVault has its own IP**, for example on `br0`: fill in **Address for partners**.
- **The other server is somewhere else:** it must reach this address directly, for example over a VPN. The relay carries no backups.
- **A server outside your group** can use **Login outside the group**. Its password shows once.

## Watch what arrives {#receiver}

The receiving box can check the copies itself, so you notice when the sender goes quiet.

1. Switch on **Receiver** under **Settings > Instances**.
2. On the **Instances** page, open the sender's **Details**.
3. Add the received repository. You need no key, because the group provides it.

You see what has arrived and how old it is. BombVault checks the repository there and warns you when it is damaged, cannot be read, or got nothing within the time you set. It never writes to it.

## Fetch instead of receive {#fetcher}

With **Pull**, a server gets another server's backups by itself.

1. Switch on **Pull** under **Settings > Instances**.
2. In the other server's **Details**, add a source: the repository, the kind of backup and how often.
3. Wait for the plan, or click **Pull now**.

- The other server does not have to run. Only its repository must be reachable.
- `rclone:` addresses do not work here.
- A failed fetch is tried again the next day, and you get one message.
- Fetched copies only grow. BombVault does not clean them up. They lie in `pulled/<source id>` in the section's own folder. Delete that folder to start over.

To get something back, see [Fetched backups](restore-other-server.md#fetched).
