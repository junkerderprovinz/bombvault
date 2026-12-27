# Pair your servers

Paired servers form a group. They show each other's status and can keep copies for each other. You need twelve words and an approval.

![The pairing page with its three step cards.](assets/screenshots/offsite/pairing-dark.png#only-dark)
![The pairing page with its three step cards.](assets/screenshots/offsite/pairing-light.png#only-light)

## Step by step {#pairing}

Set a login password on both servers first. Without one, anyone who opens the interface can read the words.

1. On the first server, open **Settings > Pairing** and click **Generate phrase**. Copy the twelve words. Do this on one server only.
2. On the second server, open the same page, click **Enter phrase** and type or paste the words.
3. Back on the first server, compare the key under **Waiting for approval** with the one the second server shows, then click **Approve**.
4. Do the same on the second server, if the first one waits there.

Next, give out [roles](roles.md).

Treat the words like a password. **Show phrase** shows them again, and **Leave group** takes the server out.

## Servers in different places {#relay}

On one network, servers find each other. Otherwise they use a relay. Pick one in the **Relay** card:

| Relay | When |
|---|---|
| **ParleyPort** | The default. Nothing to set up. Up to 5 MB/s and 2 GB a day per group. |
| **Self-hosted** | You run the [ParleyPort](https://github.com/junkerderprovinz/parleyport) container. Enter its address on every server. |
| **This instance** | This BombVault is reachable from outside. Check **Address of this instance from outside**. |

For **This instance**, your reverse proxy has to pass `/relay/connect`, `/relay/bridge` and `/relay/ygg` with WebSockets. For direct links, also forward UDP to the container's port `3443/udp`.

Backups never go through a relay. They go straight to the storage location, so the servers must reach that some other way.

## What the relay sees {#relay-privacy}

Everything is encrypted between the members. The relay sees which device talks to which, when, and how much.
