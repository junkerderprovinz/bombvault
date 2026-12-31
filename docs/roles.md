# Instances and roles

The **Instances** page shows your group: who does what for whom, and a card per server. To see it, switch on **Instances** in the **Multiple servers** card under **Settings > Instances**. The page is then in the menu.

![The Instances page: the group as a net, and a card per instance with its role tiles, one of them Inactive.](assets/screenshots/offsite/instances-dark.png#only-dark)
![The Instances page: the group as a net, and a card per instance with its role tiles, one of them Inactive.](assets/screenshots/offsite/instances-light.png#only-light)

## Give a server a role {#roles}

1. On your server, open **Instances** and switch the role on in the other server's card.
2. Go to the other server and open **Instances** there. Your server's card has a badge.
3. Open **Details** on that card and click **Allow**.

| Role | What the other server does for yours |
|---|---|
| **Receiver** | Takes copies after every backup and refuses to delete them. |
| **Fetcher** | Fetches backups on its own schedule. For this, switch on **Settings > Instances > Pull** on the other server. |
| **ZFS server** | Takes [ZFS replicas](zfs-replica.md). |
| **Key keeper** | Keeps a [sealed copy of the recovery kit](key-keeper.md). |

The other server can take back a role at any time. A dashed line in the picture is a request still waiting.

## On a card {#cards}

- **Check now** asks a server to verify one section.
- **Details** shows its received repositories, sources and storage offers.
- **Inactive** means the server is off or a phone app is closed. **Remove** takes it off the page.
- **Without an instance** shows entries that belong to no server of your group, such as a received repository from before pairing. If one says **Pair again**, [pair](pairing.md) both servers first. Then click **Edit** on the entry and choose the instance.

A server can offer another one a place for its copies. The offer shows on the other server under **Details**. You can accept or decline it there.

Members cannot start, restore or delete anything on each other. [Nodes](nodes.md) are the exception. A phone can let a server [change its schedule and selection](android-server.md#phone-plan).
