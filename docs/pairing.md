# Pair your servers

Paired servers form a group. They show each other's status and can keep copies for each other. You need twelve words and an approval.

![The pairing page with its three step cards.](assets/screenshots/offsite/pairing-dark.png#only-dark)
![The pairing page with its three step cards.](assets/screenshots/offsite/pairing-light.png#only-light)

## Step by step {#pairing}

Set a login password on both servers first. Without one, anyone who opens the interface can read the words.

1. On the first server, open **Settings > Pairing** and click **Generate phrase**. Copy the twelve words. Do this on one server only.
2. On the second server, open the same page, click **Enter phrase** and type or paste the words.
3. Go back to the first server. **Waiting for approval** lists the second one with a key. On the second server, **Settings > Pairing** shows **This instance's key**. If both are the same, click **Approve** on the first.
4. Do the same on the second server, if the first one waits there.

Next, give out [roles](roles.md).

Treat the words like a password. **Show phrase** shows them again, and **Leave group** takes the server out.

## Servers in different places {#relay}

On one network, servers find each other. Otherwise they use a relay, a server that passes messages between them. Pick one under **Settings > Pairing** in the **Relay** card:

| Relay | When |
|---|---|
| **ParleyPort** | The default. Nothing to set up. Up to 5 MB/s and 2 GB a day per group. |
| **Self-hosted** | You run the [ParleyPort](https://github.com/junkerderprovinz/parleyport) container. Enter its address on every server. |
| **This instance** | This BombVault is reachable from outside. Check **Address of this instance from outside**. |

Only **This instance** needs more setup:

- **In the reverse proxy**, the service that passes requests from the internet on to BombVault: let `/relay/connect`, `/relay/bridge` and `/relay/ygg` through and switch on WebSockets for them.
- **In the router:** forward the port of your outside address for UDP to the container's port 3443 (UDP). For `https://backup.example.com` the outside port is 443, for `https://backup.example.com:8443` it is 8443. The servers can then also connect directly.

Backups never go through a relay. Each server has to reach the storage location itself, for example over a VPN.

## What the relay sees {#relay-privacy}

Everything is encrypted between the members. The relay sees which device talks to which, when, and how much.
