# Security

!!! danger "Who controls BombVault controls your server"
    BombVault may control all containers. If you set up SSH for VMs or ZFS, it has full access to the server as the user root. Set a [login password](login.md) and do not put BombVault on the internet unprotected.

## What to do {#checklist}

1. Set a long [login password](login.md).
2. Store the [recovery kit](recovery-kit.md) away from the server.
3. Keep one copy where nobody can delete it. See [Delete protection](delete-protection.md).
4. For access from outside, use the [phone app](android-server.md), a VPN, or a reverse proxy (a web server in front of BombVault) with its own login. For [assistants in the cloud](mcp-cloud.md), exempt only the paths named there.

Without a password, everyone on your network can do everything, including restore and delete.

## What needs a sign-in {#sign-in-needed}

With a password set, the following works only in the browser, once you have signed in at this server's web interface. A paired phone or an API token is not enough:

- deleting backups
- downloading the recovery kit, leaving it with a [key keeper](key-keeper.md) and making a new recovery code for it
- exports of the flash drive or the self-backup, and the bug report
- settings files with credentials
- [nodes](nodes.md), and [roles](roles.md) for other servers

Stored passwords are never shown. A location reads `rest:https://[redacted]@host/repo`. To point it at another server, type the password again.

## Phones and group members {#phones-and-members}

- **The twelve words are a password.** Anyone who has them can ask to join. You still have to approve them.
- **A paired phone** reaches only what the app shows. It cannot delete backups or read keys. See [What a phone may do](android-server.md#sign-in).
- **Members** sign their requests with a key of their own. If a member was set up again and is refused, click **Forget key** in its **Details**.
- **A member on BombVault 9.x** cannot sign. Anyone who knows the twelve words can therefore pretend to be that member. Update it.

## Nodes {#nodes}

Home is the server that plans the backups of others. Those others are called [nodes](nodes.md).

- **If home is taken over,** the attacker controls all its nodes.
- **If a node is taken over,** the attacker does not reach other nodes. On a receiving server, old backups cannot be deleted. The node can fill the disk, so give the receiving server enough room.

## Who can read the container log {#log}

Anyone who can read it can [reset the password](login.md#forgotten). That includes programs that show logs, such as Dozzle, and every container that may control Docker (access to `/var/run/docker.sock`).

## For scripts {#scripts}

Requests that change something need `Content-Type: application/json`. Without it, BombVault answers `415`. See [API](api.md).
